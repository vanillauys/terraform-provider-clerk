// Package instanceoauth provides the clerk_instance_oauth_application_settings
// singleton: the settings that apply to every OAuth application of the
// instance.
package instanceoauth

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
	"github.com/vanillauys/terraform-provider-clerk/internal/tfutil"
)

var (
	_ resource.Resource                = (*oauthSettingsResource)(nil)
	_ resource.ResourceWithConfigure   = (*oauthSettingsResource)(nil)
	_ resource.ResourceWithImportState = (*oauthSettingsResource)(nil)
)

type oauthSettingsResource struct {
	client *clerkapi.Client
}

type resourceModel struct {
	ID                               types.String `tfsdk:"id"`
	DynamicClientRegistration        types.Bool   `tfsdk:"dynamic_oauth_client_registration"`
	DynamicClientAllowedScopes       types.Set    `tfsdk:"dynamic_client_allowed_scopes"`
	DefaultScopes                    types.Set    `tfsdk:"default_scopes"`
	JWTAccessTokens                  types.Bool   `tfsdk:"oauth_jwt_access_tokens"`
	AudClaimEnabled                  types.Bool   `tfsdk:"aud_claim_enabled"`
	AudClaimRefreshBackfillEnabled   types.Bool   `tfsdk:"aud_claim_refresh_backfill_enabled"`
	PKCERequired                     types.Bool   `tfsdk:"pkce_required"`
	RefreshTokenRotationGracePeriod  types.Int64  `tfsdk:"refresh_token_rotation_grace_period"`
	RevokeGrantsOnSessionEnd         types.Bool   `tfsdk:"revoke_oauth_grants_on_session_end"`
	RevokeGrantsOnPasswordChange     types.Bool   `tfsdk:"revoke_oauth_grants_on_password_change"`
	ClientMetadataAdvertised         types.Bool   `tfsdk:"client_id_metadata_documents_advertised"`
	ClientMetadataOnlyPreRegistered  types.Bool   `tfsdk:"client_id_metadata_documents_only_allow_pre_registered_clients"`
	ClientMetadataBlockImplicitAllow types.Bool   `tfsdk:"client_id_metadata_documents_block_implicitly_allowed_clients"`
}

// NewResource returns the clerk_instance_oauth_application_settings resource.
func NewResource() resource.Resource { return &oauthSettingsResource{} }

func (r *oauthSettingsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_instance_oauth_application_settings"
}

func boolAttr(description string) schema.Attribute {
	return schema.BoolAttribute{
		Optional:    true,
		Computed:    true,
		Description: description,
	}
}

func (r *oauthSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Settings for all OAuth applications of the instance. This is a singleton: create adopts the " +
			"instance, and destroy only removes the resource from state. An attribute that you do not set keeps the " +
			"value of the instance.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Instance id.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"dynamic_oauth_client_registration": boolAttr("Let a client register itself (RFC 7591)."),
			"dynamic_client_allowed_scopes": schema.SetAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Scopes that a client that registers itself can have. Set `[]` to remove the limit.",
			},
			"default_scopes": schema.SetAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Scopes for a client that registers itself without scopes. They must be in " +
					"`dynamic_client_allowed_scopes`. Set `[]` to clear them.",
			},
			"oauth_jwt_access_tokens":            boolAttr("Issue JWT access tokens. With `false`, the access tokens are opaque."),
			"aud_claim_enabled":                  boolAttr("Add an `aud` claim to the access token from the `resource` parameter (RFC 8707)."),
			"aud_claim_refresh_backfill_enabled": boolAttr("Let a refresh grant without a resource take the resource of the request."),
			"pkce_required":                      boolAttr("Require PKCE with S256 for every new authorization code request."),
			"refresh_token_rotation_grace_period": schema.Int64Attribute{
				Optional: true,
				Computed: true,
				Description: "Seconds after a refresh in which the client can use the previous refresh token one " +
					"more time.",
			},
			"revoke_oauth_grants_on_session_end":     boolAttr("End an OAuth grant when the session in which the user approved it ends."),
			"revoke_oauth_grants_on_password_change": boolAttr("Revoke the OAuth grants of a user when a password change signs out the other sessions."),
			"client_id_metadata_documents_advertised": boolAttr("Show support for Client ID Metadata Documents in the " +
				"metadata of the authorization server."),
			"client_id_metadata_documents_only_allow_pre_registered_clients": boolAttr("Reject a new client that uses a " +
				"Client ID Metadata Document and that nobody registered before."),
			"client_id_metadata_documents_block_implicitly_allowed_clients": boolAttr("Reject a client that uses a Client " +
				"ID Metadata Document and that nobody allowed explicitly."),
		},
	}
}

func (r *oauthSettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := tfutil.ClientFromProviderData(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if c != nil {
		r.client = c
	}
}

func updateBody(m resourceModel) clerkapi.Body {
	body := clerkapi.Body{}
	tfutil.SetKnown(body, "dynamic_oauth_client_registration", m.DynamicClientRegistration)
	setScopes(body, "dynamic_client_allowed_scopes", m.DynamicClientAllowedScopes)
	setScopes(body, "default_scopes", m.DefaultScopes)
	tfutil.SetKnown(body, "oauth_jwt_access_tokens", m.JWTAccessTokens)
	tfutil.SetKnown(body, "aud_claim_enabled", m.AudClaimEnabled)
	tfutil.SetKnown(body, "aud_claim_refresh_backfill_enabled", m.AudClaimRefreshBackfillEnabled)
	tfutil.SetKnown(body, "pkce_required", m.PKCERequired)
	tfutil.SetKnown(body, "refresh_token_rotation_grace_period", m.RefreshTokenRotationGracePeriod)
	tfutil.SetKnown(body, "revoke_oauth_grants_on_session_end", m.RevokeGrantsOnSessionEnd)
	tfutil.SetKnown(body, "revoke_oauth_grants_on_password_change", m.RevokeGrantsOnPasswordChange)
	tfutil.SetKnown(body, "client_id_metadata_documents_advertised", m.ClientMetadataAdvertised)
	tfutil.SetKnown(body, "client_id_metadata_documents_only_allow_pre_registered_clients", m.ClientMetadataOnlyPreRegistered)
	tfutil.SetKnown(body, "client_id_metadata_documents_block_implicitly_allowed_clients", m.ClientMetadataBlockImplicitAllow)
	return body
}

// setScopes sends null for an empty set: only null clears the scopes.
func setScopes(body clerkapi.Body, key string, v types.Set) {
	tfutil.SetKnown(body, key, v)
	if tfutil.Known(v) && len(v.Elements()) == 0 {
		body[key] = nil
	}
}

func flatten(s *clerkapi.OAuthApplicationSettings, m *resourceModel) {
	m.DynamicClientRegistration = types.BoolValue(s.DynamicClientRegistration)
	m.DynamicClientAllowedScopes = scopeSet(s.DynamicClientAllowedScopes)
	m.DefaultScopes = scopeSet(s.DefaultScopes)
	m.JWTAccessTokens = types.BoolValue(s.JWTAccessTokens)
	m.AudClaimEnabled = types.BoolValue(s.AudClaimEnabled)
	m.AudClaimRefreshBackfillEnabled = types.BoolValue(s.AudClaimRefreshBackfillEnabled)
	m.PKCERequired = types.BoolValue(s.PKCERequired)
	m.RefreshTokenRotationGracePeriod = types.Int64Value(s.RefreshTokenRotationGracePeriod)
	m.RevokeGrantsOnSessionEnd = types.BoolValue(s.RevokeGrantsOnSessionEnd)
	m.RevokeGrantsOnPasswordChange = types.BoolValue(s.RevokeGrantsOnPasswordChange)
	m.ClientMetadataAdvertised = types.BoolValue(s.ClientMetadataAdvertised)
	m.ClientMetadataOnlyPreRegistered = types.BoolValue(s.ClientMetadataOnlyPreRegistered)
	m.ClientMetadataBlockImplicitAllow = types.BoolValue(s.ClientMetadataBlockImplicitAllow)
}

// scopeSet returns an empty set for null, the value that setScopes clears.
func scopeSet(scopes *[]string) types.Set {
	if scopes == nil {
		return tfutil.StringSet(nil)
	}
	return tfutil.StringSet(*scopes)
}

func (r *oauthSettingsResource) apply(ctx context.Context, plan *resourceModel, diags *diag.Diagnostics) {
	res, err := r.client.UpdateOAuthApplicationSettings(ctx, updateBody(*plan))
	if err != nil {
		diags.AddError("Updating instance OAuth application settings", err.Error())
		return
	}
	flatten(res, plan)
	instance, err := r.client.GetInstance(ctx)
	if err != nil {
		diags.AddError("Reading instance", err.Error())
		return
	}
	plan.ID = types.StringValue(instance.ID)
}

func (r *oauthSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.apply(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *oauthSettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	res, err := r.client.GetOAuthApplicationSettings(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Reading instance OAuth application settings", err.Error())
		return
	}
	flatten(res, &state)
	instance, err := r.client.GetInstance(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Reading instance", err.Error())
		return
	}
	state.ID = types.StringValue(instance.ID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *oauthSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.apply(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *oauthSettingsResource) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddWarning("Instance OAuth application settings kept",
		"clerk_instance_oauth_application_settings is a singleton: destroy only removes it from state; the configuration stays on the instance")
}

func (r *oauthSettingsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Any id works; Read replaces it with the real instance id.
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
