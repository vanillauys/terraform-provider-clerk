package application_test

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/vanillauys/terraform-provider-clerk/internal/acctest"
)

var emptyPlan = resource.ConfigPlanChecks{
	PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
}

// platform is a mock of the Platform API, from its OpenAPI document. Clerk
// gives access to that API on request only, so the suite cannot use the real
// one by default.
type platform struct {
	mu     sync.Mutex
	app    map[string]any
	domain map[string]any
	config map[string]any
	images map[string]string
}

func (p *platform) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	body := map[string]any{}
	isImage := strings.HasSuffix(r.URL.Path, "/logo") || strings.HasSuffix(r.URL.Path, "/favicon")
	if !isImage && (r.Method == http.MethodPost || r.Method == http.MethodPatch) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	reply := func(v map[string]any) {
		w.Header().Set("Content-Type", "application/json")
		if v == nil {
			w.WriteHeader(http.StatusNotFound)
			_, _ = fmt.Fprint(w, `{"errors":[{"code":"resource_not_found","message":"not found"}]}`)
			return
		}
		_ = json.NewEncoder(w).Encode(v)
	}
	if r.Header.Get("Authorization") != "Bearer ak_mock" {
		http.Error(w, `{"errors":[{"code":"authentication_invalid"}]}`, http.StatusUnauthorized)
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "POST /platform/applications":
		instances := []any{}
		for _, kind := range body["environment_types"].([]any) {
			instances = append(instances, map[string]any{
				"instance_id": fmt.Sprintf("ins_%s", kind), "environment_type": kind, "publishable_key": fmt.Sprintf("pk_%s", kind),
			})
		}
		p.app = map[string]any{"application_id": "app_mock", "name": body["name"], "instances": instances}
		reply(p.app)
	case "GET /platform/applications/app_mock":
		if p.app == nil || r.URL.Query().Get("include_secret_keys") != "true" {
			reply(p.app)
			return
		}
		instances := []any{}
		for _, i := range p.app["instances"].([]any) {
			i := i.(map[string]any)
			instances = append(instances, map[string]any{
				"instance_id": i["instance_id"], "environment_type": i["environment_type"],
				"publishable_key": i["publishable_key"], "secret_key": fmt.Sprintf("sk_%s", i["environment_type"]),
			})
		}
		reply(map[string]any{"application_id": "app_mock", "name": p.app["name"], "instances": instances})
	case "PATCH /platform/applications/app_mock":
		p.app["name"] = body["name"]
		reply(p.app)
	case "POST /platform/applications/app_mock/logo", "POST /platform/applications/app_mock/favicon":
		file, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		image, err := io.ReadAll(file)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		p.images[path.Base(r.URL.Path)] = string(image)
		reply(p.app)
	case "DELETE /platform/applications/app_mock/logo", "DELETE /platform/applications/app_mock/favicon":
		delete(p.images, path.Base(r.URL.Path))
		reply(p.app)
	case "DELETE /platform/applications/app_mock":
		p.app = nil
		reply(map[string]any{"object": "application", "id": "app_mock", "deleted": true})
	case "POST /platform/applications/app_mock/domains":
		p.domain = map[string]any{
			"id": "dmn_mock", "name": body["name"], "is_satellite": false, "is_provider_domain": true,
			"frontend_api_url": fmt.Sprintf("https://%s/__clerk", body["name"]), "accounts_portal_url": nil,
			"proxy_url":     fmt.Sprintf("https://%s/__clerk", body["name"]),
			"cname_targets": []any{map[string]any{"host": fmt.Sprintf("clkmail.%s", body["name"]), "value": "mail.example.net", "required": true}},
		}
		reply(p.domain)
	case "GET /platform/applications/app_mock/domains/dmn_mock":
		reply(p.domain)
	case "DELETE /platform/applications/app_mock/domains/dmn_mock":
		p.domain = nil
		reply(map[string]any{"object": "domain", "id": "dmn_mock", "deleted": true})
	case "GET /platform/applications/app_mock/instances/production/config":
		out := map[string]any{"config_version": "v1"}
		for _, key := range r.URL.Query()["keys"] {
			if v, ok := p.config[key]; ok {
				out[key] = v
			}
		}
		reply(out)
	case "PATCH /platform/applications/app_mock/instances/production/config":
		merge(p.config, body)
		reply(map[string]any{"config_version": "v2", "dry_run": false, "before": map[string]any{}, "after": map[string]any{}})
	default:
		http.Error(w, `{"errors":[{"code":"unexpected_request"}]}`, http.StatusBadRequest)
	}
}

func merge(into, patch map[string]any) {
	for key, value := range patch {
		child, childOK := value.(map[string]any)
		live, liveOK := into[key].(map[string]any)
		switch {
		case value == nil:
			delete(into, key)
		case childOK && liveOK:
			merge(live, child)
		default:
			into[key] = value
		}
	}
}

func TestAccPlatform_mock(t *testing.T) {
	mock := &platform{images: map[string]string{}, config: map[string]any{
		"auth_email": map[string]any{"used_for_sign_in": false, "verify_at_sign_up": true},
		"other":      "keep",
	}}
	server := httptest.NewServer(mock)
	defer server.Close()
	// The key and the URL come from the provider block, so a real key in the
	// environment must not change the test.
	t.Setenv("CLERK_PLATFORM_API_KEY", "")

	config := func(name, app, settings string) string {
		return fmt.Sprintf(`
provider "clerk" {
  platform_api_key = "ak_mock"
  api_url          = %[1]q
}

resource "clerk_application" "test" {
  name              = %[2]q
  environment_types = ["development", "production"]
  domain            = "example.com"
  %[3]s
}

data "clerk_application" "test" {
  id = clerk_application.test.id
}

resource "clerk_application_domain" "test" {
  application_id = clerk_application.test.id
  name           = "example.vercel.app"
}

resource "clerk_instance_config" "test" {
  application_id = clerk_application.test.id
  instance       = "production"
  config         = jsonencode(%[4]s)
}
`, server.URL, name, app, settings)
	}
	checkConfig := func(want string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			mock.mu.Lock()
			defer mock.mu.Unlock()
			got, err := json.Marshal(mock.config)
			if err == nil && string(got) != want {
				err = fmt.Errorf("instance holds config %s, want %s", got, want)
			}
			return err
		}
	}
	checkImages := func(want map[string]string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			mock.mu.Lock()
			defer mock.mu.Unlock()
			if !maps.Equal(mock.images, want) {
				return fmt.Errorf("application holds the images %q, want %q", mock.images, want)
			}
			return nil
		}
	}
	const images = `logo    = base64encode("logo a")
  favicon = base64encode("favicon a")`
	const app, domain, settings = "clerk_application.test", "clerk_application_domain.test", "clerk_instance_config.test"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		CheckDestroy: func(*terraform.State) error {
			if mock.app != nil || mock.domain != nil {
				return fmt.Errorf("the application or the domain still exists")
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config:      config("a", `logo = "logo.png"`, `{}`),
				ExpectError: regexp.MustCompile("Invalid image"),
			},
			{
				Config:           config("a", images, `{ auth_email = { used_for_sign_in = true }, session = { lifetime = 60 } }`),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					checkImages(map[string]string{"logo": "logo a", "favicon": "favicon a"}),
					resource.TestCheckResourceAttr(domain, "is_provider_domain", "true"),
					resource.TestCheckResourceAttr(domain, "is_satellite", "false"),
					resource.TestCheckResourceAttr(app, "instances.%", "2"),
					resource.TestCheckResourceAttr(app, "instances.production.secret_key", "sk_production"),
					resource.TestCheckResourceAttr("data.clerk_application.test", "instances.development.secret_key", "sk_development"),
					resource.TestCheckResourceAttr(domain, "proxy_path", "/__clerk"),
					resource.TestCheckResourceAttr(domain, "cname_targets.0.host", "clkmail.example.vercel.app"),
					checkConfig(`{"auth_email":{"used_for_sign_in":true,"verify_at_sign_up":true},"other":"keep","session":{"lifetime":60}}`),
				),
			},
			{
				ResourceName:            app,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"environment_types", "domain", "logo", "favicon"},
			},
			{
				ResourceName:      domain,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateId:     "app_mock/dmn_mock",
			},
			{
				// The rename keeps the instances. A key that leaves the config
				// is cleared, and a key that was never in it stays.
				Config: config("b", `logo = base64encode("logo b")`, `{ auth_email = { used_for_sign_in = true } }`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction(app, plancheck.ResourceActionUpdate)},
					PostApplyPostRefresh: emptyPlan.PostApplyPostRefresh,
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(app, "name", "b"),
					checkImages(map[string]string{"logo": "logo b"}),
					resource.TestCheckResourceAttr(app, "instances.production.secret_key", "sk_production"),
					checkConfig(`{"auth_email":{"used_for_sign_in":true,"verify_at_sign_up":true},"other":"keep"}`),
				),
			},
			{
				// A change in the dashboard shows as drift.
				PreConfig: func() {
					mock.mu.Lock()
					defer mock.mu.Unlock()
					mock.config["auth_email"].(map[string]any)["used_for_sign_in"] = false
				},
				Config: config("b", "", `{ auth_email = { used_for_sign_in = true } }`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction(settings, plancheck.ResourceActionUpdate)},
					PostApplyPostRefresh: emptyPlan.PostApplyPostRefresh,
				},
			},
			{
				Config: strings.Replace(config("b", "", `{ auth_email = { used_for_sign_in = true } }`),
					`["development", "production"]`, `["development"]`, 1),
				ExpectError: regexp.MustCompile("Create-only attribute"),
			},
			{
				// environment_types can follow a change in the dashboard.
				PreConfig: func() {
					mock.mu.Lock()
					defer mock.mu.Unlock()
					mock.app["instances"] = mock.app["instances"].([]any)[1:]
				},
				Config: strings.Replace(config("b", "", `{ auth_email = { used_for_sign_in = true } }`),
					`["development", "production"]`, `["production"]`, 1),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(app, "instances.%", "1"),
					checkImages(map[string]string{}),
				),
			},
		},
	})
}

// TestAccPlatform_real creates a real application. It runs only with a
// Platform API key.
func TestAccPlatform_real(t *testing.T) {
	if os.Getenv("CLERK_PLATFORM_API_KEY") == "" {
		t.Skip("CLERK_PLATFORM_API_KEY not set")
	}
	name := acctest.RandomName("tf-acc-app")
	config := func(name, language string) string {
		return fmt.Sprintf(`
resource "clerk_application" "test" {
  name = %q
}

resource "clerk_instance_config" "test" {
  application_id = clerk_application.test.id
  instance       = "development"
  config         = jsonencode(%s)
}
`, name, language)
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:           config(name, "{}"),
				ConfigPlanChecks: emptyPlan,
				Check: resource.TestMatchResourceAttr("clerk_application.test", "instances.development.secret_key",
					regexp.MustCompile("^sk_test_")),
			},
			{
				Config:           config(name+"-b", "{}"),
				ConfigPlanChecks: emptyPlan,
			},
		},
	})
}
