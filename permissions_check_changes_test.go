// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-25, v1.23.0 pending):
// - Created. CheckWithAttributes sends what conditions read; ListChangeLogs
//   decodes the answer.
// - GetAuditLogs, ExportAudit and ShadowCheck decode theirs.
// =============================================================================

package platformxe

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestCheckSendsOnlyTheAttributesGiven(t *testing.T) {
	var body map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body = nil
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":{"allowed":false,"source":"policy_deny"}}`))
	}))
	defer srv.Close()
	c := NewClient(ClientConfig{APIKey: "k", BaseURL: srv.URL, DisableRetries: true})

	if _, err := c.Permissions.Check("a", "docs", "READ"); err != nil {
		t.Fatal(err)
	}
	if want := map[string]interface{}{"adminId": "a", "path": "docs", "action": "READ"}; !reflect.DeepEqual(body, want) {
		t.Errorf("Check sent %v, want %v", body, want)
	}

	got, err := c.Permissions.CheckWithAttributes("a", "docs", "READ", CheckAttributes{
		Resource: map[string]interface{}{"status": "published"}, Actor: map[string]interface{}{"suspended": true},
	})
	if err != nil || got.Allowed || got.Source != "policy_deny" {
		t.Fatalf("got %+v, %v", got, err)
	}
	want := map[string]interface{}{
		"adminId": "a", "path": "docs", "action": "READ",
		"resource": map[string]interface{}{"status": "published"}, "actor": map[string]interface{}{"suspended": true},
	}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("CheckWithAttributes sent %v, want %v", body, want)
	}
}

func TestListChangeLogsDecodesThePage(t *testing.T) {
	c := newShapeClient(t, "GET", "/api/v1/permissions/audit/changes",
		`{"logs":[{"id":"chg_1","organizationId":"o","changedBy":"key_1","entityType":"policy","entityId":"p","changeType":"updated",`+
			`"beforeState":{"priority":1},"afterState":{"priority":2},"reason":null,"createdAt":"2026-04-01T09:00:00.000Z"}],`+
			`"pagination":{"limit":1,"offset":0,"hasMore":true,"nextOffset":1}}`)
	got, err := c.Permissions.ListChangeLogs(map[string]string{"limit": "1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Logs) != 1 || got.Logs[0].ChangeType != "updated" || got.Logs[0].AfterState["priority"] != float64(2) || got.Logs[0].CreatedAt == "" {
		t.Errorf("logs decoded wrongly: %+v", got.Logs)
	}
	if !got.Pagination.HasMore || got.Pagination.NextOffset == nil || *got.Pagination.NextOffset != 1 {
		t.Errorf("pagination decoded wrongly: %+v", got.Pagination)
	}
}

const decisionJSON = `{"id":"aud_1","organizationId":"o","adminId":"a","path":"docs","action":"READ","allowed":true,"source":"role",` +
	`"context":{"ip":"10.0.0.1"},"latencyMs":4,"createdAt":"2026-04-01T09:00:00.000Z"}`

func TestGetAuditLogsDecodesThePage(t *testing.T) {
	c := newShapeClient(t, "GET", "/api/v1/permissions/audit",
		`{"logs":[`+decisionJSON+`,{"id":"aud_2","context":null,"latencyMs":null}],"pagination":{"page":2,"limit":2,"hasMore":true}}`)
	got, err := c.Permissions.GetAuditLogs(map[string]string{"allowed": "true", "from": "2026-04-01"})
	if err != nil {
		t.Fatal(err)
	}
	want := PermissionAuditLog{
		ID: "aud_1", OrganizationID: "o", AdminID: "a", Path: "docs", Action: "READ", Allowed: true, Source: "role",
		Context: map[string]interface{}{"ip": "10.0.0.1"}, LatencyMs: 4, CreatedAt: "2026-04-01T09:00:00.000Z",
	}
	if len(got.Logs) != 2 || !reflect.DeepEqual(got.Logs[0], want) || got.Logs[1].ID != "aud_2" {
		t.Errorf("logs decoded wrongly: %+v", got.Logs)
	}
	if want := (AuditLogPagination{Page: 2, Limit: 2, HasMore: true}); got.Pagination != want {
		t.Errorf("pagination = %+v, want %+v", got.Pagination, want)
	}
}

func TestExportAuditDecodesBothListsAndThePage(t *testing.T) {
	c := newShapeClient(t, "GET", "/api/v1/permissions/audit/export",
		`{"decisions":[`+decisionJSON+`],"changes":[{"id":"chg_1","entityType":"role","reason":null}],`+
			`"pagination":{"limit":1,"offset":0,"hasMore":true,"nextOffset":1,"decisionsHasMore":true,"changesHasMore":false}}`)
	got, err := c.Permissions.ExportAudit(map[string]string{"limit": "1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Decisions) != 1 || got.Decisions[0].ID != "aud_1" || len(got.Changes) != 1 || got.Changes[0].ID != "chg_1" {
		t.Errorf("lists decoded wrongly: %+v", got)
	}
	p := got.Pagination
	if !p.HasMore || p.NextOffset == nil || *p.NextOffset != 1 || !p.DecisionsHasMore || p.ChangesHasMore || p.Limit != 1 {
		t.Errorf("pagination decoded wrongly: %+v", p)
	}
}

func TestShadowCheckDecodesBothDecisions(t *testing.T) {
	c := newShapeClient(t, "POST", "/api/v1/permissions/shadow-check",
		`{"remoteAllowed":true,"localAllowed":false,"discrepancy":true,"source":"policy_grant"}`)
	got, err := c.Permissions.ShadowCheck(map[string]interface{}{"adminId": "a", "path": "docs", "action": "READ", "localDecision": false})
	if err != nil {
		t.Fatal(err)
	}
	if want := (ShadowCheckResult{RemoteAllowed: true, Discrepancy: true, Source: "policy_grant"}); *got != want {
		t.Errorf("got %+v, want %+v", *got, want)
	}
}
