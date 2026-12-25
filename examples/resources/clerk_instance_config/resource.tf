# The provider manages only the keys in config. "clerk config schema" and
# "clerk config pull" of the Clerk CLI show the keys and their values.
resource "clerk_instance_config" "production" {
  application_id = clerk_application.shop.id
  instance       = "production"

  config = jsonencode({
    auth_username = {
      used_for_sign_in = true
      used_for_sign_up = true
    }
    session = {
      lifetime = 604800
    }
  })
}
