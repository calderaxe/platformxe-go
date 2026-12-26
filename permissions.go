// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
//
// CHANGELOG (2026-12-21, v1.21.0 pending, platformxe#120):
// - ListModules documents what it returns: the key's organization's modules
//   (and legacy unowned ones), never PlatformXe's internal admin modules.
// CHANGELOG (2026-12-25, v1.23.0 pending):
// - CheckWithAttributes: the attributes policy conditions read.
// - ListChangeLogs decodes the answer, {logs, pagination}; it read fields the
//   API never sent, so the list was always empty. from and to are applied.
// - GetAuditLogs, ExportAudit and ShadowCheck decode theirs, for the same reason.
// - So do ListFederationGroups, RemoveFederationMember, PullFederationModules,
//   PushFederationPermissions and GetFederationStatus. The list and the push
//   failed on every call.
// - So do ListRoles, GetRoleCapabilities, GetRoleModulePermissions (each failed
//   to decode a list), RegisterModule, ListRelationships and
//   UpdateRelationships.
// - SetRoleCapabilities and SetRoleModulePermissions return the list sent; the
//   API answers success alone, so both held an empty result.
// - Every id in a path is escaped (fillPath), and "." and ".." are refused.
// - The lists refuse an empty filter before sending it.
// - PushFederationPermissions is sent once (only a 429 is sent again).
// CHANGELOG (2026-12-25, v1.24.0 pending): the roles a member accepts from a
// federation group: AcceptFederationMembershipWithRoles,
// GetFederationAcceptedRoles, SetFederationAcceptedRoles and
// AcceptAnyFederationRole. A push replaces and takes back what the group gave.
// Accepting, and reading the accepted roles, never fail open.
// ListAssignments, GetAssignment, SetAssignment and DeleteAssignment: who holds
// which role. A push waits at least 65 s.
// =============================================================================

package platformxe

import (
	"encoding/json"
	"fmt"
	"net/url"
)

// PermissionsService handles permission checks, roles, policies, relationships,
// modules, audit, and federation operations.
type PermissionsService struct {
	client *Client
}

// CheckAttributes are what policy conditions read: resource.*, actor.* and
// context.*. actor.id is always the person checked, whatever Actor holds.
type CheckAttributes struct {
	Resource map[string]interface{}
	Actor    map[string]interface{}
	Context  map[string]interface{}
}

// refuseEmptyFilters refuses a filter with no value before anything is sent, as
// the API does (400): it would read as no filter, and answer everything.
func refuseEmptyFilters(params map[string]string) error {
	for name, value := range params {
		if value == "" {
			return fmt.Errorf("platformxe: %s is empty: leave it out for no filter", name)
		}
	}
	return nil
}

// Check performs a single permission check, without attributes. A policy that
// tests a resource, actor or context attribute needs CheckWithAttributes.
func (s *PermissionsService) Check(adminID, path, action string) (*PermissionCheckResult, error) {
	return s.CheckWithAttributes(adminID, path, action, CheckAttributes{})
}

// CheckWithAttributes performs a single permission check with the attributes
// that policy conditions read.
func (s *PermissionsService) CheckWithAttributes(adminID, path, action string, attributes CheckAttributes) (*PermissionCheckResult, error) {
	body := map[string]interface{}{"adminId": adminID, "path": path, "action": action}
	for name, value := range map[string]map[string]interface{}{
		"resource": attributes.Resource, "actor": attributes.Actor, "context": attributes.Context,
	} {
		if value != nil {
			body[name] = value
		}
	}
	var result PermissionCheckResult
	err := s.client.doRequestTyped("POST", "/api/v1/permissions/check", body, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// CheckBatch performs multiple permission checks in a single request.
//
// The route answers a bare array (in request order). Before v1.11.0 this
// decoded the response as {"results": [...]}, so Results was always empty;
// it now reads the array, and still reads an object with "results".
func (s *PermissionsService) CheckBatch(checks []map[string]interface{}) (*BatchCheckResponse, error) {
	raw, err := s.client.doRequestOpts("POST", "/api/v1/permissions/check-batch", map[string]interface{}{"checks": checks}, nil, nil, callOptions{})
	if err != nil {
		return nil, err
	}
	var result BatchCheckResponse
	var source interface{} = raw
	target := interface{}(&result)
	if list, ok := raw["data"].([]interface{}); ok {
		source = list
		target = &result.Results
	}
	jsonBytes, err := json.Marshal(source)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal response: %w", err)
	}
	if err := json.Unmarshal(jsonBytes, target); err != nil {
		return nil, err
	}
	return &result, nil
}

// Resolve returns the resolved permission set for an admin. It does not hold
// resource policies or relationships, and a module's Conditions are for the
// caller to apply: use Check for a decision that counts them all.
func (s *PermissionsService) Resolve(adminID string) (*ResolvedCapabilities, error) {
	var result ResolvedCapabilities
	err := s.client.doRequestTyped("GET", fillPath("/api/v1/permissions/resolve/{adminId}", adminID), nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// ListRoles returns all roles for the organization.
func (s *PermissionsService) ListRoles() (*RoleListResponse, error) {
	result := RoleListResponse{Roles: []PermissionRole{}}
	err := s.client.doRequestTypedArray("GET", "/api/v1/permissions/roles", nil, nil, &result.Roles)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// CreateRole creates a new role.
func (s *PermissionsService) CreateRole(name, description, model string) (*PermissionRole, error) {
	var result PermissionRole
	err := s.client.doRequestTyped("POST", "/api/v1/permissions/roles", map[string]interface{}{
		"name": name, "description": description, "model": model,
	}, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// GetRole returns a single role by ID.
func (s *PermissionsService) GetRole(roleID string) (*PermissionRole, error) {
	var result PermissionRole
	err := s.client.doRequestTyped("GET", fillPath("/api/v1/permissions/roles/{id}", roleID), nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// UpdateRole updates a role by ID.
func (s *PermissionsService) UpdateRole(roleID string, updates map[string]interface{}) (*PermissionRole, error) {
	var result PermissionRole
	err := s.client.doRequestTyped("PATCH", fillPath("/api/v1/permissions/roles/{id}", roleID), updates, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// DeleteRole deletes a role by ID.
func (s *PermissionsService) DeleteRole(roleID string) (*DeleteResult, error) {
	var result DeleteResult
	err := s.client.doRequestTyped("DELETE", fillPath("/api/v1/permissions/roles/{id}", roleID), nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// GetRoleCapabilities returns capabilities for a role (Simple model).
func (s *PermissionsService) GetRoleCapabilities(roleID string) (*RoleCapabilities, error) {
	result := RoleCapabilities{RoleID: roleID, Capabilities: []string{}}
	err := s.client.doRequestTypedArray("GET", fillPath("/api/v1/permissions/roles/{id}/capabilities", roleID), nil, nil, &result.Capabilities)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// SetRoleCapabilities replaces the capabilities of a role (Simple model). The
// API answers success alone, so the list returned is the one that was sent.
func (s *PermissionsService) SetRoleCapabilities(roleID string, capabilities []string) (*RoleCapabilities, error) {
	_, err := s.client.doRequest("PUT", fillPath("/api/v1/permissions/roles/{id}/capabilities", roleID), map[string]interface{}{"capabilities": capabilities}, nil)
	if err != nil {
		return nil, err
	}
	return &RoleCapabilities{RoleID: roleID, Capabilities: capabilities}, nil
}

// GetRoleModulePermissions returns module permissions for a role (Full model).
func (s *PermissionsService) GetRoleModulePermissions(roleID string) (*RoleModulePermissions, error) {
	result := RoleModulePermissions{RoleID: roleID, Modules: []ModulePermission{}}
	err := s.client.doRequestTypedArray("GET", fillPath("/api/v1/permissions/roles/{id}/modules", roleID), nil, nil, &result.Modules)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// SetRoleModulePermissions replaces the module permissions of a role (Full
// model). Each entry is a moduleId and its actions; any other field is refused
// (400). The API answers success alone, so the list returned is the one sent.
func (s *PermissionsService) SetRoleModulePermissions(roleID string, modules []map[string]interface{}) (*RoleModulePermissions, error) {
	_, err := s.client.doRequest("PUT", fillPath("/api/v1/permissions/roles/{id}/modules", roleID), map[string]interface{}{"modules": modules}, nil)
	if err != nil {
		return nil, err
	}
	sent, err := json.Marshal(modules)
	if err != nil {
		return nil, err
	}
	result := RoleModulePermissions{RoleID: roleID}
	if err := json.Unmarshal(sent, &result.Modules); err != nil {
		return nil, err
	}
	return &result, nil
}

// ListOverrides returns admin-level permission overrides. The API answers a
// bare array; it is wrapped in OverrideListResponse.Overrides.
func (s *PermissionsService) ListOverrides(adminID string) (*OverrideListResponse, error) {
	var overrides []PermissionOverride
	err := s.client.doRequestTypedArray("GET", fillPath("/api/v1/permissions/overrides/{adminId}", adminID), nil, nil, &overrides)
	if err != nil {
		return nil, err
	}
	if overrides == nil {
		overrides = []PermissionOverride{}
	}
	return &OverrideListResponse{Overrides: overrides}, nil
}

// CreateOverride creates or replaces the one permission override for
// (adminId, path, action). The API answers 201 on create and 200 when it
// replaced the existing override; a GRANT over a live DENY is refused with
// 409 OVERRIDE_DENY_ACTIVE unless input carries "replace": true. A DENY over
// a live DENY keeps the later expiry (no expiry wins). "path" names one path:
// a "*" is refused (400), and a DENY already covers every path below its own.
// A GRANT below another live DENY is refused the same way, "replace" or not.
// "expiresAt" is a time with its zone, in the future.
func (s *PermissionsService) CreateOverride(input map[string]interface{}) (*PermissionOverride, error) {
	var result PermissionOverride
	err := s.client.doRequestTyped("POST", "/api/v1/permissions/overrides", input, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// ListAssignments returns a page of who holds a role in this organization, by
// person.
//
// params: roleId (only those who hold it), limit (default 50, at most 200),
// offset. Read on with offset = *Pagination.NextOffset while
// Pagination.HasMore.
func (s *PermissionsService) ListAssignments(params map[string]string) (*RoleAssignmentListResponse, error) {
	if err := refuseEmptyFilters(params); err != nil {
		return nil, err
	}
	var result RoleAssignmentListResponse
	err := s.client.doRequestTyped("GET", "/api/v1/permissions/assignments", nil, params, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// GetAssignment returns the role a person holds. A person who holds none is a
// 404 NOT_FOUND.
func (s *PermissionsService) GetAssignment(adminID string) (*RoleAssignment, error) {
	var result RoleAssignment
	err := s.client.doRequestTyped("GET", fillPath("/api/v1/permissions/assignments/{adminId}", adminID), nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// SetAssignment gives a person one of this organization's roles, in place of
// the one they hold: a person holds one. Sent again, it changes nothing. The
// role is this organization's own from then on, also when a federation group
// had given it: a push leaves it alone. reason goes to the change log; "" for
// none. A failure is an error with FailOpen too.
func (s *PermissionsService) SetAssignment(adminID, roleID, reason string) (*RoleAssignment, error) {
	body := map[string]interface{}{"roleId": roleID}
	if reason != "" {
		body["reason"] = reason
	}
	var result RoleAssignment
	err := s.client.doRequestTypedOpts("PUT", fillPath("/api/v1/permissions/assignments/{adminId}", adminID), body, nil, nil, callOptions{noFailOpen: true}, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// DeleteAssignment takes a person's role away, whoever gave it. Deleted is
// false when they held none. One a federation group gave comes back with the
// next push that names the person: to keep it from them, give them a role of
// this organization's own. Taking it off the accepted roles takes it from
// everyone. reason goes to the change log; "" for none. A
// failure is an error with FailOpen too.
func (s *PermissionsService) DeleteAssignment(adminID, reason string) (*DeleteResult, error) {
	var body interface{}
	if reason != "" {
		body = map[string]interface{}{"reason": reason}
	}
	var result DeleteResult
	err := s.client.doRequestTypedOpts("DELETE", fillPath("/api/v1/permissions/assignments/{adminId}", adminID), body, nil, nil, callOptions{noFailOpen: true}, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// DeleteOverride removes a permission override.
func (s *PermissionsService) DeleteOverride(overrideID string) (*DeleteResult, error) {
	var result DeleteResult
	err := s.client.doRequestTyped("DELETE", fillPath("/api/v1/permissions/overrides/remove/{id}", overrideID), nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// ListPolicies returns all resource policies.
func (s *PermissionsService) ListPolicies() (*PolicyListResponse, error) {
	var result PolicyListResponse
	err := s.client.doRequestTyped("GET", "/api/v1/permissions/policies", nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// CreatePolicy creates a new resource policy.
func (s *PermissionsService) CreatePolicy(input map[string]interface{}) (*ResourcePolicy, error) {
	var result ResourcePolicy
	err := s.client.doRequestTyped("POST", "/api/v1/permissions/policies", input, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// UpdatePolicy updates a resource policy.
func (s *PermissionsService) UpdatePolicy(policyID string, updates map[string]interface{}) (*ResourcePolicy, error) {
	var result ResourcePolicy
	err := s.client.doRequestTyped("PATCH", fillPath("/api/v1/permissions/policies/{id}", policyID), updates, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// DeletePolicy deletes a resource policy.
func (s *PermissionsService) DeletePolicy(policyID string) (*DeleteResult, error) {
	var result DeleteResult
	err := s.client.doRequestTyped("DELETE", fillPath("/api/v1/permissions/policies/{id}", policyID), nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// ListRelationships returns a page of ReBAC relationships, newest first.
//
// params: objectNamespace, objectId, subjectNamespace, subjectId, relation,
// limit (default 50, at most 100), offset. Read on with
// offset = *Pagination.NextOffset while Pagination.HasMore.
func (s *PermissionsService) ListRelationships(params map[string]string) (*RelationshipListResponse, error) {
	if err := refuseEmptyFilters(params); err != nil {
		return nil, err
	}
	var result RelationshipListResponse
	err := s.client.doRequestTyped("GET", "/api/v1/permissions/relationships", nil, params, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// UpdateRelationships writes or removes ReBAC relationship tuples. Each
// operation is {"action": "WRITE" or "DELETE", "tuple": {...}}.
func (s *PermissionsService) UpdateRelationships(operations []map[string]interface{}) (*RelationshipUpdateResult, error) {
	var result RelationshipUpdateResult
	err := s.client.doRequestTyped("POST", "/api/v1/permissions/relationships", operations, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// RegisterModule registers or updates a permission module. Its id is kept as
// sent; a new one that differs only in case from another of yours is refused
// (409). A check on a FULL role matches it as registered, or all in lower case.
func (s *PermissionsService) RegisterModule(input map[string]interface{}) (*PermissionModule, error) {
	var result struct {
		Module struct {
			ID          string   `json:"id"`
			App         string   `json:"app"`
			Name        string   `json:"name"`
			Description string   `json:"description"`
			Paths       []string `json:"paths"`
		} `json:"module"`
	}
	err := s.client.doRequestTyped("POST", "/api/v1/permissions/modules", input, nil, &result)
	if err != nil {
		return nil, err
	}
	m := result.Module
	return &PermissionModule{Key: m.ID, Name: m.Name, Description: m.Description, Category: m.App, Paths: m.Paths}, nil
}

// ListModules returns the permission modules your organization registered, plus
// legacy modules with no owner (GET /api/v1/permissions/modules). Each entry is
// { key, name, description, category, actions, paths }: category is the
// registering app, paths its registered paths and actions the six that a role
// may be given on it.
func (s *PermissionsService) ListModules() (*ModuleListResponse, error) {
	var result ModuleListResponse
	err := s.client.doRequestTyped("GET", "/api/v1/permissions/modules", nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// GetAuditLogs returns a page of permission decisions, newest first.
//
// params: adminId, path, action, allowed ("true" or "false"), from and to
// (ISO 8601), limit (default 20, at most 200), page (from 1). Ask for the next
// page while Pagination.HasMore.
func (s *PermissionsService) GetAuditLogs(params map[string]string) (*AuditLogListResponse, error) {
	if err := refuseEmptyFilters(params); err != nil {
		return nil, err
	}
	var result AuditLogListResponse
	err := s.client.doRequestTyped("GET", "/api/v1/permissions/audit", nil, params, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// ListChangeLogs returns a page of the permission change log, newest first.
//
// params: entityType (role, capability, module, override, policy,
// assignment, relationship, module_registration, federation_membership),
// entityId, changedBy,
// from and to (ISO 8601), limit (default 50, at most 200), offset.
// Read on with offset = *Pagination.NextOffset while Pagination.HasMore.
func (s *PermissionsService) ListChangeLogs(params map[string]string) (*ChangeLogListResponse, error) {
	if err := refuseEmptyFilters(params); err != nil {
		return nil, err
	}
	var result ChangeLogListResponse
	err := s.client.doRequestTyped("GET", "/api/v1/permissions/audit/changes", nil, params, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// ExportAudit exports decisions and changes together.
//
// params: from and to (ISO 8601), limit (default and at most 10,000 of each),
// offset. Read on with offset = *Pagination.NextOffset while Pagination.HasMore.
func (s *PermissionsService) ExportAudit(params map[string]string) (*AuditExportResult, error) {
	if err := refuseEmptyFilters(params); err != nil {
		return nil, err
	}
	var result AuditExportResult
	err := s.client.doRequestTyped("GET", "/api/v1/permissions/audit/export", nil, params, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// ShadowCheck performs a shadow permission check for testing policy changes.
func (s *PermissionsService) ShadowCheck(input map[string]interface{}) (*ShadowCheckResult, error) {
	var result ShadowCheckResult
	err := s.client.doRequestTyped("POST", "/api/v1/permissions/shadow-check", input, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// --- Federation ---

// CreateFederationGroup creates a new federation group.
func (s *PermissionsService) CreateFederationGroup(name string) (*FederationGroup, error) {
	var result FederationGroup
	err := s.client.doRequestTyped("POST", "/api/v1/permissions/federation/groups", map[string]interface{}{"name": name}, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// ListFederationGroups returns the federation groups this organization owns,
// without their members (GetFederationGroup has them).
func (s *PermissionsService) ListFederationGroups() (*FederationGroupListResponse, error) {
	result := FederationGroupListResponse{Groups: []FederationGroup{}}
	err := s.client.doRequestTypedArray("GET", "/api/v1/permissions/federation/groups", nil, nil, &result.Groups)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// GetFederationGroup returns a federation group by ID.
func (s *PermissionsService) GetFederationGroup(groupID string) (*FederationGroup, error) {
	var result FederationGroup
	err := s.client.doRequestTyped("GET", fillPath("/api/v1/permissions/federation/groups/{id}", groupID), nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// DeleteFederationGroup deletes a federation group.
func (s *PermissionsService) DeleteFederationGroup(groupID string) (*DeleteResult, error) {
	var result DeleteResult
	err := s.client.doRequestTyped("DELETE", fillPath("/api/v1/permissions/federation/groups/{id}", groupID), nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// AddFederationMember invites an organization into a federation group.
// Only the group owner may invite. The membership is created with
// Status "INVITED": the invited organization must call
// AcceptFederationMembership with its own API key before any pull or push
// reaches it.
func (s *PermissionsService) AddFederationMember(groupID string, input map[string]interface{}) (*FederationMemberResult, error) {
	var result FederationMemberResult
	err := s.client.doRequestTyped("POST", fillPath("/api/v1/permissions/federation/groups/{id}/members", groupID), input, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// AcceptFederationMembership accepts this organization's invitation to a
// federation group. Call it with the invited organization's own API key — the
// caller's organization is the one accepted. The returned membership is ACTIVE.
// The group may give any role in it: AcceptFederationMembershipWithRoles names
// those it may. A failure is an error with FailOpen too.
func (s *PermissionsService) AcceptFederationMembership(groupID string) (*FederationMemberResult, error) {
	return s.acceptFederationMembership(groupID, map[string]interface{}{})
}

// AcceptFederationMembershipWithRoles is AcceptFederationMembership with the
// names of the roles the group may give in this organization, compared exactly.
// With an empty or nil list it may give none. A failure is an error with
// FailOpen too.
func (s *PermissionsService) AcceptFederationMembershipWithRoles(groupID string, acceptedRoles []string) (*FederationMemberResult, error) {
	return s.acceptFederationMembership(groupID, map[string]interface{}{"acceptedRoles": namedRoles(acceptedRoles)})
}

// namedRoles never answers nil: null would mean any role.
func namedRoles(names []string) []string {
	if names == nil {
		return []string{}
	}
	return names
}

func (s *PermissionsService) acceptFederationMembership(groupID string, body map[string]interface{}) (*FederationMemberResult, error) {
	var result FederationMemberResult
	err := s.client.doRequestTypedOpts("POST", fillPath("/api/v1/permissions/federation/groups/{id}/members/accept", groupID), body, nil, nil, callOptions{noFailOpen: true}, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// GetFederationAcceptedRoles returns the roles this organization accepts from
// the group. A failure is an error with FailOpen too: an empty answer would read
// as any role.
func (s *PermissionsService) GetFederationAcceptedRoles(groupID string) (*FederationAcceptedRoles, error) {
	var result FederationAcceptedRoles
	err := s.client.doRequestTypedOpts("GET", fillPath("/api/v1/permissions/federation/groups/{id}/members/accepted-roles", groupID), nil, nil, nil, callOptions{noFailOpen: true}, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// SetFederationAcceptedRoles names the roles this organization accepts from the
// group, compared exactly. With an empty or nil list it accepts none;
// AcceptAnyFederationRole accepts any. Only the member itself can choose, never
// the owner. A role the group gave that is no longer accepted is taken back at
// once (TakenBack says from how many people); one that becomes accepted is
// given by the next push. A failure is an error with FailOpen too: the choice
// may not have changed.
func (s *PermissionsService) SetFederationAcceptedRoles(groupID string, acceptedRoles []string) (*FederationAcceptedRolesChange, error) {
	return s.setFederationAcceptedRoles(groupID, namedRoles(acceptedRoles))
}

// AcceptAnyFederationRole lets the group give any role in this organization.
func (s *PermissionsService) AcceptAnyFederationRole(groupID string) (*FederationAcceptedRolesChange, error) {
	return s.setFederationAcceptedRoles(groupID, nil)
}

func (s *PermissionsService) setFederationAcceptedRoles(groupID string, acceptedRoles []string) (*FederationAcceptedRolesChange, error) {
	var result FederationAcceptedRolesChange
	err := s.client.doRequestTypedOpts("PUT", fillPath("/api/v1/permissions/federation/groups/{id}/members/accepted-roles", groupID), map[string]interface{}{"acceptedRoles": acceptedRoles}, nil, nil, callOptions{noFailOpen: true}, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// RemoveFederationMember removes a membership from a federation group. The
// owner may remove any member; any other organization may pass its own orgID
// to leave the group or decline an invitation.
func (s *PermissionsService) RemoveFederationMember(groupID, orgID string) (*FederationRemoveResult, error) {
	var result FederationRemoveResult
	err := s.client.doRequestTyped("DELETE", fillPath("/api/v1/permissions/federation/groups/{id}/members", groupID)+"?organizationId="+url.QueryEscape(orgID), nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// PullFederationModules counts and logs the modules registered in targetOrgID,
// or in every accepted member when it is empty. It copies nothing.
func (s *PermissionsService) PullFederationModules(groupID string, targetOrgID string) (*FederationPullResult, error) {
	body := map[string]interface{}{}
	if targetOrgID != "" {
		body["targetOrgId"] = targetOrgID
	}
	path := fillPath("/api/v1/permissions/federation/groups/{id}/pull", groupID)
	// One member answers an object, every member a list.
	result := FederationPullResult{Results: []FederationPullEntry{}}
	if targetOrgID == "" {
		if err := s.client.doRequestTypedArray("POST", path, body, nil, &result.Results); err != nil {
			return nil, err
		}
		return &result, nil
	}
	var one FederationPullEntry
	if err := s.client.doRequestTyped("POST", path, body, nil, &one); err != nil {
		return nil, err
	}
	result.Results = append(result.Results, one)
	return &result, nil
}

// PushFederationPermissions mirrors people's roles, in targetOrgID or in every
// accepted member when it is empty: each gets the member's role with the name
// of the one they hold in the group owner. One the group gave before is
// replaced, or taken back when they hold none any more (AssignmentsCount 0). A
// role this group did not give is left alone, and the entry says so
// (ROLE_ALREADY_HELD, ROLE_NOT_FROM_GROUP). People who are not named are not
// touched. It never gives a system role, nor one the member does not
// accept (ROLE_NOT_ACCEPTED). A member that has no role of the name gets one
// with no permissions (RoleCreated). It takes at most 50 people. A person who is refused has
// Error on their entry, and the others are still pushed. It waits at least
// 65 s, and no answer is an error with FailOpen too. After a timeout or a
// 5xx it is not sent again, because it may have been applied: look at
// GetFederationStatus first.
func (s *PermissionsService) PushFederationPermissions(groupID string, adminIDs []string, targetOrgID string) (*FederationPushResult, error) {
	body := map[string]interface{}{"adminIds": adminIDs}
	if targetOrgID != "" {
		body["targetOrgId"] = targetOrgID
	}
	opts := s.client.federationCallOptions()
	opts.rateLimitRetriesOnly = true
	result := FederationPushResult{Results: []FederationPushEntry{}}
	err := s.client.doRequestTypedArrayOpts("POST", fillPath("/api/v1/permissions/federation/groups/{id}/push", groupID), body, nil, opts, &result.Results)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// GetFederationStatus returns the sync status of a federation group.
func (s *PermissionsService) GetFederationStatus(groupID string) (*FederationStatusResult, error) {
	var result FederationStatusResult
	err := s.client.doRequestTyped("GET", fillPath("/api/v1/permissions/federation/groups/{id}/status", groupID), nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}
