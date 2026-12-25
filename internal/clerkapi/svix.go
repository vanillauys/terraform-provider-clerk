package clerkapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
)

// WebhookEndpoint is one endpoint of the Svix app of the instance. Clerk
// sends its webhooks through Svix and has no API for the endpoints.
type WebhookEndpoint struct {
	ID          string `json:"id"`
	URL         string `json:"url"`
	Description string `json:"description"`
	Disabled    bool   `json:"disabled"`
	// EventTypes is nil when the endpoint receives every event.
	EventTypes []string `json:"eventTypes"`
}

// svixSession is a login to the Svix app of one instance.
type svixSession struct {
	client    *http.Client
	appURL    string
	token     string
	userAgent string
}

// svixError is an error response of Svix. Its format is not the Clerk format.
type svixError struct {
	status int
	body   string
}

func (e *svixError) Error() string { return fmt.Sprintf("Svix returned %d: %s", e.status, e.body) }

// svixLogin is the key in the login link that Clerk returns.
type svixLogin struct {
	AppID        string `json:"appId"`
	OneTimeToken string `json:"oneTimeToken"`
	Region       string `json:"region"`
}

// parseSvixLink reads the login key from the fragment of a link:
// https://app.svix.com/login?...#key=<base64 of a JSON object>. No error
// contains the link, because the link is a secret.
func parseSvixLink(link string) (*svixLogin, error) {
	_, key, _ := strings.Cut(link, "#key=")
	raw, err := base64.StdEncoding.DecodeString(key)
	login := &svixLogin{}
	if err != nil || json.Unmarshal(raw, login) != nil ||
		login.AppID == "" || login.OneTimeToken == "" || login.Region == "" {
		return nil, errors.New("the format of the Svix login link from Clerk is not known: update the provider, or report an issue")
	}
	return login, nil
}

// EnableSvix turns on the Svix integration of the instance and returns a login
// link. When the integration is on, it keeps the Svix app and its endpoints.
func (c *Client) EnableSvix(ctx context.Context) (*clerk.SvixWebhook, error) {
	created, err := c.SvixWebhooks.Create(ctx)
	if hasCode(err, "svix_app_exists") {
		return c.SvixWebhooks.RefreshURL(ctx)
	}
	if err == nil {
		settle(ctx)
	}
	return created, err
}

// DisableSvix turns off the Svix integration of the instance. Clerk deletes
// the Svix app with its endpoints.
func (c *Client) DisableSvix(ctx context.Context) error {
	_, err := c.SvixWebhooks.Delete(ctx)
	if err == nil {
		settle(ctx)
	}
	return err
}

// settle waits until Clerk reads the new state of the integration. Without
// the wait, a create directly after a delete fails with svix_app_exists, and
// EnableSvix then takes over an app that no longer exists.
func settle(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-time.After(settleTime):
	}
}

// svixApp logs in to the Svix app of the instance on the first call, and
// keeps the session for the next calls.
func (c *Client) svixApp(ctx context.Context) (*svixSession, error) {
	c.svixMu.Lock()
	defer c.svixMu.Unlock()
	if c.svix != nil {
		return c.svix, nil
	}
	link, err := c.SvixWebhooks.RefreshURL(ctx)
	if err != nil {
		return nil, err
	}
	login, err := parseSvixLink(link.SvixURL)
	if err != nil {
		return nil, err
	}
	api := "https://api." + login.Region + ".svix.com/api/v1"
	s := &svixSession{client: HTTPClient(), appURL: api + "/app/" + login.AppID, userAgent: c.userAgent}
	var auth struct {
		Token string `json:"token"`
	}
	if err := s.do(ctx, http.MethodPost, api+"/auth/one-time-token", Body{"oneTimeToken": login.OneTimeToken}, &auth); err != nil {
		return nil, err
	}
	s.token = auth.Token
	c.svix = s
	return s, nil
}

// do sends one request to Svix. A nil out ignores the response body.
func (s *svixSession) do(ctx context.Context, method, target string, body Body, out any) error {
	var payload io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, payload)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", s.userAgent)
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= http.StatusMultipleChoices {
		return &svixError{status: resp.StatusCode, body: string(raw)}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func (c *Client) webhookEndpoint(ctx context.Context, method, path string, body Body, out any) error {
	s, err := c.svixApp(ctx)
	if err != nil {
		return err
	}
	return s.do(ctx, method, s.appURL+"/endpoint"+path, body, out)
}

// CreateWebhookEndpoint adds an endpoint to the Svix app of the instance.
func (c *Client) CreateWebhookEndpoint(ctx context.Context, body Body) (*WebhookEndpoint, error) {
	out := &WebhookEndpoint{}
	return out, c.webhookEndpoint(ctx, http.MethodPost, "", body, out)
}

// GetWebhookEndpoint reads one endpoint.
func (c *Client) GetWebhookEndpoint(ctx context.Context, id string) (*WebhookEndpoint, error) {
	out := &WebhookEndpoint{}
	return out, c.webhookEndpoint(ctx, http.MethodGet, "/"+url.PathEscape(id), nil, out)
}

// FindWebhookEndpoint returns the id of the one endpoint with this URL. Svix
// allows many endpoints with the same URL. One page holds all the endpoints:
// 250 is the largest page, and Svix allows 50 endpoints by default.
func (c *Client) FindWebhookEndpoint(ctx context.Context, target string) (string, error) {
	var page struct {
		Data []WebhookEndpoint `json:"data"`
	}
	if err := c.webhookEndpoint(ctx, http.MethodGet, "?limit=250", nil, &page); err != nil {
		return "", err
	}
	var ids []string
	for _, e := range page.Data {
		if e.URL == target {
			ids = append(ids, e.ID)
		}
	}
	if len(ids) != 1 {
		return "", fmt.Errorf("want one endpoint with the URL %s, found %d %v", target, len(ids), ids)
	}
	return ids[0], nil
}

// UpdateWebhookEndpoint changes the fields in body. Svix keeps the value of
// an absent field.
func (c *Client) UpdateWebhookEndpoint(ctx context.Context, id string, body Body) (*WebhookEndpoint, error) {
	out := &WebhookEndpoint{}
	return out, c.webhookEndpoint(ctx, http.MethodPatch, "/"+url.PathEscape(id), body, out)
}

// DeleteWebhookEndpoint deletes one endpoint.
func (c *Client) DeleteWebhookEndpoint(ctx context.Context, id string) error {
	return c.webhookEndpoint(ctx, http.MethodDelete, "/"+url.PathEscape(id), nil, nil)
}

// GetWebhookEndpointSecret reads the signing secret (`whsec_...`) of an
// endpoint.
func (c *Client) GetWebhookEndpointSecret(ctx context.Context, id string) (string, error) {
	var out struct {
		Key string `json:"key"`
	}
	err := c.webhookEndpoint(ctx, http.MethodGet, "/"+url.PathEscape(id)+"/secret", nil, &out)
	return out.Key, err
}
