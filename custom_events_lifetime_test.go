// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-20, v1.30.0 pending): tenured and ephemeral custom event
// registrations: Register sends expiresAt only when set, ListPage sends
// lifetime only when set, and Lifetime / ExpiresAt decode on the register,
// Get and List answers.
// 2026-12-03 (lifetime review): DryRun sends expiresAt exactly as Register does
// (the same RegisterCustomEventInput), and omits it for a tenured template.
// =============================================================================

package platformxe

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type lifetimeCall struct {
	Method string
	Path   string
	Query  string
	Raw    map[string]json.RawMessage
}

func lifetimeClient(t *testing.T, answer string) (*Client, *[]lifetimeCall) {
	t.Helper()
	calls := []lifetimeCall{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]json.RawMessage
		_ = json.Unmarshal(raw, &body)
		calls = append(calls, lifetimeCall{Method: r.Method, Path: r.URL.EscapedPath(), Query: r.URL.RawQuery, Raw: body})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":` + answer + `}`))
	}))
	t.Cleanup(srv.Close)
	return NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL, DisableRetries: true}), &calls
}

var lifetimeSchema = map[string]interface{}{"type": "object"}

func TestCustomEventRegisterWithoutExpiresAtSendsNothing(t *testing.T) {
	c, calls := lifetimeClient(t, `{"id":"cer_1","status":"draft","lifetime":"tenured","expiresAt":null}`)
	res, err := c.Events.Custom.Register(RegisterCustomEventInput{Namespace: "promo", Name: "flash", Version: "1.0.0", PayloadSchema: lifetimeSchema})
	if err != nil {
		t.Fatal(err)
	}
	if _, sent := (*calls)[0].Raw["expiresAt"]; sent {
		t.Errorf("expiresAt sent for a tenured registration: %s", (*calls)[0].Raw["expiresAt"])
	}
	if res.Lifetime != string(CustomEventLifetimeTenured) || res.ExpiresAt != nil {
		t.Errorf("answer = %q %v", res.Lifetime, res.ExpiresAt)
	}
}

func TestCustomEventRegisterSendsExpiresAtAndDecodesTheLifetime(t *testing.T) {
	c, calls := lifetimeClient(t, `{"id":"cer_1","status":"draft","lifetime":"ephemeral","expiresAt":"2027-01-31T00:00:00.000Z"}`)
	lagos := time.FixedZone("WAT", 3600)
	at := CustomEventExpiresAt(time.Date(2027, 1, 31, 1, 0, 0, 0, lagos))
	if *at != "2027-01-31T01:00:00+01:00" {
		t.Fatalf("CustomEventExpiresAt = %q", *at)
	}
	res, err := c.Events.Custom.Register(RegisterCustomEventInput{Namespace: "promo", Name: "flash", Version: "1.0.0", PayloadSchema: lifetimeSchema, ExpiresAt: at})
	if err != nil {
		t.Fatal(err)
	}
	got := (*calls)[0]
	if got.Method != "POST" || got.Path != "/api/v1/events/custom" {
		t.Errorf("call = %s %s", got.Method, got.Path)
	}
	if string(got.Raw["expiresAt"]) != `"2027-01-31T01:00:00+01:00"` {
		t.Errorf("expiresAt = %s", got.Raw["expiresAt"])
	}
	if res.Lifetime != "ephemeral" || res.ExpiresAt == nil || *res.ExpiresAt != "2027-01-31T00:00:00.000Z" {
		t.Errorf("answer = %q %v", res.Lifetime, res.ExpiresAt)
	}
}

func TestCustomEventExpiresAtKeepsSubSecondPrecisionAndUTC(t *testing.T) {
	at := CustomEventExpiresAt(time.Date(2027, 1, 31, 0, 0, 0, 500_000_000, time.UTC))
	if *at != "2027-01-31T00:00:00.5Z" {
		t.Errorf("CustomEventExpiresAt = %q", *at)
	}
}

func TestCustomEventListPageSendsLifetimeOnlyWhenSet(t *testing.T) {
	c, calls := lifetimeClient(t, `{"events":[{"id":"cer_1","status":"archived","lifetime":"ephemeral","expiresAt":"2026-11-01T00:00:00.000Z"}],"pagination":{"limit":100,"offset":0,"total":1,"hasMore":false}}`)
	res, err := c.Events.Custom.ListPage(ListCustomEventsParams{Status: "archived", Lifetime: CustomEventLifetimeEphemeral})
	if err != nil {
		t.Fatal(err)
	}
	if q := (*calls)[0].Query; q != "lifetime=ephemeral&status=archived" {
		t.Errorf("query = %q", q)
	}
	e := res.Events[0]
	if e.Lifetime != "ephemeral" || e.ExpiresAt == nil || *e.ExpiresAt != "2026-11-01T00:00:00.000Z" || e.Status != "archived" {
		t.Errorf("item = %+v", e)
	}
	if _, err := c.Events.Custom.List("", ""); err != nil {
		t.Fatal(err)
	}
	if q := (*calls)[1].Query; q != "" {
		t.Errorf("unfiltered query = %q", q)
	}
}

func TestCustomEventGetDecodesTheLifetimeFields(t *testing.T) {
	c, _ := lifetimeClient(t, `{"id":"cer_1","status":"archived","lifetime":"ephemeral","expiresAt":"2026-11-01T00:00:00.000Z","archivedAt":"2026-11-01T00:00:00.000Z"}`)
	d, err := c.Events.Custom.Get("cer_1")
	if err != nil {
		t.Fatal(err)
	}
	if d.Lifetime != "ephemeral" || d.ExpiresAt == nil || d.ArchivedAt == nil || *d.ArchivedAt != *d.ExpiresAt {
		t.Errorf("detail = %+v", d)
	}
}

func TestCustomEventDryRunCarriesExpiresAtAsRegisterDoes(t *testing.T) {
	c, calls := lifetimeClient(t, `{"valid":true,"schemaHash":"h","semverBump":"initial"}`)
	at := CustomEventExpiresAt(time.Date(2027, 1, 31, 1, 0, 0, 0, time.FixedZone("WAT", 3600)))
	input := RegisterCustomEventInput{Namespace: "promo", Name: "flash", Version: "1.0.0", PayloadSchema: lifetimeSchema, ExpiresAt: at}
	if _, err := c.Events.Custom.DryRun(input); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Events.Custom.Register(input); err != nil {
		t.Fatal(err)
	}
	dry, reg := (*calls)[0], (*calls)[1]
	if dry.Method != "POST" || dry.Path != "/api/v1/events/custom/dry-run" {
		t.Errorf("dry run call = %s %s", dry.Method, dry.Path)
	}
	if string(dry.Raw["expiresAt"]) != `"2027-01-31T01:00:00+01:00"` || string(dry.Raw["expiresAt"]) != string(reg.Raw["expiresAt"]) {
		t.Errorf("dry run expiresAt = %s, register = %s", dry.Raw["expiresAt"], reg.Raw["expiresAt"])
	}
	input.ExpiresAt = nil
	if _, err := c.Events.Custom.DryRun(input); err != nil {
		t.Fatal(err)
	}
	if _, sent := (*calls)[2].Raw["expiresAt"]; sent {
		t.Errorf("expiresAt sent for a tenured dry run: %s", (*calls)[2].Raw["expiresAt"])
	}
}

// The end of the publisher's event decodes on a listing, a fork's answer and a push; null is nil.
func TestSourceExpiresAtDecodes(t *testing.T) {
	const end = "2027-01-31T00:00:00.000Z"
	for _, dated := range []bool{true, false} {
		body := `{"sourceExpiresAt":null}`
		if dated {
			body = `{"sourceExpiresAt":"` + end + `"}`
		}
		var listing MarketplaceListingSummary
		var fork ForkMarketplaceResult
		var push EventFederationPushSummary
		for _, into := range []any{&listing, &fork, &push} {
			if err := json.Unmarshal([]byte(body), into); err != nil {
				t.Fatal(err)
			}
		}
		for i, got := range []*string{listing.SourceExpiresAt, fork.SourceExpiresAt, push.SourceExpiresAt} {
			if dated && (got == nil || *got != end) || !dated && got != nil {
				t.Errorf("%d: dated=%v got %v", i, dated, got)
			}
		}
	}
}

func TestCustomEventsStopRulesIsSentAndTheStoppedRulesDecode(t *testing.T) {
	c, calls := lifetimeClient(t, `{"id":"cer_1","rulesStopped":[{"id":"wt_1","name":"Thank","reason":"event_major_not_fitted"}]}`)
	want := CustomEventRuleStopped{ID: "wt_1", Name: "Thank", Reason: "event_major_not_fitted"}
	published := CustomEventStatusPublished

	registered, err := c.Events.Custom.Register(RegisterCustomEventInput{Name: "a", StopRules: true})
	if err != nil || len(registered.RulesStopped) != 1 || registered.RulesStopped[0] != want {
		t.Fatalf("register: %+v %v", registered, err)
	}
	updated, err := c.Events.Custom.Update("cer_1", UpdateCustomEventInput{Status: &published, StopRules: true})
	if err != nil || len(updated.RulesStopped) != 1 || updated.RulesStopped[0] != want {
		t.Fatalf("update: %+v %v", updated, err)
	}
	archived, err := c.Events.Custom.Archive("cer_1")
	if err != nil || len(archived.RulesStopped) != 1 || archived.RulesStopped[0] != want {
		t.Fatalf("archive: %+v %v", archived, err)
	}
	if _, err := c.Events.Custom.Publish("cer_1"); err != nil {
		t.Fatal(err)
	}
	for i, sent := range []bool{true, true, false, false} {
		if _, ok := (*calls)[i].Raw["stopRules"]; ok != sent {
			t.Fatalf("call %d: stopRules sent = %v, want %v", i, ok, sent)
		}
	}
}

func TestWorkflowWarningsAndSampleErrorsDecode(t *testing.T) {
	c, _ := lifetimeClient(t, `{"trigger":{"id":"wt_1"},"warnings":["conditions.x: check"],`+
		`"dryRun":{"wouldMatch":false,"sample":"given","sampleErrors":[{"path":"/total","message":"must be number"}]}}`)
	created, err := c.Workflows.Create(map[string]interface{}{"name": "r"})
	if err != nil || created.ID != "wt_1" || len(created.Warnings) != 1 || created.Warnings[0] != "conditions.x: check" {
		t.Fatalf("create: %+v %v", created, err)
	}
	dry, err := c.Workflows.DryRunEntityData("wt_1", map[string]interface{}{"total": "x"})
	if err != nil || dry.Sample != "given" || len(dry.SampleErrors) != 1 || dry.SampleErrors[0].Path != "/total" {
		t.Fatalf("dry run: %+v %v", dry, err)
	}
}

func TestCustomEventsARefusedPublishNamesTheRulesInDetails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":"rules_would_stop","message":"1 running rule","details":{"rules":[{"id":"wt_1","name":"Thank","reason":"event_field_missing"}]}}}`))
	}))
	t.Cleanup(srv.Close)
	_, err := NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL, DisableRetries: true}).Events.Custom.Publish("cer_1")
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.Code != "rules_would_stop" {
		t.Fatalf("got %v", err)
	}
	rules, _ := apiErr.Details["rules"].([]interface{})
	if len(rules) != 1 || rules[0].(map[string]interface{})["name"] != "Thank" {
		t.Fatalf("details: %v", apiErr.Details)
	}
}
