resource "clerk_role_set" "enterprise" {
  name             = "Enterprise"
  key              = "role_set:enterprise"
  description      = "Roles for the enterprise customers."
  default_role_key = "org:member"
  creator_role_key = "org:admin"

  roles = [
    "org:admin",
    "org:member",
    clerk_organization_role.billing_admin.key,
  ]
}

resource "clerk_organization" "acme" {
  name         = "Acme"
  role_set_key = clerk_role_set.enterprise.key
}
