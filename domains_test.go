// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-11-24, pending release; provided-SSO code review B4):
// - Created: Domains.Add surfaces 409 DOMAIN_ALREADY_REGISTERED and 503
//   DOMAIN_LIMIT_REACHED as their closed codes, and neither is retried (the
//   provider's plan limit is not transient; a re-POST would register again).
//
// CHANGELOG (2026-12-12, v1.19.0 pending, platformxe#44):
// - Add sends the provider (and FromName only when set); id paths are escaped.
// =============================================================================

package platformxe

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

type capturedRequest struct {
	method string
	path   string
	body   map[string]interface{}
}

func captureServer(t *testing.T, data string) (*httptest.Server, *[]capturedRequest) {
	t.Helper()
	var got []capturedRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]interface{}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &body)
		}
		got = append(got, capturedRequest{method: r.Method, path: r.URL.EscapedPath(), body: body})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":` + data + `}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

func TestDomainAddSendsTheProvider(t *testing.T) {
	srv, got := captureServer(t, `{"id":"dom_1","domain":"mail.example.com"}`)
	c := NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL})

	if _, err := c.Domains.Add(AddDomainInput{Domain: "mail.example.com", Provider: "RESEND"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Domains.Add(AddDomainInput{Domain: "mail.example.com", Provider: "MAILGUN", FromName: "Acme"}); err != nil {
		t.Fatal(err)
	}
	reqs := *got
	if len(reqs) != 2 || reqs[0].method != "POST" || reqs[0].path != "/api/v1/domains" {
		t.Fatalf("requests: %#v", reqs)
	}
	if len(reqs[0].body) != 2 || reqs[0].body["domain"] != "mail.example.com" || reqs[0].body["provider"] != "RESEND" {
		t.Errorf("first body: %#v", reqs[0].body)
	}
	if reqs[1].body["provider"] != "MAILGUN" || reqs[1].body["fromName"] != "Acme" {
		t.Errorf("second body: %#v", reqs[1].body)
	}
}

func TestDomainIDPathsAreEscaped(t *testing.T) {
	srv, got := captureServer(t, `{}`)
	c := NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL})
	_, _ = c.Domains.Get("dom 1/x")
	_, _ = c.Domains.Verify("dom_1")
	_, _ = c.Domains.Delete("dom_1")
	reqs := *got
	want := []string{"GET /api/v1/domains/dom%201%2Fx", "POST /api/v1/domains/dom_1/verify", "DELETE /api/v1/domains/dom_1"}
	if len(reqs) != len(want) {
		t.Fatalf("requests: %#v", reqs)
	}
	for i, w := range want {
		if reqs[i].method+" "+reqs[i].path != w {
			t.Errorf("request %d = %s %s, want %s", i, reqs[i].method, reqs[i].path, w)
		}
	}
}

func TestDomainRegistrationRefusalsAreFinal(t *testing.T) {
	if ErrCodeDomainAlreadyRegistered != "DOMAIN_ALREADY_REGISTERED" || ErrCodeDomainLimitReached != "DOMAIN_LIMIT_REACHED" {
		t.Fatalf("codes: %q %q", ErrCodeDomainAlreadyRegistered, ErrCodeDomainLimitReached)
	}
	cases := []struct {
		status  int
		code    string
		message string
	}{
		{409, ErrCodeDomainAlreadyRegistered, "This domain is already registered."},
		{503, ErrCodeDomainLimitReached, "Domains can't be added at the moment. Contact support."},
	}
	for _, tc := range cases {
		srv, attempts := errorFixtureServer(t, aiVisionErrorFixture{
			Status: tc.status,
			Body:   json.RawMessage(`{"success":false,"error":{"code":"` + tc.code + `","message":"` + tc.message + `"}}`),
		})
		c := NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL, Retries: 2})

		_, err := c.Domains.Add(AddDomainInput{Domain: "mail.example.com", Provider: "RESEND"})
		apiErr := asAPIError(t, err)
		if apiErr.Code != tc.code || apiErr.StatusCode != tc.status || apiErr.Message != tc.message {
			t.Errorf("%s: unexpected APIError: %#v", tc.code, apiErr)
		}
		if *attempts != 1 {
			t.Errorf("%s must not be retried, got %d attempts", tc.code, *attempts)
		}
	}
}
