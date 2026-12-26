// Package directory provides the clerk_directory resource: directory sync
// (SCIM) for an enterprise connection.
package directory

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
	"github.com/vanillauys/terraform-provider-clerk/internal/tfutil"
)

var (
	_ resource.Resource                = (*directoryResource)(nil)
	_ resource.ResourceWithConfigure   = (*directoryResource)(nil)
	_ resource.ResourceWithImportState = (*directoryResource)(nil)
)

type directoryResource struct {
	client *clerkapi.Client
}

type resourceModel struct {
	ID                      types.String   `tfsdk:"id"`
	Name                    types.String   `tfsdk:"name"`
	EnterpriseConnectionID  types.String   `tfsdk:"enterprise_connection_id"`
	ProviderKey             types.String   `tfsdk:"provider_key"`
	Enabled                 types.Bool     `tfsdk:"enabled"`
	Paused                  types.Bool     `tfsdk:"paused"`
	AttributeMapping        types.Map      `tfsdk:"attribute_mapping"`
	GroupRoleMappingEnabled types.Bool     `tfsdk:"group_role_mapping_enabled"`
	GroupRoleMappings       []mappingModel `tfsdk:"group_role_mappings"`
	EndpointURL             types.String   `tfsdk:"endpoint_url"`
	APIKey                  types.String   `tfsdk:"api_key"`
	tfutil.Timestamps
}

type mappingModel struct {
	DirectoryGroupID types.String `tfsdk:"directory_group_id"`
	RoleID           types.String `tfsdk:"role_id"`
}

// NewResource returns the clerk_directory resource.
func NewResource() resource.Resource { return &directoryResource{} }

func (r *directoryResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_directory"
}

func (r *directoryResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Directory sync (SCIM) for an enterprise connection: the identity provider creates, updates, and " +
			"removes the users.",
		Attributes: map[string]schema.Attribute{
			"created_at": tfutil.CreatedAtAttribute(),
			"updated_at": tfutil.UpdatedAtAttribute(),
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Directory id.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Display name.",
			},
			"enterprise_connection_id": schema.StringAttribute{
				Required:    true,
				Description: "Id of the `clerk_enterprise_connection`. A change forces a replacement.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"provider_key": schema.StringAttribute{
				Required:    true,
				Description: "Identity provider of the directory, for example `okta`, `google`, or `custom`.",
			},
			"enabled": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Turn on the directory. Defaults to `true`.",
			},
			"paused": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
				Description: "Stop the sync for now. The users keep the memberships that the directory gave them. " +
					"Defaults to `false`.",
			},
			"attribute_mapping": schema.MapAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "User attribute to path in the directory user, for example `firstName = \"name.givenName\"`. " +
					"This is the whole mapping. If you do not set it, Clerk uses its defaults. If you remove it, the " +
					"directory keeps the mapping.",
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"group_role_mapping_enabled": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "Give organization roles from `group_role_mappings`. Defaults to `false`.",
			},
			"group_role_mappings": schema.ListNestedAttribute{
				Optional: true,
				Description: "Organization role for each directory group. When a user is in more than one group, the " +
					"first entry in the list wins. A group must exist in the directory before you can map it, so add " +
					"the mappings after the first sync. If you do not set it, the provider does not manage it. If you " +
					"remove it, the provider removes all mappings.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"directory_group_id": schema.StringAttribute{
							Required:    true,
							Description: "Id of the group in Clerk (`scim_grp_...`).",
						},
						"role_id": schema.StringAttribute{
							Required:    true,
							Description: "Id of the organization role (`role_...`).",
						},
					},
				},
			},
			"endpoint_url": schema.StringAttribute{
				Computed:    true,
				Description: "SCIM base URL, for the identity provider.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"api_key": schema.StringAttribute{
				Computed:  true,
				Sensitive: true,
				Description: "SCIM token, for the identity provider. Clerk returns it once, on create, so it is null " +
					"after an import. Replace the resource to get a new one.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *directoryResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := tfutil.ClientFromProviderData(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if c != nil {
		r.client = c
	}
}

// flatten copies the directory into the model. api_key stays as the caller
// set it: only the create response has it.
func flatten(ctx context.Context, d *clerkapi.Directory, m *resourceModel, diags *diag.Diagnostics) {
	m.ID = types.StringValue(d.ID)
	m.Timestamps = tfutil.NewTimestamps(d.CreatedAt, d.UpdatedAt)
	m.Name = types.StringValue(d.Name)
	m.EnterpriseConnectionID = types.StringPointerValue(d.EnterpriseConnectionID)
	m.ProviderKey = types.StringValue(d.Provider)
	m.Enabled = types.BoolValue(d.Enabled)
	m.Paused = types.BoolValue(d.Paused)
	m.GroupRoleMappingEnabled = types.BoolValue(d.GroupRoleMappingEnabled)
	m.EndpointURL = types.StringValue(d.EndpointURL)
	mapping, mapDiags := types.MapValueFrom(ctx, types.StringType, d.AttributeMapping)
	diags.Append(mapDiags...)
	m.AttributeMapping = mapping
}

// settings has the fields that only the update endpoint accepts. Clerk merges
// attribute_mapping, so the body has null for each live key that the plan
// does not have.
func settings(ctx context.Context, plan resourceModel, live *clerkapi.Directory, diags *diag.Diagnostics) clerkapi.Body {
	body := clerkapi.Body{}
	tfutil.SetKnown(body, "enabled", plan.Enabled)
	tfutil.SetKnown(body, "paused", plan.Paused)
	tfutil.SetKnown(body, "group_role_mapping_enabled", plan.GroupRoleMappingEnabled)
	if tfutil.Known(plan.AttributeMapping) {
		want := map[string]*string{}
		diags.Append(plan.AttributeMapping.ElementsAs(ctx, &want, false)...)
		for key := range live.AttributeMapping {
			if _, ok := want[key]; !ok {
				want[key] = nil
			}
		}
		body["attribute_mapping"] = want
	}
	return body
}

func (r *directoryResource) replaceMappings(ctx context.Context, id string, mappings []mappingModel) error {
	out := make([]clerkapi.Body, 0, len(mappings))
	for _, m := range mappings {
		out = append(out, clerkapi.Body{
			"directory_group_id": m.DirectoryGroupID.ValueString(),
			"role_id":            m.RoleID.ValueString(),
		})
	}
	return r.client.ReplaceGroupRoleMappings(ctx, id, out)
}

func (r *directoryResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := clerkapi.Body{}
	tfutil.SetKnown(body, "name", plan.Name)
	tfutil.SetKnown(body, "enterprise_connection_id", plan.EnterpriseConnectionID)
	tfutil.SetKnown(body, "provider", plan.ProviderKey)
	created, err := r.client.CreateDirectory(ctx, body)
	if err != nil {
		resp.Diagnostics.AddError("Creating directory", err.Error())
		return
	}
	// The steps below can fail. Put the directory and its only copy of the
	// token in the state first.
	want := plan
	flatten(ctx, created, &plan, &resp.Diagnostics)
	plan.APIKey = types.StringPointerValue(created.APIKey)
	plan.GroupRoleMappings = nil
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	updated, err := r.client.UpdateDirectory(ctx, created.ID, settings(ctx, want, created, &resp.Diagnostics))
	if err != nil {
		resp.Diagnostics.AddError("Updating directory after create", err.Error())
		return
	}
	if want.GroupRoleMappings != nil {
		if err := r.replaceMappings(ctx, created.ID, want.GroupRoleMappings); err != nil {
			resp.Diagnostics.AddError("Replacing group role mappings", err.Error())
			return
		}
	}
	flatten(ctx, updated, &plan, &resp.Diagnostics)
	plan.GroupRoleMappings = want.GroupRoleMappings
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *directoryResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := state.ID.ValueString()
	d, err := r.client.GetDirectory(ctx, id)
	if clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddWarning("Directory not found",
			fmt.Sprintf("directory %s no longer exists; removing it from state", id))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading directory", err.Error())
		return
	}
	imported := state.Name.IsNull()
	if state.GroupRoleMappings != nil || imported {
		live, err := r.client.ListGroupRoleMappings(ctx, id)
		if err != nil {
			resp.Diagnostics.AddError("Reading group role mappings", err.Error())
			return
		}
		if state.GroupRoleMappings != nil || len(live) > 0 {
			state.GroupRoleMappings = make([]mappingModel, 0, len(live))
		}
		for _, m := range live {
			state.GroupRoleMappings = append(state.GroupRoleMappings, mappingModel{
				DirectoryGroupID: types.StringValue(m.DirectoryGroupID),
				RoleID:           types.StringValue(m.Role.ID),
			})
		}
	}
	flatten(ctx, d, &state, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *directoryResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := plan.ID.ValueString()
	live, err := r.client.GetDirectory(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Reading directory", err.Error())
		return
	}
	body := settings(ctx, plan, live, &resp.Diagnostics)
	tfutil.SetKnown(body, "name", plan.Name)
	tfutil.SetKnown(body, "provider", plan.ProviderKey)
	if resp.Diagnostics.HasError() {
		return
	}
	updated, err := r.client.UpdateDirectory(ctx, id, body)
	if err != nil {
		resp.Diagnostics.AddError("Updating directory", err.Error())
		return
	}
	if plan.GroupRoleMappings != nil || state.GroupRoleMappings != nil {
		if err := r.replaceMappings(ctx, id, plan.GroupRoleMappings); err != nil {
			resp.Diagnostics.AddError("Replacing group role mappings", err.Error())
			return
		}
	}
	flatten(ctx, updated, &plan, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *directoryResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.DeleteDirectory(ctx, state.ID.ValueString())
	if err != nil && !clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddError("Deleting directory", err.Error())
	}
}

func (r *directoryResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
