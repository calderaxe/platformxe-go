// =============================================================================
// © 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-29, v1.29.0 pending, platformxe#37): Initial. ListHistory:
// what it sends and decodes.
// =============================================================================

package platformxe

import (
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"testing"
)

func TestListHistorySendsThePageAndDecodesTheChanges(t *testing.T) {
	var query url.Values
	var path string
	srv := newTestServer(t, func(r *http.Request) { query, path = r.URL.Query(), r.URL.EscapedPath() }, map[string]interface{}{
		"changes": []interface{}{
			map[string]interface{}{
				"version": 2, "action": "SWITCHED_OFF", "changedFields": []interface{}{"isActive"}, "isActive": false,
				"disabledReason": "Auto-disabled: 5 consecutive failures.", "changedAt": "2026-12-30T08:15:00.000Z",
				"changedBy": map[string]interface{}{"type": "PLATFORMXE", "name": nil},
			},
			map[string]interface{}{
				"version": 1, "action": "CREATED", "changedFields": []interface{}{}, "isActive": true, "disabledReason": nil,
				"changedAt": "2026-12-29T16:00:00.000Z", "changedBy": map[string]interface{}{"type": "API_KEY", "name": "Store"},
			},
		},
		"nextCursor": "1",
	})
	defer srv.Close()
	c := NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL})

	page, err := c.Workflows.ListHistory("a/b", &WorkflowHistoryOptions{Cursor: "3", Limit: 2})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != "/api/v1/workflows/a%2Fb/history" || !reflect.DeepEqual(query, url.Values{"cursor": {"3"}, "limit": {"2"}}) {
		t.Errorf("unexpected request %s %v", path, query)
	}
	if page.NextCursor == nil || *page.NextCursor != "1" || len(page.Changes) != 2 {
		t.Fatalf("page not decoded: %+v", page)
	}
	off, made := page.Changes[0], page.Changes[1]
	if off.Version != 2 || off.Action != WorkflowTriggerSwitchedOff || off.IsActive || off.DisabledReason == nil ||
		!reflect.DeepEqual(off.ChangedFields, []string{"isActive"}) || off.ChangedBy.Type != "PLATFORMXE" || off.ChangedBy.Name != nil {
		t.Errorf("the switch-off is not decoded: %+v", off)
	}
	if made.Action != WorkflowTriggerCreated || !made.IsActive || made.ChangedBy.Name == nil || *made.ChangedBy.Name != "Store" {
		t.Errorf("the creation is not decoded: %+v", made)
	}

	if _, err := c.Workflows.ListHistory("trg_1", nil); err != nil || len(query) != 0 {
		t.Errorf("no options send no query: %v, %v", err, query)
	}
	if _, err := c.Workflows.ListHistory("", nil); !errors.Is(err, ErrWorkflowIDRequired) {
		t.Errorf("an empty id: %v", err)
	}
}
