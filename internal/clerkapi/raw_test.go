package clerkapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestUpdateOrganizationSettings checks that an update with enabled also
// sends the live force_organization_selection: Clerk sets it to true when it
// is absent.
func TestUpdateOrganizationSettings(t *testing.T) {
	for name, tc := range map[string]struct {
		body Body
		want string
	}{
		"enabled alone keeps the live value": {Body{"enabled": true}, `{"enabled":true,"force_organization_selection":false}`},
		"an explicit value wins": {
			Body{"enabled": true, "force_organization_selection": true}, `{"enabled":true,"force_organization_selection":true}`,
		},
		"without enabled nothing is added": {Body{"slug_disabled": true}, `{"slug_disabled":true}`},
	} {
		t.Run(name, func(t *testing.T) {
			var sent string
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPatch {
					b, _ := io.ReadAll(r.Body)
					sent = strings.TrimSpace(string(b))
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprint(w, `{"object":"organization_settings","force_organization_selection":false}`)
			}))
			defer ts.Close()
			if _, err := New("sk_test_raw", ts.URL, "test").UpdateOrganizationSettings(context.Background(), tc.body); err != nil {
				t.Fatal(err)
			}
			if sent != tc.want {
				t.Errorf("body = %s, want %s", sent, tc.want)
			}
		})
	}
}

func TestInitialRoleSetKey(t *testing.T) {
	reply := `{"data":[{"key":"role_set:a","type":"custom"},{"key":"role_set:b","type":"initial"}],"total_count":2}`
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, reply)
	}))
	defer ts.Close()
	c := New("sk_test_raw", ts.URL, "test")
	key, err := c.InitialRoleSetKey(context.Background())
	if err != nil || key != "role_set:b" {
		t.Errorf("key = %q, error = %v; want role_set:b", key, err)
	}
	reply = `{"data":[],"total_count":0}`
	if _, err := c.InitialRoleSetKey(context.Background()); err == nil {
		t.Error("no initial role set gave no error")
	}
}
