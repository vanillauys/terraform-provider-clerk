package user_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"

	"github.com/vanillauys/terraform-provider-clerk/internal/acctest"
)

// userAPI is a mock of the user endpoints, from their OpenAPI document. The
// authenticator app, the backup codes, and the web3 wallets are off on the
// test instance, and only the dashboard can turn them on.
type userAPI struct {
	mu      sync.Mutex
	user    map[string]any
	secrets map[string]any
}

func (a *userAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	body := map[string]any{}
	if r.Method != http.MethodGet && r.Method != http.MethodDelete {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	const wallets = "/users/user_mock/web3_wallets/"
	switch request := r.Method + " " + r.URL.Path; {
	case request == "POST /users":
		a.user = map[string]any{
			"id": "user_mock", "created_at": 1350717320902, "updated_at": 1350717320902,
			"delete_self_enabled": true, "create_organization_enabled": true,
			"email_addresses": []any{}, "phone_numbers": []any{}, "web3_wallets": []any{},
		}
		for i, address := range body["web3_wallet"].([]any) {
			id := fmt.Sprintf("idn_%d", i)
			a.user["web3_wallets"] = append(a.user["web3_wallets"].([]any), map[string]any{"id": id, "web3_wallet": address})
			if i == 0 {
				a.user["primary_web3_wallet_id"] = id
			}
		}
		a.update(body)
	case request == "PATCH /users/user_mock":
		a.update(body)
	case request == "DELETE /users/user_mock/totp":
		a.user["totp_enabled"] = false
		delete(a.secrets, "totp_secret")
	case request == "DELETE /users/user_mock/backup_code":
		a.user["backup_code_enabled"] = false
		delete(a.secrets, "backup_codes")
	case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, wallets):
		a.user["web3_wallets"] = slices.DeleteFunc(a.user["web3_wallets"].([]any), func(w any) bool {
			return w.(map[string]any)["id"] == strings.TrimPrefix(r.URL.Path, wallets)
		})
	case request == "DELETE /users/user_mock":
		a.user = nil
		_, _ = fmt.Fprint(w, `{"id":"user_mock","deleted":true}`)
		return
	case request == "GET /users/user_mock", request == "PUT /users/user_mock/metadata":
	default:
		http.Error(w, `{"errors":[{"code":"unexpected_request"}]}`, http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode(a.user)
}

func (a *userAPI) update(body map[string]any) {
	for key, enabled := range map[string]string{"totp_secret": "totp_enabled", "backup_codes": "backup_code_enabled"} {
		if v, ok := body[key]; ok {
			a.secrets[key] = v
			a.user[enabled] = true
		}
	}
	if id, ok := body["primary_web3_wallet_id"]; ok {
		a.user["primary_web3_wallet_id"] = id
	}
}

func TestAccUser_mock(t *testing.T) {
	mock := &userAPI{secrets: map[string]any{}}
	server := httptest.NewServer(mock)
	defer server.Close()

	config := func(body string) string {
		return fmt.Sprintf(`
provider "clerk" {
  secret_key = "sk_test_mock"
  api_url    = %q
}

resource "clerk_user" "test" {
  %s
}
`, server.URL, body)
	}
	checkSecrets := func(want map[string]any) resource.TestCheckFunc {
		return func(*terraform.State) error {
			mock.mu.Lock()
			defer mock.mu.Unlock()
			if !reflect.DeepEqual(mock.secrets, want) {
				return fmt.Errorf("user holds the secrets %v, want %v", mock.secrets, want)
			}
			return nil
		}
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_11_0),
		},
		Steps: []resource.TestStep{
			{
				Config: config(`web3_wallets            = ["0xAA", "0xBB"]
  totp_secret_wo          = "SECRETA"
  totp_secret_wo_version  = 1
  backup_codes_wo         = ["a", "b"]
  backup_codes_wo_version = 1`),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "totp_enabled", "true"),
					resource.TestCheckResourceAttr(address, "backup_code_enabled", "true"),
					resource.TestCheckNoResourceAttr(address, "totp_secret_wo"),
					resource.TestCheckNoResourceAttr(address, "backup_codes_wo.#"),
					resource.TestCheckResourceAttr(address, "web3_wallets.0", "0xAA"),
					checkSecrets(map[string]any{"totp_secret": "SECRETA", "backup_codes": []any{"a", "b"}}),
				),
			},
			{
				ResourceName:            address,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"totp_secret_wo_version", "backup_codes_wo_version"},
			},
			{
				// The order sets the primary wallet. A secret needs a new version.
				Config: config(`web3_wallets            = ["0xBB", "0xAA"]
  totp_secret_wo          = "SECRETB"
  totp_secret_wo_version  = 2
  backup_codes_wo         = ["c"]
  backup_codes_wo_version = 1`),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "web3_wallets.0", "0xBB"),
					checkSecrets(map[string]any{"totp_secret": "SECRETB", "backup_codes": []any{"a", "b"}}),
				),
			},
			{
				Config:      config(`web3_wallets = ["0xBB", "0xCC"]`),
				ExpectError: regexp.MustCompile("New web3 wallet"),
			},
			{
				// Without the versions, the provider removes the secrets.
				Config:           config(`web3_wallets = ["0xBB"]`),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "totp_enabled", "false"),
					resource.TestCheckResourceAttr(address, "backup_code_enabled", "false"),
					resource.TestCheckResourceAttr(address, "web3_wallets.#", "1"),
					checkSecrets(map[string]any{}),
				),
			},
			{
				// The user keeps the wallet when the attribute leaves the config.
				Config:           config(""),
				ConfigPlanChecks: emptyPlan,
				Check:            resource.TestCheckResourceAttr(address, "web3_wallets.0", "0xBB"),
			},
		},
	})
}
