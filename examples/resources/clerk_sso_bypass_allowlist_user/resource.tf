resource "clerk_sso_bypass_allowlist_user" "admin" {
  user_id = clerk_user.admin.id
}
