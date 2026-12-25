package instanceprotect_test

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/vanillauys/terraform-provider-clerk/internal/acctest"
	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
)

func TestAccInstanceProtect_basic(t *testing.T) {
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
	prior, err := c.GetInstanceProtect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := c.UpdateInstanceProtect(ctx, clerkapi.Body{"rules_enabled": prior.RulesEnabled}); err != nil {
			t.Errorf("restoring rules_enabled: %v", err)
		}
	})

	const address = "clerk_instance_protect.test"
	step := func(enabled bool) resource.TestStep {
		return resource.TestStep{
			Config: fmt.Sprintf("resource \"clerk_instance_protect\" \"test\" {\n  rules_enabled = %t\n}\n", enabled),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet(address, "id"),
				resource.TestCheckResourceAttr(address, "rules_enabled", strconv.FormatBool(enabled)),
				func(*terraform.State) error {
					live, err := c.GetInstanceProtect(ctx)
					if err == nil && live.RulesEnabled != enabled {
						err = fmt.Errorf("instance holds rules_enabled=%t, want %t", live.RulesEnabled, enabled)
					}
					return err
				},
			),
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		Steps: []resource.TestStep{
			step(!prior.RulesEnabled),
			step(prior.RulesEnabled),
			{ResourceName: address, ImportState: true, ImportStateVerify: true},
		},
	})
}
