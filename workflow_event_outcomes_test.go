// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-30, v1.34.0 pending, platformxe#37): Initial. The call, and
// what it decodes.
// =============================================================================

package platformxe

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"testing"
)

func TestEventOutcomesSendsWhatWasGivenAndDecodesEveryField(t *testing.T) {
	answer := map[string]interface{}{
		"days": 30.0, "since": "2026-11-30T00:00:00.000Z", "notAccepted": 2.0,
		"events": []interface{}{map[string]interface{}{
			"name": "acme.order.paid", "sent": 28.0, "actedOn": 1.0, "conditionsNotMet": 2.0, "noTrigger": 3.0, "heldBack": 4.0,
			"refused": 5.0, "failed": 6.0, "waiting": 7.0, "oldestWaitingAt": "2026-12-30T10:00:00.000Z", "triggersLeftOut": 8.0,
			"triggersOn": 9.0, "triggersOff": 10.0, "status": "DRIFT", "driftPct": 100.0,
		}},
	}
	var query url.Values
	srv := newTestServer(t, func(r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/v1/workflows/event-outcomes" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		query = r.URL.Query()
	}, answer)
	defer srv.Close()
	c := NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL})

	customer := "cus_1"
	outcomes, err := c.Workflows.EventOutcomes(&WorkflowEventOutcomesOptions{Days: 30, CustomerRef: &customer})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := (url.Values{"days": {"30"}, "customerRef": {"cus_1"}}); !reflect.DeepEqual(query, want) {
		t.Errorf("expected query %v, got %v", want, query)
	}
	if outcomes.Events[0].Status != WorkflowEventDrift {
		t.Errorf("the status is not decoded: %+v", outcomes.Events[0])
	}
	// Written out again, it is the answer: no field is missing or misnamed.
	encoded, err := json.Marshal(outcomes)
	if err != nil {
		t.Fatal(err)
	}
	var again map[string]interface{}
	if err := json.Unmarshal(encoded, &again); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again, answer) {
		t.Errorf("expected %v, got %v", answer, again)
	}

	if _, err := c.Workflows.EventOutcomes(nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(query) != 0 {
		t.Errorf("nil options should send no query, got %v", query)
	}
}

func TestEventOutcomesRefusesAnEmptyCustomer(t *testing.T) {
	c := NewClient(ClientConfig{APIKey: "test", BaseURL: "http://127.0.0.1:1"})
	empty := ""
	if _, err := c.Workflows.EventOutcomes(&WorkflowEventOutcomesOptions{CustomerRef: &empty}); !errors.Is(err, ErrCustomerRefEmpty) {
		t.Errorf("expected ErrCustomerRefEmpty, got %v", err)
	}
}
