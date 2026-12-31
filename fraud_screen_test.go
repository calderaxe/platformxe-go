// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-25, v1.25.0 pending):
// - Created. ScreenRequest.RequireComplete is sent, and never fails open.
// =============================================================================

package platformxe

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestScreenRequireComplete(t *testing.T) {
	var body string
	srv := fixtureServer(t, json.RawMessage(`{"hits":[],"complete":true,"coverage":[]}`), nil,
		func(_ *http.Request, b []byte) { body = string(b) })
	c := NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL, FailOpen: true})
	if _, err := c.Fraud.Screen(ScreenRequest{Name: "Jane Doe"}); err != nil || strings.Contains(body, "requireComplete") {
		t.Errorf("plain screen: err %v, body %s", err, body)
	}
	if _, err := c.Fraud.Screen(ScreenRequest{Name: "Jane Doe", RequireComplete: true}); err != nil || !strings.Contains(body, `"requireComplete":true`) {
		t.Errorf("RequireComplete: err %v, body %s", err, body)
	}
}

func TestScreeningIncompleteIsNotSentAgain(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":"SCREENING_INCOMPLETE","message":"pep (no list is loaded)"}}`))
	}))
	t.Cleanup(srv.Close)
	c := NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL, Retries: 2, FailOpen: true})
	_, err := c.Fraud.Screen(ScreenRequest{Name: "Jane Doe", RequireComplete: true})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != ErrCodeScreeningIncomplete || calls != 1 {
		t.Errorf("got %v after %d calls, want SCREENING_INCOMPLETE after 1", err, calls)
	}
}

func TestScreenRequireCompleteNeverFailsOpen(t *testing.T) {
	c := NewClient(ClientConfig{APIKey: "test", BaseURL: "http://127.0.0.1:1", FailOpen: true, Retries: 1})
	if _, err := c.Fraud.Screen(ScreenRequest{Name: "Jane Doe", RequireComplete: true}); err == nil {
		t.Error("a lost call with RequireComplete answered without an error")
	}
}
