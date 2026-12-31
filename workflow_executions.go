// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-28, v1.29.0 pending, platformxe#37): Initial.
// Workflows.ListExecutions and GetExecution (GET /api/v1/workflows/executions,
// and with an id): your runs, and why one did not complete.
// 2026-12-29 (v1.29.0 pending, platformxe#37): RetryExecution (POST
// /api/v1/workflows/executions/{id}/retry), and why a run is not retried.
// 2026-12-29 (v1.29.0 pending, platformxe#37): what your app answered to an
// APP_ACTION (Outcome, Recipients, Detail), WillRetry, and its reason codes.
// 2026-12-30 (v1.31.0 pending, platformxe#37): CustomerRef on a run and on
// WorkflowExecutionListOptions; GetExecution and RetryExecution take a customerRef.
// 2026-12-31 (v1.35.0 pending, platformxe#37): why an EMIT_CUSTOM_EVENT did not send.
// =============================================================================

package platformxe

import (
	"errors"
	"strconv"
)

// Your runs, and one of them; fillPath path-escapes the id.
const (
	workflowExecutionsPath     = "/api/v1/workflows/executions"
	workflowExecutionByIDPath  = "/api/v1/workflows/executions/{id}"
	workflowExecutionRetryPath = "/api/v1/workflows/executions/{id}/retry"
)

// ErrWorkflowExecutionIDRequired is returned before any request when a run's id is empty.
var ErrWorkflowExecutionIDRequired = errors.New("platformxe: workflow execution id is required")

// WorkflowExecutionStatus is how a run stands.
type WorkflowExecutionStatus string

const (
	WorkflowExecutionPending   WorkflowExecutionStatus = "PENDING"
	WorkflowExecutionRunning   WorkflowExecutionStatus = "RUNNING"
	WorkflowExecutionCompleted WorkflowExecutionStatus = "COMPLETED"
	// WorkflowExecutionPartial: some of its actions did not complete.
	WorkflowExecutionPartial WorkflowExecutionStatus = "PARTIAL"
	WorkflowExecutionFailed  WorkflowExecutionStatus = "FAILED"
	// WorkflowExecutionSkipped: your plan's runs for the month were used, so it did not run.
	WorkflowExecutionSkipped WorkflowExecutionStatus = "SKIPPED"
)

// WorkflowRunReasonCode is why a run did not complete. A later API may answer others.
type WorkflowRunReasonCode string

const (
	WorkflowRunNotStarted              WorkflowRunReasonCode = "NOT_STARTED"
	WorkflowRunPlanLimit               WorkflowRunReasonCode = "PLAN_LIMIT"
	WorkflowRunTimedOut                WorkflowRunReasonCode = "TIMED_OUT"
	WorkflowRunNoActionCompleted       WorkflowRunReasonCode = "NO_ACTION_COMPLETED"
	WorkflowRunSomeActionsNotCompleted WorkflowRunReasonCode = "SOME_ACTIONS_NOT_COMPLETED"
	WorkflowRunResultNotRecorded       WorkflowRunReasonCode = "RESULT_NOT_RECORDED"
	WorkflowRunStopped                 WorkflowRunReasonCode = "STOPPED"
	WorkflowRunOurSide                 WorkflowRunReasonCode = "OUR_SIDE"
)

// WorkflowRunActionStatus is what became of one action of a run.
type WorkflowRunActionStatus string

const (
	WorkflowRunActionSucceeded WorkflowRunActionStatus = "SUCCESS"
	WorkflowRunActionFailed    WorkflowRunActionStatus = "FAILED"
	WorkflowRunActionSkipped   WorkflowRunActionStatus = "SKIPPED"
	// WorkflowRunActionDeferred: a message held back for capacity. It is not sent later.
	WorkflowRunActionDeferred WorkflowRunActionStatus = "DEFERRED"
	// WorkflowRunActionNotReached: the run stopped before this action.
	WorkflowRunActionNotReached WorkflowRunActionStatus = "NOT_REACHED"
)

// WorkflowActionReasonCode is why one action did not complete. A later API may answer others.
type WorkflowActionReasonCode string

const (
	WorkflowActionNoRecipient            WorkflowActionReasonCode = "NO_RECIPIENT"
	WorkflowActionNoRecord               WorkflowActionReasonCode = "NO_RECORD"
	WorkflowActionIncomplete             WorkflowActionReasonCode = "ACTION_INCOMPLETE"
	WorkflowActionUnknown                WorkflowActionReasonCode = "UNKNOWN_ACTION"
	WorkflowActionFieldNotAllowed        WorkflowActionReasonCode = "FIELD_NOT_ALLOWED"
	WorkflowActionAddressRefused         WorkflowActionReasonCode = "ADDRESS_REFUSED"
	WorkflowActionPlatformAddressRefused WorkflowActionReasonCode = "PLATFORM_ADDRESS_REFUSED"
	WorkflowActionNotSigned              WorkflowActionReasonCode = "NOT_SIGNED"
	WorkflowActionReceiverError          WorkflowActionReasonCode = "RECEIVER_ERROR"
	WorkflowActionReceiverRedirected     WorkflowActionReasonCode = "RECEIVER_REDIRECTED"
	WorkflowActionReceiverTimedOut       WorkflowActionReasonCode = "RECEIVER_TIMED_OUT"
	WorkflowActionReceiverUnreachable    WorkflowActionReasonCode = "RECEIVER_UNREACHABLE"
	WorkflowActionMessageRefused         WorkflowActionReasonCode = "MESSAGE_REFUSED"
	WorkflowActionNotSentCapacity        WorkflowActionReasonCode = "NOT_SENT_CAPACITY"
	WorkflowActionEndpointNotFound       WorkflowActionReasonCode = "ENDPOINT_NOT_FOUND"
	WorkflowActionEndpointPaused         WorkflowActionReasonCode = "ENDPOINT_PAUSED"
	WorkflowActionRefusedByApp           WorkflowActionReasonCode = "REFUSED_BY_APP"
	WorkflowActionNotNeeded              WorkflowActionReasonCode = "NOT_NEEDED"
	WorkflowActionReachedNobody          WorkflowActionReasonCode = "REACHED_NOBODY"
	WorkflowActionUnreadableAnswer       WorkflowActionReasonCode = "UNREADABLE_ANSWER"
	WorkflowActionEventRefused           WorkflowActionReasonCode = "EVENT_REFUSED"
	WorkflowActionChainTooLong           WorkflowActionReasonCode = "CHAIN_TOO_LONG"
	WorkflowActionNoEndpoint             WorkflowActionReasonCode = "NO_ENDPOINT"
	WorkflowActionTimedOut               WorkflowActionReasonCode = "TIMED_OUT"
	WorkflowActionStopped                WorkflowActionReasonCode = "STOPPED"
	WorkflowActionOurSide                WorkflowActionReasonCode = "OUR_SIDE"
)

// WorkflowRunReason is why a run did not complete, in words you can show.
type WorkflowRunReason struct {
	Code WorkflowRunReasonCode `json:"code"`
	Text string                `json:"text"`
}

// WorkflowActionReason is why an action did not complete, in words you can show.
type WorkflowActionReason struct {
	Code WorkflowActionReasonCode `json:"code"`
	Text string                   `json:"text"`
	// HTTPStatus is what the receiving server answered, for RECEIVER_ERROR and
	// RECEIVER_REDIRECTED; 0 for any other code.
	HTTPStatus int `json:"httpStatus,omitempty"`
}

// WorkflowRunAction is one action of a run.
type WorkflowRunAction struct {
	// Index is its place in the trigger's actions, from 0.
	Index  int                     `json:"index"`
	Type   string                  `json:"type"`
	Status WorkflowRunActionStatus `json:"status"`
	// Reason is nil when the action succeeded.
	Reason *WorkflowActionReason `json:"reason"`
	// Outcome, Recipients and Detail are what your app answered to an
	// APP_ACTION; "" or nil when it did not say, and for any other action.
	Outcome    AppActionOutcome `json:"outcome,omitempty"`
	Recipients *int             `json:"recipients,omitempty"`
	Detail     string           `json:"detail,omitempty"`
	// WillRetry: PlatformXe tries this action again on its own.
	WillRetry bool `json:"willRetry,omitempty"`
}

// WorkflowRunEvent is the event of your own that a run started on.
type WorkflowRunEvent struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// WorkflowExecution is one run of a trigger.
type WorkflowExecution struct {
	ID          string                  `json:"id"`
	TriggerID   string                  `json:"triggerId"`
	TriggerName string                  `json:"triggerName"`
	Status      WorkflowExecutionStatus `json:"status"`
	// Reason is nil for a run that completed, or has not ended.
	Reason *WorkflowRunReason `json:"reason"`
	// Actions is empty when the run reached none.
	Actions []WorkflowRunAction `json:"actions"`
	// StartedBy is EVENT (a built-in event), OWN_EVENT (one of yours) or SCHEDULE.
	StartedBy string `json:"startedBy"`
	// EventType is the built-in event; nil for any other start.
	EventType *string `json:"eventType"`
	// Event is your own event; nil for any other start, and once it is no longer on record.
	Event *WorkflowRunEvent `json:"event"`
	// EventID is the id your own event's emit answered.
	EventID *string `json:"eventId"`
	// EntityType and EntityID name the record the run is about: for an event of
	// your own, the subject of its emit, and nil without one.
	EntityType *string `json:"entityType"`
	EntityID   *string `json:"entityId"`
	// CustomerRef is the customer of yours the event named; nil when it named none.
	CustomerRef *string `json:"customerRef"`
	SourceApp   *string `json:"sourceApp"`
	StartedAt   string  `json:"startedAt"`
	// CompletedAt and DurationMs are nil until the run ends.
	CompletedAt *string `json:"completedAt"`
	DurationMs  *int    `json:"durationMs"`
	CreatedAt   string  `json:"createdAt"`
}

// WorkflowExecutionListOptions filters and pages ListExecutions. A zero value is left out.
type WorkflowExecutionListOptions struct {
	Status    WorkflowExecutionStatus
	TriggerID string
	// EventID is the id your own event's emit answered: the runs it started.
	EventID string
	// CustomerRef lists only the runs of that customer of yours; nil is all of them.
	CustomerRef *string
	// Cursor is the last answer's NextCursor. Keep the same filters with it.
	Cursor string
	// Limit is the page size, 1 to 100; 20 when 0.
	Limit int
}

// WorkflowExecutionList is a page of runs, newest first.
type WorkflowExecutionList struct {
	Executions []WorkflowExecution `json:"executions"`
	// NextCursor is nil on the last page.
	NextCursor *string `json:"nextCursor"`
}

// ListExecutions lists your runs, newest first (GET /api/v1/workflows/executions).
// Nil opts is the first page of every run.
func (s *WorkflowsService) ListExecutions(opts *WorkflowExecutionListOptions) (*WorkflowExecutionList, error) {
	params := map[string]string{}
	if opts != nil {
		for name, value := range map[string]string{
			"status": string(opts.Status), "triggerId": opts.TriggerID, "eventId": opts.EventID, "cursor": opts.Cursor,
		} {
			if value != "" {
				params[name] = value
			}
		}
		if opts.Limit != 0 {
			params["limit"] = strconv.Itoa(opts.Limit)
		}
		if err := addCustomerRef(params, opts.CustomerRef); err != nil {
			return nil, err
		}
	}
	var result WorkflowExecutionList
	if err := s.client.doRequestTyped("GET", workflowExecutionsPath, nil, params, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// GetExecution returns one run (GET /api/v1/workflows/executions/{id}). A run that is not
// yours is a 404 NOT_FOUND *APIError.
func (s *WorkflowsService) GetExecution(id string, customerRef ...string) (*WorkflowExecution, error) {
	if id == "" {
		return nil, ErrWorkflowExecutionIDRequired
	}
	query, err := customerQuery(customerRef)
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Execution WorkflowExecution `json:"execution"`
	}
	if err := s.client.doRequestTyped("GET", fillPath(workflowExecutionByIDPath, id), nil, query, &envelope); err != nil {
		return nil, err
	}
	return &envelope.Execution, nil
}

// The Code of the 409 *APIError when RetryExecution runs nothing. A later API may answer others.
const (
	// ErrCodeRunNotFailed: the run neither failed nor partly completed.
	ErrCodeRunNotFailed = "NOT_FAILED"
	// ErrCodeRunInProgress: the run is running now.
	ErrCodeRunInProgress = "RUN_IN_PROGRESS"
	// ErrCodeRunStepsUnknown: the run stopped before it recorded what it did.
	ErrCodeRunStepsUnknown = "RUN_STEPS_UNKNOWN"
	// ErrCodeRunTriggerOff: the trigger is switched off.
	ErrCodeRunTriggerOff = "TRIGGER_OFF"
	// ErrCodeRunTriggerChanged: the trigger has changed since the run.
	ErrCodeRunTriggerChanged = "TRIGGER_CHANGED"
	// ErrCodeRunEventGone: the event of the run is no longer kept.
	ErrCodeRunEventGone = "EVENT_GONE"
	// ErrCodeRunTriggerLimit: the trigger's cooldown has not passed, or it has had its runs for the day.
	ErrCodeRunTriggerLimit = "TRIGGER_LIMIT"
	// ErrCodeRunAlreadyRun: the trigger has run on this event since.
	ErrCodeRunAlreadyRun = "ALREADY_RUN"
)

// RetryExecution retries a run that failed or partly completed (POST
// /api/v1/workflows/executions/{id}/retry, scope workflows:write): only the
// actions that did not complete run again. The result is the run after the
// retry, which can have failed again: read its Status. A run that never started
// (WorkflowRunNotStarted) is started as a new run, with an ID of its own.
//
// An action that had no clear answer (WorkflowActionReceiverTimedOut, say) may
// have taken effect, and is then done twice. The call waits for the run and is
// not sent again after no answer, which is an error even with FailOpen: read
// the run before you retry it again.
func (s *WorkflowsService) RetryExecution(id string, customerRef ...string) (*WorkflowExecution, error) {
	if id == "" {
		return nil, ErrWorkflowExecutionIDRequired
	}
	query, err := customerQuery(customerRef)
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Execution WorkflowExecution `json:"execution"`
	}
	opts := s.client.slowOnceCallOptions()
	if err := s.client.doRequestTypedOpts("POST", fillPath(workflowExecutionRetryPath, id), nil, query, nil, opts, &envelope); err != nil {
		return nil, err
	}
	return &envelope.Execution, nil
}
