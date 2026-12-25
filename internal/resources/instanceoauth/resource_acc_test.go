package instanceoauth_test

import (
	"context"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/vanillauys/terraform-provider-clerk/internal/acctest"
	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
)

func TestAccInstanceOAuthApplicationSettings_basic(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC not set")
	}
	acctest.PreCheck(t)
	c, err := acctest.ClientFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	// The resource changes shared instance state: put it back after the test.
	prior, err := c.GetOAuthApplicationSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := c.UpdateOAuthApplicationSettings(ctx, clerkapi.Body{
			"dynamic_oauth_client_registration":   prior.DynamicClientRegistration,
			"dynamic_client_allowed_scopes":       prior.DynamicClientAllowedScopes,
			"default_scopes":                      prior.DefaultScopes,
			"pkce_required":                       prior.PKCERequired,
			"refresh_token_rotation_grace_period": prior.RefreshTokenRotationGracePeriod,
		}); err != nil {
			t.Errorf("restoring the OAuth application settings: %v", err)
		}
	})

	const address = "clerk_instance_oauth_application_settings.test"
	config := func(body string) string {
		return "resource \"clerk_instance_oauth_application_settings\" \"test\" {\n" + body + "\n}\n"
	}
	empty := resource.ConfigPlanChecks{
		PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config(`  pkce_required                       = true
  refresh_token_rotation_grace_period = 20
  dynamic_client_allowed_scopes       = ["email", "profile"]
  default_scopes                      = ["email"]`),
				ConfigPlanChecks: empty,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(address, "id"),
					resource.TestCheckResourceAttr(address, "default_scopes.#", "1"),
					resource.TestCheckResourceAttrSet(address, "oauth_jwt_access_tokens"),
				),
			},
			{ResourceName: address, ImportState: true, ImportStateVerify: true},
			{
				Config: config(`  pkce_required                 = false
  dynamic_client_allowed_scopes = []
  default_scopes                = []`),
				ConfigPlanChecks: empty,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "pkce_required", "false"),
					resource.TestCheckResourceAttr(address, "default_scopes.#", "0"),
					// The attribute that left the config keeps its value.
					resource.TestCheckResourceAttr(address, "refresh_token_rotation_grace_period", "20"),
				),
			},
		},
	})
}
