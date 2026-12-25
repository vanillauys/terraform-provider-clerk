package clerkapi

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// maxRetries is the number of retries after a 429 response. With the
// backoff below, the last retry starts about 30 seconds after the first call.
const maxRetries = 5

// maxWait caps one wait, also when Retry-After asks for more.
const maxWait = 30 * time.Second

// HTTPClient returns the HTTP client for the Clerk Backend API. It retries a
// rate-limited request (429). Clerk rate-limits each instance, and a large
// apply or the acceptance suite can reach the limit.
//
// The client has no overall timeout: the wait between retries would count
// against it. The context of the Terraform operation stops the call, and
// ResponseHeaderTimeout stops one attempt that hangs.
func HTTPClient() *http.Client {
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.ResponseHeaderTimeout = 30 * time.Second
	retry := &retryTransport{base: base, sleep: sleepContext}
	return &http.Client{Transport: &userSettingsTransport{base: retry, sleep: sleepContext}}
}

// settleTime is the pause between two writes to the user settings. Clerk
// still reads the old record for about 100 ms after a write.
const settleTime = time.Second

// userSettingsTransport sends the writes to the user settings of the instance
// one at a time, with a pause between them. Clerk reads and writes these
// settings as one record: a write that reads an old record undoes the
// previous write, and both return a success.
type userSettingsTransport struct {
	base  http.RoundTripper
	sleep func(*http.Request, time.Duration) error

	mu   sync.Mutex
	last time.Time // the end of the previous write
}

func (t *userSettingsTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !writesUserSettings(req) {
		return t.base.RoundTrip(req)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := t.sleep(req, time.Until(t.last.Add(settleTime))); err != nil {
		return nil, err
	}
	defer func() { t.last = time.Now() }()
	return t.base.RoundTrip(req)
}

func writesUserSettings(req *http.Request) bool {
	switch req.Method {
	case http.MethodPatch:
		return strings.HasSuffix(req.URL.Path, "/instance") || strings.HasSuffix(req.URL.Path, "/instance/restrictions")
	case http.MethodPost:
		return strings.HasSuffix(req.URL.Path, "/enterprise_connections")
	}
	return false
}

type retryTransport struct {
	base  http.RoundTripper
	sleep func(*http.Request, time.Duration) error
}

func (t *retryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	for attempt := 0; ; attempt++ {
		resp, err := t.base.RoundTrip(req)
		if err != nil || resp.StatusCode != http.StatusTooManyRequests || attempt == maxRetries {
			return resp, err
		}
		// A request with a body can repeat only when the body can be read
		// again. The SDK sets GetBody on each request with a body.
		if req.Body != nil && req.GetBody == nil {
			return resp, nil
		}
		wait := retryAfter(resp.Header.Get("Retry-After"), attempt)
		_ = resp.Body.Close()
		if err := t.sleep(req, wait); err != nil {
			return nil, err
		}
		if req.GetBody != nil {
			body, err := req.GetBody()
			if err != nil {
				return nil, err
			}
			req = req.Clone(req.Context())
			req.Body = body
		}
	}
}

// retryAfter returns the wait before the next attempt: the Retry-After
// seconds plus one when Clerk sends them, else 1, 2, 4, 8, and 16 seconds.
// Clerk rounds the seconds down, and sends 0 in the last second of the limit.
func retryAfter(header string, attempt int) time.Duration {
	wait := time.Second << attempt
	if s, err := strconv.Atoi(header); err == nil && s >= 0 {
		// Cap the seconds before the multiplication: a large value
		// overflows time.Duration and gives a negative wait.
		wait = time.Duration(min(s, int(maxWait/time.Second))+1) * time.Second
	}
	return min(wait, maxWait)
}

func sleepContext(req *http.Request, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-req.Context().Done():
		return req.Context().Err()
	case <-timer.C:
		return nil
	}
}
