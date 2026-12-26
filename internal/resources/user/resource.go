// Package user provides the clerk_user resource: a user that Terraform owns,
// for example a first admin or a test user.
package user

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
	"github.com/vanillauys/terraform-provider-clerk/internal/tfutil"
)

var (
	_ resource.Resource                = (*userResource)(nil)
	_ resource.ResourceWithConfigure   = (*userResource)(nil)
	_ resource.ResourceWithImportState = (*userResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*userResource)(nil)
)

type userResource struct {
	client *clerkapi.Client
}

type resourceModel struct {
	ID                        types.String         `tfsdk:"id"`
	EmailAddresses            types.List           `tfsdk:"email_addresses"`
	PhoneNumbers              types.List           `tfsdk:"phone_numbers"`
	Username                  types.String         `tfsdk:"username"`
	FirstName                 types.String         `tfsdk:"first_name"`
	LastName                  types.String         `tfsdk:"last_name"`
	ExternalID                types.String         `tfsdk:"external_id"`
	Locale                    types.String         `tfsdk:"locale"`
	Timezone                  types.String         `tfsdk:"timezone"`
	PasswordWO                types.String         `tfsdk:"password_wo"`
	PasswordDigestWO          types.String         `tfsdk:"password_digest_wo"`
	PasswordHasher            types.String         `tfsdk:"password_hasher"`
	PasswordWOVersion         types.Int64          `tfsdk:"password_wo_version"`
	PasswordEnabled           types.Bool           `tfsdk:"password_enabled"`
	PublicMetadata            jsontypes.Normalized `tfsdk:"public_metadata"`
	PrivateMetadata           jsontypes.Normalized `tfsdk:"private_metadata"`
	UnsafeMetadata            jsontypes.Normalized `tfsdk:"unsafe_metadata"`
	DeleteSelfEnabled         types.Bool           `tfsdk:"delete_self_enabled"`
	CreateOrganizationEnabled types.Bool           `tfsdk:"create_organization_enabled"`
	CreateOrganizationsLimit  types.Int64          `tfsdk:"create_organizations_limit"`
	BypassClientTrust         types.Bool           `tfsdk:"bypass_client_trust"`
	AppReviewAccount          types.Bool           `tfsdk:"app_review_account"`
	SkipLegalChecks           types.Bool           `tfsdk:"skip_legal_checks"`
	SkipRestrictionChecks     types.Bool           `tfsdk:"skip_restriction_checks"`
	SkipPasswordChecks        types.Bool           `tfsdk:"skip_password_checks"`
	Web3Wallets               types.List           `tfsdk:"web3_wallets"`
	TOTPSecretWO              types.String         `tfsdk:"totp_secret_wo"`
	TOTPSecretWOVersion       types.Int64          `tfsdk:"totp_secret_wo_version"`
	TOTPEnabled               types.Bool           `tfsdk:"totp_enabled"`
	BackupCodesWO             types.List           `tfsdk:"backup_codes_wo"`
	BackupCodesWOVersion      types.Int64          `tfsdk:"backup_codes_wo_version"`
	BackupCodeEnabled         types.Bool           `tfsdk:"backup_code_enabled"`
	LegalAcceptedAt           types.String         `tfsdk:"legal_accepted_at"`
	Banned                    types.Bool           `tfsdk:"banned"`
	Locked                    types.Bool           `tfsdk:"locked"`
	PrimaryEmailAddressID     types.String         `tfsdk:"primary_email_address_id"`
	PrimaryPhoneNumberID      types.String         `tfsdk:"primary_phone_number_id"`
	tfutil.Timestamps
}

// NewResource returns the clerk_user resource.
func NewResource() resource.Resource { return &userResource{} }

func (r *userResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_user"
}

func boolAttr(value bool, description string) schema.Attribute {
	return schema.BoolAttribute{
		Optional:    true,
		Computed:    true,
		Default:     booldefault.StaticBool(value),
		Description: fmt.Sprintf("%s Defaults to `%t`.", description, value),
	}
}

func metadataAttr(description string) schema.Attribute {
	return schema.StringAttribute{
		Optional:    true,
		Computed:    true,
		CustomType:  jsontypes.NormalizedType{},
		Default:     stringdefault.StaticString("{}"),
		Description: description + " Defaults to `{}`.",
	}
}

func contactsAttr(description string) schema.Attribute {
	return schema.ListAttribute{
		Optional:    true,
		Computed:    true,
		ElementType: types.StringType,
		Description: description + " The first one is the primary one. Clerk creates each one as verified. If you " +
			"remove the attribute, the user keeps the current values.",
		PlanModifiers: []planmodifier.List{
			listplanmodifier.UseStateForUnknown(),
		},
	}
}

func keptAttr(description string) schema.Attribute {
	return schema.StringAttribute{
		Optional:    true,
		Computed:    true,
		Description: description + " If you remove it, the user keeps the current value.",
		PlanModifiers: []planmodifier.String{
			stringplanmodifier.UseStateForUnknown(),
		},
	}
}

func timeAttr(description string) schema.Attribute {
	return schema.StringAttribute{
		Optional: true,
		Computed: true,
		Description: description + " In RFC 3339 format, for example `2012-10-20T07:15:20.902Z`. Set it when you " +
			"import a user from another system. If you remove it, the user keeps the current value.",
		PlanModifiers: []planmodifier.String{
			stringplanmodifier.UseNonNullStateForUnknown(),
		},
	}
}

func computedAttr(description string) schema.Attribute {
	return schema.StringAttribute{Computed: true, Description: description}
}

func computedBoolAttr(description string) schema.Attribute {
	return schema.BoolAttribute{Computed: true, Description: description}
}

func versionAttr(secret, noun string) schema.Attribute {
	return schema.Int64Attribute{
		Optional: true,
		Description: fmt.Sprintf("Version of `%s`. Change it to send the value again. If you remove it, the provider "+
			"removes the %s of the user.", secret, noun),
	}
}

func optionalAttr(description string) schema.Attribute {
	return schema.StringAttribute{Optional: true, Description: description}
}

func (r *userResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A user of the instance. Use it for the users that Terraform owns, for example a first admin or a " +
			"test user, and not for the users who sign up. Destroy deletes the user and all their data. The user can " +
			"change their own profile, and the next apply puts back the values of the configuration.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "User id (`user_...`).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"email_addresses": contactsAttr("Email addresses of the user."),
			"phone_numbers":   contactsAttr("Phone numbers of the user, in E.164 format, for example `+27821234567`."),
			"username":        optionalAttr("Username."),
			"first_name":      optionalAttr("First name."),
			"last_name":       optionalAttr("Last name."),
			"external_id":     optionalAttr("Id of the user in another system. It must be unique in the instance."),
			"locale":          keptAttr("Locale as a BCP-47 tag, for example `en-US`."),
			"timezone":        keptAttr("IANA time zone, for example `Africa/Johannesburg`."),
			"password_wo": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				WriteOnly: true,
				Description: "Password. Terraform does not write it to the plan or the state, so it needs Terraform 1.11 " +
					"or later. The provider sends it on create, and when `password_wo_version` changes.",
			},
			"password_digest_wo": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				WriteOnly: true,
				Description: "Password digest, in place of `password_wo`. It needs `password_hasher`, and it works like " +
					"`password_wo`.",
			},
			"password_hasher": optionalAttr("Algorithm of `password_digest_wo`, for example `bcrypt` or `argon2id`."),
			"password_wo_version": schema.Int64Attribute{
				Optional: true,
				Description: "Version of the password. Change it to send the password again. If you remove it, the " +
					"provider removes the password of the user.",
			},
			"password_enabled": schema.BoolAttribute{
				Computed:    true,
				Description: "`true` when the user has a password.",
			},
			"public_metadata":  metadataAttr("JSON object, visible to the frontend."),
			"private_metadata": metadataAttr("JSON object, visible to the backend only."),
			"unsafe_metadata": schema.StringAttribute{
				Optional:   true,
				CustomType: jsontypes.NormalizedType{},
				Description: "JSON object that the frontend can change. If you do not set it, the provider does not " +
					"manage it. If you remove it, it becomes `{}`.",
			},
			"delete_self_enabled":         boolAttr(true, "Let the user delete their account."),
			"create_organization_enabled": boolAttr(true, "Let the user create organizations."),
			"create_organizations_limit": schema.Int64Attribute{
				Optional:    true,
				Description: "Maximum number of organizations that the user can create. `0` means unlimited.",
			},
			"bypass_client_trust": boolAttr(false, "Skip the device trust checks at sign-in."),
			"app_review_account": boolAttr(false, "Let the user sign in with a password in a native app when password "+
				"sign-in is off. Use it for the account of an app store review. The user must have a password."),
			"web3_wallets": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Addresses of the web3 wallets of the user. The first one is the primary one. Clerk adds a " +
					"wallet only on create, so the provider rejects a later addition. If you remove the attribute, " +
					"the user keeps the current values. The instance must have a web3 sign-in method.",
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"skip_password_checks": schema.BoolAttribute{
				Optional: true,
				Description: "Accept a `password_wo` that does not agree with the password rules of the instance. The " +
					"provider sends it only together with the password, so a later change has no effect.",
			},
			"totp_secret_wo": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				WriteOnly: true,
				Description: "Secret of the authenticator app (TOTP), from another system. Terraform does not write it to " +
					"the plan or the state, so it needs Terraform 1.11 or later. The provider sends it on create, and " +
					"when `totp_secret_wo_version` changes. The instance must have the authenticator app factor.",
			},
			"totp_secret_wo_version": versionAttr("totp_secret_wo", "authenticator app"),
			"totp_enabled":           computedBoolAttr("`true` when the user has an authenticator app."),
			"backup_codes_wo": schema.ListAttribute{
				Optional:    true,
				Sensitive:   true,
				WriteOnly:   true,
				ElementType: types.StringType,
				Description: "Backup codes, as plain text or as bcrypt digests. It works like `totp_secret_wo`. The " +
					"instance must have the backup code factor.",
			},
			"backup_codes_wo_version":  versionAttr("backup_codes_wo", "backup codes"),
			"backup_code_enabled":      computedBoolAttr("`true` when the user has backup codes."),
			"created_at":               timeAttr("Time of the sign-up."),
			"updated_at":               tfutil.UpdatedAtAttribute(),
			"legal_accepted_at":        timeAttr("Time when the user accepted the legal requirements."),
			"banned":                   computedBoolAttr("`true` when the user is banned."),
			"locked":                   computedBoolAttr("`true` when the user is locked after too many failed sign-ins."),
			"primary_email_address_id": computedAttr("Id of the primary email address (`idn_...`)."),
			"primary_phone_number_id":  computedAttr("Id of the primary phone number (`idn_...`)."),
			"skip_legal_checks": schema.BoolAttribute{
				Optional: true,
				Description: "Create the user without the legal consent that the instance requires. Clerk uses it only on " +
					"create, so a later change has no effect.",
			},
			"skip_restriction_checks": schema.BoolAttribute{
				Optional: true,
				Description: "Create the user also when the allowlist, the blocklist, or another restriction of the " +
					"instance does not allow it. Clerk uses it only on create, so a later change has no effect.",
			},
		},
	}
}

func (r *userResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := tfutil.ClientFromProviderData(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if c != nil {
		r.client = c
	}
}

// contact is one email address or phone number of a user.
type contact struct {
	id    string
	value string
}

// contacts returns the contacts of one kind, with the primary one first.
func contacts(u *clerkapi.User, kind clerkapi.ContactKind) []contact {
	var out []contact
	var primary *string
	if kind == clerkapi.EmailAddress {
		primary = u.PrimaryEmailAddressID
		for _, e := range u.EmailAddresses {
			out = append(out, contact{id: e.ID, value: e.EmailAddress})
		}
	} else {
		primary = u.PrimaryPhoneNumberID
		for _, p := range u.PhoneNumbers {
			out = append(out, contact{id: p.ID, value: p.PhoneNumber})
		}
	}
	return primaryFirst(out, primary)
}

// wallets is contacts for the web3 wallets.
func wallets(u *clerkapi.User) []contact {
	var out []contact
	for _, w := range u.Web3Wallets {
		out = append(out, contact{id: w.ID, value: w.Web3Wallet})
	}
	return primaryFirst(out, u.PrimaryWeb3WalletID)
}

func primaryFirst(contacts []contact, primary *string) []contact {
	slices.SortStableFunc(contacts, func(a, b contact) int {
		return rank(a, primary) - rank(b, primary)
	})
	return contacts
}

func rank(c contact, primary *string) int {
	if primary != nil && c.id == *primary {
		return 0
	}
	return 1
}

// contactList returns the live contacts. Only the first position has a
// meaning, so the rest keep the order of the current list.
func contactList(ctx context.Context, current types.List, live []contact, diags *diag.Diagnostics) types.List {
	var order []string
	if tfutil.Known(current) {
		diags.Append(current.ElementsAs(ctx, &order, false)...)
	}
	values := make([]string, 0, len(live))
	for _, c := range live {
		values = append(values, c.value)
	}
	if len(values) > 1 {
		slices.SortStableFunc(values[1:], func(a, b string) int {
			return position(order, a) - position(order, b)
		})
	}
	// Clerk stores an email address in lowercase. Keep the spelling of the
	// config.
	for i, v := range values {
		if p := position(order, v); p < len(order) {
			values[i] = order[p]
		}
	}
	list, listDiags := types.ListValueFrom(ctx, types.StringType, values)
	diags.Append(listDiags...)
	return list
}

func position(order []string, value string) int {
	for i, v := range order {
		if strings.EqualFold(v, value) {
			return i
		}
	}
	return len(order)
}

func flatten(ctx context.Context, u *clerkapi.User, m *resourceModel, diags *diag.Diagnostics) {
	imported := m.DeleteSelfEnabled.IsNull()
	m.ID = types.StringValue(u.ID)
	m.EmailAddresses = contactList(ctx, m.EmailAddresses, contacts(u, clerkapi.EmailAddress), diags)
	m.PhoneNumbers = contactList(ctx, m.PhoneNumbers, contacts(u, clerkapi.PhoneNumber), diags)
	m.Username = tfutil.NullIfEmpty(u.Username)
	m.FirstName = tfutil.NullIfEmpty(u.FirstName)
	m.LastName = tfutil.NullIfEmpty(u.LastName)
	m.ExternalID = tfutil.NullIfEmpty(u.ExternalID)
	m.Locale = tfutil.NullIfEmpty(u.Locale)
	m.Timezone = tfutil.NullIfEmpty(u.Timezone)
	m.PasswordEnabled = types.BoolValue(u.PasswordEnabled)
	m.TOTPEnabled = types.BoolValue(u.TOTPEnabled)
	m.BackupCodeEnabled = types.BoolValue(u.BackupCodeEnabled)
	m.Web3Wallets = contactList(ctx, m.Web3Wallets, wallets(u), diags)
	m.CreatedAt = tfutil.KeepTimestamp(m.CreatedAt, &u.CreatedAt)
	m.UpdatedAt = tfutil.Timestamp(u.UpdatedAt)
	m.LegalAcceptedAt = tfutil.KeepTimestamp(m.LegalAcceptedAt, u.LegalAcceptedAt)
	m.Banned = types.BoolValue(u.Banned)
	m.Locked = types.BoolValue(u.Locked)
	m.PrimaryEmailAddressID = tfutil.NullIfEmpty(u.PrimaryEmailAddressID)
	m.PrimaryPhoneNumberID = tfutil.NullIfEmpty(u.PrimaryPhoneNumberID)
	m.PublicMetadata = tfutil.MetadataValue(u.PublicMetadata)
	m.PrivateMetadata = tfutil.MetadataValue(u.PrivateMetadata)
	// The frontend can change the unsafe metadata, so a null value stays
	// null. An import takes it when it is not empty.
	unsafe := tfutil.MetadataValue(u.UnsafeMetadata)
	if !m.UnsafeMetadata.IsNull() || (imported && unsafe.ValueString() != "{}") {
		m.UnsafeMetadata = unsafe
	}
	m.DeleteSelfEnabled = types.BoolValue(u.DeleteSelfEnabled)
	m.CreateOrganizationEnabled = types.BoolValue(u.CreateOrganizationEnabled)
	// Clerk returns 0 for a limit that the provider removed.
	if limit := u.CreateOrganizationsLimit; limit == nil || (*limit == 0 && m.CreateOrganizationsLimit.IsNull()) {
		m.CreateOrganizationsLimit = types.Int64Null()
	} else {
		m.CreateOrganizationsLimit = types.Int64Value(int64(*limit))
	}
	m.BypassClientTrust = types.BoolValue(u.BypassClientTrust)
	m.AppReviewAccount = types.BoolValue(u.AppReviewAccount)
}

// profileBody has the fields that the create and the update endpoint share.
func profileBody(plan, state resourceModel) clerkapi.Body {
	body := clerkapi.Body{}
	tfutil.SetOrReset(body, "username", plan.Username, state.Username, nil)
	tfutil.SetOrReset(body, "first_name", plan.FirstName, state.FirstName, "")
	tfutil.SetOrReset(body, "last_name", plan.LastName, state.LastName, "")
	tfutil.SetOrReset(body, "external_id", plan.ExternalID, state.ExternalID, "")
	tfutil.SetKnown(body, "locale", plan.Locale)
	tfutil.SetKnown(body, "timezone", plan.Timezone)
	tfutil.SetKnown(body, "delete_self_enabled", plan.DeleteSelfEnabled)
	tfutil.SetKnown(body, "create_organization_enabled", plan.CreateOrganizationEnabled)
	tfutil.SetOrReset(body, "create_organizations_limit", plan.CreateOrganizationsLimit, state.CreateOrganizationsLimit, 0)
	tfutil.SetKnown(body, "bypass_client_trust", plan.BypassClientTrust)
	tfutil.SetKnown(body, "app_review_account", plan.AppReviewAccount)
	return body
}

// setPassword adds the password to body. Only the config has a write-only
// value; the plan and the state have null.
func setPassword(body clerkapi.Body, config resourceModel) {
	tfutil.SetKnown(body, "password", config.PasswordWO)
	tfutil.SetKnown(body, "password_digest", config.PasswordDigestWO)
	tfutil.SetKnown(body, "password_hasher", config.PasswordHasher)
	// Clerk accepts skip_password_checks only together with a password.
	if tfutil.Known(config.PasswordWO) {
		tfutil.SetKnown(body, "skip_password_checks", config.SkipPasswordChecks)
	}
}

// secretChange compares the versions of a write-only attribute.
func secretChange(plan, state types.Int64) (send, remove bool) {
	changed := !plan.Equal(state)
	return changed && !plan.IsNull(), changed && plan.IsNull()
}

// ModifyPlan rejects a new web3 wallet. Clerk adds one only when it creates
// the user, and a replacement would delete the data of the user.
func (r *userResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var plan, state types.List
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("web3_wallets"), &plan)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("web3_wallets"), &state)...)
	if resp.Diagnostics.HasError() || !tfutil.Known(plan) || !tfutil.Known(state) {
		return
	}
	var live []string
	resp.Diagnostics.Append(state.ElementsAs(ctx, &live, false)...)
	for _, wallet := range plan.Elements() {
		if tfutil.Known(wallet) && position(live, wallet.(types.String).ValueString()) == len(live) {
			resp.Diagnostics.AddAttributeError(path.Root("web3_wallets"), "New web3 wallet",
				fmt.Sprintf("Clerk adds a web3 wallet only when it creates the user, so the provider cannot add %s. A "+
					"replacement deletes the user and all their data; if you want that, run terraform apply with "+
					"-replace.", wallet))
		}
	}
}

func (r *userResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := profileBody(plan, plan)
	tfutil.SetKnown(body, "email_address", plan.EmailAddresses)
	tfutil.SetKnown(body, "phone_number", plan.PhoneNumbers)
	tfutil.SetKnown(body, "public_metadata", plan.PublicMetadata)
	tfutil.SetKnown(body, "private_metadata", plan.PrivateMetadata)
	tfutil.SetKnown(body, "unsafe_metadata", plan.UnsafeMetadata)
	tfutil.SetKnown(body, "skip_legal_checks", plan.SkipLegalChecks)
	tfutil.SetKnown(body, "skip_restriction_checks", plan.SkipRestrictionChecks)
	tfutil.SetKnown(body, "web3_wallet", plan.Web3Wallets)
	tfutil.SetKnown(body, "created_at", plan.CreatedAt)
	tfutil.SetKnown(body, "legal_accepted_at", plan.LegalAcceptedAt)
	tfutil.SetKnown(body, "totp_secret", config.TOTPSecretWO)
	tfutil.SetKnown(body, "backup_codes", config.BackupCodesWO)
	setPassword(body, config)
	if config.PasswordWO.IsNull() && config.PasswordDigestWO.IsNull() {
		body["skip_password_requirement"] = true
	}
	created, err := r.client.CreateUser(ctx, body)
	if err != nil {
		resp.Diagnostics.AddError("Creating user", err.Error())
		return
	}
	flatten(ctx, created, &plan, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *userResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	u, err := r.client.GetUser(ctx, state.ID.ValueString())
	if clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddWarning("User not found",
			fmt.Sprintf("user %s no longer exists; removing it from state", state.ID.ValueString()))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading user", err.Error())
		return
	}
	flatten(ctx, u, &state, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *userResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	updated := r.update(ctx, plan, state, config, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	flatten(ctx, updated, &plan, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *userResource) update(ctx context.Context, plan, state, config resourceModel, diags *diag.Diagnostics) *clerkapi.User {
	id := plan.ID.ValueString()
	body := profileBody(plan, state)
	sendPassword, removePassword := secretChange(plan.PasswordWOVersion, state.PasswordWOVersion)
	if sendPassword {
		setPassword(body, config)
	}
	sendTOTP, removeTOTP := secretChange(plan.TOTPSecretWOVersion, state.TOTPSecretWOVersion)
	if sendTOTP {
		tfutil.SetKnown(body, "totp_secret", config.TOTPSecretWO)
	}
	sendCodes, removeCodes := secretChange(plan.BackupCodesWOVersion, state.BackupCodesWOVersion)
	if sendCodes {
		tfutil.SetKnown(body, "backup_codes", config.BackupCodesWO)
	}
	if !plan.CreatedAt.Equal(state.CreatedAt) {
		tfutil.SetKnown(body, "created_at", plan.CreatedAt)
	}
	if !plan.LegalAcceptedAt.Equal(state.LegalAcceptedAt) {
		tfutil.SetKnown(body, "legal_accepted_at", plan.LegalAcceptedAt)
	}
	u, err := r.client.UpdateUser(ctx, id, body)
	if err != nil {
		diags.AddError("Updating user", err.Error())
		return nil
	}
	if removePassword && u.PasswordEnabled {
		if err := r.client.RemoveUserPassword(ctx, id); err != nil {
			diags.AddError("Removing the password of the user", err.Error())
			return nil
		}
	}
	if removeTOTP {
		if err := r.client.DeleteUserTOTP(ctx, id); err != nil {
			diags.AddError("Removing the authenticator app of the user", err.Error())
			return nil
		}
	}
	if removeCodes {
		if err := r.client.DeleteUserBackupCodes(ctx, id); err != nil {
			diags.AddError("Removing the backup codes of the user", err.Error())
			return nil
		}
	}
	r.updateWallets(ctx, id, plan.Web3Wallets, wallets(u), diags)
	r.updateContacts(ctx, clerkapi.EmailAddress, id, plan.EmailAddresses, contacts(u, clerkapi.EmailAddress), diags)
	r.updateContacts(ctx, clerkapi.PhoneNumber, id, plan.PhoneNumbers, contacts(u, clerkapi.PhoneNumber), diags)
	if diags.HasError() {
		return nil
	}
	metadata := clerkapi.Body{}
	tfutil.SetKnown(metadata, "public_metadata", plan.PublicMetadata)
	tfutil.SetKnown(metadata, "private_metadata", plan.PrivateMetadata)
	tfutil.SetOrReset(metadata, "unsafe_metadata", plan.UnsafeMetadata, state.UnsafeMetadata, struct{}{})
	u, err = r.client.ReplaceUserMetadata(ctx, id, metadata)
	if err != nil {
		diags.AddError("Replacing user metadata", err.Error())
		return nil
	}
	return u
}

// updateContacts adds the new contacts, sets the primary one, and then
// removes the old contacts: Clerk does not delete the last identification of
// a user.
func (r *userResource) updateContacts(ctx context.Context, kind clerkapi.ContactKind, userID string, plan types.List, live []contact, diags *diag.Diagnostics) {
	if !tfutil.Known(plan) {
		return
	}
	var want []string
	diags.Append(plan.ElementsAs(ctx, &want, false)...)
	for i, value := range want {
		found := slices.IndexFunc(live, func(c contact) bool { return strings.EqualFold(c.value, value) })
		var err error
		if found < 0 {
			err = r.client.AddContact(ctx, kind, userID, value, i == 0)
		} else if i == 0 && found != 0 {
			err = r.client.SetPrimaryContact(ctx, kind, live[found].id)
		}
		if err != nil {
			diags.AddError(fmt.Sprintf("Updating %s of the user", value), err.Error())
			return
		}
	}
	for _, c := range live {
		if position(want, c.value) < len(want) {
			continue
		}
		if err := r.client.DeleteContact(ctx, kind, c.id); err != nil && !clerkapi.IsNotFound(err) {
			diags.AddError(fmt.Sprintf("Removing %s from the user", c.value), err.Error())
			return
		}
	}
}

// updateWallets sets the primary wallet and then removes the old wallets.
// ModifyPlan rejects a new one.
func (r *userResource) updateWallets(ctx context.Context, userID string, plan types.List, live []contact, diags *diag.Diagnostics) {
	if !tfutil.Known(plan) {
		return
	}
	var want []string
	diags.Append(plan.ElementsAs(ctx, &want, false)...)
	for i, w := range live {
		if i > 0 && len(want) > 0 && strings.EqualFold(w.value, want[0]) {
			if _, err := r.client.UpdateUser(ctx, userID, clerkapi.Body{"primary_web3_wallet_id": w.id}); err != nil {
				diags.AddError(fmt.Sprintf("Updating %s of the user", w.value), err.Error())
				return
			}
		}
	}
	for _, w := range live {
		if position(want, w.value) < len(want) {
			continue
		}
		if err := r.client.DeleteUserWeb3Wallet(ctx, userID, w.id); err != nil && !clerkapi.IsNotFound(err) {
			diags.AddError(fmt.Sprintf("Removing %s from the user", w.value), err.Error())
			return
		}
	}
}

func (r *userResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.DeleteUser(ctx, state.ID.ValueString())
	if err != nil && !clerkapi.IsNotFound(err) {
		resp.Diagnostics.AddError("Deleting user", err.Error())
	}
}

func (r *userResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
