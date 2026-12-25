package webhookendpoint_test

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

const name = "clerk_webhook_endpoint.test"

// config turns on the Svix integration for the time of the test. The test
// needs an instance with the integration off, as TestAccWebhook_basic does.
func config(attributes string) string {
	return fmt.Sprintf(`
resource "clerk_webhook" "test" {}

resource "clerk_webhook_endpoint" "test" {
  %s
  depends_on = [clerk_webhook.test]
}
`, attributes)
}

func TestAccWebhookEndpoint_basic(t *testing.T) {
	host := acctest.RandomName("tf-acc")
	first := fmt.Sprintf("https://%s.example.com/webhooks/clerk", host)
	second := fmt.Sprintf("https://%s.example.com/v2/webhooks/clerk", host)
	var id, secret string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		CheckDestroy:             checkDestroy(&id),
		Steps: []resource.TestStep{
			{
				Config:      config(`url = "https://example.com"` + "\n" + `event_types = ["no.such"]`),
				ExpectError: regexp.MustCompile(`no\.such`),
			},
			{
				Config: config(fmt.Sprintf(`
  url         = %q
  description = "tf-acc"
  event_types = ["user.deleted", "user.created"]
  disabled    = true
`, first)),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "url", first),
					resource.TestCheckResourceAttr(name, "event_types.#", "2"),
					resource.TestCheckResourceAttrWith(name, "id", func(v string) error { id = v; return nil }),
					resource.TestCheckResourceAttrWith(name, "signing_secret", func(v string) error { secret = v; return nil }),
					resource.TestMatchResourceAttr(name, "signing_secret", regexp.MustCompile(`^whsec_`)),
					checkRecord(&id, func(e *clerkapi.WebhookEndpoint) bool {
						return e.URL == first && e.Description == "tf-acc" && len(e.EventTypes) == 2 && e.Disabled
					}),
				),
			},
			{
				ResourceName:      name,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      name,
				ImportState:       true,
				ImportStateId:     first,
				ImportStateVerify: true,
			},
			{
				ResourceName:  name,
				ImportState:   true,
				ImportStateId: second,
				ExpectError:   regexp.MustCompile(`found 0`),
			},
			{
				// Each optional attribute reverts, and the endpoint keeps its
				// id and its signing secret.
				Config: config(fmt.Sprintf(`url = %q`, second)),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPtr(name, "id", &id),
					resource.TestCheckResourceAttrPtr(name, "signing_secret", &secret),
					resource.TestCheckNoResourceAttr(name, "description"),
					resource.TestCheckNoResourceAttr(name, "event_types"),
					resource.TestCheckResourceAttr(name, "disabled", "false"),
					checkRecord(&id, func(e *clerkapi.WebhookEndpoint) bool {
						return e.URL == second && e.Description == "" && e.EventTypes == nil && !e.Disabled
					}),
				),
			},
			{
				// The endpoint disappears outside Terraform: the plan adds it.
				PreConfig: func() {
					c, err := acctest.ClientFromEnv()
					if err == nil {
						err = c.DeleteWebhookEndpoint(context.Background(), id)
					}
					if err != nil {
						t.Fatal(err)
					}
				},
				Config: config(fmt.Sprintf(`url = %q`, second)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(name, plancheck.ResourceActionCreate),
					},
				},
			},
		},
	})
}

func checkRecord(id *string, ok func(*clerkapi.WebhookEndpoint) bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		c, err := acctest.ClientFromEnv()
		if err != nil {
			return err
		}
		e, err := c.GetWebhookEndpoint(context.Background(), *id)
		if err != nil {
			return err
		}
		if !ok(e) {
			return fmt.Errorf("unexpected webhook endpoint: %+v", *e)
		}
		return nil
	}
}

// checkDestroy also passes when the integration is off, which deletes the
// endpoints.
func checkDestroy(id *string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		c, err := acctest.ClientFromEnv()
		if err != nil {
			return err
		}
		_, err = c.GetWebhookEndpoint(context.Background(), *id)
		if err == nil {
			return fmt.Errorf("webhook endpoint %s still exists", *id)
		}
		if !clerkapi.IsNotFound(err) {
			return err
		}
		return nil
	}
}
