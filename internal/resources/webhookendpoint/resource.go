// Package webhookendpoint provides the clerk_webhook_endpoint resource: a URL
// that receives the webhook events of the instance.
package webhookendpoint

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
	"github.com/vanillauys/terraform-provider-clerk/internal/tfutil"
)

var (
	_ resource.Resource                = (*endpointResource)(nil)
	_ resource.ResourceWithConfigure   = (*endpointResource)(nil)
	_ resource.ResourceWithImportState = (*endpointResource)(nil)
)

type endpointResource struct {
	client *clerkapi.Client
}

type resourceModel struct {
	ID            types.String `tfsdk:"id"`
	URL           types.String `tfsdk:"url"`
	Description   types.String `tfsdk:"description"`
	EventTypes    types.Set    `tfsdk:"event_types"`
	Disabled      types.Bool   `tfsdk:"disabled"`
	SigningSecret types.String `tfsdk:"signing_secret"`
}

// NewResource returns the clerk_webhook_endpoint resource.
func NewResource() resource.Resource { return &endpointResource{} }

func (r *endpointResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_webhook_endpoint"
}

func (r *endpointResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A URL that receives the webhook events of the instance. The webhook integration of the " +
			"instance must be on: use `clerk_webhook`, or the dashboard. Clerk has no API for the endpoints. " +
			"The provider gets a Svix login link from Clerk and calls the Svix API. Clerk does not document " +
			"the format of that link, so a change of the format can stop this resource until a new release " +
			"of the provider. The delivery of the events does not depend on the provider.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Endpoint id (`ep_...`).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"url": schema.StringAttribute{
				Required:    true,
				Description: "URL that receives the events.",
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Description: "Free-form description.",
			},
			"event_types": schema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Events that the endpoint receives, for example `user.created`. Without this " +
					"attribute, the endpoint receives every event. The set must not be empty.",
			},
			"disabled": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "Stop the delivery of events to the endpoint. Default `false`.",
			},
			"signing_secret": schema.StringAttribute{
				Computed:  true,
				Sensitive: true,
				Description: "Secret that verifies the signature of an event (`whsec_...`). A rotation in the " +
					"dashboard updates this value on the next refresh.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *endpointResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := tfutil.ClientFromProviderData(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if c != nil {
		r.client = c
	}
}

func body(m resourceModel) clerkapi.Body {
	b := clerkapi.Body{
		"url":         m.URL.ValueString(),
		"description": m.Description.ValueString(),
		"disabled":    m.Disabled.ValueBool(),
		"eventTypes":  nil,
	}
	tfutil.SetKnown(b, "eventTypes", m.EventTypes)
	return b
}

func flatten(e *clerkapi.WebhookEndpoint, m *resourceModel) {
	m.ID = types.StringValue(e.ID)
	m.URL = types.StringValue(e.URL)
	m.Description = tfutil.NullIfEmpty(&e.Description)
	m.Disabled = types.BoolValue(e.Disabled)
	m.EventTypes = types.SetNull(types.StringType)
	if e.EventTypes != nil {
		m.EventTypes = tfutil.StringSet(e.EventTypes)
	}
}

func (r *endpointResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.client.CreateWebhookEndpoint(ctx, body(plan))
	if err != nil {
		resp.Diagnostics.AddError("Creating webhook endpoint", err.Error())
		return
	}
	flatten(created, &plan)
	secret, err := r.client.GetWebhookEndpointSecret(ctx, created.ID)
	if err != nil {
		// The endpoint exists, so the state must keep its id.
		resp.Diagnostics.AddError("Reading the signing secret of the webhook endpoint", err.Error())
	}
	plan.SigningSecret = types.StringValue(secret)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *endpointResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := state.ID.ValueString()
	endpoint, err := r.client.GetWebhookEndpoint(ctx, id)
	if clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddWarning("Webhook endpoint not found",
			fmt.Sprintf("webhook endpoint %s no longer exists; removing it from state", id))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading webhook endpoint", err.Error())
		return
	}
	secret, err := r.client.GetWebhookEndpointSecret(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Reading the signing secret of the webhook endpoint", err.Error())
		return
	}
	flatten(endpoint, &state)
	state.SigningSecret = types.StringValue(secret)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *endpointResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	updated, err := r.client.UpdateWebhookEndpoint(ctx, plan.ID.ValueString(), body(plan))
	if err != nil {
		resp.Diagnostics.AddError("Updating webhook endpoint", err.Error())
		return
	}
	flatten(updated, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *endpointResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.DeleteWebhookEndpoint(ctx, state.ID.ValueString())
	if err != nil && !clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddError("Deleting webhook endpoint", err.Error())
	}
}

func (r *endpointResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id := req.ID
	if strings.Contains(id, "://") {
		found, err := r.client.FindWebhookEndpoint(ctx, id)
		if err != nil {
			resp.Diagnostics.AddError("Importing webhook endpoint", err.Error())
			return
		}
		id = found
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
}
