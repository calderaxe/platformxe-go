// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-28, v1.29.0 pending, platformxe#37): Initial. The two run
// calls, what they decode, and the codes against the API's own list.
// 2026-12-29 (v1.29.0 pending, platformxe#37): the retry call.
// =============================================================================

package platformxe

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"testing"
)

var failedRunAnswer = map[string]interface{}{
	"id": "run_1", "triggerId": "trg_1", "triggerName": "Tell the desk", "status": "FAILED",
	"reason": map[string]interface{}{"code": "NO_ACTION_COMPLETED", "text": "None of its actions completed. Each action says why."},
	"actions": []interface{}{map[string]interface{}{
		"index": 0, "type": "WEBHOOK", "status": "FAILED",
		"reason": map[string]interface{}{"code": "RECEIVER_ERROR", "text": "The receiving server answered with an error.", "httpStatus": 503},
	}},
	"startedBy": "OWN_EVENT", "eventType": nil, "event": map[string]interface{}{"name": "order.placed", "version": "1.0.0"},
	"eventId": "cee_1", "entityType": nil, "entityId": nil, "sourceApp": nil,
	"startedAt": "2026-12-28T10:00:00.000Z", "completedAt": nil, "durationMs": nil, "createdAt": "2026-12-28T10:00:00.000Z",
}

func TestListExecutionsSendsTheFiltersAndDecodesTheReasons(t *testing.T) {
	var query url.Values
	srv := newTestServer(t, func(r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/v1/workflows/executions" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		query = r.URL.Query()
	}, map[string]interface{}{"executions": []interface{}{failedRunAnswer}, "nextCursor": "abc"})
	defer srv.Close()
	c := NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL})

	page, err := c.Workflows.ListExecutions(&WorkflowExecutionListOptions{
		Status: WorkflowExecutionFailed, TriggerID: "trg_1", EventID: "cee_1", Cursor: "a+b", Limit: 5,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := url.Values{"status": {"FAILED"}, "triggerId": {"trg_1"}, "eventId": {"cee_1"}, "cursor": {"a+b"}, "limit": {"5"}}
	if !reflect.DeepEqual(query, want) {
		t.Errorf("expected query %v, got %v", want, query)
	}
	if page.NextCursor == nil || *page.NextCursor != "abc" || len(page.Executions) != 1 {
		t.Fatalf("page not decoded: %+v", page)
	}
	run := page.Executions[0]
	if run.Reason == nil || run.Reason.Code != WorkflowRunNoActionCompleted || run.Reason.Text == "" {
		t.Errorf("the run's reason is not decoded: %+v", run.Reason)
	}
	if len(run.Actions) != 1 || run.Actions[0].Status != WorkflowRunActionFailed || run.Actions[0].Reason == nil ||
		run.Actions[0].Reason.Code != WorkflowActionReceiverError || run.Actions[0].Reason.HTTPStatus != 503 {
		t.Errorf("the action's reason is not decoded: %+v", run.Actions)
	}
	if run.Event == nil || run.Event.Name != "order.placed" || run.EventID == nil || *run.EventID != "cee_1" || run.EventType != nil {
		t.Errorf("the event is not decoded: %+v", run)
	}

	if _, err := c.Workflows.ListExecutions(nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(query) != 0 {
		t.Errorf("no options send no query, got %v", query)
	}
}

func TestGetExecutionEscapesTheIDAndRefusesAnEmptyOne(t *testing.T) {
	c, seen := recordingServer(t, map[string]interface{}{"execution": map[string]interface{}{
		"id": "run_2", "status": "COMPLETED", "reason": nil, "actions": []interface{}{}, "durationMs": 12,
	}})
	run, err := c.Workflows.GetExecution("a/b?c")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	seen.check(t, "GET", "/api/v1/workflows/executions/a%2Fb%3Fc", nil)
	if run.ID != "run_2" || run.Reason != nil || run.DurationMs == nil || *run.DurationMs != 12 {
		t.Errorf("run not decoded: %+v", run)
	}
	calls := seen.calls
	if _, err := c.Workflows.GetExecution(""); !errors.Is(err, ErrWorkflowExecutionIDRequired) {
		t.Errorf("an empty id: %v", err)
	}
	if _, err := c.Workflows.GetExecution(".."); err == nil {
		t.Errorf("a dot-segment id is refused")
	}
	if seen.calls != calls {
		t.Errorf("a refused id reached the server")
	}
}

func TestRetryExecutionAnswersTheRunAndSaysWhyNothingRan(t *testing.T) {
	c, seen := recordingServer(t, map[string]interface{}{"execution": map[string]interface{}{"id": "run_3", "status": "PARTIAL", "actions": []interface{}{}}})
	run, err := c.Workflows.RetryExecution("a/b")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	seen.check(t, "POST", "/api/v1/workflows/executions/a%2Fb/retry", nil)
	if run.ID != "run_3" || run.Status != WorkflowExecutionPartial {
		t.Errorf("run not decoded: %+v", run)
	}
	if _, err := c.Workflows.RetryExecution(""); !errors.Is(err, ErrWorkflowExecutionIDRequired) {
		t.Errorf("an empty id: %v", err)
	}

	calls, status, code := 0, 409, ErrCodeRunTriggerOff
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"success":false,"error":{"code":%q,"message":"x"}}`, code)
	}))
	defer srv.Close()
	c = NewClient(ClientConfig{BaseURL: srv.URL, APIKey: "k", Retries: 2, FailOpen: true})
	var apiErr *APIError
	if _, err := c.Workflows.RetryExecution("run_3"); !errors.As(err, &apiErr) || apiErr.Code != ErrCodeRunTriggerOff {
		t.Errorf("a refusal: %v", err)
	}
	// Its actions may have run: a 500 is not sent again.
	calls, status, code = 0, 500, "INTERNAL_ERROR"
	if _, err := c.Workflows.RetryExecution("run_3"); err == nil || calls != 1 {
		t.Errorf("a failure is an error after one call: %v, %d calls", err, calls)
	}
}

// The mirror has no server source beside it: the check runs in the PlatformXe repository.
func TestTheReasonCodesAreTheAPICodes(t *testing.T) {
	source, err := os.ReadFile("../../src/lib/services/workflow/internal/run-reason.ts")
	if err != nil {
		t.Skip("no server source beside the package")
	}
	keys := func(name string) []string {
		body := regexp.MustCompile(`(?s)export const ` + name + ` = \{(.*?)\} as const;`).FindSubmatch(source)
		if body == nil {
			t.Fatalf("%s not found", name)
		}
		var out []string
		for _, m := range regexp.MustCompile(`(?m)^  ([A-Z_]+):`).FindAllSubmatch(body[1], -1) {
			out = append(out, string(m[1]))
		}
		return out
	}
	run := []WorkflowRunReasonCode{
		WorkflowRunNotStarted, WorkflowRunPlanLimit, WorkflowRunTimedOut, WorkflowRunNoActionCompleted,
		WorkflowRunSomeActionsNotCompleted, WorkflowRunResultNotRecorded, WorkflowRunStopped, WorkflowRunOurSide,
	}
	action := []WorkflowActionReasonCode{
		WorkflowActionNoRecipient, WorkflowActionNoRecord, WorkflowActionIncomplete, WorkflowActionUnknown,
		WorkflowActionFieldNotAllowed, WorkflowActionAddressRefused, WorkflowActionPlatformAddressRefused,
		WorkflowActionNotSigned, WorkflowActionReceiverError, WorkflowActionReceiverRedirected,
		WorkflowActionReceiverTimedOut, WorkflowActionReceiverUnreachable, WorkflowActionMessageRefused,
		WorkflowActionNotSentCapacity, WorkflowActionEndpointNotFound, WorkflowActionEndpointPaused,
		WorkflowActionRefusedByApp, WorkflowActionNotNeeded, WorkflowActionReachedNobody, WorkflowActionUnreadableAnswer,
		WorkflowActionEventRefused, WorkflowActionChainTooLong,
		WorkflowActionNoEndpoint, WorkflowActionTimedOut, WorkflowActionStopped, WorkflowActionOurSide,
	}
	var runCodes, actionCodes []string
	for _, code := range run {
		runCodes = append(runCodes, string(code))
	}
	for _, code := range action {
		actionCodes = append(actionCodes, string(code))
	}
	refusals := []string{
		ErrCodeRunNotFailed, ErrCodeRunInProgress, ErrCodeRunStepsUnknown, ErrCodeRunTriggerOff,
		ErrCodeRunTriggerChanged, ErrCodeRunEventGone, ErrCodeRunTriggerLimit, ErrCodeRunAlreadyRun,
	}
	if want := keys("RETRY_REFUSALS"); !reflect.DeepEqual(refusals, want) {
		t.Errorf("retry refusals: have %v, the API has %v", refusals, want)
	}
	if want := keys("RUN_REASONS"); !reflect.DeepEqual(runCodes, want) {
		t.Errorf("run reasons: have %v, the API has %v", runCodes, want)
	}
	if want := keys("ACTION_REASONS"); !reflect.DeepEqual(actionCodes, want) {
		t.Errorf("action reasons: have %v, the API has %v", actionCodes, want)
	}
}
