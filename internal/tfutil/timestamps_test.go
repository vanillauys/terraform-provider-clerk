package tfutil

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestKeepTimestamp(t *testing.T) {
	ms := int64(1350717320902)
	for name, tc := range map[string]struct {
		current types.String
		ms      *int64
		want    types.String
	}{
		"no value on the server": {types.StringValue("2012-10-20T07:15:20Z"), nil, types.StringNull()},
		"no current value":       {types.StringNull(), &ms, types.StringValue("2012-10-20T07:15:20.902Z")},
		"same time, other zone":  {types.StringValue("2012-10-20T09:15:20.902+02:00"), &ms, types.StringValue("2012-10-20T09:15:20.902+02:00")},
		"different time":         {types.StringValue("2012-10-20T07:15:20Z"), &ms, types.StringValue("2012-10-20T07:15:20.902Z")},
	} {
		t.Run(name, func(t *testing.T) {
			if got := KeepTimestamp(tc.current, tc.ms); !got.Equal(tc.want) {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}
