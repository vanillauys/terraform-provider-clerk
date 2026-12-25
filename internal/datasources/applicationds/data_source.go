// Package applicationds provides the clerk_application data source: an
// application lookup by id, through the Platform API.
package applicationds

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
	"github.com/vanillauys/terraform-provider-clerk/internal/tfutil"
)

var (
	_ datasource.DataSource              = (*applicationDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*applicationDataSource)(nil)
)

type applicationDataSource struct {
	platform *clerkapi.Platform
}

type dataSourceModel struct {
	ID        types.String             `tfsdk:"id"`
	Name      types.String             `tfsdk:"name"`
	Instances map[string]instanceModel `tfsdk:"instances"`
}

type instanceModel struct {
	ID             types.String `tfsdk:"id"`
	PublishableKey types.String `tfsdk:"publishable_key"`
	SecretKey      types.String `tfsdk:"secret_key"`
}

// NewDataSource returns the clerk_application data source.
func NewDataSource() datasource.DataSource { return &applicationDataSource{} }

func (d *applicationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application"
}

func (d *applicationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "One Clerk application with its instances, looked up by id. It needs `platform_api_key`: the " +
			"Platform API is a private beta of Clerk. " +
			"Experimental: the tests use a mock server, so a minor release can change this data source.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:    true,
				Description: "Application id (`app_...`).",
			},
			"name": schema.StringAttribute{
				Computed:    true,
				Description: "Application name.",
			},
			"instances": schema.MapNestedAttribute{
				Computed:    true,
				Description: "Instances of the application, by environment type (`development` or `production`).",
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

func (d *applicationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	p, diags := tfutil.PlatformFromProviderData(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if p != nil {
		d.platform = p
	}
}

func (d *applicationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state dataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	a, err := d.platform.GetApplication(ctx, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Reading application", err.Error())
		return
	}
	state.Name = types.StringValue(a.Name)
	state.Instances = make(map[string]instanceModel, len(a.Instances))
	for _, i := range a.Instances {
		state.Instances[i.EnvironmentType] = instanceModel{
			ID:             types.StringValue(i.ID),
			PublishableKey: types.StringValue(i.PublishableKey),
			SecretKey:      types.StringValue(i.SecretKey),
		}
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
