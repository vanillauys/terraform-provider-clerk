resource "clerk_directory" "okta" {
  name                     = "Okta"
  enterprise_connection_id = clerk_enterprise_connection.okta.id
  provider_key             = "okta"
}

# Configure these two values at the identity provider.
output "scim_url" {
  value = clerk_directory.okta.endpoint_url
}

output "scim_token" {
  value     = clerk_directory.okta.api_key
  sensitive = true
}
