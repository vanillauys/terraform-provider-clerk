// Package organization provides the clerk_organization resource.
package organization

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
	"github.com/vanillauys/terraform-provider-clerk/internal/tfutil"
)

var (
	_ resource.Resource                = (*organizationResource)(nil)
	_ resource.ResourceWithConfigure   = (*organizationResource)(nil)
	_ resource.ResourceWithImportState = (*organizationResource)(nil)
)

type organizationResource struct {
	client *clerkapi.Client
}

type resourceModel struct {
	ID                            types.String         `tfsdk:"id"`
	Name                          types.String         `tfsdk:"name"`
	Slug                          types.String         `tfsdk:"slug"`
	MaxAllowedMemberships         types.Int64          `tfsdk:"max_allowed_memberships"`
	AdminDeleteEnabled            types.Bool           `tfsdk:"admin_delete_enabled"`
	CreatedBy                     types.String         `tfsdk:"created_by"`
	PublicMetadata                jsontypes.Normalized `tfsdk:"public_metadata"`
	PrivateMetadata               jsontypes.Normalized `tfsdk:"private_metadata"`
	RoleSetKey                    types.String         `tfsdk:"role_set_key"`
	SelfServeSSOEnabled           types.Bool           `tfsdk:"self_serve_sso_enabled"`
	SelfServeDirectorySyncEnabled types.Bool           `tfsdk:"self_serve_directory_sync_enabled"`
	tfutil.Timestamps
}

func NewResource() resource.Resource { return &organizationResource{} }

func (r *organizationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization"
}

func (r *organizationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An organization of the instance. The organizations feature must be on " +
			"(see `clerk_instance_organization_settings`).",
		Attributes: map[string]schema.Attribute{
			"created_at": tfutil.CreatedAtAttribute(),
			"updated_at": tfutil.UpdatedAtAttribute(),
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Organization id (`org_...`).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Organization name.",
			},
			"slug": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "URL-safe slug. If you do not set it, Clerk makes one from the name. " +
					"If you remove it later, the organization keeps its current slug.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"max_allowed_memberships": schema.Int64Attribute{
				Optional: true,
				Computed: true,
				Description: "Maximum members. `0` means unlimited. If you do not set it, Clerk copies " +
					"the instance default from `clerk_instance_organization_settings`. If you remove it later, " +
					"the organization keeps its current value.",
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"admin_delete_enabled": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Allow organization admins to delete the organization. Defaults to `true`.",
			},
			"created_by": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "User id of the creator. Create-only: a change forces a replacement. " +
					"When set, Clerk adds this user as the first admin member. Clerk uses it only on create, " +
					"so if you remove it, the state keeps the creator.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplaceIfConfigured(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"public_metadata": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				CustomType:  jsontypes.NormalizedType{},
				Default:     stringdefault.StaticString("{}"),
				Description: "JSON object, visible to the frontend. Defaults to `{}`.",
			},
			"private_metadata": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				CustomType:  jsontypes.NormalizedType{},
				Default:     stringdefault.StaticString("{}"),
				Description: "JSON object, visible to the backend only. Defaults to `{}`.",
			},
			"role_set_key": schema.StringAttribute{
				Optional: true,
				Description: "Key of the role set of the organization (see `clerk_role_set`). If you do not set it, " +
					"the provider does not manage it. If you remove it, the organization goes back to the " +
					"initial role set of the instance.",
			},
			"self_serve_sso_enabled": schema.BoolAttribute{
				Optional: true,
				Description: "Let the admins of the organization set up enterprise SSO. If you do not set it, " +
					"the provider does not manage it. If you remove it, it becomes `false`.",
			},
			"self_serve_directory_sync_enabled": schema.BoolAttribute{
				Optional: true,
				Description: "Let the admins of the organization set up directory sync (SCIM). If you do not set it, " +
					"the provider does not manage it. If you remove it, it becomes `false`.",
			},
		},
	}
}

func (r *organizationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := tfutil.ClientFromProviderData(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if c != nil {
		r.client = c
	}
}

// flatten copies the organization into the model. The provider does not
// manage a null role set or self-serve flag, so these stay null. An import
// has no config yet: it takes each value that is not the default.
func flatten(o *clerkapi.Organization, m *resourceModel) {
	imported := m.Name.IsNull()
	if imported || !m.RoleSetKey.IsNull() {
		m.RoleSetKey = tfutil.NullIfEmpty(o.RoleSetKey)
	}
	if !m.SelfServeSSOEnabled.IsNull() || (imported && o.SelfServeSSOEnabled) {
		m.SelfServeSSOEnabled = types.BoolValue(o.SelfServeSSOEnabled)
	}
	if !m.SelfServeDirectorySyncEnabled.IsNull() || (imported && o.SelfServeDirectorySyncEnabled) {
		m.SelfServeDirectorySyncEnabled = types.BoolValue(o.SelfServeDirectorySyncEnabled)
	}
	m.ID = types.StringValue(o.ID)
	m.Timestamps = tfutil.NewTimestamps(o.CreatedAt, o.UpdatedAt)
	m.Name = types.StringValue(o.Name)
	m.Slug = types.StringValue(o.Slug)
	m.MaxAllowedMemberships = types.Int64Value(o.MaxAllowedMemberships)
	m.AdminDeleteEnabled = types.BoolValue(o.AdminDeleteEnabled)
	if o.CreatedBy == "" {
		m.CreatedBy = types.StringNull()
	} else {
		m.CreatedBy = types.StringValue(o.CreatedBy)
	}
	m.PublicMetadata = tfutil.MetadataValue(o.PublicMetadata)
	m.PrivateMetadata = tfutil.MetadataValue(o.PrivateMetadata)
}

// updateBody has the fields that only the update endpoint accepts, plus
// role_set_key. The state is empty on create.
func updateBody(plan, state resourceModel) clerkapi.Body {
	body := clerkapi.Body{}
	tfutil.SetKnown(body, "admin_delete_enabled", plan.AdminDeleteEnabled)
	tfutil.SetKnown(body, "role_set_key", plan.RoleSetKey)
	tfutil.SetOrReset(body, "self_serve_sso_enabled", plan.SelfServeSSOEnabled, state.SelfServeSSOEnabled, false)
	tfutil.SetOrReset(body, "self_serve_directory_sync_enabled", plan.SelfServeDirectorySyncEnabled, state.SelfServeDirectorySyncEnabled, false)
	return body
}

func (r *organizationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := clerkapi.Body{}
	tfutil.SetKnown(body, "name", plan.Name)
	tfutil.SetKnown(body, "slug", plan.Slug)
	tfutil.SetKnown(body, "max_allowed_memberships", plan.MaxAllowedMemberships)
	tfutil.SetKnown(body, "created_by", plan.CreatedBy)
	tfutil.SetKnown(body, "public_metadata", plan.PublicMetadata)
	tfutil.SetKnown(body, "private_metadata", plan.PrivateMetadata)
	tfutil.SetKnown(body, "role_set_key", plan.RoleSetKey)
	created, err := r.client.CreateOrganization(ctx, body)
	if err != nil {
		resp.Diagnostics.AddError("Creating organization", err.Error())
		return
	}
	// Clerk creates the organization with the defaults of the other fields,
	// so the update runs only for another value.
	if plan.AdminDeleteEnabled.ValueBool() != created.AdminDeleteEnabled ||
		plan.SelfServeSSOEnabled.ValueBool() != created.SelfServeSSOEnabled ||
		plan.SelfServeDirectorySyncEnabled.ValueBool() != created.SelfServeDirectorySyncEnabled {
		updated, err := r.client.UpdateOrganization(ctx, created.ID, updateBody(plan, plan))
		if err != nil {
			r.recordPartialCreate(ctx, created, &plan, &resp.Diagnostics, resp)
			resp.Diagnostics.AddError("Updating organization after create", err.Error())
			return
		}
		created = updated
	}
	flatten(created, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// recordPartialCreate keeps the created id in state when the follow-up
// update fails, so the next apply converges instead of leaking the
// organization.
func (r *organizationResource) recordPartialCreate(ctx context.Context, created *clerkapi.Organization, plan *resourceModel, diags *diag.Diagnostics, resp *resource.CreateResponse) {
	if created == nil || created.ID == "" {
		return
	}
	flatten(created, plan)
	diags.Append(resp.State.Set(ctx, plan)...)
}

func (r *organizationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	o, err := r.client.GetOrganization(ctx, state.ID.ValueString())
	if clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddWarning("Organization not found",
			fmt.Sprintf("organization %s no longer exists; removing it from state", state.ID.ValueString()))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading organization", err.Error())
		return
	}
	imported := state.Name.IsNull()
	flatten(o, &state)
	if imported && !state.RoleSetKey.IsNull() {
		// Clerk returns the initial role set for an organization without its own.
		initial, err := r.client.InitialRoleSetKey(ctx)
		if err != nil {
			resp.Diagnostics.AddError("Reading the initial role set", err.Error())
			return
		}
		if state.RoleSetKey.ValueString() == initial {
			state.RoleSetKey = types.StringNull()
		}
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *organizationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := updateBody(plan, state)
	tfutil.SetKnown(body, "name", plan.Name)
	tfutil.SetKnown(body, "slug", plan.Slug)
	tfutil.SetKnown(body, "max_allowed_memberships", plan.MaxAllowedMemberships)
	if plan.RoleSetKey.IsNull() && !state.RoleSetKey.IsNull() {
		// Clerk ignores a null role_set_key.
		initial, err := r.client.InitialRoleSetKey(ctx)
		if err != nil {
			resp.Diagnostics.AddError("Reading the initial role set", err.Error())
			return
		}
		body["role_set_key"] = initial
	}
	if _, err := r.client.UpdateOrganization(ctx, plan.ID.ValueString(), body); err != nil {
		resp.Diagnostics.AddError("Updating organization", err.Error())
		return
	}
	// Terraform state is declarative, so a replace (not a merge) is correct.
	metadata := clerkapi.Body{}
	tfutil.SetKnown(metadata, "public_metadata", plan.PublicMetadata)
	tfutil.SetKnown(metadata, "private_metadata", plan.PrivateMetadata)
	if _, err := r.client.ReplaceOrganizationMetadata(ctx, plan.ID.ValueString(), metadata); err != nil {
		resp.Diagnostics.AddError("Replacing organization metadata", err.Error())
		return
	}
	// The metadata response does not have role_set_key.
	updated, err := r.client.GetOrganization(ctx, plan.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Reading organization after update", err.Error())
		return
	}
	flatten(updated, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *organizationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, err := r.client.Organizations.Delete(ctx, state.ID.ValueString())
	if err != nil && !clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddError("Deleting organization", err.Error())
	}
}

func (r *organizationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
