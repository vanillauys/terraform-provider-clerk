package tfutil

import (
	"time"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Timestamps holds the created_at and updated_at attributes. Embed it in the
// model of a resource.
type Timestamps struct {
	CreatedAt types.String `tfsdk:"created_at"`
	UpdatedAt types.String `tfsdk:"updated_at"`
}

// NewTimestamps converts the two Unix times in milliseconds that Clerk
// returns.
func NewTimestamps(createdAt, updatedAt int64) Timestamps {
	return Timestamps{CreatedAt: Timestamp(createdAt), UpdatedAt: Timestamp(updatedAt)}
}

// CreatedAtAttribute is the schema of created_at.
func CreatedAtAttribute() schema.StringAttribute {
	return schema.StringAttribute{
		Computed:    true,
		Description: "Time of the creation, in RFC 3339 format.",
		PlanModifiers: []planmodifier.String{
			// A state from before v0.11.0 has no value.
			stringplanmodifier.UseNonNullStateForUnknown(),
		},
	}
}

// UpdatedAtAttribute is the schema of updated_at.
func UpdatedAtAttribute() schema.StringAttribute {
	return schema.StringAttribute{
		Computed:    true,
		Description: "Time of the last change, in RFC 3339 format.",
	}
}

// Timestamp converts a Unix time in milliseconds to RFC 3339.
func Timestamp(ms int64) types.String {
	return types.StringValue(time.UnixMilli(ms).UTC().Format("2006-01-02T15:04:05.000Z"))
}

// KeepTimestamp is Timestamp for an attribute that the config can set. It
// keeps the spelling of current when that is the same time.
func KeepTimestamp(current types.String, ms *int64) types.String {
	if ms == nil {
		return types.StringNull()
	}
	if t, err := time.Parse(time.RFC3339, current.ValueString()); err == nil && t.UnixMilli() == *ms {
		return current
	}
	return Timestamp(*ms)
}
