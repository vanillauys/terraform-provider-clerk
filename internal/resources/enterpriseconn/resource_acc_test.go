package enterpriseconn_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/vanillauys/terraform-provider-clerk/internal/acctest"
	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
)

var emptyPlan = resource.ConfigPlanChecks{
	PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
}

const address = "clerk_enterprise_connection.test"

func TestAccEnterpriseConnection_saml(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC not set")
	}
	acctest.PreCheck(t)
	acctest.EnableOrganizations(t)
	name := acctest.RandomName("tf-acc-ent")
	domain := strings.ToLower(strings.ReplaceAll(name, "-", "")) + ".com"
	cert := acctest.SelfSignedCert(t)
	metadata := fmt.Sprintf(`<EntityDescriptor xmlns="urn:oasis:names:tc:SAML:2.0:metadata" entityID="https://xml.example.com/entity">`+
		`<IDPSSODescriptor protocolSupportEnumeration="urn:oasis:names:tc:SAML:2.0:protocol"><KeyDescriptor use="signing">`+
		`<KeyInfo xmlns="http://www.w3.org/2000/09/xmldsig#"><X509Data><X509Certificate>%s</X509Certificate></X509Data></KeyInfo>`+
		`</KeyDescriptor><SingleSignOnService Binding="urn:oasis:names:tc:SAML:2.0:bindings:HTTP-Redirect" Location="https://xml.example.com/sso"/>`+
		`</IDPSSODescriptor></EntityDescriptor>`, certBase64(cert))
	config := func(body string) string {
		return fmt.Sprintf(`
resource "clerk_organization" "test" {
  name = %[1]q
}

resource "clerk_enterprise_connection" "test" {
  name         = %[1]q
  provider_key = "saml_custom"
  domains      = [%[2]q]
  %[3]s
}
`, name, domain, body)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				// saml = {} returns the values that the identity provider needs.
				Config:           config("saml = {}"),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(address, "saml.acs_url"),
					resource.TestCheckResourceAttrSet(address, "saml.sp_entity_id"),
					resource.TestCheckResourceAttrSet(address, "saml.sp_metadata_url"),
					resource.TestCheckResourceAttr(address, "saml.attribute_mapping.user_id", "id"),
					resource.TestCheckResourceAttr(address, "active", "false"),
				),
			},
			{
				Config: config(fmt.Sprintf(`organization_id = clerk_organization.test.id
  active                             = true
  sync_user_attributes               = false
  disable_additional_identifications = false
  allow_organization_account_linking = true
  custom_attributes = [
    { name = "Department", key = "department", sso_path = "dept" },
    { name = "Groups", key = "groups", directory_path = "groups", multi_valued = true },
  ]
  saml = {
    idp_entity_id       = "https://idp.example.com/entity"
    idp_sso_url         = "https://idp.example.com/sso"
    idp_certificates    = [%q]
    allow_subdomains    = true
    allow_idp_initiated = true
    force_authn         = true
    login_hint          = { mode = "custom_attribute", source = "login" }
    attribute_mapping = {
      user_id       = "uid"
      email_address = "email"
      first_name    = "given"
      last_name     = "family"
    }
  }`, cert)),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(address, "organization_id", "clerk_organization.test", "id"),
					resource.TestCheckResourceAttr(address, "active", "true"),
					resource.TestCheckResourceAttr(address, "custom_attributes.#", "2"),
					resource.TestCheckResourceAttr(address, "saml.attribute_mapping.last_name", "family"),
				),
			},
			{
				ResourceName:      address,
				ImportState:       true,
				ImportStateVerify: true,
				// Clerk returns the certificate without the PEM lines.
				ImportStateVerifyIgnore: []string{"saml.idp_certificates.0"},
			},
			{
				// Drop each optional attribute: each one reverts on the server.
				Config:           config("saml = {}"),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr(address, "organization_id"),
					resource.TestCheckNoResourceAttr(address, "custom_attributes.#"),
					resource.TestCheckNoResourceAttr(address, "saml.login_hint.mode"),
					checkReverted,
				),
			},
			{
				Config:           config(fmt.Sprintf("saml = {\n    idp_metadata = %q\n  }", metadata)),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "saml.idp_entity_id", "https://xml.example.com/entity"),
					resource.TestCheckResourceAttr(address, "saml.idp_sso_url", "https://xml.example.com/sso"),
				),
			},
		},
	})
}

// TestAccEnterpriseConnection_keepsRestrictions creates a connection while
// the restrictions change. Clerk loses one of the two writes when they run at
// the same time.
func TestAccEnterpriseConnection_keepsRestrictions(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC not set")
	}
	acctest.PreCheck(t)
	prior := acctest.RestoreRestrictions(t)
	name := acctest.RandomName("tf-acc-ent")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "clerk_instance_restrictions" "test" {
  block_disposable_email_domains = %t
}

resource "clerk_enterprise_connection" "test" {
  name         = %q
  provider_key = "saml_okta"
  domains      = ["%s.com"]
}
`, !prior.BlockDisposableEmailDomains, name, strings.ToLower(name)),
			ConfigPlanChecks: emptyPlan,
		}},
	})
}

func certBase64(pem string) string {
	lines := strings.Split(strings.TrimSpace(pem), "\n")
	return strings.Join(lines[1:len(lines)-1], "")
}

func TestAccEnterpriseConnection_oidc(t *testing.T) {
	name := acctest.RandomName("tf-acc-ent")
	domain := strings.ToLower(strings.ReplaceAll(name, "-", ""))
	config := func(name, domains, oidc string) string {
		return fmt.Sprintf(`
resource "clerk_enterprise_connection" "test" {
  name         = %q
  provider_key = "oidc_custom"
  domains      = %s
  oidc = {
    client_id = "client"
    %s
  }
}
`, name, domains, oidc)
	}
	one := fmt.Sprintf(`["%s.com"]`, domain)
	discovery := `client_secret = "acceptance-secret"
    discovery_url = "https://accounts.google.com/.well-known/openid-configuration"`
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config:           config(name, one, discovery),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(address, "oidc.auth_url"),
					resource.TestCheckResourceAttrSet(address, "oidc.user_info_url"),
					resource.TestCheckResourceAttrSet(address, "oidc.redirect_uri"),
				),
			},
			{
				ResourceName:            address,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"oidc.client_secret"},
			},
			{
				// An update must keep user_info_url: Clerk clears it when the
				// request does not have the discovery URL.
				Config:           config(name+"-b", fmt.Sprintf(`["%[1]s.com", "%[1]sb.com"]`, domain), discovery+"\n    requires_pkce = true"),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "domains.#", "2"),
					resource.TestCheckResourceAttr(address, "oidc.requires_pkce", "true"),
					resource.TestCheckResourceAttrSet(address, "oidc.user_info_url"),
				),
			},
			{
				Config: config(name, one, `requires_pkce = true
    auth_url      = "https://idp.example.com/auth"
    token_url     = "https://idp.example.com/token"
    user_info_url = "https://idp.example.com/user"`),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr(address, "oidc.discovery_url"),
					resource.TestCheckResourceAttr(address, "oidc.token_url", "https://idp.example.com/token"),
				),
			},
		},
	})
}

// TestAccEnterpriseConnection_oidcEndpoints creates a public client without a
// discovery document.
func TestAccEnterpriseConnection_oidcEndpoints(t *testing.T) {
	name := acctest.RandomName("tf-acc-ent")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "clerk_enterprise_connection" "test" {
  name                 = %q
  provider_key         = "oidc_custom"
  domains              = ["%s.com"]
  sync_user_attributes = false
  oidc = {
    client_id     = "client"
    requires_pkce = true
    auth_url      = "https://idp.example.com/auth"
    token_url     = "https://idp.example.com/token"
    user_info_url = "https://idp.example.com/user"
  }
}
`, name, strings.ToLower(strings.ReplaceAll(name, "-", ""))),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr(address, "oidc.discovery_url"),
					resource.TestCheckResourceAttr(address, "sync_user_attributes", "false"),
				),
			},
		},
	})
}

// TestAccDirectory_basic also covers clerk_sso_bypass_allowlist_user: both
// need an enterprise connection.
func TestAccDirectory_basic(t *testing.T) {
	name := acctest.RandomName("tf-acc-dir")
	slug := strings.ToLower(strings.ReplaceAll(name, "-", ""))
	const directory, bypass = "clerk_directory.test", "clerk_sso_bypass_allowlist_user.test"
	// The group exists only after the first step, so that step writes its id
	// to a file that the next config reads.
	groupFile := filepath.Join(t.TempDir(), "group")
	phone := acctest.RandomPhone()
	config := func(body string) string {
		return fmt.Sprintf(`
resource "clerk_enterprise_connection" "test" {
  name         = %[1]q
  provider_key = "saml_okta"
  domains      = ["%[2]s.com"]
}

resource "clerk_user" "test" {
  email_addresses         = ["admin@%[2]s.com"]
  phone_numbers           = [%[3]q]
  username                = %[2]q
  skip_restriction_checks = true
  depends_on              = [clerk_enterprise_connection.test]
}

resource "clerk_sso_bypass_allowlist_user" "test" {
  user_id = clerk_user.test.id
}

resource "clerk_organization_role" "test" {
  name                        = %[1]q
  key                         = "org:%[2]s"
  include_in_initial_role_set = false
}

resource "clerk_directory" "test" {
  name                     = %[1]q
  enterprise_connection_id = clerk_enterprise_connection.test.id
  %[4]s
}
`, name, slug, phone, body)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories(),
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config:           config(`provider_key = "okta"`),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(directory, "enabled", "true"),
					resource.TestCheckResourceAttrPair(bypass, "id", "clerk_user.test", "id"),
					func(s *terraform.State) error {
						attributes := s.RootModule().Resources[directory].Primary.Attributes
						id, err := createGroup(attributes["endpoint_url"], attributes["api_key"], name)
						if err != nil {
							return err
						}
						return os.WriteFile(groupFile, []byte(id), 0o600)
					},
				),
			},
			{
				ResourceName:            directory,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api_key"},
			},
			{ResourceName: bypass, ImportState: true, ImportStateVerify: true},
			{
				Config: config(fmt.Sprintf(`provider_key               = "custom"
  enabled                    = false
  paused                     = true
  group_role_mapping_enabled = true
  attribute_mapping = {
    userName  = "userName"
    email     = "emails[0].value"
    firstName = "name.nickName"
  }
  group_role_mappings = [{
    directory_group_id = file(%q)
    role_id            = clerk_organization_role.test.id
  }]`, groupFile)),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(directory, "attribute_mapping.%", "3"),
					resource.TestCheckResourceAttr(directory, "group_role_mappings.#", "1"),
				),
			},
			{
				// Drop each optional attribute: each one reverts on the server,
				// and the import reads the server.
				Config:           config(`provider_key = "okta"`),
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(directory, "enabled", "true"),
					resource.TestCheckResourceAttr(directory, "paused", "false"),
					resource.TestCheckResourceAttr(directory, "group_role_mapping_enabled", "false"),
					resource.TestCheckNoResourceAttr(directory, "group_role_mappings.#"),
				),
			},
			{
				ResourceName:            directory,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api_key"},
			},
		},
	})
}

// createGroup adds a group to the directory in the same way as an identity
// provider: with a SCIM request.
func createGroup(endpoint, token, name string) (string, error) {
	body := fmt.Sprintf(`{"schemas":["urn:ietf:params:scim:schemas:core:2.0:Group"],"displayName":%q,"externalId":%q,"members":[]}`, name, name)
	req, err := http.NewRequest(http.MethodPost, endpoint+"/Groups", strings.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/scim+json")
	resp, err := clerkapi.HTTPClient().Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("creating the SCIM group: HTTP %d", resp.StatusCode)
	}
	var group struct {
		ID string `json:"id"`
	}
	err = json.NewDecoder(resp.Body).Decode(&group)
	return group.ID, err
}

// checkReverted reads the connection from the API: the removed attributes
// must hold the defaults on the server, not only in the state.
func checkReverted(s *terraform.State) error {
	c, err := acctest.ClientFromEnv()
	if err != nil {
		return err
	}
	live, err := c.GetEnterpriseConnection(context.Background(), s.RootModule().Resources[address].Primary.ID)
	if err != nil {
		return err
	}
	if live.OrganizationID != nil && *live.OrganizationID != "" {
		return fmt.Errorf("connection holds organization %s, want none", *live.OrganizationID)
	}
	if live.Active || !live.SyncUserAttributes || !live.DisableAdditionalIdentifications || live.AllowOrganizationAccountLinking {
		return fmt.Errorf("connection holds a flag without its default: %+v", live)
	}
	if len(live.CustomAttributes) != 0 {
		return fmt.Errorf("connection holds custom attributes %+v, want none", live.CustomAttributes)
	}
	if live.SAML.AllowSubdomains || live.SAML.AllowIdpInitiated || live.SAML.ForceAuthn || live.SAML.LoginHint.Mode != "off" {
		return fmt.Errorf("connection holds a SAML flag without its default: %+v", live.SAML)
	}
	return nil
}

func checkDestroy(s *terraform.State) error {
	c, err := acctest.ClientFromEnv()
	if err != nil {
		return err
	}
	ctx := context.Background()
	for _, rs := range s.RootModule().Resources {
		var err error
		switch rs.Type {
		case "clerk_enterprise_connection":
			_, err = c.GetEnterpriseConnection(ctx, rs.Primary.ID)
		case "clerk_directory":
			_, err = c.GetDirectory(ctx, rs.Primary.ID)
		case "clerk_user":
			_, err = c.GetUser(ctx, rs.Primary.ID)
		default:
			continue
		}
		if err == nil {
			return fmt.Errorf("%s %s still exists", rs.Type, rs.Primary.ID)
		}
		if !clerkapi.IsNotFound(err) {
			return err
		}
	}
	return nil
}
