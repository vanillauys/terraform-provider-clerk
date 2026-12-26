---
page_title: "Changelog"
subcategory: ""
description: |-
  Every release of the provider, newest first. Generated from CHANGELOG.md.
---

# Changelog

All notable changes to this project will be documented in this file.
The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.11.0] - 2026-12-26

### Added

- `created_at` and `updated_at` on `clerk_allowlist_identifier`,
  `clerk_api_key`, `clerk_blocklist_identifier`, `clerk_directory`,
  `clerk_enterprise_connection`, `clerk_jwt_template`, `clerk_machine`,
  `clerk_oauth_application`, `clerk_organization`,
  `clerk_organization_domain`, `clerk_organization_membership`,
  `clerk_organization_permission`, `clerk_organization_role`,
  `clerk_redirect_url`, `clerk_role_set`, `clerk_saml_connection`,
  `clerk_sso_bypass_allowlist_user`, and `clerk_user`.
- `clerk_user`: the fields to import a user from another system. These are
  `created_at`, `legal_accepted_at`, `web3_wallets`, `skip_password_checks`,
  `totp_secret_wo`, and `backup_codes_wo`. The two secrets are write-only.
  The user also shows `totp_enabled`, `backup_code_enabled`, `banned`,
  `locked`, `primary_email_address_id`, and `primary_phone_number_id`.
- `clerk_application`: `logo` and `favicon`.
- `clerk_saml_connection`: `attribute_mapping`, `idp_metadata`,
  `disable_additional_identifications`, and `user_count`.
- `clerk_api_key`: `last_used_at`.
- `clerk_organization_domain`: `affiliation_email_address`.
- `clerk_domain`: `accounts_portal_url`.
- `clerk_application_domain`: `is_provider_domain` and `is_satellite`.

### Changed

- The Platform API resources are experimental: `clerk_application`,
  `clerk_application_domain`, `clerk_instance_config`, and the
  `clerk_application` data source. Their tests use a mock server, so a minor
  release can change them, also after v1.0.0. Their behavior is the same as
  in 0.10.0.

## [0.10.0] - 2026-12-25

### Added

- `clerk_webhook_endpoint`: a URL that receives the webhook events of the
  instance, with its event types and its signing secret. Clerk has no API for
  the endpoints, so the provider gets a Svix login link from Clerk and calls
  the Svix API. Import an endpoint with its URL or its id.

### Fixed

- `clerk_webhook` takes over a webhook integration that is on, and keeps its
  endpoints. Before, the create failed with `svix_app_exists`. A destroy
  passes when the integration is off already.
- The documentation of `clerk_webhook` said that a destroy changes only the
  state. A destroy turns the integration off and deletes each webhook
  endpoint of the instance.

## [0.9.1] - 2026-12-25

### Fixed

- An apply no longer loses a change of `clerk_instance_restrictions` or
  `clerk_instance_settings`. Clerk loses one of two writes to these settings
  when they run at the same time, for example when the same apply creates a
  `clerk_enterprise_connection`. The provider now sends these writes one at a
  time, with a pause of one second between them. If you used 0.9.0 or
  earlier, run a plan: it shows a lost change of the restrictions. Clerk does
  not return `hibp`, so check that setting in the dashboard.
- The retry of a rate-limited request (429) waits one second more than
  `Retry-After`. Clerk rounds the value down and sends `0` in the last second
  of the limit. Before, a client near Clerk used up its five retries at once.

## [0.9.0] - 2026-12-25

### Added

- The provider can use the Clerk Platform API, a private beta that manages
  applications. Set `platform_api_key` or `CLERK_PLATFORM_API_KEY`. One of
  the two keys is enough. The tests for these resources run against a mock
  server, not against the real API:
  - `clerk_application`: an application and its instances. The
    `secret_key` of an instance can configure a second provider block.
  - `clerk_application_domain`: a provider domain of the production instance.
  - `clerk_instance_config`: settings that the Backend API does not have, for
    example the sign-in methods.
  - The `clerk_application` data source.
- `clerk_enterprise_connection`: SAML and OIDC enterprise connections, with
  many domains, custom attributes, and the SAML attribute mapping.
- `clerk_directory`: directory sync (SCIM) for an enterprise connection.
- `clerk_sso_bypass_allowlist_user`: a user who can sign in without the
  identity provider.
- `clerk_role_set`: the roles that an organization can use.
- `clerk_user`: a user that Terraform owns, for example a first admin. The
  password is write-only and needs Terraform 1.11 or later.
- `clerk_instance_oauth_application_settings`, `clerk_instance_communication`,
  and `clerk_instance_protect`: three more singletons of the instance.
- `clerk_oauth_application`: `redirect_uris`, `pkce_required`, and
  `device_authorization_grant_enabled`.
- `clerk_organization`: `role_set_key`, `self_serve_sso_enabled`, and
  `self_serve_directory_sync_enabled`.
- `clerk_organization_membership`: `public_metadata` and `private_metadata`.
- `clerk_organization_role`: `include_in_initial_role_set`.
- `clerk_api_key`: `created_by`.
- `clerk_instance_settings`: `allowed_subdomains`,
  `subdomain_allowlist_enabled`, and
  `preferred_sign_in_strategy_when_password_required`.
- `clerk_instance_organization_settings`: `slug_disabled` and
  `force_organization_selection`.
- `clerk_instance_restrictions`: `allowlist_blocklist_disabled_on_sign_in`.

### Changed

- clerk-sdk-go moves to v2.12.0, and Go moves to 1.26.12. The Go release
  fixes four vulnerabilities of the standard library that the provider can
  reach. `golang.org/x/net` moves to v0.65.0 for GO-2026-7051 and
  GO-2026-7052. The Backend API version stays `2026-05-12`.
- An unknown `secret_key` in the provider block no longer uses
  `CLERK_SECRET_KEY`. Before, a plan could read the wrong instance.

### Deprecated

- `clerk_saml_connection`: Clerk deprecated the endpoint. Use
  `clerk_enterprise_connection`. The adoption guide has the steps.
- `clerk_oauth_application.callback_url`: use `redirect_uris`.

### Removed

- **BREAKING:** `clerk_instance_restrictions.ignore_dots_for_gmail_addresses`.
  Clerk accepts the field and never returns it, so the provider could not
  prove that it had an effect. Remove it from the configuration.

### Fixed

- `clerk_instance_organization_settings` no longer sets
  `force_organization_selection` to `true`. Clerk does that when a request has
  `enabled` without the other field. The provider now sends the live value.

## [0.8.0] - 2026-11-05

### Added

- `clerk_jwt_template`: `signing_key_wo` and `signing_key_wo_version`, the
  write-only form of `signing_key`. Terraform keeps the key out of the plan
  and the state. It needs Terraform 1.11 or later. Change
  `signing_key_wo_version` to send a new key.
- The `clerk_organizations` data source lists the organizations of the
  instance. The optional `query` matches the id, the name, or the slug.

### Changed

- clerk-sdk-go moves to v2.8.0. It replaces go-jose v3 with go-jose v4.1.6
  for GHSA-mgcc-cww5-fp2q. go-jose v3 also had GHSA-4w3g-jfj2-cw2q and
  GHSA-vvm8-gf78-28g4, with no fixed v3 release. The provider calls none of
  the affected code. The Backend API version stays `2026-05-12`.
- Each optional attribute with a fixed Clerk default now has that default
  in the schema. If you remove the attribute from the configuration, it
  reverts to the default. Before, Clerk kept the last value. The defaults
  are the values that Clerk sets on create:
  - `clerk_jwt_template`: `lifetime` 60, `allowed_clock_skew` 5,
    `custom_signing_key` false, `signing_algorithm` `RS256`, `claims` `{}`.
  - `clerk_machine`: `default_token_ttl` 3600, `scoped_machines` empty.
  - `clerk_api_key`: `claims` `{}`, `scopes` empty.
  - `clerk_oauth_application`: `public` false, `consent_screen_enabled`
    true.
  - `clerk_organization`: `admin_delete_enabled` true, `public_metadata`
    and `private_metadata` `{}`.
  - `clerk_organization_role`: `permissions` empty.
  - `clerk_saml_connection`: `active`, `allow_subdomains`,
    `allow_idp_initiated` and `force_authn` false, `sync_user_attributes`
    true.

  **Upgrade note:** if a resource holds a value that is not the default, and
  the configuration does not set the attribute, the next plan changes the
  value to the default. This can occur after an import, or after a change in
  the dashboard. Before you apply, set the attribute in the configuration
  to keep the value.
- `clerk_oauth_application`: `scopes` defaults to `"email profile"`, which
  Clerk stores as its default `email offline_access profile`. Before, a
  removed `scopes` kept the last value on the server.
- **BREAKING:** `clerk_instance_organization_settings.domains_enrollment_modes`
  is now a set. Clerk returns the modes sorted, so a list in another order
  failed the apply with "Provider produced inconsistent result". An existing
  state loads with no change.
- `clerk_api_key`: an update sends `seconds_until_expiration` only when the
  value changes. Before, an unrelated change, for example to the
  description, restarted the lifetime.
- `clerk_organization` `slug`, `max_allowed_memberships` and `created_by`,
  and the `clerk_saml_connection` `idp_` fields, have no fixed default:
  Clerk derives them. Their descriptions say what occurs when you remove
  them.
- `clerk_organization_domain`: `enrollment_mode` defaults to
  `manual_invitation`. Clerk rejects a create without a mode, so a
  configuration without it failed before. If you remove the attribute, it
  reverts to the default.
- The indirect Go modules with known vulnerabilities move to fixed
  versions: golang.org/x/net v0.62.0, golang.org/x/text v0.43.0,
  google.golang.org/grpc v1.85.0 and github.com/go-jose/go-jose/v3 v3.0.5.

- The Go toolchain moves to 1.26.10. `govulncheck` reported GO-2026-6809 in
  the Go 1.26.9 `crypto/x509` package.
- CI runs the acceptance suite on each pull request and each push to
  `master`, SonarQube Cloud analysis with the merged coverage, OpenSSF
  Scorecard, and CodeQL. The nightly run tests Terraform 1.5.7, the latest
  Terraform, and OpenTofu 1.12.9.
- Each release archive carries a GitHub build provenance attestation. Verify
  an archive with `gh attestation verify <archive> --owner vanillauys`.

### Fixed

- If you remove an optional attribute from the configuration, Clerk now
  clears the value. Before, the apply failed with "Provider produced
  inconsistent result". This applies to:
  - `description` on `clerk_organization_permission`,
    `clerk_organization_role`, and `clerk_api_key`.
  - `proxy_url` on `clerk_domain`.
  - `organization_id` on `clerk_saml_connection`.
- `clerk_api_key`: if you remove all `scopes`, Clerk now clears them. The
  SDK dropped an empty scopes list from the update request.
- `clerk_saml_connection`: a PEM `idp_certificate` no longer fails the apply
  with "Provider produced inconsistent result". Clerk stores the bare
  base64 form, and the provider now keeps the configured form.
- `clerk_saml_connection`: if the update after the create fails, the error
  now shows the id of the connection that Clerk created.
- The provider retries a request that Clerk rate-limits (429), up to five
  times, and waits as long as `Retry-After` asks (at most 30 seconds). Before,
  a large apply failed with "too_many_requests". The client also drops the
  SDK's 5-second timeout for the whole call; the Terraform operation and a
  30-second header timeout for each attempt now bound it. A fuzz test
  found that a very large `Retry-After` overflowed the wait; the provider
  now caps the value before it computes the wait.
- `clerk_organization_domain`: the read pages through all the domains of the
  organization. Before, it read only the first page of 10, so a domain on a
  later page dropped from the state.
- `clerk_organization` and `clerk_saml_connection`: if the update after the
  create fails, the state keeps the created record. Before, the record
  leaked and the next apply made a duplicate.
- `clerk_api_key` and `clerk_machine`: if the record goes away between the
  read and the secret read, the resource leaves the state. Before, the
  refresh failed.
- `clerk_organization_membership`: the read filters by `user_id`. Before,
  the read searched only the first page of 10 members. In a larger
  organization, a membership could drop from the state.

## [0.7.0] - 2026-08-11

- Add the four guides: getting started, dev and prod instances, adoption
  of an existing instance with import, and secrets.
- Rework the index page and the README around the full resource surface.

## [0.6.0] - 2026-08-11

- Add the `clerk_oauth_application` resource. `client_secret` comes from
  the create response and stays in state; `scopes` is write-only because
  Clerk canonicalizes the value server-side (order, plus a forced
  `offline_access`).
- Add the `clerk_saml_connection` resource. The identity-provider key is
  `provider_key` (`provider` is a reserved attribute name in Terraform).

## [0.5.0] - 2026-08-11

- Add the `clerk_organization` resource with metadata support.
- Add the `clerk_organization_permission` and `clerk_organization_role`
  resources. A role's permission set updates in place as a whole list.
- Add the `clerk_organization_domain` resource (import id
  `organization_id/domain_id`). Needs `domains_enabled = true` on the
  instance organization settings.
- Add the `clerk_organization_membership` resource (import id
  `organization_id/user_id`).
- Add the `clerk_organization` data source with lookup by id or slug.

## [0.4.0] - 2026-08-11

- Add the `clerk_domain` resource for satellite domains. The Backend API
  cannot create a primary domain; a primary-domain change stays in the
  dashboard.
- Add the `clerk_webhook` singleton resource: create enables the Svix
  integration, destroy disables it. Write-only; the API has no read for it.
- Add the `clerk_jwks` data source with the key ids and algorithms of the
  instance.

## [0.3.0] - 2026-08-11

- Add the `clerk_api_key` resource. The secret stays in state (sensitive)
  and Read keeps it fresh through the secret endpoint; a revoked or
  expired key leaves state so the next apply replaces it.
- Add the `clerk_machine` resource with `scoped_machines` reconcile
  through the machine-scopes API.
- BREAKING: `clerk_instance_settings.allowed_origins` is now a set. As a
  list it produced phantom refresh diffs because Clerk returns the origins
  in arbitrary order.
- Make `make testacc` bypass the Go test cache (`-count=1`): a cached pass
  reported green without any API call.

## [0.2.0] - 2026-08-11

- Add the `clerk_instance_settings` singleton resource. It manages the
  general instance settings and `allowed_origins` (readable, with drift
  detection); the other fields are write-only.
- Add the `clerk_instance_restrictions` singleton resource with full drift
  detection through the empty-PATCH read.
- Add the `clerk_instance_organization_settings` singleton resource with
  full drift detection through the empty-PATCH read.
- Add the nightly acceptance workflow. It runs when the
  `CLERK_SECRET_KEY_ACC` secret exists and skips cleanly when it does not.
- Make `make testacc` serial (`-p 1`): the instance singletons share one
  instance and parallel test packages race.

## [0.1.0] - 2026-08-11

- Add the `clerk` provider with `secret_key` and `api_url` configuration and
  support for aliased providers (one instance per provider block).
- Add the `clerk_jwt_template` resource.
- Add the `clerk_redirect_url` resource.
- Add the `clerk_allowlist_identifier` resource.
- Add the `clerk_blocklist_identifier` resource.
- Add the `clerk_domains` data source with the CNAME targets for DNS.
