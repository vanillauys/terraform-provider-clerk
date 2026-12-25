data "clerk_application" "shop" {
  id = "app_2abcDEFghiJKLmnoPQRstuVWXyz"
}

output "publishable_key" {
  value = data.clerk_application.shop.instances["production"].publishable_key
}
