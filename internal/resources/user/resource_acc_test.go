package user_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"
	sdkuser "github.com/clerk/clerk-sdk-go/v2/user"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"

	"github.com/vanillauys/terraform-provider-clerk/internal/acctest"
	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
)

const address = "clerk_user.test"

var emptyPlan = resource.ConfigPlanChecks{
	PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
}

func userConfig(name, body string) string {
	return fmt.Sprintf(`
resource "clerk_user" "test" {
  username                = %q
  skip_legal_checks       = true
  skip_restriction_checks = true
  %s
}
`, name, body)
}

func TestAccUser_basic(t *testing.T) {
	name := strings.ToLower(acctest.RandomName("tf-acc-user"))
	contacts := fmt.Sprintf(`email_addresses = ["%s+clerk_test@example.com"]
  phone_numbers   = [%q]
`, name, acctest.RandomPhone())
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config:           userConfig(name, contacts),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(address, "id"),
					resource.TestCheckResourceAttr(address, "password_enabled", "false"),
					resource.TestCheckResourceAttr(address, "delete_self_enabled", "true"),
					resource.TestCheckResourceAttr(address, "create_organization_enabled", "true"),
				),
			},
			{
				// The new email address becomes the primary one.
				Config: userConfig(name, strings.Replace(contacts, "[", fmt.Sprintf(`["%s-b+clerk_test@example.com", `, name), 1)+
					fmt.Sprintf(`
  first_name                  = "Ada"
  last_name                   = "Lovelace"
  external_id                 = %q
  locale                      = "en-US"
  timezone                    = "Africa/Johannesburg"
  public_metadata             = jsonencode({ plan = { tier = 1 } })
  private_metadata            = jsonencode({ note = "a" })
  unsafe_metadata             = jsonencode({ theme = "dark" })
  delete_self_enabled         = false
  create_organization_enabled = false
  create_organizations_limit  = 3
  bypass_client_trust         = true
  created_at                  = "2012-10-20T09:15:20+02:00"
  legal_accepted_at           = "2014-10-20T07:15:20.902Z"`, name)),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					checkTimes(1350717320000, 1413789320902),
					resource.TestCheckResourceAttrSet(address, "primary_email_address_id"),
					resource.TestCheckResourceAttrSet(address, "primary_phone_number_id"),
					resource.TestCheckResourceAttr(address, "banned", "false"),
					resource.TestCheckResourceAttr(address, "locked", "false"),
					resource.TestCheckResourceAttr(address, "email_addresses.#", "2"),
					checkPrimaryEmail(name+"-b+clerk_test@example.com"),
				),
			},
			{
				ResourceName:      address,
				ImportState:       true,
				ImportStateVerify: true,
				// created_at has a different time zone in the config.
				ImportStateVerifyIgnore: []string{"skip_legal_checks", "skip_restriction_checks", "created_at"},
			},
			{
				// Drop each optional attribute: each one reverts on the server.
				// Clerk cannot clear the two times, so the user keeps them.
				Config:           userConfig(name, contacts),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					checkTimes(1350717320000, 1413789320902),
					resource.TestCheckResourceAttr(address, "email_addresses.#", "1"),
					resource.TestCheckNoResourceAttr(address, "first_name"),
					checkPrimaryEmail(name+"+clerk_test@example.com"),
					checkReverted,
				),
			},
		},
	})
}

func TestAccUser_password(t *testing.T) {
	name := strings.ToLower(acctest.RandomName("tf-acc-user"))
	contacts := fmt.Sprintf(`email_addresses = ["%s+clerk_test@example.com"]
  phone_numbers   = [%q]
`, name, acctest.RandomPhone())
	password := acctest.RandomName("Acc3ptance!")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		CheckDestroy:             checkDestroy,
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_11_0),
		},
		Steps: []resource.TestStep{
			{
				Config:           userConfig(name, contacts+fmt.Sprintf("  password_wo = %q\n  password_wo_version = 1", password)),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "password_enabled", "true"),
					resource.TestCheckNoResourceAttr(address, "password_wo"),
					checkPassword(password),
				),
			},
			{
				// A new version sends the new password.
				Config:           userConfig(name, contacts+fmt.Sprintf("  password_wo = %q\n  password_wo_version = 2", password+"b")),
				ConfigPlanChecks: emptyPlan,
				Check:            checkPassword(password + "b"),
			},
			{
				// Clerk rejects this password without skip_password_checks.
				Config:      userConfig(name, contacts+"  password_wo = \"password\"\n  password_wo_version = 3"),
				ExpectError: regexp.MustCompile("form_password"),
			},
			{
				Config: userConfig(name, contacts+"  password_wo = \"password\"\n  password_wo_version = 3\n"+
					"  skip_password_checks = true"),
				ConfigPlanChecks: emptyPlan,
				Check:            checkPassword("password"),
			},
			{
				// Clerk needs a password for an app review account.
				Config: userConfig(name, contacts+fmt.Sprintf("  password_wo = %q\n  password_wo_version = 2\n  app_review_account = true",
					password+"b")),
				ConfigPlanChecks: emptyPlan,
				Check:            resource.TestCheckResourceAttr(address, "app_review_account", "true"),
			},
			{
				// Without the version, the provider removes the password.
				Config:           userConfig(name, contacts),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "password_enabled", "false"),
					checkReverted,
				),
			},
		},
	})
}

func liveUser(s *terraform.State) (*clerkapi.User, error) {
	c, err := acctest.ClientFromEnv()
	if err != nil {
		return nil, err
	}
	return c.GetUser(context.Background(), s.RootModule().Resources[address].Primary.ID)
}

func checkPrimaryEmail(want string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		u, err := liveUser(s)
		if err != nil {
			return err
		}
		for _, e := range u.EmailAddresses {
			if u.PrimaryEmailAddressID != nil && e.ID == *u.PrimaryEmailAddressID {
				if e.EmailAddress != want {
					return fmt.Errorf("primary email address is %s, want %s", e.EmailAddress, want)
				}
				return nil
			}
		}
		return fmt.Errorf("user has no primary email address, want %s", want)
	}
}

func checkTimes(createdAt, legalAcceptedAt int64) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		u, err := liveUser(s)
		if err != nil {
			return err
		}
		if u.CreatedAt != createdAt || u.LegalAcceptedAt == nil || *u.LegalAcceptedAt != legalAcceptedAt {
			return fmt.Errorf("user holds created_at %d and legal_accepted_at %v, want %d and %d",
				u.CreatedAt, u.LegalAcceptedAt, createdAt, legalAcceptedAt)
		}
		return nil
	}
}

func checkPassword(password string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		cfg := &clerk.ClientConfig{}
		cfg.Key = clerk.String(os.Getenv("CLERK_SECRET_KEY"))
		cfg.HTTPClient = clerkapi.HTTPClient()
		_, err := sdkuser.NewClient(cfg).VerifyPassword(context.Background(), &sdkuser.VerifyPasswordParams{
			UserID:   s.RootModule().Resources[address].Primary.ID,
			Password: password,
		})
		return err
	}
}

// checkReverted reads the user from the API: the removed attributes must hold
// the defaults on the server, not only in the state.
func checkReverted(s *terraform.State) error {
	u, err := liveUser(s)
	if err != nil {
		return err
	}
	for name, v := range map[string]*string{"first_name": u.FirstName, "last_name": u.LastName, "external_id": u.ExternalID} {
		if v != nil && *v != "" {
			return fmt.Errorf("user holds %s %q, want none", name, *v)
		}
	}
	if string(u.PublicMetadata) != "{}" || string(u.PrivateMetadata) != "{}" || string(u.UnsafeMetadata) != "{}" {
		return fmt.Errorf("user holds metadata %s, %s, %s; want {}", u.PublicMetadata, u.PrivateMetadata, u.UnsafeMetadata)
	}
	if !u.DeleteSelfEnabled || !u.CreateOrganizationEnabled || u.BypassClientTrust || u.AppReviewAccount {
		return fmt.Errorf("user holds a flag without its default: %+v", u)
	}
	if u.CreateOrganizationsLimit != nil && *u.CreateOrganizationsLimit != 0 {
		return fmt.Errorf("user holds create_organizations_limit %d, want 0", *u.CreateOrganizationsLimit)
	}
	return nil
}

func checkDestroy(s *terraform.State) error {
	c, err := acctest.ClientFromEnv()
	if err != nil {
		return err
	}
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "clerk_user" {
			continue
		}
		_, err := c.GetUser(context.Background(), rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("user %s still exists", rs.Primary.ID)
		}
		if !clerkapi.IsNotFound(err) {
			return err
		}
	}
	return nil
}
