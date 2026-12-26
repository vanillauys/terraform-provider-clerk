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

# A user from another system. The user keeps the password digest, the
# authenticator app, and the date of the sign-up.
resource "clerk_user" "imported" {
  email_addresses   = ["grace@example.com"]
  created_at        = "2012-10-20T07:15:20.902Z"
  legal_accepted_at = "2012-10-20T07:15:20.902Z"

  password_digest_wo  = var.imported_password_digest
  password_hasher     = "bcrypt"
  password_wo_version = 1

  totp_secret_wo         = var.imported_totp_secret
  totp_secret_wo_version = 1
}
