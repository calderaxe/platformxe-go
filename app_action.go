// =============================================================================
// © 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
// An APP_ACTION: a workflow trigger has your own app do something. PlatformXe
// POSTs an AppActionRequest to the endpoint the action names, signed with that
// endpoint's secret, and your app answers 200 with an AppActionResponse.
//
// CHANGELOG (2026-12-29, v1.29.0 pending, platformxe#37): Initial.
// CHANGELOG (2026-12-30, v1.31.0 pending, platformxe#37): AppActionRequest.CustomerRef.
// CHANGELOG (2026-12-30, v1.32.0 pending, platformxe#37): AppActionEvent.IdempotencyKey
// and AppActionNotNeeded.
// =============================================================================

package platformxe

// AppActionOutcome is what your app says it did.
type AppActionOutcome string

const (
	AppActionDone AppActionOutcome = "done"
	// AppActionAlreadyDone: on an earlier delivery with the same DeliveryID.
	AppActionAlreadyDone AppActionOutcome = "already_done"
	// AppActionPractised: you are trying the trigger out, and did nothing.
	AppActionPractised AppActionOutcome = "practised"
	// AppActionNotNeeded: there was nothing to do (v1.32.0).
	AppActionNotNeeded AppActionOutcome = "not_needed"
	// AppActionRefused: you decided not to do it.
	AppActionRefused AppActionOutcome = "refused"
)

// AppActionRequest is the body your endpoint receives. It can arrive more than
// once: verify its signature, and keep DeliveryID with the work you did.
type AppActionRequest struct {
	ContractVersion int `json:"contractVersion"`
	// DeliveryID is the same on every attempt.
	DeliveryID  string         `json:"deliveryId"`
	RuleCode    string         `json:"ruleCode"`
	ExecutionID string         `json:"executionId"`
	Event       AppActionEvent `json:"event"`
	// CustomerRef is the customer of yours the event named; nil when it named none.
	// Do the work for that customer only.
	CustomerRef *string `json:"customerRef"`
	// Action is your name for what to do.
	Action string                 `json:"action"`
	Params map[string]interface{} `json:"params"`
	// ChainDepth is how many events led to this one; 0 for an event of its own.
	ChainDepth int `json:"chainDepth"`
}

// AppActionEvent is the event of yours that started the trigger.
type AppActionEvent struct {
	// ID is the EmitID its emit answered.
	ID string `json:"id"`
	// IdempotencyKey is the key its emit was sent with (v1.32.0); nil when it had none.
	IdempotencyKey *string `json:"idempotencyKey"`
	Name           string  `json:"name"`
	Version        string  `json:"version"`
	// Time is when the event was accepted, ISO 8601.
	Time string `json:"time"`
	// Subject is nil when the emit had none.
	Subject *CustomEventSubject    `json:"subject"`
	Data    map[string]interface{} `json:"data"`
}

// AppActionResponse is what your endpoint answers, within 10 seconds and in at
// most 16 KB. Success must be true.
type AppActionResponse struct {
	Success bool            `json:"success"`
	Data    AppActionResult `json:"data"`
}

// AppActionResult is what your app did.
type AppActionResult struct {
	Outcome AppActionOutcome `json:"outcome"`
	// Recipients is how many people it reached. Done with 0 is recorded as failed.
	Recipients *int `json:"recipients,omitempty"`
	// Detail is shown with the run: at most 200 characters are kept.
	Detail string `json:"detail,omitempty"`
}
