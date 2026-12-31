// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// The license check in front of fraud event intake: Fraud.License, Fraud.Connect, and the check IngestEvents, SendAccess and
// EventCatalog make before they send.
//
// The server is the enforcement: the organisation comes from the key, and the packs from its live grants. This check can
// be edited out by whoever holds the code. It gives an early, clear refusal, and stops one customer's deployment being run
// with another customer's key. It holds no licensing rule: it goes by the server's ready, problems, covered and active.
//
// CHANGELOG (2026-12-19, v1.20.0 pending): created. 2026-12-20: a send that waited on a read goes by the newer one when a
// connect was made meanwhile.
//
// CHANGELOG (2026-12-22, v1.22.0 pending, fraud pilot path Task 7): FraudLicensePosition.Pilots. Task 8:
// PausedBy may be pilot_ended.
//
// CHANGELOG (2026-12-27, v1.27.0 pending, platformxe#135): a send that waits to be sent again is checked again when the
// license was refused meanwhile, or a connect was made; it was sent all the same.
// =============================================================================

package platformxe

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

const fraudLicensePath = "/api/v1/fraud/license"

// fraudLicenseKeep is how long a position is gone by before the server is asked again.
const fraudLicenseKeep = 10 * time.Minute

// FraudLicenseErrorCode is why the fraud license check refused.
type FraudLicenseErrorCode string

const (
	// FraudLicenseeNotSet: ClientConfig.FraudLicensee is empty.
	FraudLicenseeNotSet FraudLicenseErrorCode = "LICENSEE_NOT_SET"
	// FraudLicenseeMismatch: the API key belongs to another organisation than FraudLicensee.
	FraudLicenseeMismatch FraudLicenseErrorCode = "LICENSEE_MISMATCH"
	// FraudLicenseRequired: no live license covers a fraud pack that is switched on.
	FraudLicenseRequired FraudLicenseErrorCode = "LICENSE_REQUIRED"
	FraudLicenseExpired  FraudLicenseErrorCode = "LICENSE_EXPIRED"
	FraudLicenseRevoked  FraudLicenseErrorCode = "LICENSE_REVOKED"
	// FraudLicenseRegistrationChanged: the organisation's verified registration is no longer the one its license was
	// issued for.
	FraudLicenseRegistrationChanged FraudLicenseErrorCode = "LICENSE_REGISTRATION_CHANGED"
	// FraudLicenseTypeRefused: the license is a trial, and RefuseTrial is set.
	FraudLicenseTypeRefused FraudLicenseErrorCode = "LICENSE_TYPE_REFUSED"
	// FraudPackNotCovered: a pack named in Packs is not covered by the license.
	FraudPackNotCovered FraudLicenseErrorCode = "PACK_NOT_COVERED"
	// FraudPackNotActive: a pack named in Packs is not switched on, or no pack is.
	FraudPackNotActive    FraudLicenseErrorCode = "PACK_NOT_ACTIVE"
	FraudTermsNotAccepted FraudLicenseErrorCode = "TERMS_NOT_ACCEPTED"
	// FraudNotReady: any other reason. The message holds the server's code.
	FraudNotReady FraudLicenseErrorCode = "NOT_READY"
)

// FraudLicenseError says the organisation is not licensed for the call. Connect, IngestEvents, SendAccess and EventCatalog return it
// before the call is made: nothing was sent. Read it with errors.As.
//
// It may also be returned before the call is sent again (v1.27.0): an earlier attempt had no answer, or a temporary error,
// so its events may be stored. Sending them again later is safe.
type FraudLicenseError struct {
	Code    FraudLicenseErrorCode
	Message string
}

func (e *FraudLicenseError) Error() string {
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

// DUPLICATION: the keys mirror FRAUD_INTAKE_PROBLEMS in src/lib/services/fraud/activation/internal/intake-standing.ts;
// src/lib/api/sdk-fraud-license-codes.test.ts fails CI when they differ. A problem not here is FraudNotReady.
var fraudProblemCodes = map[string]FraudLicenseErrorCode{
	"LICENSE_EXPIRED":              FraudLicenseExpired,
	"LICENSE_REVOKED":              FraudLicenseRevoked,
	"LICENSE_REGISTRATION_CHANGED": FraudLicenseRegistrationChanged,
	"LICENSE_REQUIRED":             FraudLicenseRequired,
	"DETECTION_PACK_REQUIRED":      FraudNotReady,
	"FRAUD_TERMS_REQUIRED":         FraudTermsNotAccepted,
	"DEMO_ORGANIZATION":            FraudNotReady,
	"DELETION_IN_PROGRESS":         FraudNotReady,
	"NO_ACTIVE_PACK":               FraudPackNotActive,
}

// FraudLicensee is the key's organisation.
type FraudLicensee struct {
	OrganizationID string `json:"organizationId"`
	Name           string `json:"name"`
}

// FraudLicenseTerms is the license that covers the organisation, live or not.
type FraudLicenseTerms struct {
	Type        string  `json:"type"`    // trial, standard
	Edition     *string `json:"edition"` // PRO, ENTERPRISE
	State       string  `json:"state"`   // valid, grace, lapsed, revoked
	ExpiresAt   string  `json:"expiresAt"`
	GraceEndsAt string  `json:"graceEndsAt"`
	DaysLeft    int     `json:"daysLeft"` // negative after the expiry day
	Live        bool    `json:"live"`
}

// FraudPackStanding is one pack or add-on.
type FraudPackStanding struct {
	ID   string `json:"id"`   // such as banking, or insurance.health for an add-on
	Kind string `json:"kind"` // pack, addon
	// Covered: the organisation may run it.
	Covered bool `json:"covered"`
	// Active: switched on and not paused. Its event types are taken.
	Active bool `json:"active"`
	// PausedBy is why one that is switched on is paused: license_expired, license_revoked, registration_changed,
	// not_licensed, pilot_ended (switched on through a pilot that has ended or was withdrawn) or parent.
	PausedBy *string `json:"pausedBy"`
}

// FraudLicensePosition is what the key's own organisation is licensed for.
type FraudLicensePosition struct {
	Licensee FraudLicensee `json:"licensee"`
	// License is nil when none covers the organisation. A revoked one covers nobody: read Problems.
	License *FraudLicenseTerms `json:"license"`
	// Exemption is first_party or demo when the organisation needs no license.
	Exemption            *string             `json:"exemption"`
	DetectionPackEnabled bool                `json:"detectionPackEnabled"`
	TermsAccepted        bool                `json:"termsAccepted"`
	Packs                []FraudPackStanding `json:"packs"`
	// Ready: nothing about the organisation refuses its events. A call still can be refused for what it holds.
	Ready bool `json:"ready"`
	// Problems is every reason it is not ready.
	Problems []string `json:"problems"`
	// Pilots is the organisation's own live pilot grants, packs before add-ons; empty when none (v1.22.0).
	Pilots []LicensePilotGrant `json:"pilots"`
}

// FraudConnectOptions is what Connect asks of the license.
type FraudConnectOptions struct {
	// Packs and add-ons that must be covered and active, such as banking. Without it, one active pack is enough.
	Packs []string
	// RefuseTrial refuses a trial license.
	RefuseTrial bool
}

// License answers what the key's own organisation is licensed for, and every reason it may not send events (GET
// /api/v1/fraud/license, scope fraud:ingest). It refuses nothing: Connect does.
func (s *FraudService) License() (*FraudLicensePosition, error) {
	return s.connection.license()
}

// Connect checks, before sending events, that this deployment may: the key belongs to ClientConfig.FraudLicensee, the
// organisation's license lets it send, and each pack in Packs is covered and active. It answers the position, or a
// *FraudLicenseError whose Code says why. When the check itself fails, the error is the usual one of a request.
//
// IngestEvents, SendAccess and EventCatalog make the same check by themselves, with the options of the last Connect made (of two that
// overlap too, and passed or refused), and go by one answer for 10 minutes. One that is waiting for its check when you
// connect does not go by the answer it was waiting for: it goes by the one Connect gets, or, when Connect has already
// been refused, asks once more and goes by that. Call this at start-up to be told at once. It always asks the server. Keep one client
// for the life of the process: each check is one of the key's 1,200 calls an hour.
//
// The server is the enforcement: the organisation comes from the key, and the packs from its live grants. This check can
// be edited out by whoever holds the code. It gives an early, clear refusal, and stops one customer's deployment being run
// with another customer's key.
func (s *FraudService) Connect(opts FraudConnectOptions) (*FraudLicensePosition, error) {
	return s.connection.connect(opts)
}

// fraudConnection is one client's license check, and the answer it goes by.
type fraudConnection struct {
	client   *Client
	licensee string
	now      func() time.Time
	fetch    func() (*FraudLicensePosition, error)

	mu      sync.Mutex
	options FraudConnectOptions
	kept    *FraudLicensePosition
	until   time.Time
	reading *fraudLicenseRead
	// turn counts what makes every earlier read out of date: a connect, and a license refusal by the server.
	turn int
	// refusals counts the refusals by this check. They leave turn alone: the sends that shared the read share its refusal.
	refusals int
}

// fraudMark is the moment a send was let through: the turn and the refusals as they stood.
type fraudMark struct{ turn, refusals int }

func newFraudConnection(client *Client, licensee string) *fraudConnection {
	c := &fraudConnection{client: client, licensee: licensee, now: time.Now}
	c.fetch = c.license
	return c
}

// fraudLicenseRead is a read under way. Its results are set before done is closed.
type fraudLicenseRead struct {
	done     chan struct{}
	position *FraudLicensePosition
	err      error
}

func (c *fraudConnection) license() (*FraudLicensePosition, error) {
	var position FraudLicensePosition
	if err := c.client.doRequestTypedOpts("GET", fraudLicensePath, nil, nil, nil, callOptions{noFailOpen: true}, &position); err != nil {
		return nil, err
	}
	if position.Licensee.OrganizationID == "" {
		return nil, errors.New("the fraud license answer names no organisation")
	}
	return &position, nil
}

// connect asks the server with a read of its own, and judges the answer by its own options. From the moment it is made,
// they bind the sends too, passed or refused, until the next connect: of two that overlap, the one made last.
func (c *fraudConnection) connect(opts FraudConnectOptions) (*FraudLicensePosition, error) {
	if err := c.stated(); err != nil {
		return nil, err
	}
	opts.Packs = append([]string(nil), opts.Packs...)
	read := &fraudLicenseRead{done: make(chan struct{})}
	c.mu.Lock()
	c.options, c.kept, c.reading = opts, nil, read
	c.turn++
	c.mu.Unlock()
	position, err := c.read(read)
	if err != nil {
		return nil, err
	}
	if err := c.judge(position, opts); err != nil {
		return nil, err
	}
	// A copy, pointers too: the caller may change it, and other goroutines read the kept one.
	var answer FraudLicensePosition
	data, err := json.Marshal(position)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &answer); err != nil {
		return nil, err
	}
	return &answer, nil
}

// send makes the call if the license lets it. The call takes the beforeRetry of its request: when a refusal or a connect
// came since it was let through, the license must let it through once more. When that check itself fails, the call ends with
// its own last error, which says what became of it.
func (c *fraudConnection) send(call func(beforeRetry func(error) error) error) error {
	if err := c.stated(); err != nil {
		return err
	}
	mark, err := c.pass()
	if err != nil {
		return err
	}
	err = call(func(lastErr error) error {
		for mark != c.mark() {
			passed, err := c.pass()
			var refused *FraudLicenseError
			if errors.As(err, &refused) {
				return err
			}
			if err != nil {
				return lastErr
			}
			mark = passed
		}
		return nil
	})
	var refused *APIError
	if errors.As(err, &refused) &&
		((refused.StatusCode == http.StatusForbidden && refused.Code == "LICENSE_REQUIRED") ||
			(refused.StatusCode == http.StatusConflict && refused.Code == "NO_ACTIVE_PACK")) {
		c.forget()
	}
	return err
}

func (c *fraudConnection) mark() fraudMark {
	c.mu.Lock()
	defer c.mu.Unlock()
	return fraudMark{c.turn, c.refusals}
}

// pass answers the moment at which the license lets a send through, or the refusal.
func (c *fraudConnection) pass() (fraudMark, error) {
	refusals := c.mark().refusals
	position, opts, turn, err := c.position()
	if err != nil {
		return fraudMark{}, err
	}
	return fraudMark{turn, refusals}, c.judge(position, opts)
}

func (c *fraudConnection) stated() error {
	if c.licensee == "" {
		return &FraudLicenseError{FraudLicenseeNotSet, "Pass the id of the organisation this deployment was licensed for: ClientConfig{FraudLicensee: ...}."}
	}
	return nil
}

func (c *fraudConnection) judge(position *FraudLicensePosition, opts FraudConnectOptions) error {
	refused := checkFraudPosition(position, c.licensee, opts)
	if refused == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refusals++
	// Not the answer of another connect made since.
	if c.kept == position {
		c.kept = nil
	}
	return refused
}

// position is the kept one, or a new one, the options that bind it and the turn: all as they stand at one moment. Sends made
// while one read is under way share it, and its failure. A read that went out of date while this waited, answer or failure,
// is not gone by: the position is taken again.
func (c *fraudConnection) position() (*FraudLicensePosition, FraudConnectOptions, int, error) {
	for {
		c.mu.Lock()
		if c.kept != nil && c.now().Before(c.until) {
			defer c.mu.Unlock()
			return c.kept, c.options, c.turn, nil
		}
		turn, read := c.turn, c.reading
		own := read == nil
		if own {
			read = &fraudLicenseRead{done: make(chan struct{})}
			c.reading = read
		}
		c.mu.Unlock()
		if own {
			_, _ = c.read(read) // its results are in read
		} else {
			<-read.done
		}
		c.mu.Lock()
		current, opts := c.turn == turn, c.options
		c.mu.Unlock()
		if current {
			return read.position, opts, turn, read.err
		}
	}
}

// read asks the server, for this call and for those that wait on read.
func (c *fraudConnection) read(read *fraudLicenseRead) (*FraudLicensePosition, error) {
	read.position, read.err = c.fetch()

	c.mu.Lock()
	// Not one that forget let go of, or that a later connect replaced.
	if c.reading == read {
		c.reading = nil
		if read.err == nil {
			c.kept, c.until = read.position, c.now().Add(fraudLicenseKeep)
		}
	}
	c.mu.Unlock()
	close(read.done)
	return read.position, read.err
}

func (c *fraudConnection) forget() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.kept, c.reading = nil, nil
	c.turn++
}

func checkFraudPosition(position *FraudLicensePosition, licensee string, opts FraudConnectOptions) *FraudLicenseError {
	if position.Licensee.OrganizationID != licensee {
		return &FraudLicenseError{FraudLicenseeMismatch, "This API key does not belong to the organisation set as FraudLicensee."}
	}
	if opts.RefuseTrial && position.License != nil && position.License.Type == "trial" {
		return &FraudLicenseError{FraudLicenseTypeRefused, "The license is a trial, and RefuseTrial is set."}
	}
	if !position.Ready || len(position.Problems) > 0 {
		code, why := FraudNotReady, "no reason given"
		if len(position.Problems) > 0 {
			if known, ok := fraudProblemCodes[position.Problems[0]]; ok {
				code = known
			}
			why = strings.Join(position.Problems, ", ")
		}
		return &FraudLicenseError{code, fmt.Sprintf("The organisation cannot send fraud events now: %s.", why)}
	}
	standing := make(map[string]FraudPackStanding, len(position.Packs))
	for _, pack := range position.Packs {
		standing[pack.ID] = pack
	}
	for _, id := range opts.Packs {
		pack := standing[id]
		if !pack.Covered {
			return &FraudLicenseError{FraudPackNotCovered, fmt.Sprintf("The organisation is not licensed for the fraud pack %s.", id)}
		}
		if !pack.Active {
			return &FraudLicenseError{FraudPackNotActive, fmt.Sprintf("The fraud pack %s is not active for the organisation.", id)}
		}
	}
	return nil
}
