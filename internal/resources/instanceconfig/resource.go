// Package instanceconfig provides the clerk_instance_config resource: the
// settings of an instance that the Backend API does not have, for example the
// sign-in methods, through the Platform API. Clerk defines the keys, so the
// configuration is free-form JSON.
package instanceconfig

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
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
	_ resource.Resource                = (*configResource)(nil)
	_ resource.ResourceWithConfigure   = (*configResource)(nil)
	_ resource.ResourceWithImportState = (*configResource)(nil)
)

type configResource struct {
	platform *clerkapi.Platform
}

type resourceModel struct {
	ID            types.String         `tfsdk:"id"`
	ApplicationID types.String         `tfsdk:"application_id"`
	Instance      types.String         `tfsdk:"instance"`
	Config        jsontypes.Normalized `tfsdk:"config"`
}

// NewResource returns the clerk_instance_config resource.
func NewResource() resource.Resource { return &configResource{} }

func (r *configResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_instance_config"
}

func (r *configResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Settings of an instance that the Clerk Backend API does not have, for example the sign-in methods. " +
			"It needs `platform_api_key`: the Platform API is a private beta of Clerk. The provider manages only the " +
			"keys in `config`. Destroy only removes the resource from state: the instance keeps its settings. " +
			"Experimental: the tests use a mock server, so a minor release can change this resource.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "`application_id/instance`.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"application_id": schema.StringAttribute{
				Required:    true,
				Description: "Id of the application. A change forces a replacement.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"instance": schema.StringAttribute{
				Required:    true,
				Description: "`development`, `production`, or an instance id. A change forces a replacement.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"config": schema.StringAttribute{
				Required:   true,
				CustomType: jsontypes.NormalizedType{},
				Description: "JSON object with the settings, for example from `jsonencode`. The provider detects drift on " +
					"the keys in it. When you remove a key, Clerk clears the setting. The Clerk endpoint " +
					"`GET /platform/applications/{id}/instances/{instance}/config/schema` lists the keys.",
			},
		},
	}
}

func (r *configResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	p, diags := tfutil.PlatformFromProviderData(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if p != nil {
		r.platform = p
	}
}

// managed returns the parts of live that are in want. The provider does not
// report a setting that the config does not have.
func managed(live, want any) any {
	liveObject, liveOK := live.(map[string]any)
	wantObject, wantOK := want.(map[string]any)
	if !liveOK || !wantOK {
		return live
	}
	out := make(map[string]any, len(wantObject))
	for key, child := range wantObject {
		if value, ok := liveObject[key]; ok {
			out[key] = managed(value, child)
		}
	}
	return out
}

func (r *configResource) apply(ctx context.Context, plan *resourceModel, old string, diags *diag.Diagnostics) {
	want, err := tfutil.JSONObject(plan.Config.ValueString())
	if err != nil {
		diags.AddAttributeError(path.Root("config"), "Invalid config", err.Error())
		return
	}
	previous, err := tfutil.JSONObject(old)
	if err != nil {
		diags.AddError("Invalid config in the state", err.Error())
		return
	}
	application, instance := plan.ApplicationID.ValueString(), plan.Instance.ValueString()
	if err := r.platform.UpdateInstanceConfig(ctx, application, instance, tfutil.MergePatch(want, previous)); err != nil {
		diags.AddError("Updating instance config", err.Error())
		return
	}
	plan.ID = types.StringValue(application + "/" + instance)
}

func (r *configResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.apply(ctx, &plan, "{}", &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *configResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	want, err := tfutil.JSONObject(state.Config.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid config in the state", err.Error())
		return
	}
	keys := make([]string, 0, len(want))
	for key := range want {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	live, err := r.platform.GetInstanceConfig(ctx, state.ApplicationID.ValueString(), state.Instance.ValueString(), keys)
	if clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddWarning("Instance not found",
			fmt.Sprintf("instance %s no longer exists; removing its config from state", state.ID.ValueString()))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading instance config", err.Error())
		return
	}
	raw, err := json.Marshal(live.Values)
	if err != nil {
		resp.Diagnostics.AddError("Reading instance config", err.Error())
		return
	}
	values, err := tfutil.JSONObject(string(raw))
	if err != nil {
		resp.Diagnostics.AddError("Reading instance config", err.Error())
		return
	}
	config, err := json.Marshal(managed(values, want))
	if err != nil {
		resp.Diagnostics.AddError("Reading instance config", err.Error())
		return
	}
	state.Config = jsontypes.NewNormalizedValue(string(config))
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *configResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.apply(ctx, &plan, state.Config.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *configResource) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddWarning("Instance config kept",
		"destroy only removes clerk_instance_config from state; the configuration stays on the instance")
}

// ImportState takes the composite id "app_.../instance". The state starts
// with an empty config, so the next apply clears no setting of the instance.
func (r *configResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	application, instance, ok := strings.Cut(req.ID, "/")
	if !ok || application == "" || instance == "" {
		resp.Diagnostics.AddError("Invalid import id",
			fmt.Sprintf("expected \"application_id/instance\", got %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("application_id"), application)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("instance"), instance)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("config"), jsontypes.NewNormalizedValue("{}"))...)
}
