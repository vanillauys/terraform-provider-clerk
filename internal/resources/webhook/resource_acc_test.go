package webhook_test

import (
	"context"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/vanillauys/terraform-provider-clerk/internal/acctest"
	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
)

// The dev instance has Svix off; the test enables it and the destroy at
// the end of the test disables it again — the prior state returns.
// TestAccWebhook_basic needs an instance with the Svix integration off: the
// create turns it on and the destroy turns it off. Clerk has no read
// endpoint for the integration, so the test cannot check it first or
// restore it, and it has no CheckDestroy.
func TestAccWebhook_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `resource "clerk_webhook" "test" {}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("clerk_webhook.test", "id"),
					resource.TestCheckResourceAttrSet("clerk_webhook.test", "svix_url"),
				),
			},
			{
				// A replace turns the integration off and on again.
				Taint:  []string{"clerk_webhook.test"},
				Config: `resource "clerk_webhook" "test" {}`,
				Check: func(*terraform.State) error {
					c, err := acctest.ClientFromEnv()
					if err != nil {
						return err
					}
					_, err = c.SvixWebhooks.RefreshURL(context.Background())
					return err
				},
			},
		},
	})
}

// TestAccWebhook_adopts checks that the create takes over an integration that
// is on and keeps its endpoints, and that the destroy passes when the
// integration is off already.
func TestAccWebhook_adopts(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC not set")
	}
	acctest.PreCheck(t)
	ctx := context.Background()
	c, err := acctest.ClientFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.EnableSvix(ctx); err != nil {
		t.Fatal(err)
	}
	off := func() {
		if err := c.DisableSvix(ctx); err != nil && !clerkapi.IsNotFound(err) {
			t.Error(err)
		}
	}
	t.Cleanup(off)
	endpoint, err := c.CreateWebhookEndpoint(ctx, clerkapi.Body{"url": "https://tf-acc.example.com/adopt"})
	if err != nil {
		t.Fatal(err)
	}
	config := `resource "clerk_webhook" "test" {}`
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: func(*terraform.State) error {
					_, err := c.GetWebhookEndpoint(ctx, endpoint.ID)
					return err
				},
			},
			{
				PreConfig: off,
				Config:    config,
				Destroy:   true,
			},
		},
	})
}
