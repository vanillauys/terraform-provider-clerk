// Package instanceprotect provides the clerk_instance_protect singleton: the
// switch for the Clerk Protect rules.
package instanceprotect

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
	_ resource.Resource                = (*protectResource)(nil)
	_ resource.ResourceWithConfigure   = (*protectResource)(nil)
	_ resource.ResourceWithImportState = (*protectResource)(nil)
)

type protectResource struct {
	client *clerkapi.Client
}

type resourceModel struct {
	ID           types.String `tfsdk:"id"`
	RulesEnabled types.Bool   `tfsdk:"rules_enabled"`
}

// NewResource returns the clerk_instance_protect resource.
func NewResource() resource.Resource { return &protectResource{} }

func (r *protectResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_instance_protect"
}

func (r *protectResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Clerk Protect settings of the instance. This is a singleton: create adopts the instance, and " +
			"destroy only removes the resource from state.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Instance id.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"rules_enabled": schema.BoolAttribute{
				Required: true,
				Description: "Enforce the Protect rules. With `false`, Clerk still evaluates the traffic, but it " +
					"blocks nothing.",
			},
		},
	}
}

func (r *protectResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := tfutil.ClientFromProviderData(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if c != nil {
		r.client = c
	}
}

func (r *protectResource) apply(ctx context.Context, plan *resourceModel, diags *diag.Diagnostics) {
	body := clerkapi.Body{}
	tfutil.SetKnown(body, "rules_enabled", plan.RulesEnabled)
	res, err := r.client.UpdateInstanceProtect(ctx, body)
	if err != nil {
		diags.AddError("Updating instance protect settings", err.Error())
		return
	}
	plan.RulesEnabled = types.BoolValue(res.RulesEnabled)
	instance, err := r.client.GetInstance(ctx)
	if err != nil {
		diags.AddError("Reading instance", err.Error())
		return
	}
	plan.ID = types.StringValue(instance.ID)
}

func (r *protectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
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

func (r *protectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	res, err := r.client.GetInstanceProtect(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Reading instance protect settings", err.Error())
		return
	}
	state.RulesEnabled = types.BoolValue(res.RulesEnabled)
	instance, err := r.client.GetInstance(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Reading instance", err.Error())
		return
	}
	state.ID = types.StringValue(instance.ID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *protectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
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

func (r *protectResource) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddWarning("Instance protect settings kept",
		"clerk_instance_protect is a singleton: destroy only removes it from state; the configuration stays on the instance")
}

func (r *protectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Any id works; Read replaces it with the real instance id.
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
