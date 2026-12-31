// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-29, v1.29.0 pending, platformxe#37): Initial.
// =============================================================================

package platformxe

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPutBundleSendsEveryRule(t *testing.T) {
	c, seen := recordingServer(t, map[string]interface{}{
		"applied": true, "revision": 4, "created": []string{"order-paid"}, "updated": []string{}, "deactivated": []string{},
		"warnings": []string{"rules.0.conditions.x: check"},
	})
	result, err := c.Workflows.PutBundle(4, []RuleDefinition{{
		Code: "order-paid", Name: "Tell the desk", Event: RuleEventRef{Name: "acme.order.paid"}, IsActive: true,
	}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	seen.check(t, "PUT", "/api/v1/workflows/bundle", map[string]interface{}{
		"contractVersion": float64(1), "revision": float64(4),
		"rules": []interface{}{map[string]interface{}{
			"code": "order-paid", "name": "Tell the desk", "event": map[string]interface{}{"name": "acme.order.paid"},
			"actions": []interface{}{}, "isActive": true,
		}},
	})
	if !result.Applied || result.Revision != 4 || len(result.Created) != 1 || len(result.Warnings) != 1 {
		t.Errorf("result not decoded: %+v", result)
	}
	// No rules is an empty list, which switches every one off, never null.
	if _, err := c.Workflows.PutBundle(5, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	seen.check(t, "PUT", "/api/v1/workflows/bundle", map[string]interface{}{
		"contractVersion": float64(1), "revision": float64(5), "rules": []interface{}{},
	})
}

func TestPutBundleSaysWhyItWasRefusedAndNoAnswerIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(409)
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":"REVISION_REUSED","message":"x"}}`))
	}))
	c := NewClient(ClientConfig{BaseURL: srv.URL, APIKey: "k", FailOpen: true})
	var apiErr *APIError
	if _, err := c.Workflows.PutBundle(4, nil); !errors.As(err, &apiErr) || apiErr.Code != ErrCodeRevisionReused {
		t.Errorf("a refusal: %v", err)
	}
	srv.Close()
	if _, err := c.Workflows.PutBundle(4, nil); err == nil {
		t.Error("no answer is an error with FailOpen too")
	}
}
