// Package enterpriseconn provides the clerk_enterprise_connection resource:
// enterprise SSO through SAML or OIDC. It replaces clerk_saml_connection,
// because Clerk deprecated the SAML connections API.
package enterpriseconn

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/samlconn"
	"github.com/vanillauys/terraform-provider-clerk/internal/tfutil"
)

var (
	_ resource.Resource                = (*connectionResource)(nil)
	_ resource.ResourceWithConfigure   = (*connectionResource)(nil)
	_ resource.ResourceWithImportState = (*connectionResource)(nil)
)

type connectionResource struct {
	client *clerkapi.Client
}

type resourceModel struct {
	ID                               types.String           `tfsdk:"id"`
	Name                             types.String           `tfsdk:"name"`
	ProviderKey                      types.String           `tfsdk:"provider_key"`
	Domains                          types.Set              `tfsdk:"domains"`
	OrganizationID                   types.String           `tfsdk:"organization_id"`
	Active                           types.Bool             `tfsdk:"active"`
	SyncUserAttributes               types.Bool             `tfsdk:"sync_user_attributes"`
	DisableAdditionalIdentifications types.Bool             `tfsdk:"disable_additional_identifications"`
	AllowOrganizationAccountLinking  types.Bool             `tfsdk:"allow_organization_account_linking"`
	CustomAttributes                 []customAttributeModel `tfsdk:"custom_attributes"`
	SAML                             *samlModel             `tfsdk:"saml"`
	OIDC                             *oidcModel             `tfsdk:"oidc"`
	tfutil.Timestamps
}

type customAttributeModel struct {
	Name          types.String `tfsdk:"name"`
	Key           types.String `tfsdk:"key"`
	SSOPath       types.String `tfsdk:"sso_path"`
	DirectoryPath types.String `tfsdk:"directory_path"`
	MultiValued   types.Bool   `tfsdk:"multi_valued"`
}

type samlModel struct {
	IdpEntityID       types.String    `tfsdk:"idp_entity_id"`
	IdpSSOURL         types.String    `tfsdk:"idp_sso_url"`
	IdpCertificates   types.List      `tfsdk:"idp_certificates"`
	IdpMetadataURL    types.String    `tfsdk:"idp_metadata_url"`
	IdpMetadata       types.String    `tfsdk:"idp_metadata"`
	AttributeMapping  types.Object    `tfsdk:"attribute_mapping"`
	AllowSubdomains   types.Bool      `tfsdk:"allow_subdomains"`
	AllowIdpInitiated types.Bool      `tfsdk:"allow_idp_initiated"`
	ForceAuthn        types.Bool      `tfsdk:"force_authn"`
	LoginHint         *loginHintModel `tfsdk:"login_hint"`
	AcsURL            types.String    `tfsdk:"acs_url"`
	SPEntityID        types.String    `tfsdk:"sp_entity_id"`
	SPMetadataURL     types.String    `tfsdk:"sp_metadata_url"`
}

type loginHintModel struct {
	Mode   types.String `tfsdk:"mode"`
	Source types.String `tfsdk:"source"`
}

type oidcModel struct {
	ClientID     types.String `tfsdk:"client_id"`
	ClientSecret types.String `tfsdk:"client_secret"`
	DiscoveryURL types.String `tfsdk:"discovery_url"`
	AuthURL      types.String `tfsdk:"auth_url"`
	TokenURL     types.String `tfsdk:"token_url"`
	UserInfoURL  types.String `tfsdk:"user_info_url"`
	RequiresPKCE types.Bool   `tfsdk:"requires_pkce"`
	RedirectURI  types.String `tfsdk:"redirect_uri"`
}

var mappingTypes = map[string]attr.Type{
	"user_id":       types.StringType,
	"email_address": types.StringType,
	"first_name":    types.StringType,
	"last_name":     types.StringType,
}

// NewResource returns the clerk_enterprise_connection resource.
func NewResource() resource.Resource { return &connectionResource{} }

func (r *connectionResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_enterprise_connection"
}

func boolAttr(value bool, description string) schema.Attribute {
	return schema.BoolAttribute{
		Optional:    true,
		Computed:    true,
		Default:     booldefault.StaticBool(value),
		Description: fmt.Sprintf("%s Defaults to `%t`.", description, value),
	}
}

// keptAttr is an attribute that Clerk can also fill in, and that the API
// cannot clear.
func keptAttr(description string) schema.Attribute {
	return schema.StringAttribute{
		Optional:    true,
		Computed:    true,
		Description: description,
	}
}

func fixedAttr(description string) schema.Attribute {
	return schema.StringAttribute{
		Computed:    true,
		Description: description,
		PlanModifiers: []planmodifier.String{
			// The saml or oidc block can be new in an update.
			stringplanmodifier.UseNonNullStateForUnknown(),
		},
	}
}

func (r *connectionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An enterprise SSO connection, through SAML or OIDC. Set the `saml` or the `oidc` block that " +
			"matches `provider_key`.",
		Attributes: map[string]schema.Attribute{
			"created_at": tfutil.CreatedAtAttribute(),
			"updated_at": tfutil.UpdatedAtAttribute(),
			"id":         fixedAttr("Enterprise connection id (`entc_...`)."),
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Display name.",
			},
			"provider_key": schema.StringAttribute{
				Required: true,
				Description: "Identity provider: `saml_custom`, `saml_okta`, `saml_google`, `saml_microsoft`, " +
					"`oidc_custom`, `oidc_github_enterprise`, or `oidc_gitlab`. A change forces a replacement.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"domains": schema.SetAttribute{
				Required:    true,
				ElementType: types.StringType,
				Description: "Email domains of the connection, in lowercase. At least one.",
			},
			"organization_id": schema.StringAttribute{
				Optional:    true,
				Description: "Id of the organization of the connection. Its users become members of that organization.",
			},
			"active": boolAttr(false, "Turn on the connection. A SAML connection needs the IdP values first."),
			"sync_user_attributes": boolAttr(true, "Update the attributes of the user from the identity provider at "+
				"each sign-in."),
			"disable_additional_identifications": boolAttr(true, "Do not let the users of the connection add other "+
				"identifications, for example a second email address."),
			"allow_organization_account_linking": boolAttr(false, "Link an existing account through its organization "+
				"membership."),
			"custom_attributes": schema.ListNestedAttribute{
				Optional: true,
				Description: "Attributes of the identity provider that Clerk writes to the public metadata of the user. " +
					"A `clerk_directory` of this connection uses the same list.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Required:    true,
							Description: "Display name.",
						},
						"key": schema.StringAttribute{
							Required:    true,
							Description: "Key in the metadata of the user.",
						},
						"sso_path": schema.StringAttribute{
							Optional:    true,
							Description: "Path of the value in the SSO claims.",
						},
						"directory_path": schema.StringAttribute{
							Optional:    true,
							Description: "GJSON path of the value in the user of the directory.",
						},
						"multi_valued": boolAttr(false, "Write the value as a list."),
					},
				},
			},
			"saml": schema.SingleNestedAttribute{
				Optional: true,
				Description: "SAML settings. Set `{}` to get the service provider values that the identity provider " +
					"needs. Clerk cannot clear an IdP value: if you remove one, the connection keeps it.",
				Attributes: map[string]schema.Attribute{
					"idp_entity_id": keptAttr("Entity id of the identity provider."),
					"idp_sso_url":   keptAttr("SSO URL of the identity provider."),
					"idp_certificates": schema.ListAttribute{
						Optional:    true,
						Computed:    true,
						ElementType: types.StringType,
						Description: "X.509 signing certificates of the identity provider, 1 to 5, as PEM or bare base64.",
					},
					"idp_metadata_url": keptAttr("URL of the IdP metadata. Clerk reads the entity id, the SSO URL, and " +
						"the certificates from it."),
					"idp_metadata": schema.StringAttribute{
						Optional: true,
						Description: "IdP metadata as XML, in place of `idp_metadata_url`. Clerk does not return it, so the " +
							"provider cannot detect drift on it.",
					},
					// An object and not a nested attribute: Terraform drops the prior
					// value of an optional nested attribute, which makes each plan
					// show a change.
					"attribute_mapping": schema.ObjectAttribute{
						Optional:       true,
						Computed:       true,
						AttributeTypes: mappingTypes,
						Description: "SAML attributes that hold the user id, the email address, the first name, and the " +
							"last name of the user. Set all four. If you do not set it, Clerk uses its defaults for the " +
							"identity provider. If you remove it, the connection keeps the mapping.",
						PlanModifiers: []planmodifier.Object{
							objectplanmodifier.UseNonNullStateForUnknown(),
						},
					},
					"allow_subdomains":    boolAttr(false, "Accept users from the subdomains of `domains`."),
					"allow_idp_initiated": boolAttr(false, "Accept a sign-in that starts at the identity provider."),
					"force_authn":         boolAttr(false, "Make the identity provider ask for the credentials at each sign-in."),
					"login_hint": schema.SingleNestedAttribute{
						Optional:    true,
						Description: "Hint that Clerk sends to the identity provider. If you do not set it, Clerk sends none.",
						Attributes: map[string]schema.Attribute{
							"mode": schema.StringAttribute{
								Required:    true,
								Description: "`email_address` or `custom_attribute`.",
							},
							"source": schema.StringAttribute{
								Optional:    true,
								Description: "Key in the public metadata of the user, for the mode `custom_attribute`.",
							},
						},
					},
					"acs_url":         fixedAttr("Assertion Consumer Service URL, for the identity provider."),
					"sp_entity_id":    fixedAttr("Entity id of Clerk, for the identity provider."),
					"sp_metadata_url": fixedAttr("URL of the metadata of Clerk, for the identity provider."),
				},
			},
			"oidc": schema.SingleNestedAttribute{
				Optional:    true,
				Description: "OIDC settings.",
				Attributes: map[string]schema.Attribute{
					"client_id": schema.StringAttribute{
						Required:    true,
						Description: "OIDC client id.",
					},
					"client_secret": schema.StringAttribute{
						Optional:  true,
						Sensitive: true,
						Description: "OIDC client secret. Clerk does not return it, so the provider cannot detect drift " +
							"on it. A public client has no secret and needs `requires_pkce`.",
					},
					"discovery_url": schema.StringAttribute{
						Optional:    true,
						Description: "OIDC discovery URL. Clerk reads the three endpoint URLs from it.",
					},
					"auth_url":      keptAttr("Authorization endpoint. Set it when there is no `discovery_url`."),
					"token_url":     keptAttr("Token endpoint. Set it when there is no `discovery_url`."),
					"user_info_url": keptAttr("User info endpoint. Set it when there is no `discovery_url`."),
					"requires_pkce": boolAttr(false, "Use PKCE."),
					"redirect_uri":  fixedAttr("Redirect URI of Clerk, for the identity provider."),
				},
			},
		},
	}
}

func (r *connectionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := tfutil.ClientFromProviderData(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if c != nil {
		r.client = c
	}
}

// providerKey converts the provider that Clerk returns into the value that
// the create endpoint accepts. Clerk adds the name of an OIDC connection.
func providerKey(provider string) string {
	for prefix, key := range map[string]string{
		"oauth_custom_":    "oidc_custom",
		"oidc_ghe_":        "oidc_github_enterprise",
		"oidc_gitlab_ent_": "oidc_gitlab",
	} {
		if strings.HasPrefix(provider, prefix) {
			return key
		}
	}
	return provider
}

// flatten copies the connection into the model. client_secret and
// idp_metadata stay as the caller set them: Clerk does not return them.
func (r *connectionResource) flatten(ctx context.Context, c *clerkapi.EnterpriseConnection, m *resourceModel, diags *diag.Diagnostics) {
	imported := m.Name.IsNull()
	m.ID = types.StringValue(c.ID)
	m.Timestamps = tfutil.NewTimestamps(c.CreatedAt, c.UpdatedAt)
	m.Name = types.StringValue(c.Name)
	m.ProviderKey = types.StringValue(providerKey(c.Provider))
	m.Domains = tfutil.StringSet(c.Domains)
	m.OrganizationID = tfutil.NullIfEmpty(c.OrganizationID)
	m.Active = types.BoolValue(c.Active)
	m.SyncUserAttributes = types.BoolValue(c.SyncUserAttributes)
	m.DisableAdditionalIdentifications = types.BoolValue(c.DisableAdditionalIdentifications)
	m.AllowOrganizationAccountLinking = types.BoolValue(c.AllowOrganizationAccountLinking)
	// Keep an empty list in the config apart from no list.
	if len(c.CustomAttributes) > 0 || m.CustomAttributes != nil {
		m.CustomAttributes = make([]customAttributeModel, 0, len(c.CustomAttributes))
	}
	for _, a := range c.CustomAttributes {
		m.CustomAttributes = append(m.CustomAttributes, customAttributeModel{
			Name:          types.StringValue(a.Name),
			Key:           types.StringValue(a.Key),
			SSOPath:       tfutil.NullIfEmpty(&a.SSOPath),
			DirectoryPath: tfutil.NullIfEmpty(&a.DirectoryPath),
			MultiValued:   types.BoolValue(a.MultiValued),
		})
	}
	if c.SAML != nil && (m.SAML != nil || imported) {
		if m.SAML == nil {
			m.SAML = &samlModel{}
		}
		r.flattenSAML(ctx, c.SAML, m.SAML, diags)
	}
	if c.OIDC != nil && (m.OIDC != nil || imported) {
		if m.OIDC == nil {
			m.OIDC = &oidcModel{}
		}
		o := m.OIDC
		o.ClientID = types.StringPointerValue(c.OIDC.ClientID)
		o.DiscoveryURL = tfutil.NullIfEmpty(c.OIDC.DiscoveryURL)
		o.AuthURL = tfutil.NullIfEmpty(c.OIDC.AuthURL)
		o.TokenURL = tfutil.NullIfEmpty(c.OIDC.TokenURL)
		o.UserInfoURL = tfutil.NullIfEmpty(c.OIDC.UserInfoURL)
		o.RequiresPKCE = types.BoolValue(c.OIDC.RequiresPKCE)
		o.RedirectURI = types.StringPointerValue(c.OIDC.RedirectURI)
	}
}

func (r *connectionResource) flattenSAML(ctx context.Context, s *clerkapi.EnterpriseSAML, m *samlModel, diags *diag.Diagnostics) {
	// The enterprise connection has no attribute mapping in its response. The
	// deprecated SAML endpoint returns the same connection with the mapping.
	legacy, err := r.client.SAMLConnections.Get(ctx, s.ID)
	if err != nil {
		diags.AddError("Reading the SAML attribute mapping", err.Error())
		return
	}
	m.AttributeMapping = types.ObjectValueMust(mappingTypes, map[string]attr.Value{
		"user_id":       types.StringValue(legacy.AttributeMapping.UserID),
		"email_address": types.StringValue(legacy.AttributeMapping.EmailAddress),
		"first_name":    types.StringValue(legacy.AttributeMapping.FirstName),
		"last_name":     types.StringValue(legacy.AttributeMapping.LastName),
	})
	m.IdpEntityID = tfutil.NullIfEmpty(s.IdpEntityID)
	m.IdpSSOURL = tfutil.NullIfEmpty(s.IdpSSOURL)
	m.IdpMetadataURL = tfutil.NullIfEmpty(s.IdpMetadataURL)
	m.IdpCertificates = certificates(ctx, s, m.IdpCertificates, diags)
	m.AllowSubdomains = types.BoolValue(s.AllowSubdomains)
	m.AllowIdpInitiated = types.BoolValue(s.AllowIdpInitiated)
	m.ForceAuthn = types.BoolValue(s.ForceAuthn)
	m.AcsURL = types.StringValue(s.AcsURL)
	m.SPEntityID = types.StringValue(s.SPEntityID)
	m.SPMetadataURL = types.StringValue(s.SPMetadataURL)
	if s.LoginHint.Mode == "" || s.LoginHint.Mode == "off" {
		m.LoginHint = nil
	} else {
		m.LoginHint = &loginHintModel{
			Mode:   types.StringValue(s.LoginHint.Mode),
			Source: tfutil.NullIfEmpty(s.LoginHint.Source),
		}
	}
}

// certificates returns the certificates of Clerk. Clerk returns the bare
// base64, so a certificate that is in the current list keeps its PEM form.
func certificates(ctx context.Context, s *clerkapi.EnterpriseSAML, current types.List, diags *diag.Diagnostics) types.List {
	var configured []string
	if tfutil.Known(current) {
		diags.Append(current.ElementsAs(ctx, &configured, false)...)
	}
	out := make([]attr.Value, 0, len(s.IdpCertificates))
	for i, live := range s.IdpCertificates {
		value := live.Certificate
		if i < len(configured) && samlconn.CertBody(configured[i]) == samlconn.CertBody(value) {
			value = configured[i]
		}
		out = append(out, types.StringValue(value))
	}
	return types.ListValueMust(types.StringType, out)
}

func body(m resourceModel) clerkapi.Body {
	b := clerkapi.Body{
		// Clerk clears the organization with "", and ignores null.
		"organization_id": m.OrganizationID.ValueString(),
	}
	tfutil.SetKnown(b, "name", m.Name)
	tfutil.SetKnown(b, "domains", m.Domains)
	tfutil.SetKnown(b, "active", m.Active)
	tfutil.SetKnown(b, "allow_organization_account_linking", m.AllowOrganizationAccountLinking)
	attributes := make([]clerkapi.Body, 0, len(m.CustomAttributes))
	for _, a := range m.CustomAttributes {
		attributes = append(attributes, clerkapi.Body{
			"name":           a.Name.ValueString(),
			"key":            a.Key.ValueString(),
			"sso_path":       a.SSOPath.ValueString(),
			"directory_path": a.DirectoryPath.ValueString(),
			"multi_valued":   a.MultiValued.ValueBool(),
		})
	}
	b["custom_attributes"] = attributes
	if m.SAML != nil {
		b["saml"] = samlBody(*m.SAML)
	}
	if m.OIDC != nil {
		b["oidc"] = oidcBody(*m.OIDC)
	}
	return b
}

func samlBody(m samlModel) clerkapi.Body {
	b := clerkapi.Body{"login_hint": clerkapi.Body{"mode": "off"}}
	tfutil.SetKnown(b, "idp_entity_id", m.IdpEntityID)
	tfutil.SetKnown(b, "idp_sso_url", m.IdpSSOURL)
	tfutil.SetKnown(b, "idp_certificates", m.IdpCertificates)
	tfutil.SetKnown(b, "idp_metadata_url", m.IdpMetadataURL)
	tfutil.SetKnown(b, "idp_metadata", m.IdpMetadata)
	tfutil.SetKnown(b, "allow_subdomains", m.AllowSubdomains)
	tfutil.SetKnown(b, "allow_idp_initiated", m.AllowIdpInitiated)
	tfutil.SetKnown(b, "force_authn", m.ForceAuthn)
	if m.LoginHint != nil {
		hint := clerkapi.Body{}
		tfutil.SetKnown(hint, "mode", m.LoginHint.Mode)
		tfutil.SetKnown(hint, "source", m.LoginHint.Source)
		b["login_hint"] = hint
	}
	if tfutil.Known(m.AttributeMapping) {
		mapping := clerkapi.Body{}
		for key, value := range m.AttributeMapping.Attributes() {
			tfutil.SetKnown(mapping, key, value)
		}
		b["attribute_mapping"] = mapping
	}
	return b
}

// oidcBody always has discovery_url: when a request has neither
// discovery_url nor user_info_url, Clerk clears the user info URL.
func oidcBody(m oidcModel) clerkapi.Body {
	b := clerkapi.Body{
		"client_secret": m.ClientSecret.ValueString(),
		"discovery_url": m.DiscoveryURL.ValueString(),
	}
	tfutil.SetKnown(b, "client_id", m.ClientID)
	tfutil.SetKnown(b, "auth_url", m.AuthURL)
	tfutil.SetKnown(b, "token_url", m.TokenURL)
	tfutil.SetKnown(b, "user_info_url", m.UserInfoURL)
	tfutil.SetKnown(b, "requires_pkce", m.RequiresPKCE)
	return b
}

func (r *connectionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	b := body(plan)
	tfutil.SetKnown(b, "provider", plan.ProviderKey)
	if plan.OrganizationID.IsNull() {
		delete(b, "organization_id")
	}
	created, err := r.client.CreateEnterpriseConnection(ctx, b)
	if err != nil {
		resp.Diagnostics.AddError("Creating enterprise connection", err.Error())
		return
	}
	// These two exist only on the update endpoint.
	if plan.SyncUserAttributes.ValueBool() != created.SyncUserAttributes ||
		plan.DisableAdditionalIdentifications.ValueBool() != created.DisableAdditionalIdentifications {
		follow := clerkapi.Body{}
		tfutil.SetKnown(follow, "sync_user_attributes", plan.SyncUserAttributes)
		tfutil.SetKnown(follow, "disable_additional_identifications", plan.DisableAdditionalIdentifications)
		updated, err := r.client.UpdateEnterpriseConnection(ctx, created.ID, follow)
		if err != nil {
			// Keep the id in the state, so the next apply does not leak the
			// connection.
			resp.Diagnostics.AddError("Updating enterprise connection after create", err.Error())
		} else {
			created = updated
		}
	}
	r.flatten(ctx, created, &plan, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *connectionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	c, err := r.client.GetEnterpriseConnection(ctx, state.ID.ValueString())
	if clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddWarning("Enterprise connection not found",
			fmt.Sprintf("enterprise connection %s no longer exists; removing it from state", state.ID.ValueString()))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading enterprise connection", err.Error())
		return
	}
	r.flatten(ctx, c, &state, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *connectionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	b := body(plan)
	tfutil.SetKnown(b, "sync_user_attributes", plan.SyncUserAttributes)
	tfutil.SetKnown(b, "disable_additional_identifications", plan.DisableAdditionalIdentifications)
	updated, err := r.client.UpdateEnterpriseConnection(ctx, plan.ID.ValueString(), b)
	if err != nil {
		resp.Diagnostics.AddError("Updating enterprise connection", err.Error())
		return
	}
	r.flatten(ctx, updated, &plan, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *connectionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.DeleteEnterpriseConnection(ctx, state.ID.ValueString())
	if err != nil && !clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddError("Deleting enterprise connection", err.Error())
	}
}

func (r *connectionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
