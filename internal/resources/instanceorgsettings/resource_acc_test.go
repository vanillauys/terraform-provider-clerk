package instanceorgsettings_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/vanillauys/terraform-provider-clerk/internal/acctest"
	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
)

func TestAccInstanceOrganizationSettings_basic(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC not set")
	}
	acctest.PreCheck(t)
	c := acctest.RestoreOrganizationSettings(t)
	ctx := context.Background()
	// Clerk sets force_organization_selection to true when a request has
	// enabled without it. Start from false, so the test proves that the
	// provider keeps a value that the config does not manage.
	if _, err := c.UpdateOrganizationSettings(ctx, clerkapi.Body{"force_organization_selection": false}); err != nil {
		t.Fatal(err)
	}
	checkForced := func(want bool) resource.TestCheckFunc {
		return func(*terraform.State) error {
			live, err := c.GetOrganizationSettings(ctx)
			if err != nil {
				return err
			}
			if live.ForceOrganizationSelection != want {
				return fmt.Errorf("instance holds force_organization_selection=%t, want %t", live.ForceOrganizationSelection, want)
			}
			return nil
		}
	}

	config := func(maxMemberships string) string {
		return `
resource "clerk_instance_organization_settings" "test" {
  enabled                 = true
  max_allowed_memberships = ` + maxMemberships + `
}
`
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config("5"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("clerk_instance_organization_settings.test", "id"),
					resource.TestCheckResourceAttr("clerk_instance_organization_settings.test", "enabled", "true"),
					resource.TestCheckResourceAttr("clerk_instance_organization_settings.test", "max_allowed_memberships", "5"),
					resource.TestCheckResourceAttrSet("clerk_instance_organization_settings.test", "creator_role"),
					resource.TestCheckResourceAttr("clerk_instance_organization_settings.test", "force_organization_selection", "false"),
					checkForced(false),
				),
			},
			{
				Config: config("5\n  slug_disabled = false\n  force_organization_selection = true"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("clerk_instance_organization_settings.test", "slug_disabled", "false"),
					checkForced(true),
				),
			},
			{
				Config: config("3"),
				Check:  resource.TestCheckResourceAttr("clerk_instance_organization_settings.test", "max_allowed_memberships", "3"),
			},
			{
				// Clerk returns the modes sorted. The config lists them in
				// another order, so the step proves that the order does not
				// matter (a list gave an inconsistent result here).
				Config: config(`3
  domains_enabled          = true
  domains_enrollment_modes = ["manual_invitation", "automatic_suggestion", "automatic_invitation"]`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckResourceAttr("clerk_instance_organization_settings.test", "domains_enrollment_modes.#", "3"),
			},
			{
				ResourceName:      "clerk_instance_organization_settings.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}
