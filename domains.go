// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
//
// CHANGELOG (2026-12-12, v1.19.0 pending, platformxe#44): Add takes an
// AddDomainInput with the email provider POST /api/v1/domains requires
// (RESEND, SENDGRID or MAILGUN) and an optional FromName. It sent only
// {"domain": ...}, so every call was refused 400 "provider is required".
// Paths are constants filled with url.PathEscape, so a domain id is escaped.
// =============================================================================

package platformxe

import (
	"net/url"
	"strings"
)

const (
	domainsPath      = "/api/v1/domains"
	domainByIDPath   = "/api/v1/domains/{id}"
	domainVerifyPath = "/api/v1/domains/{id}/verify"
)

// AddDomainInput is the body of POST /api/v1/domains.
type AddDomainInput struct {
	// Domain is the domain name to register for sending.
	Domain string `json:"domain"`
	// Provider is the email provider: "RESEND", "SENDGRID" or "MAILGUN" (required).
	Provider string `json:"provider"`
	// FromName is the default sender name (optional; omitted when empty).
	FromName string `json:"fromName,omitempty"`
}

func domainPath(template, id string) string {
	return strings.Replace(template, "{id}", url.PathEscape(id), 1)
}

// DomainsService handles sending domain management.
type DomainsService struct {
	client *Client
}

// List returns all registered sending domains.
func (s *DomainsService) List() (*DomainListResponse, error) {
	var result DomainListResponse
	err := s.client.doRequestTyped("GET", domainsPath, nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// Add registers a new sending domain with an email provider.
func (s *DomainsService) Add(input AddDomainInput) (*SendingDomain, error) {
	var result SendingDomain
	err := s.client.doRequestTyped("POST", domainsPath, input, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// Get returns a domain by ID.
func (s *DomainsService) Get(id string) (*SendingDomain, error) {
	var result SendingDomain
	err := s.client.doRequestTyped("GET", domainPath(domainByIDPath, id), nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// Delete removes a sending domain.
func (s *DomainsService) Delete(id string) (*DeleteResult, error) {
	var result DeleteResult
	err := s.client.doRequestTyped("DELETE", domainPath(domainByIDPath, id), nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// Verify triggers DNS verification for a domain.
func (s *DomainsService) Verify(id string) (*DomainVerifyResult, error) {
	var result DomainVerifyResult
	err := s.client.doRequestTyped("POST", domainPath(domainVerifyPath, id), nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}
