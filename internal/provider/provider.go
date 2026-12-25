package provider

import (
	"context"
	"fmt"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
	dsapplication "github.com/vanillauys/terraform-provider-clerk/internal/datasources/applicationds"
	dsdomains "github.com/vanillauys/terraform-provider-clerk/internal/datasources/domains"
	dsjwks "github.com/vanillauys/terraform-provider-clerk/internal/datasources/jwksds"
	dsorganization "github.com/vanillauys/terraform-provider-clerk/internal/datasources/organizationds"
	dsorganizations "github.com/vanillauys/terraform-provider-clerk/internal/datasources/organizationsds"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/apikey"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/appdomain"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/application"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/directory"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/domainres"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/enterpriseconn"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/identifier"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/instancecomms"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/instanceconfig"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/instanceoauth"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/instanceorgsettings"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/instanceprotect"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/instancerestrictions"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/instancesettings"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/jwttemplate"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/machine"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/oauthapp"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/organization"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/orgdomain"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/orgmembership"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/orgpermission"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/orgrole"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/redirecturl"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/roleset"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/samlconn"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/ssobypass"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/user"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/webhook"
	"github.com/vanillauys/terraform-provider-clerk/internal/resources/webhookendpoint"
)

var _ provider.Provider = (*ClerkProvider)(nil)

type resolvedConfig struct {
	secretKey      string
	hasSecretKey   bool
	platformKey    string
	hasPlatformKey bool
	apiURL         string
}

// resolveConfig applies the environment variable fallbacks and reports which
// required settings are still missing. One of the two keys is enough: each
// resource checks for the key that it needs.
func resolveConfig(m ClerkProviderModel, getenv func(string) string) (resolvedConfig, []string) {
	rc := resolvedConfig{
		secretKey:   m.SecretKey.ValueString(),
		platformKey: m.PlatformAPIKey.ValueString(),
		apiURL:      m.APIURL.ValueString(),
	}
	// An unknown key comes from a resource that does not exist yet, for
	// example clerk_application. Do not replace it with the environment
	// variable: that key can belong to another instance.
	if rc.secretKey == "" && !m.SecretKey.IsUnknown() {
		rc.secretKey = getenv("CLERK_SECRET_KEY")
	}
	if rc.platformKey == "" && !m.PlatformAPIKey.IsUnknown() {
		rc.platformKey = getenv("CLERK_PLATFORM_API_KEY")
	}
	if rc.apiURL == "" {
		rc.apiURL = getenv("CLERK_API_URL")
	}
	rc.hasSecretKey = rc.secretKey != "" || m.SecretKey.IsUnknown()
	rc.hasPlatformKey = rc.platformKey != "" || m.PlatformAPIKey.IsUnknown()
	var missing []string
	if !rc.hasSecretKey && !rc.hasPlatformKey {
		missing = append(missing, `"secret_key" (or the CLERK_SECRET_KEY environment variable)`)
	}
	return rc, missing
}

type ClerkProvider struct {
	version string
}

type ClerkProviderModel struct {
	SecretKey      types.String `tfsdk:"secret_key"`
	PlatformAPIKey types.String `tfsdk:"platform_api_key"`
	APIURL         types.String `tfsdk:"api_url"`
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &ClerkProvider{version: version}
	}
}

func (p *ClerkProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "clerk"
	resp.Version = p.version
}

func (p *ClerkProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manage the configuration of a Clerk instance through the Clerk Backend API. " +
			"One provider block targets one instance; use a provider alias for a second instance " +
			"(for example dev and prod).",
		Attributes: map[string]schema.Attribute{
			"secret_key": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				Description: "Clerk secret key for the instance (`sk_test_...` or `sk_live_...`). " +
					"Falls back to the `CLERK_SECRET_KEY` environment variable. Every resource and data " +
					"source needs it, except the ones that use the Platform API.",
			},
			"platform_api_key": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				Description: "Clerk Platform API key of the workspace (`ak_...`). Falls back to the " +
					"`CLERK_PLATFORM_API_KEY` environment variable. Only `clerk_application`, " +
					"`clerk_application_domain`, and `clerk_instance_config` need it. The Platform API is a " +
					"private beta of Clerk: ask Clerk for access.",
			},
			"api_url": schema.StringAttribute{
				Optional: true,
				Description: "Base URL of the Clerk Backend API. Falls back to the `CLERK_API_URL` " +
					"environment variable, then to `https://api.clerk.com/v1`.",
			},
		},
	}
}

func (p *ClerkProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config ClerkProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	rc, missing := resolveConfig(config, os.Getenv)
	for _, m := range missing {
		resp.Diagnostics.AddError(
			"Missing provider configuration",
			fmt.Sprintf("The %s must be set.", m),
		)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	c := &clerkapi.Client{}
	if rc.hasSecretKey {
		c = clerkapi.New(rc.secretKey, rc.apiURL, p.version)
	}
	if rc.hasPlatformKey {
		c.Platform = clerkapi.NewPlatform(rc.platformKey, rc.apiURL, p.version)
	}
	resp.ResourceData = c
	resp.DataSourceData = c
}

func (p *ClerkProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		jwttemplate.NewResource,
		redirecturl.NewResource,
		identifier.NewAllowlistResource,
		identifier.NewBlocklistResource,
		instancesettings.NewResource,
		instancerestrictions.NewResource,
		instanceorgsettings.NewResource,
		apikey.NewResource,
		machine.NewResource,
		domainres.NewResource,
		webhook.NewResource,
		webhookendpoint.NewResource,
		organization.NewResource,
		orgpermission.NewResource,
		orgrole.NewResource,
		orgdomain.NewResource,
		orgmembership.NewResource,
		oauthapp.NewResource,
		samlconn.NewResource,
		roleset.NewResource,
		user.NewResource,
		enterpriseconn.NewResource,
		directory.NewResource,
		ssobypass.NewResource,
		instanceoauth.NewResource,
		instancecomms.NewResource,
		instanceprotect.NewResource,
		application.NewResource,
		appdomain.NewResource,
		instanceconfig.NewResource,
	}
}

func (p *ClerkProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		dsdomains.NewDataSource,
		dsjwks.NewDataSource,
		dsorganization.NewDataSource,
		dsorganizations.NewDataSource,
		dsapplication.NewDataSource,
	}
}
