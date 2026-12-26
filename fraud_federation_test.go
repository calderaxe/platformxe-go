// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-25, v1.24.0 pending):
// - Created. The fraud push: its idempotency key, its wait, and when it is
//   sent again.
// =============================================================================

package platformxe

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFraudPushIsSentAgainOnlyWithAKeyOrAfterA429(t *testing.T) {
	push := func(s *FraudFederationService) error { _, err := s.Push("g"); return err }
	withKey := func(key string) func(*FraudFederationService) error {
		return func(s *FraudFederationService) error { _, err := s.PushWithIdempotencyKey("g", key); return err }
	}
	preview := func(s *FraudFederationService) error { _, err := s.Preview("g"); return err }
	cases := []struct {
		name  string
		call  func(*FraudFederationService) error
		first int // the first answer; the next is 200
		sends int
		key   string
	}{
		{"no key, 503", push, http.StatusServiceUnavailable, 1, ""},
		{"no key, 429", push, http.StatusTooManyRequests, 2, ""},
		{"no key, lost", push, 0, 1, ""},
		{"empty key, 503", withKey(""), http.StatusServiceUnavailable, 1, ""},
		{"key, 503", withKey("k1"), http.StatusServiceUnavailable, 2, "k1"},
		{"key, lost", withKey("k1"), 0, 2, "k1"},
		{"preview, 503", preview, http.StatusServiceUnavailable, 2, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sends := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				sends++
				if got := r.Header.Get("x-idempotency-key"); got != c.key {
					t.Errorf("key %q, want %q", got, c.key)
				}
				if sends == 1 && c.first == 0 {
					panic(http.ErrAbortHandler) // the connection is lost, with no answer
				}
				if sends == 1 {
					w.WriteHeader(c.first)
					return
				}
				_, _ = w.Write([]byte(`{"success":true,"data":{"groupId":"g"}}`))
			}))
			defer srv.Close()
			client := NewClient(ClientConfig{APIKey: "k", BaseURL: srv.URL, Retries: 1, FailOpen: true})
			err := c.call(client.Fraud.Federation)
			if sends != c.sends || (err == nil) != (c.sends == 2) {
				t.Fatalf("sent %d times (want %d), err %v", sends, c.sends, err)
			}
		})
	}
}

func TestFraudPushNeverFailsOpen(t *testing.T) {
	srv := httptest.NewServer(nil)
	srv.Close() // nothing listens
	federation := NewClient(ClientConfig{APIKey: "k", BaseURL: srv.URL, DisableRetries: true, FailOpen: true}).Fraud.Federation
	if _, err := federation.Preview("g"); err == nil {
		t.Error("preview: no error")
	}
	if _, err := federation.Push("g"); err == nil {
		t.Error("push: no error")
	}
	if _, err := federation.PushWithIdempotencyKey("g", "k1"); err == nil {
		t.Error("push with a key: no error")
	}
}

func TestFederationPushesWaitAtLeast65Seconds(t *testing.T) {
	for client, want := range map[int]time.Duration{0: 65 * time.Second, 30: 65 * time.Second, 120: 120 * time.Second} {
		got := NewClient(ClientConfig{APIKey: "k", Timeout: client}).federationCallOptions().timeout
		if got != want {
			t.Errorf("client timeout %d: waits %s, want %s", client, got, want)
		}
	}
}
