package instancesettings_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/vanillauys/terraform-provider-clerk/internal/acctest"
)

func TestAccInstanceSettings_basic(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC not set")
	}
	acctest.PreCheck(t)
	c, err := acctest.ClientFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	// The resource mutates shared instance state: snapshot allowed_origins
	// and restore it after the test. An empty prior restores to [] which
	// clears the field — the same end state.
	prior, err := c.GetInstance(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.UpdateAllowedOrigins(ctx, prior.AllowedOrigins); err != nil {
			t.Errorf("restoring allowed_origins: %v", err)
		}
	})

	// test_mode is write-only, so the test cannot read and restore it. A
	// development instance runs with test mode on, which is the value that
	// the config sets.
	config := func(origins string) string {
		return `
resource "clerk_instance_settings" "test" {
  test_mode       = true
  allowed_origins = ` + origins + `
}
`
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config(`["https://acc.example.com"]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("clerk_instance_settings.test", "id"),
					resource.TestCheckResourceAttr("clerk_instance_settings.test", "environment_type", "development"),
					resource.TestCheckResourceAttr("clerk_instance_settings.test", "allowed_origins.#", "1"),
				),
			},
			{
				Config: config(`["https://acc.example.com", "https://acc2.example.com"]`),
				Check:  resource.TestCheckResourceAttr("clerk_instance_settings.test", "allowed_origins.#", "2"),
			},
		},
	})
}

// TestAccInstanceSettings_production uses a mock server: Clerk accepts the
// subdomain attributes on a production instance only, and the acceptance
// tests never use one.
func TestAccInstanceSettings_production(t *testing.T) {
	var mu sync.Mutex
	instance := map[string]any{
		"object": "instance", "id": "ins_mock", "environment_type": "production",
		"allowed_origins": []any{}, "allowed_subdomains": []any{}, "subdomain_allowlist_enabled": false,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path != "/instance" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Method == http.MethodPatch {
			if err := json.NewDecoder(r.Body).Decode(&instance); err != nil {
				t.Error(err)
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(instance)
	}))
	defer server.Close()

	config := func(body string) string {
		return fmt.Sprintf(`
provider "clerk" {
  secret_key = "sk_test_mock"
  api_url    = %q
}

resource "clerk_instance_settings" "test" {
  %s
}
`, server.URL, body)
	}
	checkLive := func(key string, want any) resource.TestCheckFunc {
		return func(*terraform.State) error {
			mu.Lock()
			defer mu.Unlock()
			if !reflect.DeepEqual(instance[key], want) {
				return fmt.Errorf("instance holds %s=%v, want %v", key, instance[key], want)
			}
			return nil
		}
	}
	empty := resource.ConfigPlanChecks{
		PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config(`allowed_subdomains          = ["app.example.com"]
  subdomain_allowlist_enabled = true
  preferred_sign_in_strategy_when_password_required = "otp"`),
				ConfigPlanChecks: empty,
				Check: resource.ComposeAggregateTestCheckFunc(
					checkLive("allowed_subdomains", []any{"app.example.com"}),
					checkLive("subdomain_allowlist_enabled", true),
					checkLive("preferred_sign_in_strategy_when_password_required", "otp"),
				),
			},
			{
				// A change in the dashboard shows as drift.
				PreConfig: func() {
					mu.Lock()
					defer mu.Unlock()
					instance["allowed_subdomains"] = []any{"other.example.com"}
				},
				Config:           config(`allowed_subdomains = ["app.example.com"]`),
				ConfigPlanChecks: empty,
				Check:            checkLive("allowed_subdomains", []any{"app.example.com"}),
			},
		},
	})
}
