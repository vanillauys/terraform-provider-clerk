package clerkapi

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/url"

	"github.com/clerk/clerk-sdk-go/v2"
)

// Platform is a client for the Clerk Platform API. That API manages the
// applications of a workspace, and it uses its own key (`ak_...`).
type Platform struct {
	backend clerk.Backend
}

// NewPlatform builds a Platform client. An empty apiURL keeps the default
// https://api.clerk.com/v1.
func NewPlatform(platformKey, apiURL, version string) *Platform {
	return &Platform{backend: clerk.NewBackend(backendConfig(platformKey, apiURL, version))}
}

// Application is one object of /platform/applications.
type Application struct {
	clerk.APIResource
	ID        string                `json:"application_id"`
	Name      string                `json:"name"`
	Instances []ApplicationInstance `json:"instances"`
}

// ApplicationInstance is one instance of an application.
type ApplicationInstance struct {
	ID              string `json:"instance_id"`
	EnvironmentType string `json:"environment_type"`
	SecretKey       string `json:"secret_key"`
	PublishableKey  string `json:"publishable_key"`
}

func applicationPath(id string) string { return "/platform/applications/" + url.PathEscape(id) }

// CreateApplication calls POST /platform/applications.
func (p *Platform) CreateApplication(ctx context.Context, body Body) (*Application, error) {
	return call[Application](ctx, p.backend, http.MethodPost, "/platform/applications", body)
}

// GetApplication calls GET /platform/applications/{id} with the secret keys.
func (p *Platform) GetApplication(ctx context.Context, id string) (*Application, error) {
	return call[Application](ctx, p.backend, http.MethodGet, applicationPath(id)+"?include_secret_keys=true", nil)
}

// UpdateApplication calls PATCH /platform/applications/{id}.
func (p *Platform) UpdateApplication(ctx context.Context, id string, body Body) (*Application, error) {
	return call[Application](ctx, p.backend, http.MethodPatch, applicationPath(id), body)
}

// DeleteApplication calls DELETE /platform/applications/{id}.
func (p *Platform) DeleteApplication(ctx context.Context, id string) error {
	_, err := call[clerk.APIResource](ctx, p.backend, http.MethodDelete, applicationPath(id), nil)
	return err
}

// upload is the body of a request with one file.
type upload []byte

// ToQuery implements clerk.Params.
func (upload) ToQuery() url.Values { return nil }

// ToMultipart implements clerk.Params.
func (u upload) ToMultipart() ([]byte, string, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", "image")
	if err != nil {
		return nil, "", err
	}
	if _, err := part.Write(u); err != nil {
		return nil, "", err
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return body.Bytes(), w.FormDataContentType(), nil
}

// UploadApplicationImage calls POST /platform/applications/{id}/{kind}. The
// kind is "logo" or "favicon".
func (p *Platform) UploadApplicationImage(ctx context.Context, id, kind string, image []byte) error {
	req := clerk.NewMultipartAPIRequest(http.MethodPost, applicationPath(id)+"/"+kind)
	req.SetParams(upload(image))
	return p.backend.Call(ctx, req, &clerk.APIResource{})
}

// DeleteApplicationImage calls DELETE /platform/applications/{id}/{kind}.
func (p *Platform) DeleteApplicationImage(ctx context.Context, id, kind string) error {
	_, err := call[clerk.APIResource](ctx, p.backend, http.MethodDelete, applicationPath(id)+"/"+kind, nil)
	return err
}

// ApplicationDomain is a domain of the production instance of an application.
type ApplicationDomain struct {
	clerk.APIResource
	ID                string      `json:"id"`
	Name              string      `json:"name"`
	IsProviderDomain  bool        `json:"is_provider_domain"`
	IsSatellite       bool        `json:"is_satellite"`
	FrontendAPIURL    string      `json:"frontend_api_url"`
	AccountsPortalURL *string     `json:"accounts_portal_url"`
	ProxyURL          *string     `json:"proxy_url"`
	CNAMETargets      []DNSTarget `json:"cname_targets"`
}

// DNSTarget is one DNS record that Clerk needs for a domain.
type DNSTarget struct {
	Host     string `json:"host"`
	Value    string `json:"value"`
	Required bool   `json:"required"`
}

// CreateApplicationDomain calls POST /platform/applications/{id}/domains.
func (p *Platform) CreateApplicationDomain(ctx context.Context, applicationID string, body Body) (*ApplicationDomain, error) {
	return call[ApplicationDomain](ctx, p.backend, http.MethodPost, applicationPath(applicationID)+"/domains", body)
}

// GetApplicationDomain calls GET /platform/applications/{id}/domains/{domain}.
// The domain can be an id or a name.
func (p *Platform) GetApplicationDomain(ctx context.Context, applicationID, domain string) (*ApplicationDomain, error) {
	return call[ApplicationDomain](ctx, p.backend, http.MethodGet, applicationPath(applicationID)+"/domains/"+url.PathEscape(domain), nil)
}

// DeleteApplicationDomain calls DELETE
// /platform/applications/{id}/domains/{domain}.
func (p *Platform) DeleteApplicationDomain(ctx context.Context, applicationID, domain string) error {
	_, err := call[clerk.APIResource](ctx, p.backend, http.MethodDelete, applicationPath(applicationID)+"/domains/"+url.PathEscape(domain), nil)
	return err
}

// InstanceConfig is the free-form configuration of an instance. Each value
// keeps the JSON that Clerk returned.
type InstanceConfig struct {
	clerk.APIResource
	Values map[string]json.RawMessage
}

// UnmarshalJSON implements json.Unmarshaler.
func (c *InstanceConfig) UnmarshalJSON(b []byte) error {
	return json.Unmarshal(b, &c.Values)
}

func instanceConfigPath(applicationID, instance string) string {
	return applicationPath(applicationID) + "/instances/" + url.PathEscape(instance) + "/config"
}

// GetInstanceConfig calls GET .../config for the given top-level keys. The
// instance can be an id, "development", or "production".
func (p *Platform) GetInstanceConfig(ctx context.Context, applicationID, instance string, keys []string) (*InstanceConfig, error) {
	path := instanceConfigPath(applicationID, instance)
	if len(keys) > 0 {
		path += "?" + url.Values{"keys": keys}.Encode()
	}
	return call[InstanceConfig](ctx, p.backend, http.MethodGet, path, nil)
}

// UpdateInstanceConfig calls PATCH .../config. The destructive parameter
// lets Clerk clear a key that the body sets to null.
func (p *Platform) UpdateInstanceConfig(ctx context.Context, applicationID, instance string, body Body) error {
	_, err := call[clerk.APIResource](ctx, p.backend, http.MethodPatch,
		instanceConfigPath(applicationID, instance)+"?destructive=true", body)
	return err
}
