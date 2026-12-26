// Package roleset provides the clerk_role_set resource: a named set of
// organization roles that Clerk gives to an organization.
package roleset

import (
	"context"
	"fmt"
	"slices"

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
	_ resource.Resource                = (*roleSetResource)(nil)
	_ resource.ResourceWithConfigure   = (*roleSetResource)(nil)
	_ resource.ResourceWithImportState = (*roleSetResource)(nil)
)

type roleSetResource struct {
	client *clerkapi.Client
}

type resourceModel struct {
	ID             types.String `tfsdk:"id"`
	Name           types.String `tfsdk:"name"`
	Key            types.String `tfsdk:"key"`
	Description    types.String `tfsdk:"description"`
	Roles          types.Set    `tfsdk:"roles"`
	DefaultRoleKey types.String `tfsdk:"default_role_key"`
	CreatorRoleKey types.String `tfsdk:"creator_role_key"`
	Type           types.String `tfsdk:"type"`
	tfutil.Timestamps
}

// NewResource returns the clerk_role_set resource.
func NewResource() resource.Resource { return &roleSetResource{} }

func (r *roleSetResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_role_set"
}

func (r *roleSetResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A role set: the roles that the members of an organization can have. Each organization uses " +
			"one role set (see `role_set_key` of `clerk_organization`). Clerk " +
			"does not delete a role set that an organization uses, so move the organization first.",
		Attributes: map[string]schema.Attribute{
			"created_at": tfutil.CreatedAtAttribute(),
			"updated_at": tfutil.UpdatedAtAttribute(),
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Role set id (`roleset_...`).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Display name.",
			},
			"key": schema.StringAttribute{
				Required: true,
				Description: "Role set key. It starts with `role_set:`, and the rest has only lowercase letters, " +
					"digits, and underscores.",
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Description: "Free-form description.",
			},
			"roles": schema.SetAttribute{
				Required:    true,
				ElementType: types.StringType,
				Description: "Keys of the roles in the set, 1 to 10. When you remove a role, Clerk gives its members " +
					"the role in `default_role_key`.",
			},
			"default_role_key": schema.StringAttribute{
				Required:    true,
				Description: "Key of the role for a new organization member. It must be in `roles`.",
			},
			"creator_role_key": schema.StringAttribute{
				Required:    true,
				Description: "Key of the role for the creator of an organization. It must be in `roles`.",
			},
			"type": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "`initial` for the role set of each new organization, or `custom`. An instance always has " +
					"one initial role set. Set `initial` to make this set the initial one: the previous one becomes " +
					"`custom`. If you remove it, the role set keeps its type. Clerk does not delete the initial role set.",
			},
		},
	}
}

func (r *roleSetResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := tfutil.ClientFromProviderData(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if c != nil {
		r.client = c
	}
}

func flatten(s *clerkapi.RoleSet, m *resourceModel) {
	m.ID = types.StringValue(s.ID)
	m.Timestamps = tfutil.NewTimestamps(s.CreatedAt, s.UpdatedAt)
	m.Name = types.StringValue(s.Name)
	m.Key = types.StringValue(s.Key)
	m.Description = tfutil.NullIfEmpty(s.Description)
	m.Type = types.StringValue(s.Type)
	m.Roles = tfutil.StringSet(roleKeys(s))
	m.DefaultRoleKey = types.StringNull()
	if s.DefaultRole != nil {
		m.DefaultRoleKey = types.StringValue(s.DefaultRole.Key)
	}
	m.CreatorRoleKey = types.StringNull()
	if s.CreatorRole != nil {
		m.CreatorRoleKey = types.StringValue(s.CreatorRole.Key)
	}
}

func roleKeys(s *clerkapi.RoleSet) []string {
	keys := make([]string, 0, len(s.Roles))
	for _, role := range s.Roles {
		keys = append(keys, role.Key)
	}
	return keys
}

func updateBody(m resourceModel) clerkapi.Body {
	body := clerkapi.Body{"description": m.Description.ValueString()}
	tfutil.SetKnown(body, "name", m.Name)
	tfutil.SetKnown(body, "key", m.Key)
	tfutil.SetKnown(body, "default_role_key", m.DefaultRoleKey)
	tfutil.SetKnown(body, "creator_role_key", m.CreatorRoleKey)
	// The update endpoint accepts only "initial". Another role set must
	// become the initial one before Clerk changes a type to "custom".
	if m.Type.ValueString() == "initial" {
		body["type"] = "initial"
	}
	return body
}

func (r *roleSetResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := updateBody(plan)
	tfutil.SetKnown(body, "roles", plan.Roles)
	created, err := r.client.CreateRoleSet(ctx, body)
	if err != nil {
		resp.Diagnostics.AddError("Creating role set", err.Error())
		return
	}
	flatten(created, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *roleSetResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	s, err := r.client.GetRoleSet(ctx, state.ID.ValueString())
	if clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddWarning("Role set not found",
			fmt.Sprintf("role set %s no longer exists; removing it from state", state.ID.ValueString()))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading role set", err.Error())
		return
	}
	flatten(s, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *roleSetResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	updated := r.update(ctx, plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	flatten(updated, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// update adds the new roles first, because the default and the creator role
// must be in the set. It removes the old roles last, because Clerk moves
// their members to the new default role.
func (r *roleSetResource) update(ctx context.Context, plan resourceModel, diags *diag.Diagnostics) *clerkapi.RoleSet {
	id := plan.ID.ValueString()
	var want []string
	diags.Append(plan.Roles.ElementsAs(ctx, &want, false)...)
	if diags.HasError() {
		return nil
	}
	// Compare with the live set, not with the state: Clerk adds a new role to
	// the initial role set on its own.
	current, err := r.client.GetRoleSet(ctx, id)
	if err != nil {
		diags.AddError("Reading role set", err.Error())
		return nil
	}
	have := roleKeys(current)
	var added []string
	for _, key := range want {
		if !slices.Contains(have, key) {
			added = append(added, key)
		}
	}
	if len(added) > 0 {
		if _, err := r.client.AddRoleSetRoles(ctx, id, added); err != nil {
			diags.AddError("Adding roles to role set", err.Error())
			return nil
		}
	}
	updated, err := r.client.UpdateRoleSet(ctx, id, updateBody(plan))
	if err != nil {
		diags.AddError("Updating role set", err.Error())
		return nil
	}
	for _, key := range have {
		if slices.Contains(want, key) {
			continue
		}
		updated, err = r.client.ReplaceRoleSetRole(ctx, id, key, plan.DefaultRoleKey.ValueString())
		if err != nil {
			diags.AddError(fmt.Sprintf("Removing role %s from role set", key), err.Error())
			return nil
		}
	}
	return updated
}

func (r *roleSetResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.DeleteRoleSet(ctx, state.ID.ValueString())
	if err != nil && !clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddError("Deleting role set", err.Error())
	}
}

// ImportState takes the id or the key of the role set. Read replaces a key
// with the id.
func (r *roleSetResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
