// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-09-15): gofmt only — the FraudService sub-namespace list
// is now a tab-indented doc-comment code block, as gofmt (Go 1.19+) requires.
// CHANGELOG (2026-11-07, v1.9.0 pending): Activate turns the Detection Pack
// on for the key's own organisation (POST /api/v1/fraud/activate).
// CHANGELOG (2026-11-18, v1.12.0 pending): Rules.Publish and Rules.Archive
// post to /api/v1/fraud/rules/:id/transition {target}; they posted to
// /rules/:id/publish and /rules/:id/archive, which do not exist (every call was
// a 404). Rules.Transition, Rules.Draft, Rules.Shadow, Rules.ShadowReport, the
// FraudRuleStatus* constants and FraudRuleTransitions added. Cases.Transition
// documents 409 CASE_AT_MLRO_STAGE (ErrCodeCaseAtMlroStage).
// CHANGELOG (2026-11-18, v1.12.0 pending, review round 1): FraudRuleTransitions
// carries a DUPLICATION marker naming the server table it mirrors;
// src/lib/api/sdk-fraud-rule-transitions.test.ts fails CI when they differ.
// CHANGELOG (2026-11-19, v1.13.0 pending, X12): the rule paths are constants
// (fraudRuleByIDPath, ...; the id is path-escaped); Rules.Transition and
// TransitionAtVersion document 409 FEED_MISSING (ErrCodeFeedMissing) and
// FEED_NOT_REALTIME (ErrCodeFeedNotRealtime); Cases.Transition documents that
// a resolve records the outcome at once.
// CHANGELOG (2026-11-21, pending, spec 03 PM-1): Decide and ShadowDecide
// document 400 CARD_NUMBER_REFUSED (ErrCodeCardNumberRefused). Fix:
// DecideRequest marshals to the nested body the routes read (subject and
// resource objects); the flat body it sent was refused (every call a 400).
// CHANGELOG (2026-11-19, v1.13.0 pending): a rule's `version` is its revision
// (it goes up on every PATCH that changes something). FraudRuleVersion reads
// it from a rule. Rules.TransitionAtVersion and Rules.UpdateAtVersion send
// expectedVersion: a rule edited since is a 409 VERSION_MISMATCH
// (ErrCodeVersionMismatch) and nothing changes. Rules.ShadowReportForVersion
// counts one revision's decisions (the report counts the current one by
// default, and returns ruleVersion and currentVersion).
// CHANGELOG (2026-12-28, v1.33.0 pending): SendAccess (POST
// /api/v1/fraud/access): who was given or lost which access, and full lists.
// Rules.Transition documents a 400 for a finding that cannot be used in a rule;
// Federation.Push documents the reasons in rulesSkipped.
// CHANGELOG (2026-12-19, v1.20.0 pending): IngestEvents (POST
// /api/v1/fraud/events) and EventCatalog (GET /api/v1/fraud/event-catalog), which
// go through the license check of Connect (fraud_license.go).
// CHANGELOG (2026-12-22, v1.22.0 pending, fraud pilot path Task 6): Rules.Transition
// and TransitionAtVersion document 409 PILOT_RULES_LOCKED
// (ErrCodePilotRulesLocked).
// CHANGELOG (2026-12-25, v1.24.0 pending): Federation.Preview and Push escape
// the group id (fillPath), wait at least 65 s and never fail open. Without a
// key only a 429 is sent again. PushWithIdempotencyKey.
// CHANGELOG (2026-12-27, v1.25.0 pending): FraudCatalogField.PlainCode (`plainCode`), so
// the event catalogue's own-code text fields decode; Format may be geohash6.
// =============================================================================

package platformxe

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

const (
	fraudRulesPath            = "/api/v1/fraud/rules"
	fraudRuleByIDPath         = "/api/v1/fraud/rules/{id}"
	fraudRuleTransitionPath   = "/api/v1/fraud/rules/{id}/transition"
	fraudRuleShadowReportPath = "/api/v1/fraud/rules/{id}/shadow-report"
)

// FraudService handles all Fraud Detection Engine endpoints (Phase 6A–6H).
//
// Sub-namespaces:
//
//	client.Fraud.Cases       — cases workflow (Phase 6E)
//	client.Fraud.Rules       — rule CRUD (Phase 6B)
//	client.Fraud.Lists       — tenant blocklists / allowlists (Phase 6C)
//	client.Fraud.Devices     — device fingerprint registry (Phase 6D)
//	client.Fraud.Terms       — T&Cs status / accept (Phase 6H)
//	client.Fraud.Federation  — federation push / preview (Phase 6G)
//
// Note: Idempotency-Key headers are not surfaced in v1; the server-side
// withIdempotency middleware degrades cleanly when no key is provided.
type FraudService struct {
	client     *Client
	connection *fraudConnection

	Cases      *FraudCasesService
	Rules      *FraudRulesService
	Lists      *FraudListsService
	Devices    *FraudDevicesService
	Terms      *FraudTermsService
	Federation *FraudFederationService
}

func newFraudService(c *Client, licensee string) *FraudService {
	s := &FraudService{client: c, connection: newFraudConnection(c, licensee)}
	s.Cases = &FraudCasesService{client: c}
	s.Rules = &FraudRulesService{client: c}
	s.Lists = &FraudListsService{client: c}
	s.Devices = &FraudDevicesService{client: c}
	s.Terms = &FraudTermsService{client: c}
	s.Federation = &FraudFederationService{client: c}
	return s
}

// ----------------------------------------------------------------------------
// /decide and /shadow-decide (Phase 6A)
// ----------------------------------------------------------------------------

// DecideRequest is the body shape for POST /api/v1/fraud/decide.
type DecideRequest struct {
	SubjectID    string                 `json:"subjectId"`
	SubjectKind  string                 `json:"subjectKind"`
	Action       string                 `json:"action"`
	ResourceKind string                 `json:"resourceKind"`
	ResourceID   string                 `json:"resourceId,omitempty"`
	Context      map[string]interface{} `json:"context,omitempty"`
}

// MarshalJSON sends the body the decide routes read:
// {subject: {id, kind}, action, resource: {kind, id?}, context?}. The flat
// subjectId / subjectKind / resourceKind fields the struct tags name were never
// read by the API (every Decide was a 400 BAD_REQUEST before 2026-11-21).
func (r DecideRequest) MarshalJSON() ([]byte, error) {
	resource := map[string]interface{}{"kind": r.ResourceKind}
	if r.ResourceID != "" {
		resource["id"] = r.ResourceID
	}
	body := map[string]interface{}{
		"subject":  map[string]interface{}{"id": r.SubjectID, "kind": r.SubjectKind},
		"action":   r.Action,
		"resource": resource,
	}
	if len(r.Context) > 0 {
		body["context"] = r.Context
	}
	return json.Marshal(body)
}

// Activate turns the Detection Pack addon on for the key's own organisation
// (POST /api/v1/fraud/activate, scope fraud:manage). Idempotent: a pack
// already on answers alreadyActive true and bills nothing again. An empty
// idempotencyKey sends no header. Accept the terms next with Terms.Accept.
// "billing" is FIRST_PARTY_METERED, PLAN_INCLUDED, INVOICED, DEMO_SEED,
// LICENSED (under an Enterprise License: nothing invoiced here) or null.
// After the licensing cut-over, with no live license grant naming a fraud
// pack, the API answers 403 ErrCodeLicenseRequired (v1.15.0).
func (s *FraudService) Activate(idempotencyKey string) (map[string]interface{}, error) {
	var headers map[string]string
	if idempotencyKey != "" {
		headers = map[string]string{"x-idempotency-key": idempotencyKey}
	}
	return s.client.doRequestWithHeaders("POST", "/api/v1/fraud/activate", map[string]interface{}{}, nil, headers)
}

// FraudIntakeEntity is a customer, account, device and so on. Its Attributes are the ones the catalogue lists for its
// type.
type FraudIntakeEntity struct {
	EntityType string `json:"entityType"`
	// ExternalRef is your own code, or a token: FraudCatalogEntity.Ref says which.
	ExternalRef string `json:"externalRef"`
	// AsOf is when the attributes were true (RFC 3339). Send the full set of attributes with it.
	AsOf       string                 `json:"asOf,omitempty"`
	Attributes map[string]interface{} `json:"attributes,omitempty"`
}

// FraudIntakeEntityRef is one party of an event.
type FraudIntakeEntityRef struct {
	Role        string `json:"role"`
	EntityType  string `json:"entityType"`
	ExternalRef string `json:"externalRef"`
}

// FraudIntakeEvent is one event. SourceEventID is your own id of it, and makes a call safe to send again.
type FraudIntakeEvent struct {
	EventType     string `json:"eventType"`
	SourceEventID string `json:"sourceEventId"`
	// OccurredAt is RFC 3339, at most 5 minutes ahead.
	OccurredAt string `json:"occurredAt"`
	// AmountMinor is in minor units (kobo); nil sends none.
	AmountMinor *int64                 `json:"amountMinor,omitempty"`
	Currency    string                 `json:"currency,omitempty"`
	EntityRefs  []FraudIntakeEntityRef `json:"entityRefs"`
	Attributes  map[string]interface{} `json:"attributes,omitempty"`
}

// FraudEventsRequest is one call: at most 500 Events and 500 Entities, and 4 MiB.
type FraudEventsRequest struct {
	// SourceID is the id of one of your data sources (portal).
	SourceID string `json:"sourceId"`
	// TokenKeyID is TokenKeyID(key).
	TokenKeyID string `json:"tokenKeyId"`
	// DryRun checks everything and stores nothing. A developer sandbox key must send it.
	DryRun   bool                `json:"dryRun,omitempty"`
	Entities []FraudIntakeEntity `json:"entities,omitempty"`
	Events   []FraudIntakeEvent  `json:"events,omitempty"`
}

// FraudIntakeIssue is one item that was not stored. It never holds a value.
type FraudIntakeIssue struct {
	// List is "entities" or "events", and Index the item's place in it as sent, from 0.
	List  string `json:"list"`
	Index int    `json:"index"`
	// Code is UNKNOWN_TYPE, UNKNOWN_FIELD, MISSING_FIELD, INVALID_VALUE, NOT_TOKENISED, OCCURRED_IN_FUTURE, TOO_OLD,
	// INVALID_AMOUNT, CURRENCY_MISMATCH or DUPLICATE_CHANGED.
	Code  string `json:"code"`
	Field string `json:"field,omitempty"`
}

// FraudEventsResult counts the events stored, those already stored with the same content, and the Issues. Stored
// entities are in none of the counts.
type FraudEventsResult struct {
	Accepted   int                `json:"accepted"`
	Duplicates int                `json:"duplicates"`
	Rejected   int                `json:"rejected"`
	Issues     []FraudIntakeIssue `json:"issues"`
	DryRun     bool               `json:"dryRun"`
}

// FraudCatalogField is one attribute: its type, and what limits its value.
type FraudCatalogField struct {
	Name string `json:"name"`
	// Type is string, integer, number, boolean, timestamp, date, money_minor, token, ref or photo.
	Type     string `json:"type"`
	Required bool   `json:"required,omitempty"`
	// Values is a closed list; KnownValues is advice.
	Values      []string `json:"values,omitempty"`
	KnownValues []string `json:"knownValues,omitempty"`
	// MaxLength of a string is 128 when 0.
	MaxLength int `json:"maxLength,omitempty"`
	// PlainCode: a string without values or format that is your own code, with no leading or trailing whitespace.
	PlainCode bool `json:"plainCode,omitempty"`
	// Format is the exact shape of a string, such as country2, mcc4, bin, month, sha256, phash or geohash6.
	Format string `json:"format,omitempty"`
	// OrDate: a timestamp may be a calendar day too.
	OrDate      bool `json:"orDate,omitempty"`
	MaxDecimals *int `json:"maxDecimals,omitempty"`
	// TokenType is the type to tokenise the value as; RefType the entity type a ref names.
	TokenType TokenType `json:"tokenType,omitempty"`
	RefType   string    `json:"refType,omitempty"`
	// List: an array of the type, at most MaxItems items, or 50 when MaxItems is 0.
	List        bool     `json:"list,omitempty"`
	MaxItems    int      `json:"maxItems,omitempty"`
	UsedBy      []string `json:"usedBy"`
	Description string   `json:"description"`
}

// FraudCatalogEntity is an entity type. Ref is "plain" (your own code), or the TokenType its ExternalRef is.
type FraudCatalogEntity struct {
	Type   string              `json:"type"`
	Ref    string              `json:"ref"`
	Fields []FraudCatalogField `json:"fields"`
}

// FraudCatalogRole is a party an event may name; Many means more than once.
type FraudCatalogRole struct {
	Role        string   `json:"role"`
	EntityTypes []string `json:"entityTypes"`
	Required    bool     `json:"required,omitempty"`
	Many        bool     `json:"many,omitempty"`
	Description string   `json:"description,omitempty"`
}

// FraudCatalogEvent is an event type. Amount is required, optional or none.
type FraudCatalogEvent struct {
	Type   string              `json:"type"`
	Roles  []FraudCatalogRole  `json:"roles"`
	Amount string              `json:"amount"`
	Fields []FraudCatalogField `json:"fields"`
}

// FraudEventCatalog is what IngestEvents takes from this organisation, by its active packs and add-ons.
type FraudEventCatalog struct {
	Packs    []string             `json:"packs"`
	Addons   []string             `json:"addons"`
	Entities []FraudCatalogEntity `json:"entities"`
	Events   []FraudCatalogEvent  `json:"events"`
}

// IngestEvents sends entities and events (POST /api/v1/fraud/events, scope fraud:ingest). Make tokens with Tokenise.
// It connects first (see Connect): a *FraudLicenseError means nothing was sent, or, when the license was refused while the
// call waited to be sent again, that it was not sent again.
//
// A refused item does not stop the others: read Issues on every call. A refusal of the whole call is an *APIError.
// Sending the same request again is safe: events already stored are counted in Duplicates. The client sends it again by
// its usual rule for a POST (no answer, 429, 502, 503 or 504; never 500). A lost call is an error even with FailOpen,
// whose empty answer would read as events stored.
func (s *FraudService) IngestEvents(req FraudEventsRequest) (*FraudEventsResult, error) {
	var result FraudEventsResult
	// The route may run for 60 s.
	opts := callOptions{timeout: 65 * time.Second, noFailOpen: true}
	err := s.connection.send(func(beforeRetry func(error) error) error {
		opts.beforeRetry = beforeRetry
		return s.client.doRequestTypedOpts("POST", "/api/v1/fraud/events", req, nil, nil, opts, &result)
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// FraudAccessRequest is one call of SendAccess: Changes or List, never both. At most 500 changes or lines, and 4 MiB.
type FraudAccessRequest struct {
	SourceID   string `json:"sourceId"`
	TokenKeyID string `json:"tokenKeyId"`
	// DryRun checks the call and stores nothing.
	DryRun  bool                 `json:"dryRun,omitempty"`
	Changes []FraudAccessChange  `json:"changes,omitempty"`
	List    *FraudAccessListPage `json:"list,omitempty"`
}

// FraudAccessChange is one permission that a member of staff was given or lost in one system.
//
// Make Staff, Actor and Approvers with Tokenise("person", id, key): the same id and key as for the staff on your events. A
// token of another type, or of another id of the same person, is taken but matches nobody.
type FraudAccessChange struct {
	// SourceChangeID is your own id of the change. The same id with the same content is a duplicate.
	SourceChangeID string `json:"sourceChangeId"`
	// Change is "granted" or "revoked".
	Change     string `json:"change"`
	Staff      string `json:"staff"`
	System     string `json:"system"`
	Permission string `json:"permission"`
	// OccurredAt is a date and time with a zone, never a date alone.
	OccurredAt string `json:"occurredAt"`
	// Actor is who made the change, and Approvers who approved it.
	Actor     string   `json:"actor,omitempty"`
	Approvers []string `json:"approvers,omitempty"`
	// ExpiresAt is when the access ends by itself.
	ExpiresAt           string `json:"expiresAt,omitempty"`
	AuthorityLimitMinor *int64 `json:"authorityLimitMinor,omitempty"`
	ReasonCode          string `json:"reasonCode,omitempty"`
}

// FraudAccessListPage is one page of a full list: who holds what in one system at AsOf. Send every page with the same
// System, ListID, AsOf and TotalLines. The list counts once all of its TotalLines have arrived.
type FraudAccessListPage struct {
	System     string            `json:"system"`
	ListID     string            `json:"listId"`
	AsOf       string            `json:"asOf"`
	TotalLines int               `json:"totalLines"`
	Lines      []FraudAccessLine `json:"lines,omitempty"`
}

// FraudAccessLine is one permission that one person holds. Give ExpiresAt when the access has an end: without it the list
// says that it has none.
type FraudAccessLine struct {
	Staff               string `json:"staff"`
	Permission          string `json:"permission"`
	ExpiresAt           string `json:"expiresAt,omitempty"`
	AuthorityLimitMinor *int64 `json:"authorityLimitMinor,omitempty"`
}

// FraudAccessResult is the answer of SendAccess. List is nil for a call with Changes.
type FraudAccessResult struct {
	Accepted   int                      `json:"accepted"`
	Duplicates int                      `json:"duplicates"`
	Rejected   int                      `json:"rejected"`
	Issues     []FraudAccessIssue       `json:"issues"`
	List       *FraudAccessListProgress `json:"list"`
	DryRun     bool                     `json:"dryRun"`
}

// FraudAccessIssue is one refused change or line. List is "changes" or "lines", and Index its place in the call. Code is
// one of UNKNOWN_FIELD, MISSING_FIELD, INVALID_VALUE, NOT_TOKENISED, OCCURRED_IN_FUTURE, TOO_OLD, INVALID_AMOUNT,
// DUPLICATE_CHANGED and SYSTEM_TAKEN.
type FraudAccessIssue struct {
	List  string `json:"list"`
	Index int    `json:"index"`
	Code  string `json:"code"`
	Field string `json:"field,omitempty"`
}

// FraudAccessListProgress says where a list stands. State is "receiving", "complete", or "not_compared": another
// list of the system with the same or a later asOf is already complete, so this one is not used.
type FraudAccessListProgress struct {
	State      string `json:"state"`
	Received   int    `json:"received"`
	TotalLines int    `json:"totalLines"`
}

// SendAccess sends who was given or lost which access, or one page of a full list of who holds what in one system (POST
// /api/v1/fraud/access, scope fraud:ingest). Controls Assurance must be switched on (409 CONTROLS_NOT_ACTIVE). It connects
// first, as IngestEvents does.
//
// Changes: a refused one does not stop the others, so read Issues on every call. A list: a page with one bad line is
// refused whole (400 BAD_REQUEST, the lines in Details["issues"] of the *APIError), and the list counts only when List.State
// is "complete".
//
// Sending the same request again is safe: what is stored already is counted in Duplicates. The client sends it again by its
// usual rule for a POST (no answer, 429, 502, 503 or 504; never 500), unless Retry-After is more than 5 seconds: then the
// error is returned at once, with RetryAfter. So is a 409 BUSY: send it again after RetryAfter seconds. Each attempt waits
// up to 155 s for an answer. A lost call is an error even with FailOpen.
//
// When ctx ends, so does the call, with ctx's error. An attempt under way may still be stored. The license check does not
// stop with ctx, because other calls share its answer: it keeps the client's own time-out. If ctx ends
// while it runs, nothing is sent; when the check itself fails, the error is the check's, not ctx's.
func (s *FraudService) SendAccess(ctx context.Context, req FraudAccessRequest) (*FraudAccessResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var result FraudAccessResult
	// The route may run for 150 s.
	opts := callOptions{ctx: ctx, timeout: 155 * time.Second, noFailOpen: true}
	err := s.connection.send(func(beforeRetry func(error) error) error {
		opts.beforeRetry = beforeRetry
		return s.client.doRequestTypedOpts("POST", "/api/v1/fraud/access", req, nil, nil, opts, &result)
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// EventCatalog answers the types and fields IngestEvents takes from this organisation (GET /api/v1/fraud/event-catalog,
// scope fraud:ingest). It connects first (see Connect).
func (s *FraudService) EventCatalog() (*FraudEventCatalog, error) {
	var catalog FraudEventCatalog
	err := s.connection.send(func(beforeRetry func(error) error) error {
		opts := callOptions{noFailOpen: true, beforeRetry: beforeRetry}
		return s.client.doRequestTypedOpts("GET", "/api/v1/fraud/event-catalog", nil, nil, nil, opts, &catalog)
	})
	if err != nil {
		return nil, err
	}
	return &catalog, nil
}

// Decide renders a production verdict. A request carrying a card number or a
// card field (pan, cvv ...) anywhere in Subject, Action, Resource or Context
// (only Context's amount value skips the number test) is refused with a 400 *APIError coded
// ErrCodeCardNumberRefused before anything is decided or recorded: send a
// token, never card data.
func (s *FraudService) Decide(req DecideRequest) (map[string]interface{}, error) {
	return s.client.doRequest("POST", "/api/v1/fraud/decide", req, nil)
}

// ShadowDecide renders a non-enforcing verdict for rule validation. It refuses
// card data as Decide does (ErrCodeCardNumberRefused).
func (s *FraudService) ShadowDecide(req DecideRequest) (map[string]interface{}, error) {
	return s.client.doRequest("POST", "/api/v1/fraud/shadow-decide", req, nil)
}

// ----------------------------------------------------------------------------
// /screen (Phase 6C)
// ----------------------------------------------------------------------------

type ScreenRequest struct {
	Name        string            `json:"name"`
	DOB         string            `json:"dob,omitempty"`
	Country     string            `json:"country,omitempty"`
	Identifiers map[string]string `json:"identifiers,omitempty"`
	Kinds       []string          `json:"kinds,omitempty"`
	Threshold   float64           `json:"threshold,omitempty"`
	DecisionID  string            `json:"decisionId,omitempty"`
	// RequireComplete refuses a screen that could not be complete: 503
	// SCREENING_INCOMPLETE. Name the Kinds with it: the default asks for "pep",
	// which may have no list.
	RequireComplete bool `json:"requireComplete,omitempty"`
}

// Screen runs a sanctions / blocklist screen (no PEP list is loaded yet). No hits means clear only
// when "complete" is true: "coverage" says, for each kind, which lists were
// checked and how fresh they are. With RequireComplete a lost call is an error
// even when FailOpen is on.
func (s *FraudService) Screen(req ScreenRequest) (map[string]interface{}, error) {
	return s.client.doRequestOpts("POST", "/api/v1/fraud/screen", req, nil, nil, callOptions{noFailOpen: req.RequireComplete})
}

// ----------------------------------------------------------------------------
// /decisions (Phase 6A)
// ----------------------------------------------------------------------------

type ListDecisionsParams struct {
	SubjectID string
	Verdict   string
	Limit     int
	Offset    int
}

// ListDecisions returns the audit trail.
func (s *FraudService) ListDecisions(p ListDecisionsParams) (map[string]interface{}, error) {
	q := map[string]string{}
	if p.SubjectID != "" {
		q["subjectId"] = p.SubjectID
	}
	if p.Verdict != "" {
		q["verdict"] = p.Verdict
	}
	if p.Limit > 0 {
		q["limit"] = fmt.Sprintf("%d", p.Limit)
	}
	if p.Offset > 0 {
		q["offset"] = fmt.Sprintf("%d", p.Offset)
	}
	return s.client.doRequest("GET", "/api/v1/fraud/decisions", nil, q)
}

// GetDecision fetches a single decision by id.
func (s *FraudService) GetDecision(id string) (map[string]interface{}, error) {
	return s.client.doRequest("GET", "/api/v1/fraud/decisions/"+id, nil, nil)
}

// ----------------------------------------------------------------------------
// FraudCasesService — Phase 6E
// ----------------------------------------------------------------------------

type FraudCasesService struct{ client *Client }

type ListCasesParams struct {
	Status      string
	DecisionID  string
	OverdueOnly bool
	Limit       int
	Offset      int
}

func (s *FraudCasesService) List(p ListCasesParams) (map[string]interface{}, error) {
	q := map[string]string{}
	if p.Status != "" {
		q["status"] = p.Status
	}
	if p.DecisionID != "" {
		q["decisionId"] = p.DecisionID
	}
	if p.OverdueOnly {
		q["overdueOnly"] = "true"
	}
	if p.Limit > 0 {
		q["limit"] = fmt.Sprintf("%d", p.Limit)
	}
	if p.Offset > 0 {
		q["offset"] = fmt.Sprintf("%d", p.Offset)
	}
	return s.client.doRequest("GET", "/api/v1/fraud/cases", nil, q)
}

func (s *FraudCasesService) Get(id string) (map[string]interface{}, error) {
	return s.client.doRequest("GET", "/api/v1/fraud/cases/"+id, nil, nil)
}

func (s *FraudCasesService) Open(payload map[string]interface{}) (map[string]interface{}, error) {
	return s.client.doRequest("POST", "/api/v1/fraud/cases", payload, nil)
}

func (s *FraudCasesService) Update(id string, payload map[string]interface{}) (map[string]interface{}, error) {
	return s.client.doRequest("PATCH", "/api/v1/fraud/cases/"+id, payload, nil)
}

// Transition moves a case (POST /api/v1/fraud/cases/:id/transition; payload
// target, optional resolution and note). A case at an MLRO stage (mlro,
// sar_filed, le_referred) is refused for every transition with a 409
// *APIError coded ErrCodeCaseAtMlroStage: that decision is the MLRO desk's in
// the portal, and an API key holds no desk role. A move not allowed from the
// current status, or one that lost a race, is 409 CONFLICT. A move to
// resolved records the case's outcome at once (as a portal close does), named
// api-key:<key id>; a false_positive close also withdraws the case's open
// recovery actions. The response is unchanged.
func (s *FraudCasesService) Transition(id string, payload map[string]interface{}) (map[string]interface{}, error) {
	return s.client.doRequest("POST", "/api/v1/fraud/cases/"+id+"/transition", payload, nil)
}

// ----------------------------------------------------------------------------
// FraudRulesService — Phase 6B
// ----------------------------------------------------------------------------

// FraudRulesService manages tenant fraud rules: CRUD, status transitions and
// the shadow report.
type FraudRulesService struct{ client *Client }

// The fraud rule statuses.
const (
	FraudRuleStatusDraft     = "draft"
	FraudRuleStatusShadow    = "shadow"
	FraudRuleStatusPublished = "published"
	FraudRuleStatusArchived  = "archived"
)

// FraudRuleTransitions are the moves POST /rules/:id/transition allows from
// each status: draft to shadow or archived; shadow to draft, published or
// archived; published to archived; archived is terminal.
//
// DUPLICATION: mirrors TRANSITIONS in src/lib/services/fraud/rules/api.ts
// (caldera-platformxe), so callers and the Terraform provider can check a move
// before sending it. src/lib/api/sdk-fraud-rule-transitions.test.ts parses
// both and fails CI when they differ.
var FraudRuleTransitions = map[string][]string{
	FraudRuleStatusDraft:     {FraudRuleStatusShadow, FraudRuleStatusArchived},
	FraudRuleStatusShadow:    {FraudRuleStatusDraft, FraudRuleStatusPublished, FraudRuleStatusArchived},
	FraudRuleStatusPublished: {FraudRuleStatusArchived},
	FraudRuleStatusArchived:  {},
}

func (s *FraudRulesService) List(status string) (map[string]interface{}, error) {
	q := map[string]string{}
	if status != "" {
		q["status"] = status
	}
	return s.client.doRequest("GET", fraudRulesPath, nil, q)
}

func (s *FraudRulesService) Get(id string) (map[string]interface{}, error) {
	return s.client.doRequest("GET", fillPath(fraudRuleByIDPath, id), nil, nil)
}

func (s *FraudRulesService) Create(payload map[string]interface{}) (map[string]interface{}, error) {
	return s.client.doRequest("POST", fraudRulesPath, payload, nil)
}

func (s *FraudRulesService) Update(id string, payload map[string]interface{}) (map[string]interface{}, error) {
	return s.client.doRequest("PATCH", fillPath(fraudRuleByIDPath, id), payload, nil)
}

// UpdateAtVersion is Update guarded by the version the caller last read
// (FraudRuleVersion of the rule it read): when the rule was edited since,
// the API answers 409 VERSION_MISMATCH (ErrCodeVersionMismatch) and writes
// nothing, so a stale edit never overwrites a newer one. payload is not
// modified.
func (s *FraudRulesService) UpdateAtVersion(id string, payload map[string]interface{}, expectedVersion int64) (map[string]interface{}, error) {
	body := make(map[string]interface{}, len(payload)+1)
	for k, v := range payload {
		body[k] = v
	}
	body["expectedVersion"] = expectedVersion
	return s.client.doRequest("PATCH", fillPath(fraudRuleByIDPath, id), body, nil)
}

// FraudRuleVersion is a rule's version (its revision) from a rule the API
// returned, and whether the rule carried one.
func FraudRuleVersion(rule map[string]interface{}) (int64, bool) {
	switch v := rule["version"].(type) {
	case float64:
		return int64(v), true
	case int64:
		return v, true
	case int:
		return int64(v), true
	}
	return 0, false
}

// Transition moves a rule to target (POST /api/v1/fraud/rules/:id/transition
// with {"target": target}, scope fraud:manage) and returns the rule. target is
// one of the FraudRuleStatus* constants; FraudRuleTransitions lists the moves
// allowed from each status. A move not allowed from the rule's status is a
// 409 CONFLICT *APIError, an unknown target 400, a rule not found 404.
func (s *FraudRulesService) Transition(id, target string) (map[string]interface{}, error) {
	return s.client.doRequest("POST", fillPath(fraudRuleTransitionPath, id), map[string]interface{}{"target": target}, nil)
}

// Publishing a rule that reads a feed the organisation has not sent recently
// is 409 FEED_MISSING (ErrCodeFeedMissing); one that needs a real-time
// payment feed where the pack's paymentFeed setting is not realtime is 409
// FEED_NOT_REALTIME (ErrCodeFeedNotRealtime). Publishing a rule named after
// a rule template of a pilot pack or add-on is 409 PILOT_RULES_LOCKED
// (ErrCodePilotRulesLocked): it can run in shadow only. A rule that tests a
// finding that cannot be used in a rule is a 400 (ErrCodeBadRequest), on create
// and update too. All four also apply to TransitionAtVersion.
//
// TransitionAtVersion is Transition guarded by the revision the caller
// reviewed (expectedVersion, the rule's `version`): when the rule was edited
// since, the API answers 409 VERSION_MISMATCH (ErrCodeVersionMismatch) and
// nothing changes, so a publish never carries an edit nobody reviewed.
func (s *FraudRulesService) TransitionAtVersion(id, target string, expectedVersion int64) (map[string]interface{}, error) {
	return s.client.doRequest("POST", fillPath(fraudRuleTransitionPath, id),
		map[string]interface{}{"target": target, "expectedVersion": expectedVersion}, nil)
}

// Draft moves a shadow rule back to draft (Transition(id, "draft")).
func (s *FraudRulesService) Draft(id string) (map[string]interface{}, error) {
	return s.Transition(id, FraudRuleStatusDraft)
}

// Shadow moves a draft rule to shadow: evaluated, never enforced.
func (s *FraudRulesService) Shadow(id string) (map[string]interface{}, error) {
	return s.Transition(id, FraudRuleStatusShadow)
}

// Publish publishes a shadow rule (Transition(id, "published")). A draft rule
// must go to shadow first. Before v1.12.0 it posted to /rules/:id/publish,
// which does not exist (every call was a 404).
func (s *FraudRulesService) Publish(id string) (map[string]interface{}, error) {
	return s.Transition(id, FraudRuleStatusPublished)
}

// Archive archives a rule from any status but archived (terminal).
// Before v1.12.0 it posted to /rules/:id/archive, which does not exist.
func (s *FraudRulesService) Archive(id string) (map[string]interface{}, error) {
	return s.Transition(id, FraudRuleStatusArchived)
}

// ShadowReport returns the rule's trigger-rate metrics over a window
// (GET /api/v1/fraud/rules/:id/shadow-report, scope fraud:manage), to check a
// shadow rule before publishing it. from and to are ISO-8601 timestamps; an
// empty one is not sent (the window defaults to the last 7 days). A timestamp
// that does not parse is 400.
func (s *FraudRulesService) ShadowReport(id, from, to string) (map[string]interface{}, error) {
	return s.ShadowReportForVersion(id, from, to, 0)
}

// ShadowReportForVersion is ShadowReport for one revision's decisions: version
// (sent as ?version=) when it is above 0, else the rule's current one. The
// report's ruleVersion is the revision counted (the one to publish with
// TransitionAtVersion); currentVersion is the rule's version now.
func (s *FraudRulesService) ShadowReportForVersion(id, from, to string, version int64) (map[string]interface{}, error) {
	q := map[string]string{}
	if from != "" {
		q["from"] = from
	}
	if to != "" {
		q["to"] = to
	}
	if version > 0 {
		q["version"] = fmt.Sprintf("%d", version)
	}
	return s.client.doRequest("GET", fillPath(fraudRuleShadowReportPath, id), nil, q)
}

// ----------------------------------------------------------------------------
// FraudListsService — Phase 6C
// ----------------------------------------------------------------------------

type FraudListsService struct{ client *Client }

func (s *FraudListsService) List() (map[string]interface{}, error) {
	return s.client.doRequest("GET", "/api/v1/fraud/lists", nil, nil)
}

func (s *FraudListsService) Get(id string) (map[string]interface{}, error) {
	return s.client.doRequest("GET", "/api/v1/fraud/lists/"+id, nil, nil)
}

func (s *FraudListsService) Create(source, name, kind string) (map[string]interface{}, error) {
	return s.client.doRequest("POST", "/api/v1/fraud/lists", map[string]interface{}{
		"source": source,
		"name":   name,
		"kind":   kind,
	}, nil)
}

func (s *FraudListsService) Update(id string, payload map[string]interface{}) (map[string]interface{}, error) {
	return s.client.doRequest("PATCH", "/api/v1/fraud/lists/"+id, payload, nil)
}

func (s *FraudListsService) Delete(id string) (map[string]interface{}, error) {
	return s.client.doRequest("DELETE", "/api/v1/fraud/lists/"+id, nil, nil)
}

func (s *FraudListsService) ListEntries(id string) (map[string]interface{}, error) {
	return s.client.doRequest("GET", "/api/v1/fraud/lists/"+id+"/entries", nil, nil)
}

func (s *FraudListsService) AddEntry(id string, payload map[string]interface{}) (map[string]interface{}, error) {
	return s.client.doRequest("POST", "/api/v1/fraud/lists/"+id+"/entries", payload, nil)
}

func (s *FraudListsService) RemoveEntry(listID, entryID string) (map[string]interface{}, error) {
	return s.client.doRequest("DELETE", "/api/v1/fraud/lists/"+listID+"/entries/"+entryID, nil, nil)
}

// ----------------------------------------------------------------------------
// FraudDevicesService — Phase 6D
// ----------------------------------------------------------------------------

type FraudDevicesService struct{ client *Client }

func (s *FraudDevicesService) Seen(payload map[string]interface{}) (map[string]interface{}, error) {
	return s.client.doRequest("POST", "/api/v1/fraud/devices/seen", payload, nil)
}

// ----------------------------------------------------------------------------
// FraudTermsService — Phase 6H
// ----------------------------------------------------------------------------

type FraudTermsService struct{ client *Client }

func (s *FraudTermsService) Status() (map[string]interface{}, error) {
	return s.client.doRequest("GET", "/api/v1/fraud/terms/status", nil, nil)
}

func (s *FraudTermsService) Accept(acceptedBy, version string) (map[string]interface{}, error) {
	return s.client.doRequest("POST", "/api/v1/fraud/terms/accept", map[string]interface{}{
		"acceptedBy": acceptedBy,
		"version":    version,
	}, nil)
}

// ----------------------------------------------------------------------------
// FraudFederationService — Phase 6G (Enterprise)
// ----------------------------------------------------------------------------

type FraudFederationService struct{ client *Client }

// Preview answers what a push would write and end in each member. It writes
// nothing.
func (s *FraudFederationService) Preview(groupID string) (map[string]interface{}, error) {
	return s.client.doRequestOpts("GET", fillPath("/api/v1/permissions/federation/groups/{id}/fraud/preview", groupID), nil, nil, nil, s.client.federationCallOptions())
}

// Push copies your published rules and your tenant lists into every member. A
// member gets all of it or none: read "status" on each of "members", and
// "listsKept" for the lists it did not get because it has its own under that
// source. "rulesSkipped" names the rules left out, each with a "reason":
// pilot_rules_locked (a pilot rule is never published) or rule_not_allowed (the
// rule was skipped because it cannot be used there). A copy that an earlier
// push published stays as it is.
//
// Only a 429 is sent again. After an error with no answer the push may have
// been made all the same; use PushWithIdempotencyKey to send it again safely.
func (s *FraudFederationService) Push(groupID string) (map[string]interface{}, error) {
	return s.PushWithIdempotencyKey(groupID, "")
}

// PushWithIdempotencyKey is Push with an idempotency key: the client's retries
// apply, and the API gives the first answer back for 24 hours. Use a new key
// for each push, also to retry a failed member. ErrCodeConflict (409): the
// first request with that key is still running. An empty key is none.
func (s *FraudFederationService) PushWithIdempotencyKey(groupID, idempotencyKey string) (map[string]interface{}, error) {
	opts := s.client.federationCallOptions()
	var headers map[string]string
	if idempotencyKey == "" {
		opts.rateLimitRetriesOnly = true
	} else {
		headers = map[string]string{"x-idempotency-key": idempotencyKey}
	}
	return s.client.doRequestOpts("POST", fillPath("/api/v1/permissions/federation/groups/{id}/fraud/push", groupID), map[string]interface{}{}, nil, headers, opts)
}
