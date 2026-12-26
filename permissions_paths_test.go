// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-25, v1.23.0 pending):
// - Created. Every id in a permissions path is escaped once and stays one
//   segment; "." and ".." are refused before anything is sent.
// - An empty filter is refused too, and a push is sent once.
// CHANGELOG (2026-12-25, v1.24.0 pending): the roles a member accepts, and the
// fraud push's paths. A push outlasts a short client timeout, and never fails
// open.
// =============================================================================

package platformxe

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPermissionPathsEscapeTheirIDs(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Method + " " + r.RequestURI
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":{}}`))
	}))
	defer srv.Close()
	client := NewClient(ClientConfig{APIKey: "pxk_test_x", BaseURL: srv.URL})
	p := client.Permissions

	const id, esc = "a/b?c#d%e", "a%2Fb%3Fc%23d%25e"
	const base = " /api/v1/permissions/"
	calls := []struct {
		want string
		call func(id string) error
	}{
		{"GET" + base + "resolve/" + esc, func(id string) error { _, err := p.Resolve(id); return err }},
		{"GET" + base + "roles/" + esc, func(id string) error { _, err := p.GetRole(id); return err }},
		{"PATCH" + base + "roles/" + esc, func(id string) error { _, err := p.UpdateRole(id, nil); return err }},
		{"DELETE" + base + "roles/" + esc, func(id string) error { _, err := p.DeleteRole(id); return err }},
		{"GET" + base + "roles/" + esc + "/capabilities", func(id string) error { _, err := p.GetRoleCapabilities(id); return err }},
		{"PUT" + base + "roles/" + esc + "/capabilities", func(id string) error { _, err := p.SetRoleCapabilities(id, nil); return err }},
		{"GET" + base + "roles/" + esc + "/modules", func(id string) error { _, err := p.GetRoleModulePermissions(id); return err }},
		{"PUT" + base + "roles/" + esc + "/modules", func(id string) error { _, err := p.SetRoleModulePermissions(id, nil); return err }},
		{"GET" + base + "overrides/" + esc, func(id string) error { _, err := p.ListOverrides(id); return err }},
		{"DELETE" + base + "overrides/remove/" + esc, func(id string) error { _, err := p.DeleteOverride(id); return err }},
		{"GET" + base + "assignments/" + esc, func(id string) error { _, err := p.GetAssignment(id); return err }},
		{"PUT" + base + "assignments/" + esc, func(id string) error { _, err := p.SetAssignment(id, "r", ""); return err }},
		{"DELETE" + base + "assignments/" + esc, func(id string) error { _, err := p.DeleteAssignment(id, ""); return err }},
		{"PATCH" + base + "policies/" + esc, func(id string) error { _, err := p.UpdatePolicy(id, nil); return err }},
		{"DELETE" + base + "policies/" + esc, func(id string) error { _, err := p.DeletePolicy(id); return err }},
		{"GET" + base + "federation/groups/" + esc, func(id string) error { _, err := p.GetFederationGroup(id); return err }},
		{"DELETE" + base + "federation/groups/" + esc, func(id string) error { _, err := p.DeleteFederationGroup(id); return err }},
		{"POST" + base + "federation/groups/" + esc + "/members", func(id string) error { _, err := p.AddFederationMember(id, nil); return err }},
		{"POST" + base + "federation/groups/" + esc + "/members/accept", func(id string) error { _, err := p.AcceptFederationMembership(id); return err }},
		{"POST" + base + "federation/groups/" + esc + "/members/accept", func(id string) error { _, err := p.AcceptFederationMembershipWithRoles(id, nil); return err }},
		{"GET" + base + "federation/groups/" + esc + "/members/accepted-roles", func(id string) error { _, err := p.GetFederationAcceptedRoles(id); return err }},
		{"PUT" + base + "federation/groups/" + esc + "/members/accepted-roles", func(id string) error { _, err := p.SetFederationAcceptedRoles(id, nil); return err }},
		{"PUT" + base + "federation/groups/" + esc + "/members/accepted-roles", func(id string) error { _, err := p.AcceptAnyFederationRole(id); return err }},
		{"GET" + base + "federation/groups/" + esc + "/fraud/preview", func(id string) error { _, err := client.Fraud.Federation.Preview(id); return err }},
		{"POST" + base + "federation/groups/" + esc + "/fraud/push", func(id string) error { _, err := client.Fraud.Federation.Push(id); return err }},
		{"DELETE" + base + "federation/groups/" + esc + "/members?organizationId=o%26x%3D1", func(id string) error { _, err := p.RemoveFederationMember(id, "o&x=1"); return err }},
		{"POST" + base + "federation/groups/" + esc + "/pull", func(id string) error { _, err := p.PullFederationModules(id, ""); return err }},
		{"POST" + base + "federation/groups/" + esc + "/push", func(id string) error { _, err := p.PushFederationPermissions(id, nil, ""); return err }},
		{"GET" + base + "federation/groups/" + esc + "/status", func(id string) error { _, err := p.GetFederationStatus(id); return err }},
	}
	for _, c := range calls {
		got = ""
		_ = c.call(id) // the empty answer does not decode as every call's list; the request is what is read
		if got != c.want {
			t.Errorf("sent %q, want %q", got, c.want)
		}
		got = ""
		if err := c.call(".."); !errors.Is(err, ErrDotSegmentPath) || got != "" {
			t.Errorf("%s with an id of ..: err %v, sent %q", c.want, err, got)
		}
	}
}

func TestEmptyFilterIsRefusedBeforeSending(t *testing.T) {
	sent := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent++
		_, _ = w.Write([]byte(`{"success":true,"data":{}}`))
	}))
	defer srv.Close()
	p := NewClient(ClientConfig{APIKey: "pxk_test_x", BaseURL: srv.URL}).Permissions
	calls := map[string]func(map[string]string) error{
		"subjectId": func(f map[string]string) error { _, err := p.ListRelationships(f); return err },
		"adminId":   func(f map[string]string) error { _, err := p.GetAuditLogs(f); return err },
		"entityId":  func(f map[string]string) error { _, err := p.ListChangeLogs(f); return err },
		"from":      func(f map[string]string) error { _, err := p.ExportAudit(f); return err },
	}
	for name, call := range calls {
		if err := call(map[string]string{"limit": "5", name: ""}); err == nil || !strings.Contains(err.Error(), name+" is empty") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if sent != 0 {
		t.Fatalf("%d requests were sent", sent)
	}
	for name, call := range calls {
		if err := call(nil); err != nil {
			t.Errorf("%s left out: %v", name, err)
		}
	}
}

func TestPushIsNotSentAgain(t *testing.T) {
	for name, answer := range map[string]http.HandlerFunc{
		"no answer": func(w http.ResponseWriter, r *http.Request) { panic(http.ErrAbortHandler) },
		"answer cut off": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "1000")
			_, _ = w.Write([]byte(`{"success":`))
		},
		"503": func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) },
	} {
		var sent atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sent.Add(1)
			answer(w, r)
		}))
		client := NewClient(ClientConfig{APIKey: "pxk_test_x", BaseURL: srv.URL, Retries: 2, FailOpen: true})
		if _, err := client.Permissions.PushFederationPermissions("grp", []string{"a"}, ""); err == nil {
			t.Errorf("%s: no error", name)
		}
		if n := sent.Load(); n != 1 {
			t.Errorf("%s: sent %d times", name, n)
		}
		srv.Close()
	}
}

func TestPushOutlastsAShortClientTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(1200 * time.Millisecond)
		_, _ = w.Write([]byte(`{"success":true,"data":[]}`))
	}))
	defer srv.Close()
	client := NewClient(ClientConfig{APIKey: "pxk_test_x", BaseURL: srv.URL, Timeout: 1, DisableRetries: true})
	if _, err := client.Permissions.PushFederationPermissions("grp", []string{"a"}, ""); err != nil {
		t.Errorf("the push did not wait: %v", err)
	}
}

func TestAcceptedRolesAreSentAndReadAsMeant(t *testing.T) {
	var sent string
	answer := `{"success":true,"data":{"groupId":"g","status":"ACTIVE","acceptedRoles":[],"takenBack":2}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		sent = string(body)
		_, _ = w.Write([]byte(answer))
	}))
	defer srv.Close()
	p := NewClient(ClientConfig{APIKey: "pxk_test_x", BaseURL: srv.URL}).Permissions
	for _, c := range []struct {
		want string
		call func() error
	}{
		{`{}`, func() error { _, err := p.AcceptFederationMembership("g"); return err }},
		{`{"acceptedRoles":[]}`, func() error { _, err := p.AcceptFederationMembershipWithRoles("g", nil); return err }},
		{`{"acceptedRoles":["Editor"]}`, func() error { _, err := p.AcceptFederationMembershipWithRoles("g", []string{"Editor"}); return err }},
		{`{"acceptedRoles":[]}`, func() error { _, err := p.SetFederationAcceptedRoles("g", nil); return err }},
		{`{"acceptedRoles":null}`, func() error { _, err := p.AcceptAnyFederationRole("g"); return err }},
	} {
		if err := c.call(); err != nil || sent != c.want {
			t.Errorf("sent %s, want %s (err %v)", sent, c.want, err)
		}
	}
	change, err := p.SetFederationAcceptedRoles("g", []string{})
	if err != nil || change.TakenBack != 2 || change.GroupID != "g" || change.AcceptedRoles == nil || len(change.AcceptedRoles) != 0 {
		t.Errorf("none: %+v, %v", change, err)
	}
	answer = `{"success":true,"data":{"groupId":"g","status":"ACTIVE","acceptedRoles":null}}`
	if held, err := p.GetFederationAcceptedRoles("g"); err != nil || held.AcceptedRoles != nil {
		t.Errorf("any: %+v, %v", held, err)
	}
}

func TestAssignmentsAreSentAndReadAsMeant(t *testing.T) {
	var sent string
	answer := `{"success":true,"data":{"adminId":"ada","roleId":"r","roleName":"Editor","federationGroupId":"g"}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		sent = r.Method + " " + r.URL.RawQuery + " " + string(body)
		_, _ = w.Write([]byte(answer))
	}))
	defer srv.Close()
	p := NewClient(ClientConfig{APIKey: "pxk_test_x", BaseURL: srv.URL}).Permissions
	if held, err := p.SetAssignment("ada", "r", "new"); err != nil || sent != `PUT  {"reason":"new","roleId":"r"}` || held.RoleName != "Editor" || *held.FederationGroupID != "g" {
		t.Errorf("set: sent %s, %+v, %v", sent, held, err)
	}
	answer = `{"success":true,"data":{"deleted":true}}`
	if gone, err := p.DeleteAssignment("ada", ""); err != nil || sent != "DELETE  " || !gone.Deleted {
		t.Errorf("delete: sent %q, %+v, %v", sent, gone, err)
	}
	if _, err := p.DeleteAssignment("ada", "left"); err != nil || sent != `DELETE  {"reason":"left"}` {
		t.Errorf("delete with a reason: sent %q, %v", sent, err)
	}
	answer = `{"success":true,"data":{"assignments":[{"adminId":"ada"}],"pagination":{"limit":1,"offset":0,"hasMore":true,"nextOffset":1}}}`
	page, err := p.ListAssignments(map[string]string{"roleId": "r"})
	if err != nil || sent != "GET roleId=r " || len(page.Assignments) != 1 || *page.Pagination.NextOffset != 1 {
		t.Errorf("list: sent %q, %+v, %v", sent, page, err)
	}
	if _, err := p.ListAssignments(map[string]string{"roleId": ""}); err == nil {
		t.Error("an empty filter was sent")
	}
}

func TestAChoiceOfRolesThatWasNotSentIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.Close()
	p := NewClient(ClientConfig{APIKey: "pxk_test_x", BaseURL: srv.URL, FailOpen: true}).Permissions
	for name, call := range map[string]func() error{
		"accept":      func() error { _, err := p.AcceptFederationMembership("g"); return err },
		"accept some": func() error { _, err := p.AcceptFederationMembershipWithRoles("g", nil); return err },
		"read":        func() error { _, err := p.GetFederationAcceptedRoles("g"); return err },
		"choice":      func() error { _, err := p.SetFederationAcceptedRoles("g", nil); return err },
		"give":        func() error { _, err := p.SetAssignment("a", "r", ""); return err },
		"take":        func() error { _, err := p.DeleteAssignment("a", ""); return err },
	} {
		if call() == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
