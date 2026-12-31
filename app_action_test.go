// =============================================================================
// © 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
// An APP_ACTION's request as PlatformXe sends it, the answer an app gives, and
// what the run then says of it.
//
// CHANGELOG (2026-12-29, v1.29.0 pending, platformxe#37): Initial.
// =============================================================================

package platformxe

import (
	"encoding/json"
	"testing"
)

func TestAppActionRequestAndAnswer(t *testing.T) {
	var request AppActionRequest
	sent := `{"contractVersion":1,"deliveryId":"run_1:0","ruleCode":"PACK","executionId":"run_1",
		"event":{"id":"cee_1","idempotencyKey":"evt_7","name":"acme.order_paid","version":"1.0.0","time":"2026-12-30T10:00:00.000Z",
			"subject":{"entityType":"order","entityId":"ord_1"},"data":{"amount":5}},
		"action":"orders.pack","params":{"note":"x"},"chainDepth":2}`
	if err := json.Unmarshal([]byte(sent), &request); err != nil {
		t.Fatal(err)
	}
	if request.DeliveryID != "run_1:0" || request.Event.Subject.EntityID != "ord_1" || request.Params["note"] != "x" || request.Event.IdempotencyKey == nil || *request.Event.IdempotencyKey != "evt_7" || request.ChainDepth != 2 {
		t.Fatalf("unexpected request: %+v", request)
	}

	reached := 0
	answer, err := json.Marshal(AppActionResponse{Success: true, Data: AppActionResult{Outcome: AppActionAlreadyDone, Recipients: &reached}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"success":true,"data":{"outcome":"already_done","recipients":0}}`; string(answer) != want {
		t.Fatalf("answer = %s, want %s", answer, want)
	}
}

func TestAppActionNotNeeded(t *testing.T) {
	var action WorkflowRunAction
	if err := json.Unmarshal([]byte(`{"index":0,"type":"APP_ACTION","status":"SKIPPED","reason":{"code":"NOT_NEEDED","text":""},"outcome":"not_needed"}`), &action); err != nil {
		t.Fatal(err)
	}
	if action.Outcome != AppActionNotNeeded || action.Reason.Code != WorkflowActionNotNeeded {
		t.Fatalf("unexpected action: %+v", action)
	}
	var event AppActionEvent
	if err := json.Unmarshal([]byte(`{"id":"cee_1","idempotencyKey":null}`), &event); err != nil || event.IdempotencyKey != nil {
		t.Fatalf("unexpected key: %+v, %v", event, err)
	}
}

func TestWorkflowRunActionOfAnApp(t *testing.T) {
	var action WorkflowRunAction
	if err := json.Unmarshal([]byte(`{"index":0,"type":"APP_ACTION","status":"FAILED","reason":{"code":"REACHED_NOBODY","text":""},"outcome":"done","recipients":0,"detail":"No one is on shift"}`), &action); err != nil {
		t.Fatal(err)
	}
	if action.Outcome != AppActionDone || action.Recipients == nil || *action.Recipients != 0 || action.Reason.Code != WorkflowActionReachedNobody || action.WillRetry {
		t.Fatalf("unexpected action: %+v", action)
	}
}
