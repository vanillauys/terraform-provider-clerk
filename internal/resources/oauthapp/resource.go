// Package oauthapp provides the clerk_oauth_application resource: the
// instance as an OAuth identity provider for other applications.
package oauthapp

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
	"github.com/vanillauys/terraform-provider-clerk/internal/tfutil"
)

var (
	_ resource.Resource                   = (*oauthAppResource)(nil)
	_ resource.ResourceWithConfigure      = (*oauthAppResource)(nil)
	_ resource.ResourceWithImportState    = (*oauthAppResource)(nil)
	_ resource.ResourceWithValidateConfig = (*oauthAppResource)(nil)
)

type oauthAppResource struct {
	client *clerkapi.Client
}

type resourceModel struct {
	ID                              types.String `tfsdk:"id"`
	Name                            types.String `tfsdk:"name"`
	CallbackURL                     types.String `tfsdk:"callback_url"`
	RedirectURIs                    types.Set    `tfsdk:"redirect_uris"`
	PKCERequired                    types.Bool   `tfsdk:"pkce_required"`
	DeviceAuthorizationGrantEnabled types.Bool   `tfsdk:"device_authorization_grant_enabled"`
	Scopes                          types.String `tfsdk:"scopes"`
	Public                          types.Bool   `tfsdk:"public"`
	ConsentScreenEnabled            types.Bool   `tfsdk:"consent_screen_enabled"`
	ClientID                        types.String `tfsdk:"client_id"`
	ClientSecret                    types.String `tfsdk:"client_secret"`
	AuthorizeURL                    types.String `tfsdk:"authorize_url"`
	TokenFetchURL                   types.String `tfsdk:"token_fetch_url"`
	UserInfoURL                     types.String `tfsdk:"user_info_url"`
	DiscoveryURL                    types.String `tfsdk:"discovery_url"`
	tfutil.Timestamps
}

func NewResource() resource.Resource { return &oauthAppResource{} }

func (r *oauthAppResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_oauth_application"
}

func (r *oauthAppResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An OAuth application: the instance acts as an OAuth identity provider " +
			"for another application.",
		Attributes: map[string]schema.Attribute{
			"created_at": tfutil.CreatedAtAttribute(),
			"updated_at": tfutil.UpdatedAtAttribute(),
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "OAuth application id.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Application name, shown on the consent screen.",
			},
			"callback_url": schema.StringAttribute{
				Optional:           true,
				Computed:           true,
				DeprecationMessage: "Use redirect_uris instead. Clerk keeps callback_url only for old clients.",
				Description: "The single redirect URI of the application. Use `redirect_uris` instead: you can set " +
					"only one of the two. When you set `redirect_uris`, this is one of them.",
			},
			"redirect_uris": schema.SetAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Redirect URIs of the application. Clerk cannot clear the list, so if you remove " +
					"this attribute, the application keeps its current URIs.",
			},
			"pkce_required": schema.BoolAttribute{
				Optional: true,
				Description: "Require PKCE in the authorization flow. If you do not set it, the provider does not " +
					"manage it. If you remove it, it becomes `false`.",
			},
			"device_authorization_grant_enabled": schema.BoolAttribute{
				Optional: true,
				Description: "Allow the device authorization flow (RFC 8628). If you do not set it, the provider " +
					"does not manage it. If you remove it, it becomes `false`.",
			},
			"scopes": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString("email profile"),
				Description: "Space-separated scopes, for example `\"profile email\"`. Clerk " +
					"normalizes the value server-side (order, plus a forced `offline_access`); " +
					"the provider keeps the configured value in state and cannot detect " +
					"server-side drift on this field. Defaults to `\"email profile\"`, which " +
					"Clerk stores as its own default `email offline_access profile`.",
			},
			"public": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "`true` for a public client (PKCE, no secret). Create-only: a change forces a replacement. Defaults to `false`.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.RequiresReplace(),
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"consent_screen_enabled": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Show the consent screen in the authorization flow. Defaults to `true`.",
			},
			"client_id": schema.StringAttribute{
				Computed:    true,
				Description: "OAuth client id.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"client_secret": schema.StringAttribute{
				Computed:  true,
				Sensitive: true,
				Description: "OAuth client secret. Clerk returns it once, on create; the provider " +
					"keeps that value in state. Null for a public client. Replace the resource to rotate it.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"authorize_url": schema.StringAttribute{
				Computed:    true,
				Description: "Authorization endpoint.",
			},
			"token_fetch_url": schema.StringAttribute{
				Computed:    true,
				Description: "Token endpoint.",
			},
			"user_info_url": schema.StringAttribute{
				Computed:    true,
				Description: "User info endpoint.",
			},
			"discovery_url": schema.StringAttribute{
				Computed:    true,
				Description: "OIDC discovery endpoint.",
			},
		},
	}
}

func (r *oauthAppResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := tfutil.ClientFromProviderData(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if c != nil {
		r.client = c
	}
}

// flatten copies the application into the model. Two fields stay as the
// caller set them: client_secret (only the create response carries it) and
// scopes (Clerk canonicalizes the string — order plus a forced
// offline_access — so a read-back can never match the config).
// The provider does not manage a null pkce_required or
// device_authorization_grant_enabled, so these stay null. An import has no
// config yet: it takes each value that is not the default.
func flatten(a *clerkapi.OAuthApplication, m *resourceModel) {
	imported := m.Name.IsNull()
	if !m.PKCERequired.IsNull() || (imported && a.PKCERequired) {
		m.PKCERequired = types.BoolValue(a.PKCERequired)
	}
	if !m.DeviceAuthorizationGrantEnabled.IsNull() || (imported && a.DeviceAuthorizationGrantEnabled) {
		m.DeviceAuthorizationGrantEnabled = types.BoolValue(a.DeviceAuthorizationGrantEnabled)
	}
	m.RedirectURIs = tfutil.StringSet(a.RedirectURIs)
	m.ID = types.StringValue(a.ID)
	m.Timestamps = tfutil.NewTimestamps(a.CreatedAt, a.UpdatedAt)
	m.Name = types.StringValue(a.Name)
	m.CallbackURL = types.StringValue(a.CallbackURL)
	m.Public = types.BoolValue(a.Public)
	m.ConsentScreenEnabled = types.BoolValue(a.ConsentScreenEnabled)
	m.ClientID = types.StringValue(a.ClientID)
	m.AuthorizeURL = types.StringValue(a.AuthorizeURL)
	m.TokenFetchURL = types.StringValue(a.TokenFetchURL)
	m.UserInfoURL = types.StringValue(a.UserInfoURL)
	m.DiscoveryURL = types.StringValue(a.DiscoveryURL)
}

// ValidateConfig rejects a config with both callback_url and redirect_uris:
// Clerk writes the two fields to the same list.
func (r *oauthAppResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config resourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if !config.CallbackURL.IsNull() && !config.RedirectURIs.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("callback_url"), "Conflicting attributes",
			"Set redirect_uris or callback_url, not both.")
	}
}

// updateBody has the fields that the create and the update endpoint share.
// On create, the state is the plan.
func updateBody(plan, state resourceModel) clerkapi.Body {
	body := clerkapi.Body{}
	tfutil.SetKnown(body, "name", plan.Name)
	tfutil.SetKnown(body, "callback_url", plan.CallbackURL)
	tfutil.SetKnown(body, "redirect_uris", plan.RedirectURIs)
	tfutil.SetKnown(body, "scopes", plan.Scopes)
	tfutil.SetKnown(body, "consent_screen_enabled", plan.ConsentScreenEnabled)
	tfutil.SetOrReset(body, "pkce_required", plan.PKCERequired, state.PKCERequired, false)
	tfutil.SetOrReset(body, "device_authorization_grant_enabled",
		plan.DeviceAuthorizationGrantEnabled, state.DeviceAuthorizationGrantEnabled, false)
	return body
}

func (r *oauthAppResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := updateBody(plan, plan)
	tfutil.SetKnown(body, "public", plan.Public)
	created, err := r.client.CreateOAuthApplication(ctx, body)
	if err != nil {
		resp.Diagnostics.AddError("Creating OAuth application", err.Error())
		return
	}
	flatten(created, &plan)
	plan.ClientSecret = types.StringPointerValue(created.ClientSecret)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *oauthAppResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	a, err := r.client.GetOAuthApplication(ctx, state.ID.ValueString())
	if clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddWarning("OAuth application not found",
			fmt.Sprintf("OAuth application %s no longer exists; removing it from state", state.ID.ValueString()))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading OAuth application", err.Error())
		return
	}
	flatten(a, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *oauthAppResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	updated, err := r.client.UpdateOAuthApplication(ctx, plan.ID.ValueString(), updateBody(plan, state))
	if err != nil {
		resp.Diagnostics.AddError("Updating OAuth application", err.Error())
		return
	}
	flatten(updated, &plan)
	plan.ClientSecret = state.ClientSecret
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *oauthAppResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, err := r.client.OAuthApps.DeleteOAuthApplication(ctx, state.ID.ValueString())
	if err != nil && !clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddError("Deleting OAuth application", err.Error())
	}
}

func (r *oauthAppResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
