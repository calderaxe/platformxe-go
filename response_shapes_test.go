// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-11-01, v1.7.2 pending):
// - Created. Pins the response shapes the API really returns for the calls
//   the Terraform provider depends on, each found decoding wrongly:
//   identity providers { name, healthy }, event subscriptions (create
//   { subscription, secret }, list { items, total }), permission overrides
//   (a bare array) and federation members (id / groupId). Payloads follow
//   @caldera/platformxe-types and the route handlers.
//
// CHANGELOG (2026-12-25, v1.23.0 pending):
// - Permission federation: group list, member removal, pull, push and status.
// - Roles, a role's capabilities and modules, modules, relationships and
//   resolved conditions; the two role setters.
// =============================================================================

package platformxe

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newShapeClient(t *testing.T, method, path string, data string) *Client {
	t.Helper()
	srv := fixtureServer(t, json.RawMessage(data), nil, func(r *http.Request, _ []byte) {
		if r.Method != method || r.URL.Path != path {
			t.Errorf("unexpected %s %s (want %s %s)", r.Method, r.URL.Path, method, path)
		}
	})
	return NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL})
}

func TestIdentityProvidersDecodesHealthy(t *testing.T) {
	c := newShapeClient(t, "GET", "/api/v1/identity/providers",
		`{"providers":[{"name":"smile-id","healthy":true},{"name":"nimc","healthy":false}]}`)
	got, err := c.Identity.Providers()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.Providers) != 2 || got.Providers[0].Name != "smile-id" || !got.Providers[0].Healthy || got.Providers[1].Healthy {
		t.Errorf("providers not decoded: %#v", got.Providers)
	}
}

func TestCreateSubscriptionDecodesNestedSubscriptionAndSecret(t *testing.T) {
	c := newShapeClient(t, "POST", "/api/v1/event-subscriptions",
		`{"subscription":{"id":"sub_1","organizationId":"org_1","name":"orders","eventTypes":["order.created"],"webhookUrl":"https://example.com/h","status":"ACTIVE","consecutiveFailures":0,"lastTriggeredAt":null,"createdAt":"2026-11-01T00:00:00Z"},"secret":"whsec_abc"}`)
	got, err := c.Events.CreateSubscription(map[string]interface{}{"name": "orders"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != "sub_1" || got.Name != "orders" || got.Status != "ACTIVE" {
		t.Errorf("subscription not decoded: %#v", got)
	}
	if got.Secret != "whsec_abc" {
		t.Errorf("secret = %q, want whsec_abc", got.Secret)
	}
}

func TestListSubscriptionsReadsItems(t *testing.T) {
	c := newShapeClient(t, "GET", "/api/v1/event-subscriptions",
		`{"items":[{"id":"sub_1","name":"orders","status":"PAUSED"}],"total":1}`)
	got, err := c.Events.ListSubscriptions()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Total != 1 || len(got.Items) != 1 || got.Items[0].ID != "sub_1" {
		t.Errorf("items not decoded: %#v", got)
	}
	if len(got.Subscriptions) != 1 || got.Subscriptions[0].ID != "sub_1" {
		t.Errorf("deprecated Subscriptions not filled: %#v", got.Subscriptions)
	}
}

func TestListOverridesDecodesBareArray(t *testing.T) {
	c := newShapeClient(t, "GET", "/api/v1/permissions/overrides/adm_1",
		`[{"id":"ovr_1","adminId":"adm_1","path":"chat/session","action":"READ","effect":"DENY","reason":null,"expiresAt":null,"createdAt":"2026-11-01T00:00:00Z"}]`)
	got, err := c.Permissions.ListOverrides("adm_1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.Overrides) != 1 || got.Overrides[0].ID != "ovr_1" || got.Overrides[0].Effect != "DENY" || got.Overrides[0].ExpiresAt != nil {
		t.Errorf("overrides not decoded: %#v", got.Overrides)
	}
}

func TestListOverridesEmptyArray(t *testing.T) {
	c := newShapeClient(t, "GET", "/api/v1/permissions/overrides/adm_1", `[]`)
	got, err := c.Permissions.ListOverrides("adm_1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Overrides == nil || len(got.Overrides) != 0 {
		t.Errorf("want an empty, non-nil list: %#v", got.Overrides)
	}
}

func TestFederationMembersCarryID(t *testing.T) {
	c := newShapeClient(t, "GET", "/api/v1/permissions/federation/groups/grp_1",
		`{"id":"grp_1","name":"Caldera","ownerOrgId":"org_1","createdAt":"2026-11-01T00:00:00Z","members":[{"id":"mem_1","groupId":"grp_1","organizationId":"org_2","prefix":"LT","role":"member","joinedAt":"2026-11-01T00:00:00Z"}]}`)
	got, err := c.Permissions.GetFederationGroup("grp_1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.Members) != 1 || got.Members[0].ID != "mem_1" || got.Members[0].GroupID != "grp_1" || got.Members[0].OrganizationID != "org_2" {
		t.Errorf("member not decoded: %#v", got.Members)
	}
}

func TestFederationPullDecodesOneMemberAndEvery(t *testing.T) {
	const path = "/api/v1/permissions/federation/groups/grp_1/pull"
	one, err := newShapeClient(t, "POST", path, `{"targetOrgId":"org_2","modulesCount":3,"durationMs":12}`).
		Permissions.PullFederationModules("grp_1", "org_2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(one.Results) != 1 || one.Results[0] != (FederationPullEntry{TargetOrgID: "org_2", ModulesCount: 3, DurationMs: 12}) {
		t.Errorf("one member not decoded: %#v", one)
	}
	every, err := newShapeClient(t, "POST", path, `[{"targetOrgId":"org_2","modulesCount":3,"durationMs":12},{"targetOrgId":"org_3","error":"Error: x"}]`).
		Permissions.PullFederationModules("grp_1", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(every.Results) != 2 || every.Results[1].Error != "Error: x" {
		t.Errorf("every member not decoded: %#v", every)
	}
}

func TestFederationPushDecodesTheList(t *testing.T) {
	c := newShapeClient(t, "POST", "/api/v1/permissions/federation/groups/grp_1/push",
		`[{"adminId":"adm_1","targetOrgId":"org_2","assignmentsCount":1,"durationMs":7},{"adminId":"adm_1","targetOrgId":"org_3","error":"ROLE_ALREADY_HELD: the person has another role in this organization, and a push does not replace it"}]`)
	got, err := c.Permissions.PushFederationPermissions("grp_1", []string{"adm_1"}, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.Results) != 2 || got.Results[0] != (FederationPushEntry{AdminID: "adm_1", TargetOrgID: "org_2", AssignmentsCount: 1, DurationMs: 7}) || got.Results[1].Error == "" {
		t.Errorf("push not decoded: %#v", got)
	}
}

func TestFederationStatusDecodesItsSyncs(t *testing.T) {
	c := newShapeClient(t, "GET", "/api/v1/permissions/federation/groups/grp_1/status",
		`{"group":{"id":"grp_1","name":"Apps","ownerOrgId":"org_1","createdAt":"2026-04-04T00:00:00.000Z"},"members":[],"recentSyncs":[{"id":"s1","groupId":"grp_1","organizationId":"org_2","direction":"push","status":"failed","modulesCount":null,"adminsCount":1,"durationMs":null,"error":"Error: x","createdAt":"2026-12-25T00:00:00.000Z"}]}`)
	got, err := c.Permissions.GetFederationStatus("grp_1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.RecentSyncs) != 1 {
		t.Fatalf("syncs not decoded: %#v", got)
	}
	sync := got.RecentSyncs[0]
	if sync.OrganizationID != "org_2" || sync.Direction != "push" || sync.ModulesCount != nil || sync.AdminsCount == nil || *sync.AdminsCount != 1 ||
		sync.Error != "Error: x" || sync.CreatedAt == "" {
		t.Errorf("sync not decoded: %#v", sync)
	}
}

func TestFederationGroupListAndMemberRemoval(t *testing.T) {
	list, err := newShapeClient(t, "GET", "/api/v1/permissions/federation/groups", `[{"id":"grp_1","name":"Apps","ownerOrgId":"org_1","createdAt":"2026-04-04T00:00:00.000Z"}]`).
		Permissions.ListFederationGroups()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(list.Groups) != 1 || list.Groups[0].ID != "grp_1" {
		t.Errorf("groups not decoded: %#v", list)
	}
	removed, err := newShapeClient(t, "DELETE", "/api/v1/permissions/federation/groups/grp_1/members", `{"removed":true}`).
		Permissions.RemoveFederationMember("grp_1", "org_2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !removed.Removed {
		t.Errorf("removal not decoded: %#v", removed)
	}
}

func TestRoleListsAreBareArrays(t *testing.T) {
	roles, err := newShapeClient(t, "GET", "/api/v1/permissions/roles", `[{"id":"role_1","name":"Editor","model":"FULL"}]`).Permissions.ListRoles()
	if err != nil {
		t.Fatalf("ListRoles: %v", err)
	}
	if len(roles.Roles) != 1 || roles.Roles[0].Name != "Editor" {
		t.Errorf("roles not decoded: %#v", roles)
	}
	caps, err := newShapeClient(t, "GET", "/api/v1/permissions/roles/role_1/capabilities", `["docs:read"]`).Permissions.GetRoleCapabilities("role_1")
	if err != nil {
		t.Fatalf("GetRoleCapabilities: %v", err)
	}
	if caps.RoleID != "role_1" || len(caps.Capabilities) != 1 || caps.Capabilities[0] != "docs:read" {
		t.Errorf("capabilities not decoded: %#v", caps)
	}
	mods, err := newShapeClient(t, "GET", "/api/v1/permissions/roles/role_1/modules", `[{"moduleId":"docs","actions":["READ"]}]`).Permissions.GetRoleModulePermissions("role_1")
	if err != nil {
		t.Fatalf("GetRoleModulePermissions: %v", err)
	}
	if mods.RoleID != "role_1" || len(mods.Modules) != 1 || mods.Modules[0].ModuleID != "docs" || mods.Modules[0].Actions[0] != "READ" {
		t.Errorf("modules not decoded: %#v", mods)
	}
	none, err := newShapeClient(t, "GET", "/api/v1/permissions/roles/role_1/capabilities", `[]`).Permissions.GetRoleCapabilities("role_1")
	if err != nil || none.Capabilities == nil || len(none.Capabilities) != 0 {
		t.Errorf("empty list: %#v, %v", none, err)
	}
}

func TestModulesCarryTheirPaths(t *testing.T) {
	list, err := newShapeClient(t, "GET", "/api/v1/permissions/modules",
		`{"modules":[{"key":"docs","name":"Docs","description":"","category":"app","actions":["READ"],"paths":["docs"]}]}`).Permissions.ListModules()
	if err != nil {
		t.Fatalf("ListModules: %v", err)
	}
	if len(list.Modules) != 1 || len(list.Modules[0].Paths) != 1 || list.Modules[0].Paths[0] != "docs" {
		t.Errorf("paths not decoded: %#v", list)
	}
	one, err := newShapeClient(t, "POST", "/api/v1/permissions/modules",
		`{"message":"Module registered","module":{"id":"docs","app":"app","name":"Docs","description":"All","paths":["docs"]}}`).
		Permissions.RegisterModule(map[string]interface{}{"id": "docs"})
	if err != nil {
		t.Fatalf("RegisterModule: %v", err)
	}
	if one.Key != "docs" || one.Category != "app" || one.Description != "All" || len(one.Paths) != 1 {
		t.Errorf("registered module not decoded: %#v", one)
	}
}

func TestRelationshipsDecodeTuplesPageAndMessage(t *testing.T) {
	page, err := newShapeClient(t, "GET", "/api/v1/permissions/relationships",
		`{"relationships":[{"id":"r1","objectNamespace":"folder","objectId":"f1","relation":"viewer","subjectNamespace":"team","subjectId":"t1","subjectRelation":"member"}],"pagination":{"limit":1,"offset":0,"hasMore":true,"nextOffset":1}}`).
		Permissions.ListRelationships(nil)
	if err != nil {
		t.Fatalf("ListRelationships: %v", err)
	}
	if len(page.Relationships) != 1 {
		t.Fatalf("relationships not decoded: %#v", page)
	}
	r := page.Relationships[0]
	if r.ObjectNamespace != "folder" || r.SubjectNamespace != "team" || r.SubjectRelation == nil || *r.SubjectRelation != "member" {
		t.Errorf("tuple not decoded: %#v", r)
	}
	if !page.Pagination.HasMore || page.Pagination.NextOffset == nil || *page.Pagination.NextOffset != 1 {
		t.Errorf("page not decoded: %#v", page.Pagination)
	}
	done, err := newShapeClient(t, "POST", "/api/v1/permissions/relationships", `{"message":"1 operations processed"}`).
		Permissions.UpdateRelationships([]map[string]interface{}{{"action": "WRITE"}})
	if err != nil || done.Message != "1 operations processed" {
		t.Errorf("update not decoded: %#v, %v", done, err)
	}
}

func TestResolveCarriesModuleConditions(t *testing.T) {
	got, err := newShapeClient(t, "GET", "/api/v1/permissions/resolve/adm_1",
		`{"adminId":"adm_1","capabilities":[],"permissions":[{"moduleId":"docs","actions":["READ"],"conditions":[{"id":"c1","condition":{"field":"resource.status","operator":"equals","value":"draft"},"effect":"GRANT"}]}],"ttl":60}`).
		Permissions.Resolve("adm_1")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(got.Permissions) != 1 || len(got.Permissions[0].Conditions) != 1 {
		t.Fatalf("conditions not decoded: %#v", got)
	}
	if c := got.Permissions[0].Conditions[0]; c.Effect != "GRANT" || c.Condition["field"] != "resource.status" {
		t.Errorf("condition not decoded: %#v", c)
	}
}

// The two setters are answered {"success": true} alone, so they return the list that was sent.
func TestRoleSettersReturnWhatWasSent(t *testing.T) {
	for _, path := range []string{"capabilities", "modules"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "PUT" || r.URL.Path != "/api/v1/permissions/roles/role_1/"+path {
				t.Errorf("sent %s %s", r.Method, r.URL.Path)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true}`))
		}))
		c := NewClient(ClientConfig{APIKey: "pxk_test_x", BaseURL: srv.URL})
		if path == "capabilities" {
			got, err := c.Permissions.SetRoleCapabilities("role_1", []string{"docs:read"})
			if err != nil || got.RoleID != "role_1" || len(got.Capabilities) != 1 || got.Capabilities[0] != "docs:read" {
				t.Errorf("capabilities: %#v, %v", got, err)
			}
		} else {
			got, err := c.Permissions.SetRoleModulePermissions("role_1", []map[string]interface{}{{"moduleId": "docs", "actions": []string{"READ"}}})
			if err != nil || got.RoleID != "role_1" || len(got.Modules) != 1 || got.Modules[0].ModuleID != "docs" || got.Modules[0].Actions[0] != "READ" {
				t.Errorf("modules: %#v, %v", got, err)
			}
		}
		srv.Close()
	}
}
