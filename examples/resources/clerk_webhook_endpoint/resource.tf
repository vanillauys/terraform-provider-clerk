resource "clerk_webhook_endpoint" "api" {
  url         = "https://api.example.com/webhooks/clerk"
  description = "User sync"
  event_types = ["user.created", "user.updated", "user.deleted"]

  # Omit this line and the clerk_webhook resource when webhooks are on already.
  depends_on = [clerk_webhook.this]
}

resource "clerk_webhook" "this" {}

# Give the signing secret to the application that receives the events.
output "clerk_webhook_signing_secret" {
  value     = clerk_webhook_endpoint.api.signing_secret
  sensitive = true
}
