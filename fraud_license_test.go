// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// The fraud license check: Fraud.License, Fraud.Connect, and what IngestEvents and EventCatalog do before they send.
//
// CHANGELOG (2026-12-19, v1.20.0 pending): created. Review: overlapping calls, copies, bad answers. 2026-12-20: a send that
// waits goes by the newest read.
// CHANGELOG (2026-12-22, v1.22.0 pending, fraud pilot path Task 7): the position's Pilots decode.
// CHANGELOG (2026-12-27, v1.27.0 pending, platformxe#135): a license refusal stops a send that waits to be sent again.
// =============================================================================

package platformxe

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	callLicense = "GET /api/v1/fraud/license"
	callEvents  = "POST /api/v1/fraud/events"
	callCatalog = "GET /api/v1/fraud/event-catalog"
)

const licensedPosition = `{
	"licensee":{"organizationId":"org_bank","name":"Example Bank"},
	"license":{"type":"standard","edition":"ENTERPRISE","state":"valid","expiresAt":"2027-10-14T10:00:00.000Z","graceEndsAt":"2027-11-13T10:00:00.000Z","daysLeft":300,"live":true},
	"exemption":null,"detectionPackEnabled":true,"termsAccepted":true,
	"packs":[
		{"id":"banking","kind":"pack","covered":true,"active":true,"pausedBy":null},
		{"id":"insurance","kind":"pack","covered":false,"active":false,"pausedBy":"not_licensed"},
		{"id":"utilities","kind":"pack","covered":true,"active":false,"pausedBy":null}],
	"ready":true,"problems":[],
	"pilots":[{"plugin":"utilities","endsOn":"2027-02-28"},{"plugin":"insurance.health","endsOn":"2027-03-31"}]}`

// licenseServer answers the license route with the position, changed by change, and the others with success or refusal.
type licenseServer struct {
	*httptest.Server
	mu      sync.Mutex
	calls   []string
	change  map[string]interface{}
	refusal *APIError
	hold    chan struct{} // when set, a license answer waits for it
}

func newLicenseServer(t *testing.T) *licenseServer {
	t.Helper()
	s := &licenseServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := r.Method + " " + r.URL.Path
		s.mu.Lock()
		s.calls = append(s.calls, call)
		change, refusal, hold := s.change, s.refusal, s.hold
		s.mu.Unlock()
		if r.Header.Get("x-api-key") != "test" {
			t.Errorf("%s without the key", call)
		}
		data := map[string]interface{}{}
		if call == callLicense {
			if hold != nil {
				<-hold
			}
			if err := json.Unmarshal([]byte(licensedPosition), &data); err != nil {
				t.Error(err)
			}
			for k, v := range change {
				data[k] = v
			}
		} else if refusal != nil {
			w.WriteHeader(refusal.StatusCode)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": refusal})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": data})
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *licenseServer) set(change map[string]interface{}, refusal *APIError) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.change, s.refusal = change, refusal
}

func (s *licenseServer) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.calls...)
}

func (s *licenseServer) count(call string) int {
	n := 0
	for _, c := range s.seen() {
		if c == call {
			n++
		}
	}
	return n
}

func (s *licenseServer) client(licensee string) *Client {
	return NewClient(ClientConfig{APIKey: "test", BaseURL: s.URL, DisableRetries: true, FailOpen: true, FraudLicensee: licensee})
}

func notReady(problems ...string) map[string]interface{} {
	return map[string]interface{}{"ready": false, "problems": problems}
}

func wantLicenseError(t *testing.T, err error, code FraudLicenseErrorCode) string {
	t.Helper()
	var refused *FraudLicenseError
	if !errors.As(err, &refused) || refused.Code != code {
		t.Fatalf("err = %v, want %s", err, code)
	}
	return refused.Error()
}

func wantCalls(t *testing.T, s *licenseServer, want ...string) {
	t.Helper()
	if got := s.seen(); !reflect.DeepEqual(got, append([]string{}, want...)) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

func TestFraudLicense(t *testing.T) {
	s := newLicenseServer(t)
	position, err := s.client("").Fraud.License()
	if err != nil {
		t.Fatal(err)
	}
	if position.Licensee != (FraudLicensee{OrganizationID: "org_bank", Name: "Example Bank"}) || !position.Ready || !position.DetectionPackEnabled || !position.TermsAccepted || position.Exemption != nil {
		t.Errorf("position = %+v", position)
	}
	if l := position.License; l == nil || l.Type != "standard" || *l.Edition != "ENTERPRISE" || l.State != "valid" || !l.Live || l.DaysLeft != 300 || l.ExpiresAt == "" || l.GraceEndsAt == "" {
		t.Errorf("license = %+v", l)
	}
	if p := position.Packs; len(p) != 3 || p[0].ID != "banking" || p[0].Kind != "pack" || !p[0].Covered || !p[0].Active || p[0].PausedBy != nil || *p[1].PausedBy != "not_licensed" {
		t.Errorf("packs = %+v", p)
	}
	if want := []LicensePilotGrant{{Plugin: "utilities", EndsOn: "2027-02-28"}, {Plugin: "insurance.health", EndsOn: "2027-03-31"}}; !reflect.DeepEqual(position.Pilots, want) {
		t.Errorf("pilots = %+v", position.Pilots)
	}
	wantCalls(t, s, callLicense)
}

func TestFraudConnect(t *testing.T) {
	s := newLicenseServer(t)
	c := s.client("org_bank")
	for _, opts := range []FraudConnectOptions{{}, {Packs: []string{"banking"}}} {
		if position, err := c.Fraud.Connect(opts); err != nil || position.Licensee.OrganizationID != "org_bank" {
			t.Errorf("Connect(%+v) = %+v, %v", opts, position, err)
		}
	}
	// It always asks the server.
	wantCalls(t, s, callLicense, callLicense)

	// Ready with no license: first-party, or a stored plan.
	for _, exemption := range []interface{}{"first_party", nil} {
		s.set(map[string]interface{}{"license": nil, "exemption": exemption}, nil)
		if position, err := c.Fraud.Connect(FraudConnectOptions{RefuseTrial: true}); err != nil || position.License != nil {
			t.Errorf("exemption %v: %+v, %v", exemption, position, err)
		}
	}
}

func TestFraudLicenseeNotSet(t *testing.T) {
	s := newLicenseServer(t)
	c := s.client("")
	_, err := c.Fraud.Connect(FraudConnectOptions{})
	wantLicenseError(t, err, FraudLicenseeNotSet)
	_, err = c.Fraud.IngestEvents(fraudEventsBody())
	wantLicenseError(t, err, FraudLicenseeNotSet)
	_, err = c.Fraud.EventCatalog()
	wantLicenseError(t, err, FraudLicenseeNotSet)
	wantCalls(t, s)
}

func TestFraudLicenseeMismatchNamesNobody(t *testing.T) {
	s := newLicenseServer(t)
	for _, change := range []map[string]interface{}{nil, notReady("LICENSE_EXPIRED")} {
		s.set(change, nil)
		_, err := s.client("org_other").Fraud.Connect(FraudConnectOptions{})
		wantLicenseError(t, err, FraudLicenseeMismatch)
		if text := fmt.Sprintf("%+v %#v", err, err); strings.Contains(text, "org_bank") || strings.Contains(text, "Example Bank") {
			t.Errorf("the error names the other organisation: %s", text)
		}
	}
}

func TestFraudProblemCodes(t *testing.T) {
	s := newLicenseServer(t)
	for problem, code := range map[string]FraudLicenseErrorCode{
		"LICENSE_EXPIRED":              FraudLicenseExpired,
		"LICENSE_REVOKED":              FraudLicenseRevoked,
		"LICENSE_REGISTRATION_CHANGED": FraudLicenseRegistrationChanged,
		"LICENSE_REQUIRED":             FraudLicenseRequired,
		"DETECTION_PACK_REQUIRED":      FraudNotReady,
		"FRAUD_TERMS_REQUIRED":         FraudTermsNotAccepted,
		"DEMO_ORGANIZATION":            FraudNotReady,
		"DELETION_IN_PROGRESS":         FraudNotReady,
		"NO_ACTIVE_PACK":               FraudPackNotActive,
		"FROM_A_NEWER_SERVER":          FraudNotReady,
	} {
		s.set(notReady(problem), nil)
		_, err := s.client("org_bank").Fraud.Connect(FraudConnectOptions{})
		if text := wantLicenseError(t, err, code); !strings.Contains(text, problem) {
			t.Errorf("%s is not in %q", problem, text)
		}
	}
	s.set(notReady("LICENSE_EXPIRED", "FRAUD_TERMS_REQUIRED"), nil)
	_, err := s.client("org_bank").Fraud.Connect(FraudConnectOptions{Packs: []string{"insurance"}})
	if text := wantLicenseError(t, err, FraudLicenseExpired); !strings.Contains(text, "LICENSE_EXPIRED, FRAUD_TERMS_REQUIRED") {
		t.Errorf("message = %q", text)
	}
	// Not ready with no reason, no word on ready, or a reason beside it.
	for _, change := range []map[string]interface{}{{"ready": false}, {"ready": nil}, {"problems": []string{"NEW"}}} {
		s.set(change, nil)
		_, err := s.client("org_bank").Fraud.Connect(FraudConnectOptions{})
		wantLicenseError(t, err, FraudNotReady)
	}
}

func TestFraudRefuseTrial(t *testing.T) {
	s := newLicenseServer(t)
	s.set(map[string]interface{}{"license": map[string]interface{}{"type": "trial", "state": "valid", "live": true}}, nil)
	c := s.client("org_bank")
	if _, err := c.Fraud.Connect(FraudConnectOptions{}); err != nil {
		t.Errorf("a trial: %v", err)
	}
	_, err := c.Fraud.Connect(FraudConnectOptions{RefuseTrial: true})
	wantLicenseError(t, err, FraudLicenseTypeRefused)
	_, err = c.Fraud.IngestEvents(fraudEventsBody())
	wantLicenseError(t, err, FraudLicenseTypeRefused)
	if s.count(callEvents) != 0 {
		t.Error("events were sent")
	}
}

func TestFraudConnectPacks(t *testing.T) {
	for _, tc := range []struct {
		packs []string
		code  FraudLicenseErrorCode
	}{
		{[]string{"insurance"}, FraudPackNotCovered},
		{[]string{"banking", "insurance"}, FraudPackNotCovered},
		{[]string{"no-such-pack"}, FraudPackNotCovered},
		{[]string{"utilities"}, FraudPackNotActive},
	} {
		s := newLicenseServer(t)
		c := s.client("org_bank")
		_, err := c.Fraud.Connect(FraudConnectOptions{Packs: tc.packs})
		if text := wantLicenseError(t, err, tc.code); !strings.Contains(text, tc.packs[len(tc.packs)-1]) {
			t.Errorf("message = %q", text)
		}
		// Later sends are held to the same packs.
		_, err = c.Fraud.IngestEvents(fraudEventsBody())
		wantLicenseError(t, err, tc.code)
		if s.count(callEvents) != 0 {
			t.Error("events were sent")
		}
	}
}

func TestFraudFirstCallConnectsAndTheAnswerIsKept(t *testing.T) {
	s := newLicenseServer(t)
	c := s.client("org_bank")
	now := time.Now()
	c.Fraud.connection.now = func() time.Time { return now }
	send := func() {
		t.Helper()
		if _, err := c.Fraud.IngestEvents(fraudEventsBody()); err != nil {
			t.Fatal(err)
		}
	}
	send()
	if _, err := c.Fraud.EventCatalog(); err != nil {
		t.Fatal(err)
	}
	now = now.Add(10*time.Minute - time.Millisecond)
	send()
	wantCalls(t, s, callLicense, callEvents, callCatalog, callEvents)
	now = now.Add(time.Millisecond)
	send()
	wantCalls(t, s, callLicense, callEvents, callCatalog, callEvents, callLicense, callEvents)
}

func TestFraudConcurrentFirstCallsShareOneCheck(t *testing.T) {
	s := newLicenseServer(t)
	s.hold = make(chan struct{})
	c := s.client("org_bank")
	const callers = 16
	errs := make(chan error, callers)
	for i := 0; i < callers; i++ {
		go func() {
			_, err := c.Fraud.IngestEvents(fraudEventsBody())
			errs <- err
		}()
	}
	for s.count(callLicense) == 0 {
		time.Sleep(time.Millisecond)
	}
	close(s.hold)
	for i := 0; i < callers; i++ {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	if s.count(callLicense) != 1 || s.count(callEvents) != callers {
		t.Errorf("%d checks, %d sends", s.count(callLicense), s.count(callEvents))
	}
}

// heldReads makes each license read of the client wait for its turn, in the order they were made.
type heldReads struct {
	arrived chan chan FraudLicensePosition
}

func holdReads(c *Client) *heldReads {
	h := &heldReads{arrived: make(chan chan FraudLicensePosition)}
	c.Fraud.connection.fetch = func() (*FraudLicensePosition, error) {
		turn := make(chan FraudLicensePosition)
		h.arrived <- turn
		position := <-turn
		if position.Licensee.OrganizationID == "" {
			return nil, errors.New("the read failed")
		}
		return &position, nil
	}
	return h
}

func positionWith(t *testing.T, change func(*FraudLicensePosition)) FraudLicensePosition {
	t.Helper()
	var position FraudLicensePosition
	if err := json.Unmarshal([]byte(licensedPosition), &position); err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(&position)
	}
	return position
}

func outcomeOf(err error) FraudLicenseErrorCode {
	var refused *FraudLicenseError
	if errors.As(err, &refused) {
		return refused.Code
	}
	if err != nil {
		return FraudLicenseErrorCode(err.Error())
	}
	return "ok"
}

// Each connect is judged by its own options, and the last one made binds the sends, whatever order the answers come in.
func TestFraudOverlappingConnects(t *testing.T) {
	standard := func(p *FraudLicensePosition) {}
	trial := func(p *FraudLicensePosition) { p.License.Type = "trial" }
	banking, insurance := FraudConnectOptions{Packs: []string{"banking"}}, FraudConnectOptions{Packs: []string{"insurance"}}
	for i, tc := range []struct {
		change        func(*FraudLicensePosition)
		first, second FraudConnectOptions
		want          [2]FraudLicenseErrorCode
	}{
		{standard, insurance, banking, [2]FraudLicenseErrorCode{FraudPackNotCovered, "ok"}},
		{standard, banking, insurance, [2]FraudLicenseErrorCode{"ok", FraudPackNotCovered}},
		{trial, FraudConnectOptions{RefuseTrial: true}, FraudConnectOptions{}, [2]FraudLicenseErrorCode{FraudLicenseTypeRefused, "ok"}},
		{trial, FraudConnectOptions{}, FraudConnectOptions{RefuseTrial: true}, [2]FraudLicenseErrorCode{"ok", FraudLicenseTypeRefused}},
	} {
		for _, order := range [][2]int{{0, 1}, {1, 0}} {
			s := newLicenseServer(t)
			c := s.client("org_bank")
			held := holdReads(c)
			var turns [2]chan FraudLicensePosition
			var results [2]chan FraudLicenseErrorCode
			for n, opts := range []FraudConnectOptions{tc.first, tc.second} {
				result, opts := make(chan FraudLicenseErrorCode, 1), opts
				results[n] = result
				go func() {
					_, err := c.Fraud.Connect(opts)
					result <- outcomeOf(err)
				}()
				turns[n] = <-held.arrived
			}
			for _, n := range order {
				turns[n] <- positionWith(t, tc.change)
				if got := <-results[n]; got != tc.want[n] {
					t.Errorf("case %d, order %v: connect %d = %s, want %s", i, order, n, got, tc.want[n])
				}
			}
			reads := 0
			c.Fraud.connection.fetch = func() (*FraudLicensePosition, error) {
				reads++
				position := positionWith(t, tc.change)
				return &position, nil
			}
			_, err := c.Fraud.IngestEvents(fraudEventsBody())
			if got := outcomeOf(err); got != tc.want[1] {
				t.Errorf("case %d, order %v: send = %s, want %s", i, order, got, tc.want[1])
			}
			// The last connect's answer is kept when it passed, whatever came of the other.
			if want := map[bool]int{true: 0, false: 1}[tc.want[1] == "ok"]; reads != want {
				t.Errorf("case %d, order %v: %d reads, want %d", i, order, reads, want)
			}
		}
	}
}

func TestFraudConnectDoesNotJoinAnEarlierRead(t *testing.T) {
	s := newLicenseServer(t)
	c := s.client("org_bank")
	held := holdReads(c)
	early := make(chan error, 1)
	go func() {
		_, err := c.Fraud.IngestEvents(fraudEventsBody())
		early <- err
	}()
	before := <-held.arrived
	connected := make(chan *FraudLicensePosition, 1)
	go func() {
		position, err := c.Fraud.Connect(FraudConnectOptions{})
		if err != nil {
			t.Error(err)
		}
		connected <- position
	}()
	(<-held.arrived) <- positionWith(t, func(p *FraudLicensePosition) { p.TermsAccepted = false })
	if position := <-connected; position == nil || position.TermsAccepted {
		t.Errorf("position = %+v", position)
	}
	before <- positionWith(t, func(p *FraudLicensePosition) { p.Ready, p.Problems = false, []string{"LICENSE_EXPIRED"} })
	if err := <-early; err != nil {
		t.Error(err)
	}
	// The older answer neither replaces nor ends the newer one: another read would wait here for ever.
	if _, err := c.Fraud.IngestEvents(fraudEventsBody()); err != nil {
		t.Error(err)
	}
}

// overlap is sends that wait on one read, and a connect made after them: both reads are held.
type overlap struct {
	s            *licenseServer
	c            *Client
	held         *heldReads
	sends        chan FraudLicenseErrorCode
	connected    chan FraudLicenseErrorCode
	older, newer chan FraudLicensePosition
}

func newOverlap(t *testing.T, sends int) *overlap {
	t.Helper()
	s := newLicenseServer(t)
	o := &overlap{s: s, c: s.client("org_bank"), sends: make(chan FraudLicenseErrorCode, sends), connected: make(chan FraudLicenseErrorCode, 1)}
	o.held = holdReads(o.c)
	for i := 0; i < sends; i++ {
		go func() {
			_, err := o.c.Fraud.IngestEvents(fraudEventsBody())
			o.sends <- outcomeOf(err)
		}()
	}
	o.older = <-o.held.arrived
	waitForSends(t, sends)
	go func() {
		_, err := o.c.Fraud.Connect(FraudConnectOptions{})
		o.connected <- outcomeOf(err)
	}()
	o.newer = <-o.held.arrived
	return o
}

// waitForSends returns once n goroutines wait for a license read inside a send.
func waitForSends(t *testing.T, n int) {
	t.Helper()
	deadline, buf := time.Now().Add(10*time.Second), make([]byte, 1<<20)
	for time.Now().Before(deadline) {
		waiting := 0
		for _, stack := range strings.Split(string(buf[:runtime.Stack(buf, true)]), "\n\n") {
			if strings.Contains(strings.SplitN(stack, "\n", 2)[0], "[chan receive") && strings.Contains(stack, "(*fraudConnection).send(") {
				waiting++
			}
		}
		if waiting == n {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("%d sends never waited", n)
}

func wantSends(t *testing.T, o *overlap, n int, want FraudLicenseErrorCode) {
	t.Helper()
	for i := 0; i < n; i++ {
		select {
		case got := <-o.sends:
			if got != want {
				t.Errorf("send = %s, want %s", got, want)
			}
		case <-o.held.arrived:
			t.Fatal("another read")
		}
	}
}

func TestFraudSendsThatWaitWhileAConnectIsRefused(t *testing.T) {
	expired := positionWith(t, func(p *FraudLicensePosition) { p.Ready, p.Problems = false, []string{"LICENSE_EXPIRED"} })
	for _, n := range []int{1, 3} {
		o := newOverlap(t, n)
		o.newer <- expired
		if got := <-o.connected; got != FraudLicenseExpired {
			t.Errorf("connect = %s", got)
		}
		o.older <- positionWith(t, nil)
		// They ask once more, together.
		select {
		case again := <-o.held.arrived:
			waitForSends(t, n)
			again <- expired
		case got := <-o.sends:
			t.Fatalf("a send went by the older read: %s, calls %v", got, o.s.seen())
		}
		wantSends(t, o, n, FraudLicenseExpired)
		wantCalls(t, o.s)
	}
}

func TestFraudSendGoesByAConnectStillUnderWay(t *testing.T) {
	o := newOverlap(t, 1)
	o.older <- positionWith(t, nil)
	select {
	case got := <-o.sends:
		t.Fatalf("a send went by the older read: %s", got)
	case <-time.After(50 * time.Millisecond):
	}
	o.newer <- positionWith(t, func(p *FraudLicensePosition) { p.Ready, p.Problems = false, []string{"LICENSE_EXPIRED"} })
	wantSends(t, o, 1, FraudLicenseExpired)
	if got := <-o.connected; got != FraudLicenseExpired {
		t.Errorf("connect = %s", got)
	}
	wantCalls(t, o.s)
}

func TestFraudSendGoesByANewerConnectThatPassed(t *testing.T) {
	expired := positionWith(t, func(p *FraudLicensePosition) { p.Ready, p.Problems = false, []string{"LICENSE_EXPIRED"} })
	// A read that names no organisation is one that failed.
	for _, older := range []FraudLicensePosition{expired, {}} {
		for _, n := range []int{1, 3} {
			o := newOverlap(t, n)
			o.newer <- positionWith(t, nil)
			if got := <-o.connected; got != "ok" {
				t.Errorf("connect = %s", got)
			}
			o.older <- older
			wantSends(t, o, n, "ok")
			if got := o.s.count(callEvents); got != n {
				t.Errorf("%d sends, want %d", got, n)
			}
		}
	}
}

func TestFraudReadOvertakenByAServerRefusal(t *testing.T) {
	s := newLicenseServer(t)
	c := s.client("org_bank")
	if _, err := c.Fraud.Connect(FraudConnectOptions{}); err != nil {
		t.Fatal(err)
	}
	held := holdReads(c)
	calling, refuse, refused := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		refused <- c.Fraud.connection.send(func(func(error) error) error {
			close(calling)
			<-refuse
			return &APIError{Code: "LICENSE_REQUIRED", Message: "x", StatusCode: 403}
		})
	}()
	<-calling
	c.Fraud.connection.mu.Lock()
	c.Fraud.connection.kept = nil
	c.Fraud.connection.mu.Unlock()
	sent := make(chan FraudLicenseErrorCode, 1)
	go func() {
		_, err := c.Fraud.IngestEvents(fraudEventsBody())
		sent <- outcomeOf(err)
	}()
	overtaken := <-held.arrived
	close(refuse)
	if err := <-refused; err == nil {
		t.Error("no refusal")
	}
	overtaken <- positionWith(t, nil)
	select {
	case again := <-held.arrived:
		again <- positionWith(t, func(p *FraudLicensePosition) { p.Ready, p.Problems = false, []string{"LICENSE_EXPIRED"} })
	case got := <-sent:
		t.Fatalf("the send went by the older read: %s", got)
	}
	if got := <-sent; got != FraudLicenseExpired {
		t.Errorf("send = %s", got)
	}
	wantCalls(t, s, callLicense)
}

func TestFraudConnectAnswersACopy(t *testing.T) {
	s := newLicenseServer(t)
	s.set(map[string]interface{}{"exemption": "first_party"}, nil)
	c := s.client("org_bank")
	position, err := c.Fraud.Connect(FraudConnectOptions{RefuseTrial: true, Packs: []string{"banking"}})
	if err != nil {
		t.Fatal(err)
	}
	kept := c.Fraud.connection.kept
	position.Ready = false
	position.License.Type = "trial"
	*position.License.Edition = "changed"
	*position.Exemption = "changed"
	position.Packs[0].Active = false
	*position.Packs[1].PausedBy = "changed"
	if *kept.License.Edition != "ENTERPRISE" || *kept.Exemption != "first_party" || *kept.Packs[1].PausedBy != "not_licensed" {
		t.Error("the kept position was changed")
	}
	if _, err := c.Fraud.IngestEvents(fraudEventsBody()); err != nil {
		t.Error(err)
	}
	wantCalls(t, s, callLicense, callEvents)
}

func TestFraudBadAnswer(t *testing.T) {
	for _, data := range []string{`null`, `{}`, `{"licensee":null,"ready":true}`, `{"licensee":{"organizationId":7},"ready":true}`, `"text"`} {
		var calls []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls = append(calls, r.Method+" "+r.URL.Path)
			_, _ = w.Write([]byte(`{"success":true,"data":` + data + `}`))
		}))
		c := NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL, FraudLicensee: "org_bank"})
		_, connect := c.Fraud.Connect(FraudConnectOptions{})
		_, ingest := c.Fraud.IngestEvents(fraudEventsBody())
		_, license := c.Fraud.License()
		for _, err := range []error{connect, ingest, license} {
			var refused *FraudLicenseError
			if err == nil || errors.As(err, &refused) {
				t.Errorf("%s: err = %v", data, err)
			}
		}
		srv.Close()
		if !reflect.DeepEqual(calls, []string{callLicense, callLicense, callLicense}) {
			t.Errorf("%s: calls = %v", data, calls)
		}
	}
}

func TestFraudNothingIsSentAfterARefusal(t *testing.T) {
	s := newLicenseServer(t)
	s.set(notReady("LICENSE_EXPIRED"), nil)
	c := s.client("org_bank")
	_, err := c.Fraud.IngestEvents(fraudEventsBody())
	wantLicenseError(t, err, FraudLicenseExpired)
	_, err = c.Fraud.EventCatalog()
	wantLicenseError(t, err, FraudLicenseExpired)
	wantCalls(t, s, callLicense, callLicense)

	// The next call asks again, and a refused Connect ends the kept answer.
	s.set(nil, nil)
	if _, err := c.Fraud.IngestEvents(fraudEventsBody()); err != nil {
		t.Fatal(err)
	}
	s.set(notReady("LICENSE_REVOKED"), nil)
	_, err = c.Fraud.Connect(FraudConnectOptions{})
	wantLicenseError(t, err, FraudLicenseRevoked)
	_, err = c.Fraud.IngestEvents(fraudEventsBody())
	wantLicenseError(t, err, FraudLicenseRevoked)
	if s.count(callEvents) != 1 {
		t.Errorf("%d sends", s.count(callEvents))
	}
}

func TestFraudServerRefusalDropsTheAnswer(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
		checks int
	}{
		{403, "LICENSE_REQUIRED", 2}, {409, "NO_ACTIVE_PACK", 2}, {409, "TOKEN_KEY_MISMATCH", 1}, {403, "FORBIDDEN", 1},
	} {
		s := newLicenseServer(t)
		s.set(nil, &APIError{Code: tc.code, Message: "x", StatusCode: tc.status})
		c := s.client("org_bank")
		_, err := c.Fraud.IngestEvents(fraudEventsBody())
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != tc.status || apiErr.Code != tc.code {
			t.Errorf("err = %v", err)
		}
		s.set(nil, nil)
		if _, err := c.Fraud.EventCatalog(); err != nil {
			t.Error(err)
		}
		if got := s.count(callLicense); got != tc.checks {
			t.Errorf("%s: %d checks, want %d", tc.code, got, tc.checks)
		}
	}
}

// With FailOpen a lost call answers an empty result: a lost check must not look like one.
func TestFraudCheckThatFailsSendsNothing(t *testing.T) {
	var mu sync.Mutex
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls = append(calls, r.Method+" "+r.URL.Path)
		mu.Unlock()
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	c := NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL, DisableRetries: true, FailOpen: true, FraudLicensee: "org_bank"})
	tryAll := func() {
		t.Helper()
		_, ingest := c.Fraud.IngestEvents(fraudEventsBody())
		_, catalog := c.Fraud.EventCatalog()
		_, connect := c.Fraud.Connect(FraudConnectOptions{})
		_, license := c.Fraud.License()
		for _, err := range []error{ingest, catalog, connect, license} {
			var refused *FraudLicenseError
			if err == nil || errors.As(err, &refused) {
				t.Errorf("err = %v", err)
			}
		}
	}
	tryAll()
	srv.Close()
	if !reflect.DeepEqual(calls, []string{callLicense, callLicense, callLicense, callLicense}) {
		t.Errorf("calls = %v", calls)
	}
	tryAll()
}

func TestFraudEarlierMethodsAskForNoLicense(t *testing.T) {
	s := newLicenseServer(t)
	if _, err := s.client("").Fraud.Terms.Status(); err != nil {
		t.Fatal(err)
	}
	wantCalls(t, s, "GET /api/v1/fraud/terms/status")
}

// retryClient sends again up to twice. Every event send gets a 503; before the first is answered, meanwhile is done.
func retryClient(t *testing.T, s *licenseServer, meanwhile func(c *Client)) *Client {
	t.Helper()
	s.set(nil, &APIError{Code: "SERVICE_UNAVAILABLE", Message: "the send's own error", StatusCode: 503})
	c := NewClient(ClientConfig{APIKey: "test", BaseURL: s.URL, FailOpen: true, FraudLicensee: "org_bank"})
	var once sync.Once
	c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method+" "+r.URL.Path == callEvents {
			// After the answer: what happens while the send waits.
			resp, err := http.DefaultTransport.RoundTrip(r)
			once.Do(func() { meanwhile(c) })
			return resp, err
		}
		return http.DefaultTransport.RoundTrip(r)
	})
	return c
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFraudRefusalStopsASendThatWaitsToBeSentAgain(t *testing.T) {
	expired := notReady("LICENSE_EXPIRED")
	for name, meanwhile := range map[string]func(s *licenseServer, c *Client){
		"a connect refused": func(s *licenseServer, c *Client) {
			s.set(expired, nil)
			_, err := c.Fraud.Connect(FraudConnectOptions{})
			wantLicenseError(t, err, FraudLicenseExpired)
		},
		"another send refused by the server": func(s *licenseServer, c *Client) {
			s.set(expired, &APIError{Code: "LICENSE_REQUIRED", Message: "x", StatusCode: 403})
			if _, err := c.Fraud.EventCatalog(); err == nil {
				t.Error("no refusal")
			}
		},
		"another send refused once the kept answer expired": func(s *licenseServer, c *Client) {
			s.set(expired, nil)
			c.Fraud.connection.mu.Lock()
			c.Fraud.connection.until = time.Time{}
			c.Fraud.connection.mu.Unlock()
			_, err := c.Fraud.EventCatalog()
			wantLicenseError(t, err, FraudLicenseExpired)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newLicenseServer(t)
			c := retryClient(t, s, func(c *Client) { meanwhile(s, c) })
			_, err := c.Fraud.IngestEvents(fraudEventsBody())
			wantLicenseError(t, err, FraudLicenseExpired)
			if got := s.count(callEvents); got != 1 {
				t.Errorf("%d sends, want 1", got)
			}
		})
	}
}

func TestFraudSendIsSentAgain(t *testing.T) {
	// No refusal meanwhile: sent again, with no new check.
	s := newLicenseServer(t)
	c := retryClient(t, s, func(*Client) {})
	var apiErr *APIError
	if _, err := c.Fraud.IngestEvents(fraudEventsBody()); !errors.As(err, &apiErr) || apiErr.StatusCode != 503 {
		t.Errorf("err = %v", err)
	}
	wantCalls(t, s, callLicense, callEvents, callEvents, callEvents)

	// A connect that passed meanwhile: its answer is gone by, with no third check.
	s = newLicenseServer(t)
	c = retryClient(t, s, func(c *Client) {
		s.set(nil, nil)
		if _, err := c.Fraud.Connect(FraudConnectOptions{Packs: []string{"banking"}}); err != nil {
			t.Error(err)
		}
	})
	if _, err := c.Fraud.IngestEvents(fraudEventsBody()); err != nil {
		t.Error(err)
	}
	wantCalls(t, s, callLicense, callEvents, callLicense, callEvents)
}

func TestFraudSendEndsWithItsOwnErrorWhenTheNewCheckFails(t *testing.T) {
	s := newLicenseServer(t)
	c := retryClient(t, s, func(c *Client) {
		c.Fraud.connection.forget()
		c.Fraud.connection.fetch = func() (*FraudLicensePosition, error) { return nil, errors.New("no license answer") }
	})
	var apiErr *APIError
	if _, err := c.Fraud.IngestEvents(fraudEventsBody()); !errors.As(err, &apiErr) || apiErr.Message != "the send's own error" {
		t.Errorf("err = %v", err)
	}
	if got := s.count(callEvents); got != 1 {
		t.Errorf("%d sends, want 1", got)
	}
}
