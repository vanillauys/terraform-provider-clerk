# This provider block manages the applications of the workspace. The key falls
# back to the CLERK_PLATFORM_API_KEY environment variable.
provider "clerk" {
  alias            = "platform"
  platform_api_key = var.clerk_platform_api_key
}

resource "clerk_application" "shop" {
  provider = clerk.platform

  name              = "Shop"
  environment_types = ["development", "production"]
  domain            = "shop.example.com"
  logo              = filebase64("${path.module}/logo.png")
  favicon           = filebase64("${path.module}/favicon.png")

  # A destroy deletes the application and all its users.
  lifecycle {
    prevent_destroy = true
  }
}

# This provider block configures the new development instance.
provider "clerk" {
  alias      = "shop_dev"
  secret_key = clerk_application.shop.instances["development"].secret_key
}

resource "clerk_instance_restrictions" "shop_dev" {
  provider = clerk.shop_dev

  block_disposable_email_domains = true
}
