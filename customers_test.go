// =============================================================================
// © 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-30, v1.31.0 pending, platformxe#37): Initial. A client's
// customers are kept apart.
// =============================================================================

package platformxe

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"testing"
)

type customerCall struct {
	line  string
	query url.Values
	body  map[string]interface{}
	calls int
}

func customerClient(t *testing.T, data map[string]interface{}) (*Client, *customerCall) {
	t.Helper()
	seen := &customerCall{}
	srv := newTestServer(t, func(r *http.Request) {
		seen.calls++
		seen.line, seen.query, seen.body = r.Method+" "+r.URL.Path, r.URL.Query(), nil
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &seen.body)
	}, data)
	t.Cleanup(srv.Close)
	return NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL}), seen
}

func TestCustomerRefIsSentWhenGivenAndAnEmptyOneIsRefused(t *testing.T) {
	c, seen := customerClient(t, map[string]interface{}{})
	w := c.Workflows
	// An options struct's pointer, from the same optional argument.
	ref := func(given []string) *string {
		if len(given) == 0 {
			return nil
		}
		return &given[0]
	}
	for _, tc := range []struct {
		line string
		call func(customer ...string) error
	}{
		{"GET /api/v1/workflows", func(customer ...string) error {
			_, err := w.List(&WorkflowListOptions{CustomerRef: ref(customer)})
			return err
		}},
		{"GET /api/v1/workflows/t1", func(customer ...string) error { _, err := w.Get("t1", customer...); return err }},
		{"PATCH /api/v1/workflows/t1", func(customer ...string) error {
			_, err := w.Update("t1", map[string]interface{}{"allCustomers": false}, customer...)
			return err
		}},
		{"DELETE /api/v1/workflows/t1", func(customer ...string) error { _, err := w.Delete("t1", customer...); return err }},
		{"POST /api/v1/workflows/t1", func(customer ...string) error { _, err := w.DryRun("t1", nil, customer...); return err }},
		{"POST /api/v1/workflows/t1", func(customer ...string) error {
			_, err := w.DryRunEntityData("t1", nil, customer...)
			return err
		}},
		{"GET /api/v1/workflows/t1/history", func(customer ...string) error {
			_, err := w.ListHistory("t1", &WorkflowHistoryOptions{CustomerRef: ref(customer)})
			return err
		}},
		{"GET /api/v1/workflows/executions", func(customer ...string) error {
			_, err := w.ListExecutions(&WorkflowExecutionListOptions{CustomerRef: ref(customer)})
			return err
		}},
		{"GET /api/v1/workflows/executions/r1", func(customer ...string) error { _, err := w.GetExecution("r1", customer...); return err }},
		{"POST /api/v1/workflows/executions/r1/retry", func(customer ...string) error {
			_, err := w.RetryExecution("r1", customer...)
			return err
		}},
	} {
		if err := tc.call("cus 1&a=b"); err != nil || seen.line != tc.line ||
			!reflect.DeepEqual(seen.query, url.Values{"customerRef": {"cus 1&a=b"}}) {
			t.Errorf("%s: %v, sent %s %v", tc.line, err, seen.line, seen.query)
		}
		if err := tc.call(); err != nil || len(seen.query) != 0 {
			t.Errorf("%s without one: %v, sent %v", tc.line, err, seen.query)
		}
		before := seen.calls
		if err := tc.call(""); !errors.Is(err, ErrCustomerRefEmpty) || seen.calls != before {
			t.Errorf("%s with an empty one: %v, %d requests", tc.line, err, seen.calls-before)
		}
	}
	before := seen.calls
	if _, err := w.Get("t1", "cus_1", "cus_2"); err == nil || seen.calls != before {
		t.Errorf("two customers: %v", err)
	}
	if _, err := w.List(&WorkflowListOptions{Code: "thank"}); err != nil || !reflect.DeepEqual(seen.query, url.Values{"code": {"thank"}}) {
		t.Errorf("code: %v, sent %v", err, seen.query)
	}
}

func TestPutBundleOfOneCustomer(t *testing.T) {
	c, seen := customerClient(t, map[string]interface{}{"applied": true, "revision": 1})
	rules := []RuleDefinition{{Code: "a", Name: "A", Event: RuleEventRef{Name: "shop.paid"}, AllCustomers: true}, {Code: "b", Name: "B"}}
	if _, err := c.Workflows.PutBundle(1, rules, "cus_1"); err != nil || seen.body["customerRef"] != "cus_1" || seen.body["revision"] != 1.0 {
		t.Fatalf("%v, sent %v", err, seen.body)
	}
	sent := seen.body["rules"].([]interface{})
	if sent[0].(map[string]interface{})["allCustomers"] != true {
		t.Errorf("allCustomers is not sent: %v", sent[0])
	}
	if _, given := sent[1].(map[string]interface{})["allCustomers"]; given {
		t.Errorf("allCustomers is sent when it is not set: %v", sent[1])
	}
	if _, err := c.Workflows.PutBundle(1, rules); err != nil {
		t.Fatal(err)
	}
	if _, given := seen.body["customerRef"]; given {
		t.Errorf("no customer sends none: %v", seen.body)
	}
	before := seen.calls
	if _, err := c.Workflows.PutBundle(1, rules, ""); !errors.Is(err, ErrCustomerRefEmpty) || seen.calls != before {
		t.Errorf("an empty one: %v", err)
	}
}

func TestATriggerAndARunSayWhoseTheyAre(t *testing.T) {
	c, _ := customerClient(t, map[string]interface{}{
		"trigger":   map[string]interface{}{"id": "t1", "customerRef": "cus_1", "allCustomers": false},
		"execution": map[string]interface{}{"id": "r1", "customerRef": "cus_1"},
	})
	if trigger, err := c.Workflows.Get("t1"); err != nil || trigger.CustomerRef != "cus_1" || trigger.AllCustomers {
		t.Errorf("trigger: %+v, %v", trigger, err)
	}
	if run, err := c.Workflows.GetExecution("r1"); err != nil || run.CustomerRef == nil || *run.CustomerRef != "cus_1" {
		t.Errorf("run: %+v, %v", run, err)
	}
	c, _ = customerClient(t, map[string]interface{}{
		"trigger":   map[string]interface{}{"id": "t2", "customerRef": nil, "allCustomers": true},
		"execution": map[string]interface{}{"id": "r2", "customerRef": nil},
	})
	if trigger, err := c.Workflows.Get("t2"); err != nil || trigger.CustomerRef != "" || !trigger.AllCustomers {
		t.Errorf("trigger for all: %+v, %v", trigger, err)
	}
	if run, err := c.Workflows.GetExecution("r2"); err != nil || run.CustomerRef != nil {
		t.Errorf("run of none: %+v, %v", run, err)
	}
	var one, none AppActionRequest
	if err := json.Unmarshal([]byte(`{"customerRef":"cus_1"}`), &one); err != nil || one.CustomerRef == nil || *one.CustomerRef != "cus_1" {
		t.Errorf("app action: %+v, %v", one, err)
	}
	if err := json.Unmarshal([]byte(`{"customerRef":null}`), &none); err != nil || none.CustomerRef != nil {
		t.Errorf("app action of none: %+v, %v", none, err)
	}
}

func TestCustomEventsNameACustomer(t *testing.T) {
	c, seen := customerClient(t, map[string]interface{}{"id": "cer_1", "customerRequired": true})
	custom := c.Events.Custom
	registered, err := custom.Register(RegisterCustomEventInput{CustomerRequired: true})
	if err != nil || !registered.CustomerRequired || seen.body["customerRequired"] != true {
		t.Errorf("register: %+v, %v, sent %v", registered, err, seen.body)
	}
	if _, err := custom.DryRun(RegisterCustomEventInput{}); err != nil {
		t.Fatal(err)
	}
	if _, given := seen.body["customerRequired"]; given {
		t.Errorf("not required sends nothing: %v", seen.body)
	}
	if detail, err := custom.Get("cer_1"); err != nil || !detail.CustomerRequired {
		t.Errorf("get: %+v, %v", detail, err)
	}
	for name, emit := range map[string]func(EmitCustomEventInput) error{
		"emit":    func(in EmitCustomEventInput) error { _, err := custom.Emit(in); return err },
		"dry run": func(in EmitCustomEventInput) error { _, err := custom.DryRunEmit(in); return err },
	} {
		// The API refuses an empty one; left out, the emit would be of no customer.
		for _, customer := range []string{"cus_1", ""} {
			if err := emit(EmitCustomEventInput{Name: "shop.paid", CustomerRef: &customer}); err != nil || seen.body["customerRef"] != customer {
				t.Errorf("%s of %q: %v, sent %v", name, customer, err, seen.body)
			}
		}
		if err := emit(EmitCustomEventInput{Name: "shop.paid"}); err != nil {
			t.Fatal(err)
		}
		if _, given := seen.body["customerRef"]; given {
			t.Errorf("%s of none: sent %v", name, seen.body)
		}
	}
}
