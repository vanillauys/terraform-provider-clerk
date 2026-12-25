package oauthapp_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/vanillauys/terraform-provider-clerk/internal/acctest"
	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
)

func TestAccOAuthApplication_basic(t *testing.T) {
	name := acctest.RandomName("tf-acc-oauth")
	config := func(name, body string) string {
		return fmt.Sprintf(`
resource "clerk_oauth_application" "test" {
  name         = %q
  callback_url = "https://app.example.com/oauth/callback"
  %s
}
`, name, body)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: config(name, `scopes = "profile email"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("clerk_oauth_application.test", "id"),
					resource.TestCheckResourceAttr("clerk_oauth_application.test", "name", name),
					resource.TestCheckResourceAttrSet("clerk_oauth_application.test", "client_id"),
					resource.TestCheckResourceAttrSet("clerk_oauth_application.test", "client_secret"),
					resource.TestCheckResourceAttrSet("clerk_oauth_application.test", "authorize_url"),
					resource.TestCheckResourceAttr("clerk_oauth_application.test", "public", "false"),
					resource.TestCheckResourceAttr("clerk_oauth_application.test", "consent_screen_enabled", "true"),
				),
			},
			{
				Config: config(name+"-renamed", `scopes = "profile email"`),
				Check:  resource.TestCheckResourceAttr("clerk_oauth_application.test", "name", name+"-renamed"),
			},
			{
				ResourceName:            "clerk_oauth_application.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"client_secret", "scopes"},
			},
			{
				Config: config(name+"-renamed", "scopes = \"profile\"\n  public = true\n  consent_screen_enabled = false"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("clerk_oauth_application.test", "public", "true"),
					resource.TestCheckResourceAttr("clerk_oauth_application.test", "consent_screen_enabled", "false"),
				),
			},
			{
				// Remove both optional attributes: each one reverts to its default.
				// public is create-only, so this step replaces the application.
				Config: config(name+"-renamed", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("clerk_oauth_application.test", "public", "false"),
					resource.TestCheckResourceAttr("clerk_oauth_application.test", "consent_screen_enabled", "true"),
					resource.TestCheckResourceAttr("clerk_oauth_application.test", "scopes", "email profile"),
					checkDefaults,
				),
			},
		},
	})
}

func TestAccOAuthApplication_redirectURIs(t *testing.T) {
	name := acctest.RandomName("tf-acc-oauth")
	const address = "clerk_oauth_application.test"
	config := func(body string) string {
		return fmt.Sprintf(`
resource "clerk_oauth_application" "test" {
  name = %q
  %s
}
`, name, body)
	}
	checkFlags := func(want bool) resource.TestCheckFunc {
		return func(s *terraform.State) error {
			c, err := acctest.ClientFromEnv()
			if err != nil {
				return err
			}
			app, err := c.GetOAuthApplication(context.Background(), s.RootModule().Resources[address].Primary.ID)
			if err != nil {
				return err
			}
			if app.PKCERequired != want || app.DeviceAuthorizationGrantEnabled != want {
				return fmt.Errorf("application holds pkce=%t device=%t, want %t", app.PKCERequired, app.DeviceAuthorizationGrantEnabled, want)
			}
			return nil
		}
	}
	empty := resource.ConfigPlanChecks{
		PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: config(`callback_url  = "https://a.example.com/cb"
  redirect_uris = ["https://a.example.com/cb"]`),
				ExpectError: regexp.MustCompile("Conflicting attributes"),
			},
			{
				Config: config(`redirect_uris = ["https://a.example.com/cb", "https://b.example.com/cb"]
  pkce_required = true
  device_authorization_grant_enabled = true`),
				ConfigPlanChecks: empty,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "redirect_uris.#", "2"),
					checkFlags(true),
				),
			},
			{
				ResourceName:            address,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"client_secret", "scopes"},
			},
			{
				// The two flags revert to false on the server.
				Config:           config(`redirect_uris = ["https://b.example.com/cb"]`),
				ConfigPlanChecks: empty,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "redirect_uris.#", "1"),
					resource.TestCheckResourceAttr(address, "callback_url", "https://b.example.com/cb"),
					resource.TestCheckNoResourceAttr(address, "pkce_required"),
					checkFlags(false),
				),
			},
			{
				// The move back to the deprecated attribute works too.
				Config:           config(`callback_url = "https://c.example.com/cb"`),
				ConfigPlanChecks: empty,
				Check:            resource.TestCheckTypeSetElemAttr(address, "redirect_uris.*", "https://c.example.com/cb"),
			},
		},
	})
}

// checkDefaults reads the application from the API: the removed attributes
// must hold the defaults on the server, not only in the state.
func checkDefaults(s *terraform.State) error {
	c, err := acctest.ClientFromEnv()
	if err != nil {
		return err
	}
	app, err := c.OAuthApps.Get(context.Background(), s.RootModule().Resources["clerk_oauth_application.test"].Primary.ID)
	if err != nil {
		return err
	}
	if app.Public || !app.ConsentScreenEnabled {
		return fmt.Errorf("application holds public=%t consent=%t, want false and true", app.Public, app.ConsentScreenEnabled)
	}
	// Clerk adds offline_access and sorts the scopes.
	if app.Scopes != "email offline_access profile" {
		return fmt.Errorf("application holds scopes %q, want the Clerk default", app.Scopes)
	}
	return nil
}

func checkDestroy(s *terraform.State) error {
	c, err := acctest.ClientFromEnv()
	if err != nil {
		return err
	}
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "clerk_oauth_application" {
			continue
		}
		_, err := c.OAuthApps.Get(context.Background(), rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("OAuth application %s still exists", rs.Primary.ID)
		}
		if !clerkapi.IsNotFound(err) {
			return err
		}
	}
	return nil
}
