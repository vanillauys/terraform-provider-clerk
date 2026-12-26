package clerkapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/clerk/clerk-sdk-go/v2"
)

// EnterpriseConnection is one object of /enterprise_connections. The SDK has
// no write support for this endpoint.
type EnterpriseConnection struct {
	clerk.APIResource
	ID                               string            `json:"id"`
	Name                             string            `json:"name"`
	Provider                         string            `json:"provider"`
	Active                           bool              `json:"active"`
	Domains                          []string          `json:"domains"`
	OrganizationID                   *string           `json:"organization_id"`
	SyncUserAttributes               bool              `json:"sync_user_attributes"`
	DisableAdditionalIdentifications bool              `json:"disable_additional_identifications"`
	AllowOrganizationAccountLinking  bool              `json:"allow_organization_account_linking"`
	CustomAttributes                 []CustomAttribute `json:"custom_attributes"`
	SAML                             *EnterpriseSAML   `json:"saml_connection"`
	OIDC                             *EnterpriseOIDC   `json:"oauth_config"`
	CreatedAt                        int64             `json:"created_at"`
	UpdatedAt                        int64             `json:"updated_at"`
}

// CustomAttribute maps one IdP attribute to the metadata of the user.
type CustomAttribute struct {
	Name          string `json:"name"`
	Key           string `json:"key"`
	SSOPath       string `json:"sso_path"`
	DirectoryPath string `json:"directory_path"`
	MultiValued   bool   `json:"multi_valued"`
}

// EnterpriseSAML is the SAML part of an enterprise connection.
type EnterpriseSAML struct {
	ID              string  `json:"id"`
	IdpEntityID     *string `json:"idp_entity_id"`
	IdpSSOURL       *string `json:"idp_sso_url"`
	IdpCertificates []struct {
		Certificate string `json:"certificate"`
	} `json:"idp_certificates"`
	IdpMetadataURL    *string `json:"idp_metadata_url"`
	AcsURL            string  `json:"acs_url"`
	SPEntityID        string  `json:"sp_entity_id"`
	SPMetadataURL     string  `json:"sp_metadata_url"`
	AllowSubdomains   bool    `json:"allow_subdomains"`
	AllowIdpInitiated bool    `json:"allow_idp_initiated"`
	ForceAuthn        bool    `json:"force_authn"`
	LoginHint         struct {
		Mode   string  `json:"mode"`
		Source *string `json:"source"`
	} `json:"login_hint"`
}

// EnterpriseOIDC is the OIDC part of an enterprise connection.
type EnterpriseOIDC struct {
	ClientID     *string `json:"client_id"`
	DiscoveryURL *string `json:"discovery_url"`
	AuthURL      *string `json:"auth_url"`
	TokenURL     *string `json:"token_url"`
	UserInfoURL  *string `json:"user_info_url"`
	RedirectURI  *string `json:"redirect_uri"`
	RequiresPKCE bool    `json:"requires_pkce"`
}

func enterpriseConnectionPath(id string) string {
	return "/enterprise_connections/" + url.PathEscape(id)
}

// CreateEnterpriseConnection calls POST /enterprise_connections.
func (c *Client) CreateEnterpriseConnection(ctx context.Context, body Body) (*EnterpriseConnection, error) {
	return call[EnterpriseConnection](ctx, c.backend, http.MethodPost, "/enterprise_connections", body)
}

// GetEnterpriseConnection calls GET /enterprise_connections/{id}.
func (c *Client) GetEnterpriseConnection(ctx context.Context, id string) (*EnterpriseConnection, error) {
	return call[EnterpriseConnection](ctx, c.backend, http.MethodGet, enterpriseConnectionPath(id), nil)
}

// UpdateEnterpriseConnection calls PATCH /enterprise_connections/{id}.
func (c *Client) UpdateEnterpriseConnection(ctx context.Context, id string, body Body) (*EnterpriseConnection, error) {
	return call[EnterpriseConnection](ctx, c.backend, http.MethodPatch, enterpriseConnectionPath(id), body)
}

// DeleteEnterpriseConnection calls DELETE /enterprise_connections/{id}.
func (c *Client) DeleteEnterpriseConnection(ctx context.Context, id string) error {
	_, err := call[clerk.DeletedResource](ctx, c.backend, http.MethodDelete, enterpriseConnectionPath(id), nil)
	return err
}

// Directory is one object of /directories.
type Directory struct {
	clerk.APIResource
	ID                      string            `json:"id"`
	Name                    string            `json:"name"`
	EnterpriseConnectionID  *string           `json:"enterprise_connection_id"`
	EndpointURL             string            `json:"endpoint_url"`
	Provider                string            `json:"provider"`
	Enabled                 bool              `json:"enabled"`
	Paused                  bool              `json:"paused"`
	GroupRoleMappingEnabled bool              `json:"group_role_mapping_enabled"`
	AttributeMapping        map[string]string `json:"attribute_mapping"`
	CreatedAt               int64             `json:"created_at"`
	UpdatedAt               int64             `json:"updated_at"`
	// APIKey is in the create response only.
	APIKey *string `json:"api_key"`
}

// GroupRoleMapping gives the members of a directory group a role.
type GroupRoleMapping struct {
	DirectoryGroupID string `json:"directory_group_id"`
	Role             struct {
		ID string `json:"id"`
	} `json:"role"`
	Precedence int64 `json:"precedence"`
}

type groupRoleMappingList struct {
	clerk.APIResource
	Data []GroupRoleMapping `json:"data"`
}

func directoryPath(id string) string { return "/directories/" + url.PathEscape(id) }

// CreateDirectory calls POST /directories.
func (c *Client) CreateDirectory(ctx context.Context, body Body) (*Directory, error) {
	return call[Directory](ctx, c.backend, http.MethodPost, "/directories", body)
}

// GetDirectory calls GET /directories/{id}.
func (c *Client) GetDirectory(ctx context.Context, id string) (*Directory, error) {
	return call[Directory](ctx, c.backend, http.MethodGet, directoryPath(id), nil)
}

// UpdateDirectory calls PATCH /directories/{id}.
func (c *Client) UpdateDirectory(ctx context.Context, id string, body Body) (*Directory, error) {
	return call[Directory](ctx, c.backend, http.MethodPatch, directoryPath(id), body)
}

// DeleteDirectory calls DELETE /directories/{id}.
func (c *Client) DeleteDirectory(ctx context.Context, id string) error {
	_, err := call[clerk.DeletedResource](ctx, c.backend, http.MethodDelete, directoryPath(id), nil)
	return err
}

// ListGroupRoleMappings calls GET /directories/{id}/group_role_mappings.
// Clerk returns the mappings in the order of their precedence.
func (c *Client) ListGroupRoleMappings(ctx context.Context, directoryID string) ([]GroupRoleMapping, error) {
	list, err := call[groupRoleMappingList](ctx, c.backend, http.MethodGet, directoryPath(directoryID)+"/group_role_mappings", nil)
	if err != nil {
		return nil, err
	}
	return list.Data, nil
}

// ReplaceGroupRoleMappings calls PUT /directories/{id}/group_role_mappings.
// The order of the mappings sets their precedence.
func (c *Client) ReplaceGroupRoleMappings(ctx context.Context, directoryID string, mappings []Body) error {
	_, err := call[groupRoleMappingList](ctx, c.backend, http.MethodPut,
		directoryPath(directoryID)+"/group_role_mappings", Body{"mappings": mappings})
	return err
}

// SSOBypassUser is one object of /sso_bypass_allowlist_users.
type SSOBypassUser struct {
	clerk.APIResource
	UserID    string `json:"user_id"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// ssoBypassUsers is the response of GET /sso_bypass_allowlist_users: a plain
// JSON array.
type ssoBypassUsers struct {
	clerk.APIResource
	users []SSOBypassUser
}

func (l *ssoBypassUsers) UnmarshalJSON(b []byte) error { return json.Unmarshal(b, &l.users) }

const ssoBypassPath = "/sso_bypass_allowlist_users"

// AddSSOBypassUser calls POST /sso_bypass_allowlist_users.
func (c *Client) AddSSOBypassUser(ctx context.Context, userID string) (*SSOBypassUser, error) {
	return call[SSOBypassUser](ctx, c.backend, http.MethodPost, ssoBypassPath, Body{"user_id": userID})
}

// ListSSOBypassUsers calls GET /sso_bypass_allowlist_users.
func (c *Client) ListSSOBypassUsers(ctx context.Context) ([]SSOBypassUser, error) {
	list, err := call[ssoBypassUsers](ctx, c.backend, http.MethodGet, ssoBypassPath, nil)
	if err != nil {
		return nil, err
	}
	return list.users, nil
}

// RemoveSSOBypassUser calls DELETE /sso_bypass_allowlist_users/{user_id}.
func (c *Client) RemoveSSOBypassUser(ctx context.Context, userID string) error {
	_, err := call[clerk.DeletedResource](ctx, c.backend, http.MethodDelete, ssoBypassPath+"/"+url.PathEscape(userID), nil)
	return err
}
