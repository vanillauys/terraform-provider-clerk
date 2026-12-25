# SAML with the metadata URL of the identity provider.
resource "clerk_enterprise_connection" "okta" {
  name            = "Okta"
  provider_key    = "saml_okta"
  domains         = ["example.com"]
  organization_id = clerk_organization.acme.id
  active          = true

  saml = {
    idp_metadata_url = "https://example.okta.com/app/abc123/sso/saml/metadata"
  }
}

# Configure these two values at the identity provider.
output "acs_url" {
  value = clerk_enterprise_connection.okta.saml.acs_url
}

output "sp_entity_id" {
  value = clerk_enterprise_connection.okta.saml.sp_entity_id
}

# OIDC with a discovery document.
resource "clerk_enterprise_connection" "partner" {
  name         = "Partner"
  provider_key = "oidc_custom"
  domains      = ["partner.example.com"]

  oidc = {
    client_id     = "clerk"
    client_secret = var.partner_client_secret
    discovery_url = "https://idp.partner.example.com/.well-known/openid-configuration"
  }
}
