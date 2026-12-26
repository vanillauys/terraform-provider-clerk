// Package appdomain provides the clerk_application_domain resource: a
// provider domain of the production instance of an application, through the
// Platform API. clerk_domain is a satellite domain of the Backend API.
package appdomain

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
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
	_ resource.Resource                = (*domainResource)(nil)
	_ resource.ResourceWithConfigure   = (*domainResource)(nil)
	_ resource.ResourceWithImportState = (*domainResource)(nil)
)

type domainResource struct {
	platform *clerkapi.Platform
}

type resourceModel struct {
	ID                types.String `tfsdk:"id"`
	ApplicationID     types.String `tfsdk:"application_id"`
	Name              types.String `tfsdk:"name"`
	ProxyPath         types.String `tfsdk:"proxy_path"`
	FrontendAPIURL    types.String `tfsdk:"frontend_api_url"`
	AccountsPortalURL types.String `tfsdk:"accounts_portal_url"`
	CNAMETargets      types.List   `tfsdk:"cname_targets"`
	IsProviderDomain  types.Bool   `tfsdk:"is_provider_domain"`
	IsSatellite       types.Bool   `tfsdk:"is_satellite"`
}

var targetTypes = map[string]attr.Type{
	"host":     types.StringType,
	"value":    types.StringType,
	"required": types.BoolType,
}

// NewResource returns the clerk_application_domain resource.
func NewResource() resource.Resource { return &domainResource{} }

func (r *domainResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application_domain"
}

func (r *domainResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A provider domain of the production instance of a `clerk_application`. It needs " +
			"`platform_api_key`: the Platform API is a private beta of Clerk. Clerk has no update for a domain, so each " +
			"change forces a replacement. For a satellite domain, use `clerk_domain`. " +
			"Experimental: the tests use a mock server, so a minor release can change this resource.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Domain id.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"application_id": schema.StringAttribute{
				Required:    true,
				Description: "Id of the `clerk_application`.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Domain name.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"proxy_path": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "Path of the proxy for the Clerk Frontend API, for example `/__clerk`. If you do not set it, " +
					"Clerk chooses it.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplaceIfConfigured(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"frontend_api_url": schema.StringAttribute{
				Computed:    true,
				Description: "URL of the Clerk Frontend API on the domain.",
			},
			"accounts_portal_url": schema.StringAttribute{
				Computed:    true,
				Description: "URL of the account portal on the domain.",
			},
			"is_provider_domain": schema.BoolAttribute{
				Computed:    true,
				Description: "`true` when a hosting provider owns the domain, for example `example.vercel.app`.",
			},
			"is_satellite": schema.BoolAttribute{
				Computed:    true,
				Description: "`true` for a satellite domain.",
			},
			"cname_targets": schema.ListNestedAttribute{
				Computed:    true,
				Description: "CNAME records that Clerk needs. Create them with the provider of your DNS zone.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"host": schema.StringAttribute{
							Computed:    true,
							Description: "Name of the record.",
						},
						"value": schema.StringAttribute{
							Computed:    true,
							Description: "Target of the record.",
						},
						"required": schema.BoolAttribute{
							Computed:    true,
							Description: "`true` when the domain does not work without the record.",
						},
					},
				},
			},
		},
	}
}

func (r *domainResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	p, diags := tfutil.PlatformFromProviderData(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if p != nil {
		r.platform = p
	}
}

func flatten(d *clerkapi.ApplicationDomain, m *resourceModel) {
	m.ID = types.StringValue(d.ID)
	m.Name = types.StringValue(d.Name)
	// Clerk returns the whole proxy URL and not the path.
	m.ProxyPath = types.StringNull()
	if d.ProxyURL != nil {
		if u, err := url.Parse(*d.ProxyURL); err == nil {
			m.ProxyPath = tfutil.NullIfEmpty(&u.Path)
		}
	}
	m.FrontendAPIURL = types.StringValue(d.FrontendAPIURL)
	m.AccountsPortalURL = tfutil.NullIfEmpty(d.AccountsPortalURL)
	m.IsProviderDomain = types.BoolValue(d.IsProviderDomain)
	m.IsSatellite = types.BoolValue(d.IsSatellite)
	targets := make([]attr.Value, 0, len(d.CNAMETargets))
	for _, t := range d.CNAMETargets {
		targets = append(targets, types.ObjectValueMust(targetTypes, map[string]attr.Value{
			"host":     types.StringValue(t.Host),
			"value":    types.StringValue(t.Value),
			"required": types.BoolValue(t.Required),
		}))
	}
	m.CNAMETargets = types.ListValueMust(types.ObjectType{AttrTypes: targetTypes}, targets)
}

func (r *domainResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := clerkapi.Body{}
	tfutil.SetKnown(body, "name", plan.Name)
	tfutil.SetKnown(body, "proxy_path", plan.ProxyPath)
	created, err := r.platform.CreateApplicationDomain(ctx, plan.ApplicationID.ValueString(), body)
	if err != nil {
		resp.Diagnostics.AddError("Creating application domain", err.Error())
		return
	}
	flatten(created, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *domainResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	d, err := r.platform.GetApplicationDomain(ctx, state.ApplicationID.ValueString(), state.ID.ValueString())
	if clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddWarning("Application domain not found",
			fmt.Sprintf("application domain %s no longer exists; removing it from state", state.ID.ValueString()))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading application domain", err.Error())
		return
	}
	flatten(d, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update keeps the plan: only a removed proxy_path gets here, and the domain
// keeps its path.
func (r *domainResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *domainResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.platform.DeleteApplicationDomain(ctx, state.ApplicationID.ValueString(), state.ID.ValueString())
	if err != nil && !clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddError("Deleting application domain", err.Error())
	}
}

// ImportState takes the composite id "app_.../domain". The domain can be an
// id or a name; Read replaces a name with the id.
func (r *domainResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	application, domain, ok := strings.Cut(req.ID, "/")
	if !ok || application == "" || domain == "" {
		resp.Diagnostics.AddError("Invalid import id",
			fmt.Sprintf("expected \"application_id/domain_id\", got %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("application_id"), application)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), domain)...)
}
