// Package ssobypass provides the clerk_sso_bypass_allowlist_user resource: a
// user who can sign in with an email code when enterprise SSO is down.
package ssobypass

import (
	"context"
	"fmt"
	"slices"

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
	_ resource.Resource                = (*ssoBypassResource)(nil)
	_ resource.ResourceWithConfigure   = (*ssoBypassResource)(nil)
	_ resource.ResourceWithImportState = (*ssoBypassResource)(nil)
)

type ssoBypassResource struct {
	client *clerkapi.Client
}

type resourceModel struct {
	ID     types.String `tfsdk:"id"`
	UserID types.String `tfsdk:"user_id"`
	tfutil.Timestamps
}

// NewResource returns the clerk_sso_bypass_allowlist_user resource.
func NewResource() resource.Resource { return &ssoBypassResource{} }

func (r *ssoBypassResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sso_bypass_allowlist_user"
}

func (r *ssoBypassResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A user who can sign in with an email code when the identity provider of an enterprise " +
			"connection is down. The user must have a verified email address on a domain of a " +
			"`clerk_enterprise_connection`.",
		Attributes: map[string]schema.Attribute{
			"created_at": tfutil.CreatedAtAttribute(),
			"updated_at": tfutil.UpdatedAtAttribute(),
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Same value as `user_id`.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"user_id": schema.StringAttribute{
				Required:    true,
				Description: "User id. A change forces a replacement.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (r *ssoBypassResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := tfutil.ClientFromProviderData(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if c != nil {
		r.client = c
	}
}

func (r *ssoBypassResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	added, err := r.client.AddSSOBypassUser(ctx, plan.UserID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Adding SSO bypass user", err.Error())
		return
	}
	plan.ID = plan.UserID
	plan.Timestamps = tfutil.NewTimestamps(added.CreatedAt, added.UpdatedAt)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ssoBypassResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	users, err := r.client.ListSSOBypassUsers(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Listing SSO bypass users", err.Error())
		return
	}
	i := slices.IndexFunc(users, func(u clerkapi.SSOBypassUser) bool { return u.UserID == state.ID.ValueString() })
	if i < 0 {
		resp.Diagnostics.AddWarning("SSO bypass user not found",
			fmt.Sprintf("user %s is no longer on the SSO bypass allowlist; removing it from state", state.ID.ValueString()))
		resp.State.RemoveResource(ctx)
		return
	}
	state.UserID = state.ID
	state.Timestamps = tfutil.NewTimestamps(users[i].CreatedAt, users[i].UpdatedAt)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update has nothing to do: a change of user_id forces a replacement.
func (r *ssoBypassResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {
}

func (r *ssoBypassResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.RemoveSSOBypassUser(ctx, state.UserID.ValueString())
	if err != nil && !clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddError("Removing SSO bypass user", err.Error())
	}
}

func (r *ssoBypassResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
