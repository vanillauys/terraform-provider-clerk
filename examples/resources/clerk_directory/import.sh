# Clerk returns the SCIM token only on create, so api_key is null after an import.
terraform import clerk_directory.okta <directory_id>
