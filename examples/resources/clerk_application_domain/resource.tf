resource "clerk_application_domain" "preview" {
  application_id = clerk_application.shop.id
  name           = "shop.vercel.app"
  proxy_path     = "/__clerk"
}
