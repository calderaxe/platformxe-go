// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// Staff access records: Fraud.SendAccess. The license check itself is fraud_license_test.go's.
//
// CHANGELOG (2026-12-28, v1.33.0 pending): created.
// =============================================================================

package platformxe

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

const callAccess = "POST /api/v1/fraud/access"

func accessChanges() FraudAccessRequest {
	limit := int64(0)
	return FraudAccessRequest{
		SourceID: "fds_1", TokenKeyID: "k_133170fa",
		Changes: []FraudAccessChange{{
			SourceChangeID: "IAM-20931", Change: "granted", Staff: "pxt1_a", System: "core-banking", Permission: "TRANSFER_APPROVE",
			OccurredAt: "2026-12-18T09:14:03Z", Approvers: []string{"pxt1_b"}, ExpiresAt: "2027-01-01T00:00:00Z",
			AuthorityLimitMinor: &limit, ReasonCode: "LEAVE_COVER",
		}},
	}
}

func accessPage() FraudAccessRequest {
	return FraudAccessRequest{
		SourceID: "fds_1", TokenKeyID: "k_133170fa",
		List: &FraudAccessListPage{
			System: "core-banking", ListID: "core-banking-2026-12", AsOf: "2026-12-01T00:00:00Z", TotalLines: 2,
			Lines: []FraudAccessLine{{Staff: "pxt1_b", Permission: "TRANSFER_APPROVE"}},
		},
	}
}

func TestFraudSendAccessChanges(t *testing.T) {
	srv := fixtureServer(t,
		json.RawMessage(`{"accepted":0,"duplicates":0,"rejected":1,"issues":[{"list":"changes","index":0,"code":"TOO_OLD","field":"occurredAt"}],"list":null,"dryRun":false}`),
		nil,
		func(r *http.Request, body []byte) {
			if got := r.Method + " " + r.URL.Path; got != callAccess {
				t.Errorf("unexpected %s", got)
			}
			for name := range r.Header {
				if strings.Contains(strings.ToLower(name), "idempotency") {
					t.Errorf("sent %s", name)
				}
			}
			assertSameJSON(t, "changes body", body, json.RawMessage(`{"sourceId":"fds_1","tokenKeyId":"k_133170fa","changes":[{"sourceChangeId":"IAM-20931","change":"granted","staff":"pxt1_a","system":"core-banking","permission":"TRANSFER_APPROVE","occurredAt":"2026-12-18T09:14:03Z","approvers":["pxt1_b"],"expiresAt":"2027-01-01T00:00:00Z","authorityLimitMinor":0,"reasonCode":"LEAVE_COVER"}]}`))
		})
	res, err := connectedClient(ClientConfig{BaseURL: srv.URL}).Fraud.SendAccess(context.Background(), accessChanges())
	if err != nil {
		t.Fatal(err)
	}
	want := &FraudAccessResult{Rejected: 1, Issues: []FraudAccessIssue{{List: "changes", Index: 0, Code: "TOO_OLD", Field: "occurredAt"}}}
	if !reflect.DeepEqual(res, want) {
		t.Errorf("result = %+v", res)
	}
}

func TestFraudSendAccessList(t *testing.T) {
	srv := fixtureServer(t,
		json.RawMessage(`{"accepted":1,"duplicates":0,"rejected":0,"issues":[],"list":{"state":"receiving","received":1,"totalLines":2},"dryRun":false}`),
		nil,
		func(_ *http.Request, body []byte) {
			assertSameJSON(t, "list body", body, json.RawMessage(`{"sourceId":"fds_1","tokenKeyId":"k_133170fa","list":{"system":"core-banking","listId":"core-banking-2026-12","asOf":"2026-12-01T00:00:00Z","totalLines":2,"lines":[{"staff":"pxt1_b","permission":"TRANSFER_APPROVE"}]}}`))
		})
	res, err := connectedClient(ClientConfig{BaseURL: srv.URL}).Fraud.SendAccess(context.Background(), accessPage())
	if err != nil {
		t.Fatal(err)
	}
	if want := (FraudAccessListProgress{State: "receiving", Received: 1, TotalLines: 2}); res.List == nil || *res.List != want {
		t.Errorf("list = %+v", res.List)
	}
}

// A system where nobody holds anything: totalLines 0 is sent, not left out.
func TestFraudAccessEmptyListSaysZero(t *testing.T) {
	body, err := json.Marshal(FraudAccessListPage{System: "s", ListID: "l", AsOf: "2026-12-01T00:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	assertSameJSON(t, "empty list", body, json.RawMessage(`{"system":"s","listId":"l","asOf":"2026-12-01T00:00:00Z","totalLines":0}`))
}

func TestFraudSendAccessWaits155Seconds(t *testing.T) {
	c := connectedClient(ClientConfig{BaseURL: "http://platformxe.test", DisableRetries: true})
	c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		deadline, ok := r.Context().Deadline()
		if left := time.Until(deadline); !ok || left > 155*time.Second || left < 150*time.Second {
			t.Errorf("waits %s", left)
		}
		return nil, errors.New("down")
	})
	if _, err := c.Fraud.SendAccess(context.Background(), accessPage()); err == nil {
		t.Error("no error")
	}
}

func TestFraudSendAccessChecksTheLicenseFirst(t *testing.T) {
	s := newLicenseServer(t)
	s.set(notReady("LICENSE_EXPIRED"), nil)
	_, err := s.client("org_bank").Fraud.SendAccess(context.Background(), accessChanges())
	wantLicenseError(t, err, FraudLicenseExpired)
	wantCalls(t, s, callLicense)
}

func TestFraudSendAccessIsNotSentAgainAfterARefusedLicense(t *testing.T) {
	s := newLicenseServer(t)
	s.set(nil, &APIError{Code: "SERVICE_UNAVAILABLE", Message: "x", StatusCode: 503})
	c := NewClient(ClientConfig{APIKey: "test", BaseURL: s.URL, FraudLicensee: "org_bank"})
	c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		resp, err := http.DefaultTransport.RoundTrip(r)
		if r.Method+" "+r.URL.Path == callAccess {
			s.set(notReady("LICENSE_REVOKED"), nil)
			_, refused := c.Fraud.Connect(FraudConnectOptions{})
			wantLicenseError(t, refused, FraudLicenseRevoked)
		}
		return resp, err
	})
	_, err := c.Fraud.SendAccess(context.Background(), accessChanges())
	wantLicenseError(t, err, FraudLicenseRevoked)
	if got := s.count(callAccess); got != 1 {
		t.Errorf("%d sends, want 1", got)
	}
}

func TestFraudSendAccessRefusals(t *testing.T) {
	for _, tc := range []struct {
		status     int
		body       string
		retryAfter string
		code       string
	}{
		{409, `{"success":false,"error":{"code":"BUSY","message":"x"}}`, "30", "BUSY"},
		{400, `{"success":false,"error":{"code":"BAD_REQUEST","message":"x","details":{"issues":[{"list":"lines","index":0,"code":"NOT_TOKENISED","field":"staff"}]}}}`, "", "BAD_REQUEST"},
		{500, `{"success":false,"error":{"code":"INTERNAL_ERROR","message":"x"}}`, "", "INTERNAL_ERROR"},
	} {
		calls := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls++
			if tc.retryAfter != "" {
				w.Header().Set("Retry-After", tc.retryAfter)
			}
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		}))
		_, err := connectedClient(ClientConfig{BaseURL: srv.URL}).Fraud.SendAccess(context.Background(), accessPage())
		srv.Close()
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != tc.status || apiErr.Code != tc.code || calls != 1 {
			t.Fatalf("%s: err = %v after %d calls", tc.code, err, calls)
		}
		if tc.code == "BUSY" && apiErr.RetryAfter != 30 {
			t.Errorf("RetryAfter = %d", apiErr.RetryAfter)
		}
		if tc.code == "BAD_REQUEST" && len(apiErr.Details["issues"].([]interface{})) != 1 {
			t.Errorf("Details = %+v", apiErr.Details)
		}
	}
}

// With FailOpen a lost call answers an empty result: access that was never stored would look sent.
func TestFraudSendAccessNeverFailsOpen(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	c := connectedClient(ClientConfig{BaseURL: srv.URL, FailOpen: true, DisableRetries: true})
	if res, err := c.Fraud.SendAccess(context.Background(), accessChanges()); err == nil {
		t.Errorf("SendAccess = %+v", res)
	}
}

func TestFraudSendAccessEndsWithItsContext(t *testing.T) {
	// Done before the call: nothing is sent, the license check included.
	s := newLicenseServer(t)
	done, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.client("org_bank").Fraud.SendAccess(done, accessChanges()); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
	wantCalls(t, s)

	// During an attempt, and in the wait before the next: not sent again.
	for name, answered := range map[string]bool{"attempt": false, "wait": true} {
		ctx, cancel := context.WithCancel(context.Background())
		calls := 0
		c := connectedClient(ClientConfig{BaseURL: "http://platformxe.test"})
		c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			if answered {
				time.AfterFunc(20*time.Millisecond, cancel)
				return &http.Response{StatusCode: 503, Header: http.Header{"Retry-After": {"4"}}, Body: http.NoBody, Request: r}, nil
			}
			cancel()
			<-r.Context().Done()
			return nil, r.Context().Err()
		})
		started := time.Now()
		_, err := c.Fraud.SendAccess(ctx, accessChanges())
		if !errors.Is(err, context.Canceled) || calls != 1 {
			t.Errorf("%s: err = %v after %d calls", name, err, calls)
		}
		if took := time.Since(started); took > 2*time.Second {
			t.Errorf("%s: ended after %s", name, took)
		}
	}
}

// The license check does not stop with ctx. Nothing is sent after it, and a check that fails answers with its own error.
func TestFraudSendAccessContextEndsDuringTheLicenseCheck(t *testing.T) {
	down := errors.New("license route down")
	for name, tc := range map[string]struct{ fails, want error }{
		"the check passes": {nil, context.Canceled},
		"the check fails":  {down, down},
	} {
		s := newLicenseServer(t)
		c := s.client("org_bank")
		ctx, cancel := context.WithCancel(context.Background())
		checks := 0
		c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.Method+" "+r.URL.Path == callLicense {
				checks++
				cancel()
				if tc.fails != nil {
					return nil, tc.fails
				}
			}
			return http.DefaultTransport.RoundTrip(r)
		})
		_, err := c.Fraud.SendAccess(ctx, accessChanges())
		cancel()
		if !errors.Is(err, tc.want) || (tc.fails != nil && errors.Is(err, context.Canceled)) {
			t.Errorf("%s: err = %v", name, err)
		}
		if sent := s.count(callAccess); checks != 1 || sent != 0 {
			t.Errorf("%s: %d checks and %d sends", name, checks, sent)
		}
	}
}
