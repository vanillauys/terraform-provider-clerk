// Package instancecomms provides the clerk_instance_communication singleton:
// the countries to which Clerk sends no SMS.
package instancecomms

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
	_ resource.Resource                = (*communicationResource)(nil)
	_ resource.ResourceWithConfigure   = (*communicationResource)(nil)
	_ resource.ResourceWithImportState = (*communicationResource)(nil)
)

type communicationResource struct {
	client *clerkapi.Client
}

type resourceModel struct {
	ID                  types.String `tfsdk:"id"`
	BlockedCountryCodes types.Set    `tfsdk:"blocked_country_codes"`
}

// NewResource returns the clerk_instance_communication resource.
func NewResource() resource.Resource { return &communicationResource{} }

func (r *communicationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_instance_communication"
}

func (r *communicationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "SMS settings of the instance. This is a singleton: create adopts the instance, and destroy " +
			"only removes the resource from state.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Instance id.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"blocked_country_codes": schema.SetAttribute{
				Required:    true,
				ElementType: types.StringType,
				Description: "Countries to which Clerk sends no SMS, as uppercase ISO 3166-1 alpha-2 codes. This is the " +
					"whole list. Clerk blocks many countries by default, and it unblocks some of them only for some plans.",
			},
		},
	}
}

func (r *communicationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := tfutil.ClientFromProviderData(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if c != nil {
		r.client = c
	}
}

func (r *communicationResource) apply(ctx context.Context, plan *resourceModel, diags *diag.Diagnostics) {
	body := clerkapi.Body{}
	tfutil.SetKnown(body, "blocked_country_codes", plan.BlockedCountryCodes)
	res, err := r.client.UpdateInstanceCommunication(ctx, body)
	if err != nil {
		diags.AddError("Updating instance communication", err.Error())
		return
	}
	plan.BlockedCountryCodes = tfutil.StringSet(res.BlockedCountryCodes)
	instance, err := r.client.GetInstance(ctx)
	if err != nil {
		diags.AddError("Reading instance", err.Error())
		return
	}
	plan.ID = types.StringValue(instance.ID)
}

func (r *communicationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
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

func (r *communicationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	res, err := r.client.GetInstanceCommunication(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Reading instance communication", err.Error())
		return
	}
	state.BlockedCountryCodes = tfutil.StringSet(res.BlockedCountryCodes)
	instance, err := r.client.GetInstance(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Reading instance", err.Error())
		return
	}
	state.ID = types.StringValue(instance.ID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *communicationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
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

func (r *communicationResource) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddWarning("Instance communication settings kept",
		"clerk_instance_communication is a singleton: destroy only removes it from state; the configuration stays on the instance")
}

func (r *communicationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Any id works; Read replaces it with the real instance id.
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
