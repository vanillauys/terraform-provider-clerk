package roleset_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/vanillauys/terraform-provider-clerk/internal/acctest"
	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
)

// TestAccRoleSet_basic covers the role set, and the attributes of the
// organization and the membership that depend on it.
func TestAccRoleSet_basic(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC not set")
	}
	acctest.PreCheck(t)
	acctest.EnableOrganizations(t)
	c, err := acctest.ClientFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	user := acctest.TestUser(t)
	name := acctest.RandomName("tf-acc-rs")
	key := strings.ToLower(strings.ReplaceAll(name, "-", ""))
	const set, org, member = "clerk_role_set.test", "clerk_organization.test", "clerk_organization_membership.test"

	config := func(setBody, orgBody, memberRole, memberBody string) string {
		return fmt.Sprintf(`
resource "clerk_organization_role" "test" {
  name                        = %[1]q
  key                         = "org:%[2]s"
  include_in_initial_role_set = false
}

resource "clerk_role_set" "test" {
  name             = %[1]q
  creator_role_key = "org:admin"
  %[3]s
}

resource "clerk_organization" "test" {
  name = %[1]q
  %[4]s
}

resource "clerk_organization_membership" "test" {
  organization_id = clerk_organization.test.id
  user_id         = %[5]q
  role            = %[6]q
  %[7]s
}
`, name, key, setBody, orgBody, user, memberRole, memberBody)
	}
	full := fmt.Sprintf(`key = "role_set:%s"
  description      = "acceptance"
  default_role_key = clerk_organization_role.test.key
  roles            = ["org:admin", "org:member", clerk_organization_role.test.key]`, key)
	reduced := fmt.Sprintf(`key = "role_set:%sb"
  default_role_key = "org:member"
  roles            = ["org:admin", "org:member"]`, key)
	empty := resource.ConfigPlanChecks{
		PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
	}
	restoreInitial := func() {
		if _, err := c.UpdateRoleSet(ctx, "role_set:default", clerkapi.Body{"type": "initial"}); err != nil {
			t.Errorf("restoring the initial role set: %v", err)
		}
	}
	t.Cleanup(restoreInitial)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config:           config(full, "role_set_key = clerk_role_set.test.key", "org:member", ""),
				ConfigPlanChecks: empty,
				Check:            resource.TestCheckResourceAttr(org, "role_set_key", "role_set:"+key),
			},
			{
				Config: config(full, `role_set_key = clerk_role_set.test.key
  self_serve_sso_enabled            = true
  self_serve_directory_sync_enabled = true`, "org:member", `public_metadata  = jsonencode({ nested = { x = 1 } })
  private_metadata = jsonencode({ note = "b" })`),
				ConfigPlanChecks: empty,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(set, "roles.#", "3"),
					resource.TestCheckResourceAttr(set, "type", "custom"),
					resource.TestCheckResourceAttr(set, "default_role_key", "org:"+key),
					resource.TestCheckResourceAttr(org, "role_set_key", "role_set:"+key),
					checkInitialHasNot(c, "org:"+key),
				),
			},
			{ResourceName: set, ImportState: true, ImportStateVerify: true},
			{ResourceName: org, ImportState: true, ImportStateVerify: true},
			{
				ResourceName:      member,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return s.RootModule().Resources[org].Primary.ID + "/" + user, nil
				},
			},
			{
				// Rename the key, drop the role, and drop each optional
				// attribute: each one reverts on the server.
				Config:           config(reduced, "", "org:member", ""),
				ConfigPlanChecks: empty,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(set, "roles.#", "2"),
					resource.TestCheckNoResourceAttr(set, "description"),
					resource.TestCheckNoResourceAttr(org, "role_set_key"),
					resource.TestCheckNoResourceAttr(member, "public_metadata"),
					checkReverted(c, org, user),
				),
			},
			{
				Config:           config(reduced+"\n  type = \"initial\"", "", "org:member", ""),
				ConfigPlanChecks: empty,
				Check:            resource.TestCheckResourceAttr(set, "type", "initial"),
			},
			{
				// Clerk does not delete the initial role set. Make the default
				// one initial again, so the destroy works.
				PreConfig:        restoreInitial,
				Config:           config(reduced, "", "org:member", ""),
				ConfigPlanChecks: empty,
				Check:            resource.TestCheckResourceAttr(set, "type", "custom"),
			},
		},
	})
}

func checkInitialHasNot(c *clerkapi.Client, role string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		initial, err := c.GetRoleSet(context.Background(), "role_set:default")
		if err != nil {
			return err
		}
		for _, r := range initial.Roles {
			if r.Key == role {
				return fmt.Errorf("the initial role set holds %s, want include_in_initial_role_set = false to keep it out", role)
			}
		}
		return nil
	}
}

func checkReverted(c *clerkapi.Client, org, user string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		ctx := context.Background()
		id := s.RootModule().Resources[org].Primary.ID
		o, err := c.GetOrganization(ctx, id)
		if err != nil {
			return err
		}
		if o.RoleSetKey == nil || *o.RoleSetKey != "role_set:default" || o.SelfServeSSOEnabled || o.SelfServeDirectorySyncEnabled {
			return fmt.Errorf("organization holds role set %v, SSO %t, directory sync %t; want the initial one, false, false",
				o.RoleSetKey, o.SelfServeSSOEnabled, o.SelfServeDirectorySyncEnabled)
		}
		// An empty merge returns the current membership without a change.
		m, err := c.MergeMembershipMetadata(ctx, id, user, clerkapi.Body{})
		if err != nil {
			return err
		}
		if string(m.PublicMetadata) != "{}" || string(m.PrivateMetadata) != "{}" {
			return fmt.Errorf("membership holds metadata %s and %s, want {}", m.PublicMetadata, m.PrivateMetadata)
		}
		return nil
	}
}

func checkDestroy(s *terraform.State) error {
	c, err := acctest.ClientFromEnv()
	if err != nil {
		return err
	}
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "clerk_role_set" {
			continue
		}
		_, err := c.GetRoleSet(context.Background(), rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("role set %s still exists", rs.Primary.ID)
		}
		if !clerkapi.IsNotFound(err) {
			return err
		}
	}
	return nil
}
