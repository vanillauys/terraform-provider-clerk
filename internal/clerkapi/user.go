package clerkapi

import (
	"context"
	"net/http"
	"net/url"

	"github.com/clerk/clerk-sdk-go/v2"
)

// User adds the fields that the SDK type does not have.
type User struct {
	clerk.User
	BypassClientTrust bool `json:"bypass_client_trust"`
	AppReviewAccount  bool `json:"app_review_account"`
}

// ContactKind is a type of contact identifier that a user can have more than
// one of. Clerk uses the same three endpoints for each kind.
type ContactKind struct {
	path  string
	field string
}

// The contact kinds that the provider manages.
var (
	EmailAddress = ContactKind{path: "/email_addresses", field: "email_address"}
	PhoneNumber  = ContactKind{path: "/phone_numbers", field: "phone_number"}
)

func userPath(id string) string { return "/users/" + url.PathEscape(id) }

// CreateUser calls POST /users.
func (c *Client) CreateUser(ctx context.Context, body Body) (*User, error) {
	return call[User](ctx, c.backend, http.MethodPost, "/users", body)
}

// GetUser calls GET /users/{id}.
func (c *Client) GetUser(ctx context.Context, id string) (*User, error) {
	return call[User](ctx, c.backend, http.MethodGet, userPath(id), nil)
}

// UpdateUser calls PATCH /users/{id}.
func (c *Client) UpdateUser(ctx context.Context, id string, body Body) (*User, error) {
	return call[User](ctx, c.backend, http.MethodPatch, userPath(id), body)
}

// ReplaceUserMetadata calls PUT /users/{id}/metadata. Clerk replaces each
// metadata field in the body and keeps an absent field.
func (c *Client) ReplaceUserMetadata(ctx context.Context, id string, body Body) (*User, error) {
	return call[User](ctx, c.backend, http.MethodPut, userPath(id)+"/metadata", body)
}

// RemoveUserPassword calls POST /users/{id}/remove_password.
func (c *Client) RemoveUserPassword(ctx context.Context, id string) error {
	_, err := call[User](ctx, c.backend, http.MethodPost, userPath(id)+"/remove_password", Body{})
	return err
}

// DeleteUserTOTP calls DELETE /users/{id}/totp.
func (c *Client) DeleteUserTOTP(ctx context.Context, id string) error {
	_, err := call[clerk.APIResource](ctx, c.backend, http.MethodDelete, userPath(id)+"/totp", nil)
	return err
}

// DeleteUserBackupCodes calls DELETE /users/{id}/backup_code.
func (c *Client) DeleteUserBackupCodes(ctx context.Context, id string) error {
	_, err := call[clerk.APIResource](ctx, c.backend, http.MethodDelete, userPath(id)+"/backup_code", nil)
	return err
}

// DeleteUserWeb3Wallet calls DELETE /users/{id}/web3_wallets/{wallet}.
func (c *Client) DeleteUserWeb3Wallet(ctx context.Context, id, wallet string) error {
	_, err := call[clerk.DeletedResource](ctx, c.backend, http.MethodDelete, userPath(id)+"/web3_wallets/"+url.PathEscape(wallet), nil)
	return err
}

// DeleteUser calls DELETE /users/{id}.
func (c *Client) DeleteUser(ctx context.Context, id string) error {
	_, err := call[clerk.DeletedResource](ctx, c.backend, http.MethodDelete, userPath(id), nil)
	return err
}

// AddContact adds a verified contact to a user.
func (c *Client) AddContact(ctx context.Context, kind ContactKind, userID, value string, primary bool) error {
	_, err := call[clerk.APIResource](ctx, c.backend, http.MethodPost, kind.path, Body{
		"user_id":  userID,
		kind.field: value,
		"verified": true,
		"primary":  primary,
	})
	return err
}

// SetPrimaryContact makes a contact the primary one of its kind.
func (c *Client) SetPrimaryContact(ctx context.Context, kind ContactKind, id string) error {
	_, err := call[clerk.APIResource](ctx, c.backend, http.MethodPatch, kind.path+"/"+url.PathEscape(id), Body{"primary": true})
	return err
}

// DeleteContact removes a contact from its user.
func (c *Client) DeleteContact(ctx context.Context, kind ContactKind, id string) error {
	_, err := call[clerk.DeletedResource](ctx, c.backend, http.MethodDelete, kind.path+"/"+url.PathEscape(id), nil)
	return err
}
