package tfutil

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
)

// Known reports whether v has a value: not null and not unknown.
func Known(v attr.Value) bool { return !v.IsNull() && !v.IsUnknown() }

// SetKnown adds v to body when v has a value.
func SetKnown(body clerkapi.Body, key string, v attr.Value) {
	if Known(v) {
		body[key] = plain(v)
	}
}

// SetOrReset adds plan to body when plan has a value. When the config no
// longer has the attribute but the state does, it adds reset: Clerk keeps the
// old value of an absent field.
func SetOrReset(body clerkapi.Body, key string, plan, state attr.Value, reset any) {
	SetKnown(body, key, plan)
	if plan.IsNull() && !state.IsNull() {
		body[key] = reset
	}
}

func plain(v attr.Value) any {
	switch v := v.(type) {
	case types.String:
		return v.ValueString()
	case jsontypes.Normalized:
		return json.RawMessage(v.ValueString())
	case types.Bool:
		return v.ValueBool()
	case types.Int64:
		return v.ValueInt64()
	case types.Set:
		return plainElements(v.Elements())
	case types.List:
		return plainElements(v.Elements())
	}
	panic(fmt.Sprintf("tfutil: no JSON conversion for %T", v))
}

func plainElements(elements []attr.Value) []any {
	out := make([]any, 0, len(elements))
	for _, e := range elements {
		out = append(out, plain(e))
	}
	return out
}

// MetadataValue converts a metadata object that Clerk returns. Clerk returns
// an empty value, null, or {} for no metadata; all three become {}.
func MetadataValue(raw json.RawMessage) jsontypes.Normalized {
	if len(raw) == 0 || string(raw) == "null" {
		return jsontypes.NewNormalizedValue("{}")
	}
	return jsontypes.NewNormalizedValue(string(raw))
}

// JSONObject decodes a JSON object and keeps the exact form of each number.
// An empty string is an empty object.
func JSONObject(raw string) (map[string]any, error) {
	out := map[string]any{}
	if raw == "" || raw == "null" {
		return out, nil
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		return nil, fmt.Errorf("the value must be a JSON object: %w", err)
	}
	return out, nil
}

// MergePatch returns want, plus null for each key that only live has. An
// endpoint with a deep merge clears a key that is null and keeps an absent
// key, so the result of the merge is want.
func MergePatch(want, live map[string]any) map[string]any {
	out := make(map[string]any, len(want))
	for key, value := range want {
		out[key] = value
		wantChild, wantOK := value.(map[string]any)
		liveChild, liveOK := live[key].(map[string]any)
		if wantOK && liveOK {
			out[key] = MergePatch(wantChild, liveChild)
		}
	}
	for key := range live {
		if _, ok := want[key]; !ok {
			out[key] = nil
		}
	}
	return out
}

// StringSet converts strings that Clerk returns into a set. A nil slice
// becomes an empty set.
func StringSet(values []string) types.Set {
	elements := make([]attr.Value, 0, len(values))
	for _, v := range values {
		elements = append(elements, types.StringValue(v))
	}
	return types.SetValueMust(types.StringType, elements)
}
