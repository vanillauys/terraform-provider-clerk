package tfutil

import (
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/vanillauys/terraform-provider-clerk/internal/clerkapi"
)

func encode(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSetOrReset(t *testing.T) {
	list := types.ListValueMust(types.StringType, []attr.Value{types.StringValue("a")})
	for name, tc := range map[string]struct {
		plan, state attr.Value
		reset       any
		want        string
	}{
		"value":                 {types.StringValue("a"), types.StringNull(), "", `{"k":"a"}`},
		"list":                  {list, types.ListNull(types.StringType), nil, `{"k":["a"]}`},
		"json":                  {jsontypes.NewNormalizedValue(`{"a":1}`), jsontypes.NewNormalizedNull(), nil, `{"k":{"a":1}}`},
		"removed":               {types.BoolNull(), types.BoolValue(true), false, `{"k":false}`},
		"removed, null reset":   {types.StringNull(), types.StringValue("a"), nil, `{"k":null}`},
		"never set":             {types.StringNull(), types.StringNull(), "", `{}`},
		"unknown stays out":     {types.StringUnknown(), types.StringValue("a"), "", `{}`},
		"zero values are known": {types.Int64Value(0), types.Int64Null(), nil, `{"k":0}`},
	} {
		t.Run(name, func(t *testing.T) {
			body := clerkapi.Body{}
			SetOrReset(body, "k", tc.plan, tc.state, tc.reset)
			if got := encode(t, body); got != tc.want {
				t.Errorf("body = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestMergePatch(t *testing.T) {
	for name, tc := range map[string]struct{ want, live, patch string }{
		"new key":              {`{"a":1}`, `{}`, `{"a":1}`},
		"removed key":          {`{}`, `{"a":1}`, `{"a":null}`},
		"removed nested key":   {`{"a":{"b":1}}`, `{"a":{"b":2,"c":3}}`, `{"a":{"b":1,"c":null}}`},
		"object becomes value": {`{"a":1}`, `{"a":{"b":2}}`, `{"a":1}`},
		"value becomes object": {`{"a":{"b":2}}`, `{"a":1}`, `{"a":{"b":2}}`},
		"list is one value":    {`{"a":[1]}`, `{"a":[1,2]}`, `{"a":[1]}`},
		"empty live":           {`{"a":12345678901234567890}`, ``, `{"a":12345678901234567890}`},
	} {
		t.Run(name, func(t *testing.T) {
			want, err := JSONObject(tc.want)
			if err != nil {
				t.Fatal(err)
			}
			live, err := JSONObject(tc.live)
			if err != nil {
				t.Fatal(err)
			}
			if got := encode(t, MergePatch(want, live)); got != tc.patch {
				t.Errorf("patch = %s, want %s", got, tc.patch)
			}
		})
	}
}

func TestJSONObjectRejectsOtherValues(t *testing.T) {
	for _, raw := range []string{`[]`, `"a"`, `1`, `{`} {
		if _, err := JSONObject(raw); err == nil {
			t.Errorf("JSONObject(%s) gave no error", raw)
		}
	}
}
