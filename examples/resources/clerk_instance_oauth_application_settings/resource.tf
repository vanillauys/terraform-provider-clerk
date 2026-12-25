resource "clerk_instance_oauth_application_settings" "this" {
  pkce_required                      = true
  oauth_jwt_access_tokens            = true
  revoke_oauth_grants_on_session_end = true

  # Let MCP clients register themselves, with these scopes only.
  dynamic_oauth_client_registration = true
  dynamic_client_allowed_scopes     = ["email", "profile"]
}
