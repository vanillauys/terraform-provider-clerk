// Package application provides the clerk_application resource: a Clerk
// application with its instances, through the Platform API.
package application

import (
	"context"
	"encoding/base64"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
	"github.com/vanillauys/terraform-provider-clerk/internal/tfutil"
)

var (
	_ resource.Resource                   = (*applicationResource)(nil)
	_ resource.ResourceWithConfigure      = (*applicationResource)(nil)
	_ resource.ResourceWithImportState    = (*applicationResource)(nil)
	_ resource.ResourceWithModifyPlan     = (*applicationResource)(nil)
	_ resource.ResourceWithValidateConfig = (*applicationResource)(nil)
)

type applicationResource struct {
	platform *clerkapi.Platform
}

type resourceModel struct {
	ID               types.String `tfsdk:"id"`
	Name             types.String `tfsdk:"name"`
	EnvironmentTypes types.Set    `tfsdk:"environment_types"`
	Domain           types.String `tfsdk:"domain"`
	ProxyPath        types.String `tfsdk:"proxy_path"`
	Template         types.String `tfsdk:"template"`
	Logo             types.String `tfsdk:"logo"`
	Favicon          types.String `tfsdk:"favicon"`
	Instances        types.Map    `tfsdk:"instances"`
}

var instanceTypes = map[string]attr.Type{
	"id":              types.StringType,
	"publishable_key": types.StringType,
	"secret_key":      types.StringType,
}

// NewResource returns the clerk_application resource.
func NewResource() resource.Resource { return &applicationResource{} }

func (r *applicationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application"
}

func imageAttr(name string) schema.Attribute {
	return schema.StringAttribute{
		Optional: true,
		Description: name + " of the application: the base64 content of the image file, from the `filebase64` " +
			"function. Clerk does not return it, so the provider cannot detect drift on it. If you remove it, the " +
			"provider deletes the image.",
	}
}

func (r *applicationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	const createOnly = " Clerk uses it only on create, so the provider rejects a later change."
	resp.Schema = schema.Schema{
		Description: "A Clerk application with its instances. It needs `platform_api_key`: the Platform API is a private " +
			"beta of Clerk. Destroy deletes the application, its instances, and all their users, so add " +
			"`prevent_destroy` to the `lifecycle` block of a real application. " +
			"Experimental: the tests use a mock server, so a minor release can change this resource.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Application id (`app_...`).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Application name.",
			},
			"environment_types": schema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Instances to create: `development`, `production`, or both. If you do not set it, Clerk creates " +
					"a development instance. Clerk uses it only on create. If you add an instance in the dashboard " +
					"later, add it here too.",
			},
			"domain": schema.StringAttribute{
				Optional:    true,
				Description: "Domain of the production instance." + createOnly,
			},
			"proxy_path": schema.StringAttribute{
				Optional:    true,
				Description: "Proxy path for a provider domain, for example `/__clerk`." + createOnly,
			},
			"template": schema.StringAttribute{
				Optional: true,
				Description: "Template with the first configuration, for example `b2b-saas`, `b2c-saas`, or `waitlist`." +
					createOnly,
			},
			"logo":    imageAttr("Logo"),
			"favicon": imageAttr("Favicon"),
			"instances": schema.MapNestedAttribute{
				Computed: true,
				Description: "Instances of the application, by environment type (`development` or `production`). Use the " +
					"`secret_key` in a second provider block to configure the instance.",
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Computed:    true,
							Description: "Instance id (`ins_...`).",
						},
						"publishable_key": schema.StringAttribute{
							Computed:    true,
							Description: "Publishable key (`pk_...`).",
						},
						"secret_key": schema.StringAttribute{
							Computed:    true,
							Sensitive:   true,
							Description: "Secret key (`sk_...`).",
						},
					},
				},
			},
		},
	}
}

func (r *applicationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	p, diags := tfutil.PlatformFromProviderData(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if p != nil {
		r.platform = p
	}
}

// ValidateConfig rejects an image that is not base64 before Clerk creates the
// application.
func (r *applicationResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	for _, kind := range []string{"logo", "favicon"} {
		var image types.String
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(kind), &image)...)
		if _, err := base64.StdEncoding.DecodeString(image.ValueString()); err != nil {
			resp.Diagnostics.AddAttributeError(path.Root(kind), "Invalid image",
				fmt.Sprintf("The value must be the base64 content of a file. Use the filebase64 function: %s", err))
		}
	}
}

// ModifyPlan rejects a change of a create-only attribute. A replacement would
// delete all users of the application. An attribute that is null in the state
// comes from an import, so the config can set it. environment_types must match
// the live instances, because someone can add one in the dashboard.
func (r *applicationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var plan, state resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	live := []attr.Value{}
	for environment := range state.Instances.Elements() {
		live = append(live, types.StringValue(environment))
	}
	for name, v := range map[string][2]attr.Value{
		"environment_types": {plan.EnvironmentTypes, types.SetValueMust(types.StringType, live)},
		"domain":            {plan.Domain, state.Domain},
		"proxy_path":        {plan.ProxyPath, state.ProxyPath},
		"template":          {plan.Template, state.Template},
	} {
		if tfutil.Known(v[0]) && tfutil.Known(v[1]) && !v[0].Equal(v[1]) {
			resp.Diagnostics.AddAttributeError(path.Root(name), "Create-only attribute",
				fmt.Sprintf("Clerk uses %s only when it creates the application. Put back the value, or remove the "+
					"attribute from the configuration. A replacement deletes the application and all its users; "+
					"if you want that, run terraform apply with -replace.", name))
		}
	}
}

func flatten(a *clerkapi.Application, m *resourceModel) {
	m.ID = types.StringValue(a.ID)
	m.Name = types.StringValue(a.Name)
	instances := map[string]attr.Value{}
	for _, i := range a.Instances {
		instances[i.EnvironmentType] = types.ObjectValueMust(instanceTypes, map[string]attr.Value{
			"id":              types.StringValue(i.ID),
			"publishable_key": types.StringValue(i.PublishableKey),
			"secret_key":      types.StringValue(i.SecretKey),
		})
	}
	m.Instances = types.MapValueMust(types.ObjectType{AttrTypes: instanceTypes}, instances)
}

// updateImages uploads each image that is not in the state, and deletes each
// one that left the config.
func (r *applicationResource) updateImages(ctx context.Context, plan, state resourceModel, diags *diag.Diagnostics) {
	for kind, v := range map[string][2]types.String{
		"logo":    {plan.Logo, state.Logo},
		"favicon": {plan.Favicon, state.Favicon},
	} {
		if v[0].Equal(v[1]) {
			continue
		}
		if v[0].IsNull() {
			if err := r.platform.DeleteApplicationImage(ctx, plan.ID.ValueString(), kind); err != nil {
				diags.AddAttributeError(path.Root(kind), "Deleting the "+kind+" of the application", err.Error())
			}
			continue
		}
		image, err := base64.StdEncoding.DecodeString(v[0].ValueString())
		if err == nil {
			err = r.platform.UploadApplicationImage(ctx, plan.ID.ValueString(), kind, image)
		}
		if err != nil {
			diags.AddAttributeError(path.Root(kind), "Uploading the "+kind+" of the application", err.Error())
		}
	}
}

func (r *applicationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := clerkapi.Body{}
	tfutil.SetKnown(body, "name", plan.Name)
	tfutil.SetKnown(body, "environment_types", plan.EnvironmentTypes)
	tfutil.SetKnown(body, "domain", plan.Domain)
	tfutil.SetKnown(body, "proxy_path", plan.ProxyPath)
	tfutil.SetKnown(body, "template", plan.Template)
	created, err := r.platform.CreateApplication(ctx, body)
	if err != nil {
		resp.Diagnostics.AddError("Creating application", err.Error())
		return
	}
	// Record the application before the next call, so an error does not leak
	// it. Only the GET endpoint promises the secret keys.
	flatten(created, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	a, err := r.platform.GetApplication(ctx, created.ID)
	if err != nil {
		resp.Diagnostics.AddError("Reading application after create", err.Error())
		return
	}
	flatten(a, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	r.updateImages(ctx, plan, resourceModel{}, &resp.Diagnostics)
}

func (r *applicationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	a, err := r.platform.GetApplication(ctx, state.ID.ValueString())
	if clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddWarning("Application not found",
			fmt.Sprintf("application %s no longer exists; removing it from state", state.ID.ValueString()))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading application", err.Error())
		return
	}
	flatten(a, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *applicationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := clerkapi.Body{}
	tfutil.SetKnown(body, "name", plan.Name)
	updated, err := r.platform.UpdateApplication(ctx, plan.ID.ValueString(), body)
	if err != nil {
		resp.Diagnostics.AddError("Updating application", err.Error())
		return
	}
	r.updateImages(ctx, plan, state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	// The name is the only field of the response that changes. The plan has the
	// instances of the state, with their secret keys.
	plan.Name = types.StringValue(updated.Name)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *applicationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.platform.DeleteApplication(ctx, state.ID.ValueString())
	if err != nil && !clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddError("Deleting application", err.Error())
	}
}

func (r *applicationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
