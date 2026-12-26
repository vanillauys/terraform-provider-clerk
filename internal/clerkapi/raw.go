package clerkapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/clerk/clerk-sdk-go/v2"
)

// Body is the JSON body of a raw call. Clerk keeps the value of an absent
// key, so a resource adds only the keys that it manages.
type Body map[string]any

// ToQuery implements clerk.Params.
func (Body) ToQuery() url.Values { return nil }

// ToMultipart implements clerk.Params.
func (Body) ToMultipart() ([]byte, string, error) { return nil, "", nil }

// call sends one request for an endpoint, or a field, that the SDK does not
// wrap yet. Escape each id in path with url.PathEscape.
func call[T any, PT interface {
	*T
	clerk.ResponseReader
}](ctx context.Context, b clerk.Backend, method, path string, body Body) (*T, error) {
	req := clerk.NewAPIRequest(method, path)
	if body != nil {
		req.SetParams(body)
	}
	out := new(T)
	if err := b.Call(ctx, req, PT(out)); err != nil {
		return nil, err
	}
	return out, nil
}

// OrganizationSettings adds the fields that the SDK type does not have.
type OrganizationSettings struct {
	clerk.OrganizationSettings
	SlugDisabled               bool `json:"slug_disabled"`
	ForceOrganizationSelection bool `json:"force_organization_selection"`
}

const organizationSettingsPath = "/instance/organization_settings"

// GetOrganizationSettings calls GET /instance/organization_settings.
func (c *Client) GetOrganizationSettings(ctx context.Context) (*OrganizationSettings, error) {
	return call[OrganizationSettings](ctx, c.backend, http.MethodGet, organizationSettingsPath, nil)
}

// UpdateOrganizationSettings calls PATCH /instance/organization_settings.
// Clerk sets force_organization_selection to true when a request has enabled
// but not force_organization_selection. This call sends the live value in
// that case, so an update of enabled changes only enabled.
func (c *Client) UpdateOrganizationSettings(ctx context.Context, body Body) (*OrganizationSettings, error) {
	const force = "force_organization_selection"
	_, hasEnabled := body["enabled"]
	_, hasForce := body[force]
	if hasEnabled && !hasForce {
		live, err := c.GetOrganizationSettings(ctx)
		if err != nil {
			return nil, err
		}
		body[force] = live.ForceOrganizationSelection
	}
	return call[OrganizationSettings](ctx, c.backend, http.MethodPatch, organizationSettingsPath, body)
}

// InstanceRestrictions adds the field that the SDK type does not have.
type InstanceRestrictions struct {
	clerk.InstanceRestrictions
	DisabledOnSignIn bool `json:"allowlist_blocklist_disabled_on_sign_in"`
}

// UpdateRestrictions calls PATCH /instance/restrictions. An empty body
// returns the current object without a change.
func (c *Client) UpdateRestrictions(ctx context.Context, body Body) (*InstanceRestrictions, error) {
	return call[InstanceRestrictions](ctx, c.backend, http.MethodPatch, "/instance/restrictions", body)
}

// UpdateInstance calls PATCH /instance. The response has no body.
func (c *Client) UpdateInstance(ctx context.Context, body Body) error {
	_, err := call[clerk.APIResource](ctx, c.backend, http.MethodPatch, "/instance", body)
	return err
}

// OAuthApplicationSettings is the object of
// /instance/oauth_application_settings.
type OAuthApplicationSettings struct {
	clerk.APIResource
	DynamicClientRegistration        bool      `json:"dynamic_oauth_client_registration"`
	DynamicClientAllowedScopes       *[]string `json:"dynamic_client_allowed_scopes"`
	DefaultScopes                    *[]string `json:"default_scopes"`
	JWTAccessTokens                  bool      `json:"oauth_jwt_access_tokens"`
	AudClaimEnabled                  bool      `json:"aud_claim_enabled"`
	AudClaimRefreshBackfillEnabled   bool      `json:"aud_claim_refresh_backfill_enabled"`
	PKCERequired                     bool      `json:"pkce_required"`
	RefreshTokenRotationGracePeriod  int64     `json:"refresh_token_rotation_grace_period"`
	RevokeGrantsOnSessionEnd         bool      `json:"revoke_oauth_grants_on_session_end"`
	RevokeGrantsOnPasswordChange     bool      `json:"revoke_oauth_grants_on_password_change"`
	ClientMetadataAdvertised         bool      `json:"client_id_metadata_documents_advertised"`
	ClientMetadataOnlyPreRegistered  bool      `json:"client_id_metadata_documents_only_allow_pre_registered_clients"`
	ClientMetadataBlockImplicitAllow bool      `json:"client_id_metadata_documents_block_implicitly_allowed_clients"`
}

const oauthApplicationSettingsPath = "/instance/oauth_application_settings"

// GetOAuthApplicationSettings calls GET /instance/oauth_application_settings.
func (c *Client) GetOAuthApplicationSettings(ctx context.Context) (*OAuthApplicationSettings, error) {
	return call[OAuthApplicationSettings](ctx, c.backend, http.MethodGet, oauthApplicationSettingsPath, nil)
}

// UpdateOAuthApplicationSettings calls PATCH
// /instance/oauth_application_settings.
func (c *Client) UpdateOAuthApplicationSettings(ctx context.Context, body Body) (*OAuthApplicationSettings, error) {
	return call[OAuthApplicationSettings](ctx, c.backend, http.MethodPatch, oauthApplicationSettingsPath, body)
}

// InstanceCommunication is the object of /instance/communication.
type InstanceCommunication struct {
	clerk.APIResource
	BlockedCountryCodes []string `json:"blocked_country_codes"`
}

// GetInstanceCommunication calls GET /instance/communication.
func (c *Client) GetInstanceCommunication(ctx context.Context) (*InstanceCommunication, error) {
	return call[InstanceCommunication](ctx, c.backend, http.MethodGet, "/instance/communication", nil)
}

// UpdateInstanceCommunication calls PATCH /instance/communication.
func (c *Client) UpdateInstanceCommunication(ctx context.Context, body Body) (*InstanceCommunication, error) {
	return call[InstanceCommunication](ctx, c.backend, http.MethodPatch, "/instance/communication", body)
}

// InstanceProtect is the object of /instance/protect.
type InstanceProtect struct {
	clerk.APIResource
	RulesEnabled bool `json:"rules_enabled"`
}

// GetInstanceProtect calls GET /instance/protect.
func (c *Client) GetInstanceProtect(ctx context.Context) (*InstanceProtect, error) {
	return call[InstanceProtect](ctx, c.backend, http.MethodGet, "/instance/protect", nil)
}

// UpdateInstanceProtect calls PATCH /instance/protect.
func (c *Client) UpdateInstanceProtect(ctx context.Context, body Body) (*InstanceProtect, error) {
	return call[InstanceProtect](ctx, c.backend, http.MethodPatch, "/instance/protect", body)
}

// RoleKey is the part of a role that a role set needs.
type RoleKey struct {
	Key string `json:"key"`
}

// RoleSet is one object of /role_sets.
type RoleSet struct {
	clerk.APIResource
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Key         string    `json:"key"`
	Description *string   `json:"description"`
	Type        string    `json:"type"`
	Roles       []RoleKey `json:"roles"`
	DefaultRole *RoleKey  `json:"default_role"`
	CreatorRole *RoleKey  `json:"creator_role"`
	CreatedAt   int64     `json:"created_at"`
	UpdatedAt   int64     `json:"updated_at"`
}

func roleSetPath(id string) string { return "/role_sets/" + url.PathEscape(id) }

type roleSetList struct {
	clerk.APIResource
	Data []RoleSet `json:"data"`
}

// InitialRoleSetKey returns the key of the role set that Clerk gives to a new
// organization.
func (c *Client) InitialRoleSetKey(ctx context.Context) (string, error) {
	list, err := call[roleSetList](ctx, c.backend, http.MethodGet, "/role_sets?limit=500", nil)
	if err != nil {
		return "", err
	}
	for _, s := range list.Data {
		if s.Type == "initial" {
			return s.Key, nil
		}
	}
	return "", errors.New("the instance has no initial role set")
}

// CreateRoleSet calls POST /role_sets. The SDK params have no
// default_role_key and no creator_role_key, and Clerk requires both.
func (c *Client) CreateRoleSet(ctx context.Context, body Body) (*RoleSet, error) {
	return call[RoleSet](ctx, c.backend, http.MethodPost, "/role_sets", body)
}

// GetRoleSet calls GET /role_sets/{id}. The id can also be the key.
func (c *Client) GetRoleSet(ctx context.Context, id string) (*RoleSet, error) {
	return call[RoleSet](ctx, c.backend, http.MethodGet, roleSetPath(id), nil)
}

// UpdateRoleSet calls PATCH /role_sets/{id}.
func (c *Client) UpdateRoleSet(ctx context.Context, id string, body Body) (*RoleSet, error) {
	return call[RoleSet](ctx, c.backend, http.MethodPatch, roleSetPath(id), body)
}

// AddRoleSetRoles calls POST /role_sets/{id}/roles.
func (c *Client) AddRoleSetRoles(ctx context.Context, id string, keys []string) (*RoleSet, error) {
	return call[RoleSet](ctx, c.backend, http.MethodPost, roleSetPath(id)+"/roles", Body{"role_keys": keys})
}

// ReplaceRoleSetRole calls POST /role_sets/{id}/roles/replace. It removes
// the role from the set and gives its members the role toKey.
func (c *Client) ReplaceRoleSetRole(ctx context.Context, id, key, toKey string) (*RoleSet, error) {
	return call[RoleSet](ctx, c.backend, http.MethodPost, roleSetPath(id)+"/roles/replace",
		Body{"role_key": key, "to_role_key": toKey})
}

// DeleteRoleSet calls DELETE /role_sets/{id}.
func (c *Client) DeleteRoleSet(ctx context.Context, id string) error {
	_, err := call[clerk.DeletedResource](ctx, c.backend, http.MethodDelete, roleSetPath(id), nil)
	return err
}

// Organization adds the fields that the SDK type does not have.
type Organization struct {
	clerk.Organization
	SelfServeSSOEnabled           bool `json:"self_serve_sso_enabled"`
	SelfServeDirectorySyncEnabled bool `json:"self_serve_directory_sync_enabled"`
}

func organizationPath(id string) string { return "/organizations/" + url.PathEscape(id) }

// CreateOrganization calls POST /organizations.
func (c *Client) CreateOrganization(ctx context.Context, body Body) (*Organization, error) {
	return call[Organization](ctx, c.backend, http.MethodPost, "/organizations", body)
}

// GetOrganization calls GET /organizations/{id}.
func (c *Client) GetOrganization(ctx context.Context, id string) (*Organization, error) {
	return call[Organization](ctx, c.backend, http.MethodGet, organizationPath(id), nil)
}

// UpdateOrganization calls PATCH /organizations/{id}.
func (c *Client) UpdateOrganization(ctx context.Context, id string, body Body) (*Organization, error) {
	return call[Organization](ctx, c.backend, http.MethodPatch, organizationPath(id), body)
}

// ReplaceOrganizationMetadata calls PUT /organizations/{id}/metadata. Clerk
// replaces each metadata field in the body and keeps an absent field.
func (c *Client) ReplaceOrganizationMetadata(ctx context.Context, id string, body Body) (*Organization, error) {
	return call[Organization](ctx, c.backend, http.MethodPut, organizationPath(id)+"/metadata", body)
}

// CreateMembership calls POST /organizations/{id}/memberships. The SDK params
// have no metadata.
func (c *Client) CreateMembership(ctx context.Context, organizationID string, body Body) (*clerk.OrganizationMembership, error) {
	return call[clerk.OrganizationMembership](ctx, c.backend, http.MethodPost,
		organizationPath(organizationID)+"/memberships", body)
}

// MergeMembershipMetadata calls PATCH
// /organizations/{id}/memberships/{user_id}/metadata. Clerk merges the body
// into the metadata and removes a key that is null. A membership has no
// endpoint that replaces the metadata.
func (c *Client) MergeMembershipMetadata(ctx context.Context, organizationID, userID string, body Body) (*clerk.OrganizationMembership, error) {
	return call[clerk.OrganizationMembership](ctx, c.backend, http.MethodPatch,
		organizationPath(organizationID)+"/memberships/"+url.PathEscape(userID)+"/metadata", body)
}

// OAuthApplication adds the fields that the SDK type does not have.
type OAuthApplication struct {
	clerk.OAuthApplication
	RedirectURIs                    []string `json:"redirect_uris"`
	PKCERequired                    bool     `json:"pkce_required"`
	DeviceAuthorizationGrantEnabled bool     `json:"device_authorization_grant_enabled"`
}

func oauthApplicationPath(id string) string { return "/oauth_applications/" + url.PathEscape(id) }

// CreateOAuthApplication calls POST /oauth_applications.
func (c *Client) CreateOAuthApplication(ctx context.Context, body Body) (*OAuthApplication, error) {
	return call[OAuthApplication](ctx, c.backend, http.MethodPost, "/oauth_applications", body)
}

// GetOAuthApplication calls GET /oauth_applications/{id}.
func (c *Client) GetOAuthApplication(ctx context.Context, id string) (*OAuthApplication, error) {
	return call[OAuthApplication](ctx, c.backend, http.MethodGet, oauthApplicationPath(id), nil)
}

// UpdateOAuthApplication calls PATCH /oauth_applications/{id}.
func (c *Client) UpdateOAuthApplication(ctx context.Context, id string, body Body) (*OAuthApplication, error) {
	return call[OAuthApplication](ctx, c.backend, http.MethodPatch, oauthApplicationPath(id), body)
}
