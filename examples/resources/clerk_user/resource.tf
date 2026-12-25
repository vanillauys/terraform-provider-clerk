# The first admin of the instance. The password stays out of the plan and the
# state. Change password_wo_version to send a new password.
resource "clerk_user" "admin" {
  email_addresses = ["admin@example.com"]
  first_name      = "Ada"
  last_name       = "Lovelace"

  password_wo         = var.admin_password
  password_wo_version = 1

  public_metadata = jsonencode({
    role = "admin"
  })

  lifecycle {
    prevent_destroy = true
  }
}
