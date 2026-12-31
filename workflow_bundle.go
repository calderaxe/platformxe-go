// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-29, v1.29.0 pending, platformxe#37): Initial.
// Workflows.PutBundle (PUT /api/v1/workflows/bundle): your app registers all its
// rules from its code.
// CHANGELOG (2026-12-30, v1.31.0 pending, platformxe#37): PutBundle
// takes an optional customerRef; RuleDefinition.AllCustomers.
// =============================================================================

package platformxe

const workflowBundlePath = "/api/v1/workflows/bundle"

// RuleEventRef names an event of your own.
type RuleEventRef struct {
	Name string `json:"name"`
	// Major is the only major version to run on; nil: every published one the rule fits.
	Major *int `json:"major,omitempty"`
}

// RuleAction is what a rule does.
type RuleAction struct {
	Type   string                 `json:"type"`
	Config map[string]interface{} `json:"config"`
}

// RuleDefinition is one rule of an app.
type RuleDefinition struct {
	// Code names the rule for good: it is unique within the organisation.
	Code        string       `json:"code"`
	Name        string       `json:"name"`
	Description string       `json:"description,omitempty"`
	Event       RuleEventRef `json:"event"`
	// AllCustomers runs the rule on the events of every customer of yours. Not with a
	// bundle of one customer.
	AllCustomers bool                   `json:"allCustomers,omitempty"`
	Conditions   map[string]interface{} `json:"conditions,omitempty"`
	Actions      []RuleAction           `json:"actions"`
	// IsActive counts only when the rule is created: after that a person switches it on or off.
	IsActive         bool `json:"isActive"`
	Priority         int  `json:"priority,omitempty"`
	CooldownMinutes  *int `json:"cooldownMinutes,omitempty"`
	MaxExecutionsDay *int `json:"maxExecutionsDay,omitempty"`
}

// Why a bundle was not applied (RuleBundleResult.Reason).
const (
	RuleBundleUnchanged     = "unchanged"
	RuleBundleOlderRevision = "older_revision"
)

// The Code of a 409 *APIError about a rule that an app registers.
const (
	// ErrCodeRevisionReused: the revision was registered before with other rules.
	ErrCodeRevisionReused = "REVISION_REUSED"
	// ErrCodeManagedByApp: Update or Delete of a rule that an app's bundle holds. Only isActive can be changed.
	ErrCodeManagedByApp = "MANAGED_BY_APP"
)

// RuleBundleResult is what PutBundle did, by the codes of the rules.
type RuleBundleResult struct {
	Applied bool `json:"applied"`
	// Reason is set when Applied is false.
	Reason string `json:"reason,omitempty"`
	// Revision is the one held now.
	Revision    int      `json:"revision"`
	Created     []string `json:"created"`
	Updated     []string `json:"updated"`
	Deactivated []string `json:"deactivated"`
	// Warnings is what to check in the rules created or updated, as "rules.2.path: message". They are saved all the same.
	Warnings []string `json:"warnings"`
}

// PutBundle registers all of your app's rules from its code (PUT
// /api/v1/workflows/bundle, scope workflows:write), at most 200, applied whole or
// not at all. Raise revision with every change: a rule left out of a newer one is
// switched off. Sent again it changes nothing more. No answer is an error, even
// with FailOpen.
//
// With a customerRef it is the bundle of that one customer, with a revision of its own:
// every other customer's rules, and those that name none, stay as they are.
func (s *WorkflowsService) PutBundle(revision int, rules []RuleDefinition, customerRef ...string) (*RuleBundleResult, error) {
	customer, err := customerQuery(customerRef)
	if err != nil {
		return nil, err
	}
	sent := make([]RuleDefinition, len(rules))
	for i, rule := range rules {
		if rule.Actions == nil {
			rule.Actions = []RuleAction{}
		}
		sent[i] = rule
	}
	body := map[string]interface{}{"contractVersion": 1, "revision": revision, "rules": sent}
	for name, value := range customer {
		body[name] = value
	}
	opts := callOptions{timeout: s.client.slowCallTimeout(), noFailOpen: true}
	var result RuleBundleResult
	if err := s.client.doRequestTypedOpts("PUT", workflowBundlePath, body, nil, nil, opts, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
