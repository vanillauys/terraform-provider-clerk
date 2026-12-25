package clerkapi

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func svixLink(key string) string {
	return "https://app.svix.com/login?primaryColor=6c47ff#key=" + base64.StdEncoding.EncodeToString([]byte(key))
}

func TestParseSvixLink(t *testing.T) {
	login, err := parseSvixLink(svixLink(`{"appId":"app_1","oneTimeToken":"tok","region":"eu"}`))
	if err != nil || *login != (svixLogin{AppID: "app_1", OneTimeToken: "tok", Region: "eu"}) {
		t.Errorf("login = %+v, error = %v", login, err)
	}
	for name, link := range map[string]string{
		"empty":           "",
		"no key":          "https://app.svix.com/login",
		"not base64":      "https://app.svix.com/login#key=s3cret!",
		"not JSON":        svixLink("s3cret"),
		"no region":       svixLink(`{"appId":"app_1","oneTimeToken":"s3cret"}`),
		"no one-time key": svixLink(`{"appId":"app_1","token":"s3cret","region":"eu"}`),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := parseSvixLink(link)
			if err == nil {
				t.Fatal("no error for an unknown format")
			}
			if strings.Contains(err.Error(), "s3cret") {
				t.Errorf("the error contains the secret: %v", err)
			}
		})
	}
}

// TestWebhookEndpoint checks the request that Svix gets, and the text and the
// type of a Svix error.
func TestWebhookEndpoint(t *testing.T) {
	status, reply := http.StatusOK, `{"id":"ep_1","url":"https://example.com","eventTypes":null}`
	var got string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = fmt.Sprintf("%s %s %s %s", r.Method, r.URL.EscapedPath(), r.Header.Get("Authorization"), b)
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, reply)
	}))
	defer ts.Close()
	c := New("sk_test_svix", ts.URL, "test")
	c.svix = &svixSession{client: ts.Client(), appURL: ts.URL + "/app/app_1", token: "tok"}

	e, err := c.UpdateWebhookEndpoint(context.Background(), "ep/1", Body{"eventTypes": nil})
	if err != nil || e.ID != "ep_1" || e.EventTypes != nil {
		t.Errorf("endpoint = %+v, error = %v", e, err)
	}
	if want := `PATCH /app/app_1/endpoint/ep%2F1 Bearer tok {"eventTypes":null}`; got != want {
		t.Errorf("request = %s, want %s", got, want)
	}

	reply = `{"data":[{"id":"ep_1","url":"https://a.example.com"},{"id":"ep_2","url":"https://b.example.com"},{"id":"ep_3","url":"https://b.example.com"}]}`
	if id, err := c.FindWebhookEndpoint(context.Background(), "https://a.example.com"); err != nil || id != "ep_1" {
		t.Errorf("id = %q, error = %v; want ep_1", id, err)
	}
	if _, err := c.FindWebhookEndpoint(context.Background(), "https://b.example.com"); err == nil || !strings.Contains(err.Error(), "[ep_2 ep_3]") {
		t.Errorf("error = %v, want both ids", err)
	}

	status, reply = http.StatusUnprocessableEntity, `{"code":"validation","detail":[{"msg":"The following event types don't exist: no.such"}]}`
	if _, err = c.CreateWebhookEndpoint(context.Background(), Body{}); err == nil || !strings.Contains(err.Error(), "no.such") || IsNotFound(err) {
		t.Errorf("error = %v, want the detail of Svix", err)
	}
	status = http.StatusNotFound
	if err = c.DeleteWebhookEndpoint(context.Background(), "ep_1"); !IsNotFound(err) {
		t.Errorf("IsNotFound(%v) = false", err)
	}
}

// TestSvixState checks the two errors that tell the state of the integration.
func TestSvixState(t *testing.T) {
	code := "svix_app_exists"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if code == "svix_app_exists" && r.URL.Path == "/webhooks/svix_url" {
			_, _ = fmt.Fprint(w, `{"svix_url":"https://app.svix.com/login"}`)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintf(w, `{"errors":[{"code":%q}]}`, code)
	}))
	defer ts.Close()
	c := New("sk_test_svix", ts.URL, "test")
	if got, err := c.EnableSvix(context.Background()); err != nil || got.SvixURL != "https://app.svix.com/login" {
		t.Errorf("integration is on: link = %+v, error = %v", got, err)
	}
	code = "svix_app_missing"
	if _, err := c.GetWebhookEndpoint(context.Background(), "ep_1"); !IsNotFound(err) {
		t.Errorf("integration is off: IsNotFound(%v) = false", err)
	}
	code = "other"
	if _, err := c.EnableSvix(context.Background()); err == nil || IsNotFound(err) {
		t.Errorf("other error: %v", err)
	}
}
