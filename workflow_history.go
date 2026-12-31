// =============================================================================
// © 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-29, v1.29.0 pending, platformxe#37): Initial.
// Workflows.ListHistory (GET /api/v1/workflows/{id}/history): what changed on a
// trigger, and who changed it.
// CHANGELOG (2026-12-30, v1.31.0 pending, platformxe#37): WorkflowHistoryOptions.CustomerRef.
// =============================================================================

package platformxe

import "strconv"

const workflowHistoryPath = "/api/v1/workflows/{id}/history"

// WorkflowTriggerChangeAction says what a change did. A later API may answer others.
type WorkflowTriggerChangeAction string

const (
	WorkflowTriggerCreated     WorkflowTriggerChangeAction = "CREATED"
	WorkflowTriggerChanged     WorkflowTriggerChangeAction = "CHANGED"
	WorkflowTriggerSwitchedOn  WorkflowTriggerChangeAction = "SWITCHED_ON"
	WorkflowTriggerSwitchedOff WorkflowTriggerChangeAction = "SWITCHED_OFF"
	WorkflowTriggerDeleted     WorkflowTriggerChangeAction = "DELETED"
)

// WorkflowTriggerChangedBy is who made a change.
type WorkflowTriggerChangedBy struct {
	// Type is API_KEY, MEMBER (a person, in the portal) or PLATFORMXE (PlatformXe itself, or its support).
	Type string `json:"type"`
	// Name is the key's name now; nil once the key no longer exists, and for PLATFORMXE.
	Name *string `json:"name"`
}

// WorkflowTriggerChange is one change to a trigger.
type WorkflowTriggerChange struct {
	// Version counts the changes of the trigger from 1, the first on record.
	Version int                         `json:"version"`
	Action  WorkflowTriggerChangeAction `json:"action"`
	// ChangedFields are the settings that changed, by the names Update takes, never
	// their values. Empty for CREATED.
	ChangedFields []string `json:"changedFields"`
	// IsActive says whether the trigger was on after the change.
	IsActive bool `json:"isActive"`
	// DisabledReason says why it was off; nil when it was on, or a key switched it off.
	DisabledReason *string                  `json:"disabledReason"`
	ChangedBy      WorkflowTriggerChangedBy `json:"changedBy"`
	ChangedAt      string                   `json:"changedAt"`
}

// WorkflowHistoryOptions pages ListHistory. A zero value is left out.
type WorkflowHistoryOptions struct {
	// Cursor is the last answer's NextCursor.
	Cursor string
	// Limit is the page size, 1 to 100; 20 when 0.
	Limit int
	// CustomerRef answers only for a trigger of that customer of yours; nil for any of yours.
	CustomerRef *string
}

// WorkflowHistory is a page of changes, newest first.
type WorkflowHistory struct {
	Changes []WorkflowTriggerChange `json:"changes"`
	// NextCursor is nil on the last page.
	NextCursor *string `json:"nextCursor"`
}

// ListHistory lists the changes to one trigger, newest first (GET
// /api/v1/workflows/{id}/history). A trigger older than this history has only the
// changes made since, and a change is kept for 365 days. A trigger that is not yours
// is a 404 NOT_FOUND *APIError.
func (s *WorkflowsService) ListHistory(id string, opts *WorkflowHistoryOptions) (*WorkflowHistory, error) {
	if id == "" {
		return nil, ErrWorkflowIDRequired
	}
	params := map[string]string{}
	if opts != nil {
		if opts.Cursor != "" {
			params["cursor"] = opts.Cursor
		}
		if opts.Limit != 0 {
			params["limit"] = strconv.Itoa(opts.Limit)
		}
		if err := addCustomerRef(params, opts.CustomerRef); err != nil {
			return nil, err
		}
	}
	var result WorkflowHistory
	if err := s.client.doRequestTyped("GET", fillPath(workflowHistoryPath, id), nil, params, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
