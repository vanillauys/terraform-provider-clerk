# Turn on the Svix webhook integration of the instance. Add the endpoints with
# clerk_webhook_endpoint. A destroy deletes each endpoint of the instance.
resource "clerk_webhook" "this" {
  lifecycle {
    prevent_destroy = true
  }
}
