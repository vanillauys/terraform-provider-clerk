# This is the whole list: Clerk sends SMS to each country that is not in it.
resource "clerk_instance_communication" "this" {
  blocked_country_codes = ["KP", "RU"]
}
