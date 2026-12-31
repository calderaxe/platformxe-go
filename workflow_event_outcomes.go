// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-30, v1.34.0 pending, platformxe#37): Initial.
// Workflows.EventOutcomes (GET /api/v1/workflows/event-outcomes): what became of
// the events you sent.
// =============================================================================

package platformxe

import "strconv"

const workflowEventOutcomesPath = "/api/v1/workflows/event-outcomes"

// WorkflowEventHealth is how the events of one name stand. A later API may answer others.
type WorkflowEventHealth string

const (
	WorkflowEventOK WorkflowEventHealth = "OK"
	// WorkflowEventDrift: none of the events that should have been acted on was.
	WorkflowEventDrift WorkflowEventHealth = "DRIFT"
	// WorkflowEventNoSubscriber: no trigger and no webhook subscription listens to it.
	WorkflowEventNoSubscriber WorkflowEventHealth = "NO_SUBSCRIBER"
)

// WorkflowEventOutcome is what became of the events of one name, every version of it. Each
// event is in one count, so ActedOn to Waiting add up to Sent.
type WorkflowEventOutcome struct {
	// Name is namespace.name.
	Name string `json:"name"`
	Sent int    `json:"sent"`
	// ActedOn: at least one trigger ran on it, and every run completed.
	ActedOn int `json:"actedOn"`
	// ConditionsNotMet: a trigger was listening, but the event did not meet its conditions.
	ConditionsNotMet int `json:"conditionsNotMet"`
	// NoTrigger: no trigger was listening for it. A webhook subscription may have received it.
	NoTrigger int `json:"noTrigger"`
	// HeldBack: a limit stopped it, the trigger's cooldown or its runs a day, or a chain of events that had reached 10.
	HeldBack int `json:"heldBack"`
	// Refused: a trigger did not run on it, as your plan's runs for the month were used.
	Refused int `json:"refused"`
	// Failed: a trigger did not start, or a run did not complete all of its actions.
	Failed int `json:"failed"`
	// Waiting: not processed yet, or a run is still going.
	Waiting int `json:"waiting"`
	// OldestWaitingAt is nil when none is waiting.
	OldestWaitingAt *string `json:"oldestWaitingAt"`
	// TriggersLeftOut counts the triggers that matched but were not run: one event runs at most 50.
	TriggersLeftOut int `json:"triggersLeftOut"`
	// TriggersOn and TriggersOff are the triggers on the event now.
	TriggersOn  int                 `json:"triggersOn"`
	TriggersOff int                 `json:"triggersOff"`
	Status      WorkflowEventHealth `json:"status"`
	// DriftPct is how many of the events that should have been acted on were not, as a percentage.
	DriftPct int `json:"driftPct"`
}

// WorkflowEventOutcomes is the answer of EventOutcomes.
type WorkflowEventOutcomes struct {
	Days int `json:"days"`
	// Since is the start of the days counted.
	Since string `json:"since"`
	// NotAccepted counts the events refused with 402 when they were sent, as your plan's events for
	// the month were used; nil when a CustomerRef was sent.
	NotAccepted *int `json:"notAccepted"`
	// Events has the names that need a look first.
	Events []WorkflowEventOutcome `json:"events"`
}

// WorkflowEventOutcomesOptions narrows EventOutcomes. A zero value is left out.
type WorkflowEventOutcomesOptions struct {
	// Days is how many days back, 1 to 30; 7 when 0.
	Days int
	// CustomerRef counts only the events of that customer of yours; nil is all of them.
	CustomerRef *string
}

// EventOutcomes answers what became of the events you sent, by name (GET
// /api/v1/workflows/event-outcomes, scope workflows:read). Nil opts is the last 7 days.
func (s *WorkflowsService) EventOutcomes(opts *WorkflowEventOutcomesOptions) (*WorkflowEventOutcomes, error) {
	params := map[string]string{}
	if opts != nil {
		if opts.Days != 0 {
			params["days"] = strconv.Itoa(opts.Days)
		}
		if err := addCustomerRef(params, opts.CustomerRef); err != nil {
			return nil, err
		}
	}
	var result WorkflowEventOutcomes
	if err := s.client.doRequestTyped("GET", workflowEventOutcomesPath, nil, params, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
