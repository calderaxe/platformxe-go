// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
//
// CHANGELOG (2026-11-16, pending: wave 2 Task 5b fix round 1, ruling c1):
// - EmailHealth: a key with an organisation reads the routes as chain
//   positions (primary, fallback_1, ...), never provider names.
//
// CHANGELOG (2026-12-20, v1.21.0 pending, platformxe#116/#118):
// - SendEmail documents the "noQueue" key (bool): an email holding a secret is
//   never stored in the retry queue; a total failure is ErrCodeEmailNotAccepted.
//
// CHANGELOG (2026-12-26, v1.26.0 pending, platformxe#58):
// - SendEmail documents an attachment that names a stored file.
//
// CHANGELOG (2026-12-27, v1.27.0 pending, platformxe#58):
// - SendEmail with a stored file waits at least 65 s, and is sent again only
//   after a 429.
// =============================================================================

package platformxe

import "encoding/json"

// MessagingService handles email, SMS, and WhatsApp dispatch.
type MessagingService struct {
	client *Client
}

// GetProcessor returns the messaging processor configuration.
func (s *MessagingService) GetProcessor() (*ProcessorConfig, error) {
	var result ProcessorConfig
	err := s.client.doRequestTyped("GET", "/api/v1/messaging/processor", nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// UpdateProcessor updates the messaging processor configuration.
func (s *MessagingService) UpdateProcessor(input map[string]interface{}) (*ProcessorConfig, error) {
	var result ProcessorConfig
	err := s.client.doRequestTyped("PUT", "/api/v1/messaging/processor", input, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// SendEmail sends a transactional email (POST /api/v1/messaging/email/send).
//
// Keys of input, as the route reads them:
//   - "from" (required): an address or "Name <address>", at most 320 characters
//   - "to" (required, []string), "cc" / "bcc" ([]string, up to 10 each): one
//     address or "Name <address>" per entry
//   - "subject", "html" (required); "text"; "callerRef" (at most 200
//     characters, stored with the email's message log entries);
//     "attachments" ([]map with a non-empty "filename" and base64 "content",
//     or a "fileId", a stored file of your organisation's, with an optional
//     "filename": the key then needs storage:read too, and the attachments
//     hold at most 15 MB in all. Such an email waits at least 65 s, and is sent
//     again only after a 429: after no answer (an error, even with FailOpen)
//     or a 5xx it may have gone out)
//   - "replyTo": a string, or a []string of 1 to 5, each at most 320 characters
//   - "templateId", with "variables" (map[string]string) or none: a built-in,
//     platform or your organisation's template (another's or an unknown id:
//     404); its subject, HTML and text replace "subject" / "html" / "text"
//   - "noQueue" (bool): for an email that holds a secret (a temporary
//     password, a sign-in link). It is never stored in the retry queue, so
//     when every route fails the answer is ErrCodeEmailNotAccepted (503,
//     RetryAfter) and you send it again yourself
//
// The server checks every limit and answers 400 or 404 (an *APIError).
//
// The result's Queued is true when every provider failed and the email is in
// the retry queue; Deduplicated is true with it when your identical email
// (same recipients, subject and content) was already queued. An email neither
// sent nor queued is an *APIError the client never retries; wait its
// RetryAfter (seconds) before sending again:
//   - ErrCodeEmailRateLimited (429): the sending limit for the recipient
//   - ErrCodeEmailNotAccepted (503): every route failed, the queue could not
//     store it
//   - ErrCodeEmailProviderUnavailable (503): no email route is available
func (s *MessagingService) SendEmail(input map[string]interface{}) (*SendMessageResult, error) {
	var result SendMessageResult
	var opts callOptions
	if attachesStoredFile(input["attachments"]) {
		opts = s.client.slowOnceCallOptions()
	}
	err := s.client.doRequestTypedOpts("POST", "/api/v1/messaging/email/send", input, nil, nil, opts, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// attachesStoredFile reports whether an attachment names a stored file. The
// list has whatever Go type the caller chose, so it is read as it is sent.
func attachesStoredFile(attachments interface{}) bool {
	if attachments == nil {
		return false
	}
	sent, err := json.Marshal(attachments)
	if err != nil {
		return false // the request fails on the same error
	}
	var list []struct {
		FileID *string `json:"fileId"`
	}
	if json.Unmarshal(sent, &list) != nil {
		return false // not a list: the server refuses it
	}
	for _, attachment := range list {
		if attachment.FileID != nil {
			return true
		}
	}
	return false
}

// SendSMS sends an SMS message.
func (s *MessagingService) SendSMS(to, message string) (*SendMessageResult, error) {
	var result SendMessageResult
	err := s.client.doRequestTyped("POST", "/api/v1/messaging/sms", map[string]interface{}{
		"to": to, "message": message,
	}, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// SendWhatsApp dispatches a WhatsApp send.
//
// PlatformXe defaults to click-to-chat mode: when no Meta credentials are
// configured server-side, the response carries clickToChatUrl + deepLink
// instead of a messageId. The calling app surfaces those URLs to the operator
// (e.g. an "Open WhatsApp" button) and the operator's own WhatsApp Desktop /
// mobile app handles the send. When Meta credentials are configured, the call
// routes through Meta's Graph API and returns a messageId instead.
func (s *MessagingService) SendWhatsApp(input map[string]interface{}) (map[string]interface{}, error) {
	return s.client.doRequest("POST", "/api/v1/messaging/whatsapp", input, nil)
}

// BuildWhatsAppLink builds a click-to-chat URL pair (wa.me + whatsapp://) for
// the given recipient + optional pre-populated message. Pure transform, no
// audit log. Use SendWhatsApp() if you want the call recorded.
func (s *MessagingService) BuildWhatsAppLink(to string, message string) (map[string]interface{}, error) {
	body := map[string]interface{}{"to": to}
	if message != "" {
		body["message"] = message
	}
	return s.client.doRequest("POST", "/api/v1/messaging/whatsapp/link", body, nil)
}

// WhatsAppHealth runs the WhatsApp diagnostic probe. Returns the active
// operating mode (click_to_chat vs meta_cloud_api), per-check results, and
// the calling organisation's own most recent FAILED rows from the
// transactional message log (recipients masked).
func (s *MessagingService) WhatsAppHealth() (map[string]interface{}, error) {
	return s.client.doRequest("GET", "/api/v1/messaging/whatsapp/health", nil, nil)
}

// EmailHealth returns the email routes in the order they are tried, with
// their circuit-breaker state, and the retry queue counts. A key with an
// organisation reads each route as its chain position ("primary",
// "fallback_1", ...) and its own organisation's counts; a platform key reads
// the route names and the whole queue.
func (s *MessagingService) EmailHealth() (*EmailHealthResponse, error) {
	var result EmailHealthResponse
	err := s.client.doRequestTyped("GET", "/api/v1/messaging/email/health", nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// SMSHealth returns the health status of the SMS service.
func (s *MessagingService) SMSHealth() (*SmsHealthResponse, error) {
	var result SmsHealthResponse
	err := s.client.doRequestTyped("GET", "/api/v1/messaging/sms/health", nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// QueueStats returns the email retry queue by status. The counts are the
// key's organisation's emails only (a platform key, with no organisation,
// reads the whole queue).
func (s *MessagingService) QueueStats() (*QueueStats, error) {
	var result QueueStats
	err := s.client.doRequestTyped("GET", "/api/v1/messaging/queue/stats", nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// ProcessQueue triggers processing of the email retry queue (20 due emails).
// Platform keys only: the queue holds every organisation's emails, so a key
// with an organisation gets a 403 FORBIDDEN *APIError. The queue processes on
// its own schedule; tenants never need this.
func (s *MessagingService) ProcessQueue() (*QueueProcessResult, error) {
	var result QueueProcessResult
	err := s.client.doRequestTyped("POST", "/api/v1/messaging/queue/process", nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}
