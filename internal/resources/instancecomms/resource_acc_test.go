package instancecomms_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/vanillauys/terraform-provider-clerk/internal/acctest"
)

// TestAccInstanceCommunication_basic sends the list that the instance has:
// Clerk does not let the plan of the test instance unblock a country.
func TestAccInstanceCommunication_basic(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC not set")
	}
	acctest.PreCheck(t)
	c, err := acctest.ClientFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	live, err := c.GetInstanceCommunication(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	codes, err := json.Marshal(live.BlockedCountryCodes)
	if err != nil {
		t.Fatal(err)
	}
	const address = "clerk_instance_communication.test"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf("resource \"clerk_instance_communication\" \"test\" {\n  blocked_country_codes = %s\n}\n", codes),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(address, "id"),
					resource.TestCheckResourceAttr(address, "blocked_country_codes.#", strconv.Itoa(len(live.BlockedCountryCodes))),
				),
			},
			{ResourceName: address, ImportState: true, ImportStateVerify: true},
		},
	})
}
