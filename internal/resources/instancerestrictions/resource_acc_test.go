package instancerestrictions_test

import (
	"os"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/vanillauys/terraform-provider-clerk/internal/acctest"
)

func TestAccInstanceRestrictions_basic(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC not set")
	}
	acctest.PreCheck(t)
	prior := acctest.RestoreRestrictions(t)

	config := func(v string) string {
		return `
resource "clerk_instance_restrictions" "test" {
  block_email_subaddresses = ` + v + `
}
`
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config("true"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("clerk_instance_restrictions.test", "id"),
					resource.TestCheckResourceAttr("clerk_instance_restrictions.test", "block_email_subaddresses", "true"),
					resource.TestCheckResourceAttrSet("clerk_instance_restrictions.test", "allowlist"),
					resource.TestCheckResourceAttrSet("clerk_instance_restrictions.test", "blocklist"),
					resource.TestCheckResourceAttr("clerk_instance_restrictions.test", "allowlist_blocklist_disabled_on_sign_in",
						strconv.FormatBool(prior.DisabledOnSignIn)),
				),
			},
			{
				Config: config("false"),
				Check:  resource.TestCheckResourceAttr("clerk_instance_restrictions.test", "block_email_subaddresses", "false"),
			},
			{
				ResourceName:      "clerk_instance_restrictions.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}
