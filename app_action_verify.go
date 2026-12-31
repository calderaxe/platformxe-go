// =============================================================================
// © 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
// VerifyAppAction checks an APP_ACTION request before your app acts on it. The
// TypeScript and Python SDKs answer the same for the same request
// (testdata/app-action-vectors.json), so a change here is a change in all three.
//
// CHANGELOG (2026-12-30, v1.33.0 pending, platformxe#37): Initial.
// =============================================================================

package platformxe

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	appActionToleranceSeconds = 300
	appActionContractVersion  = 1
)

// The Code of an *AppActionError. For the first four, answer 401.
const (
	// ErrCodeSignatureMissing: no X-Caldera-Signature or no X-Caldera-Timestamp header.
	ErrCodeSignatureMissing = "MISSING"
	// ErrCodeSignatureBadTimestamp: X-Caldera-Timestamp is not a time in seconds.
	ErrCodeSignatureBadTimestamp = "BAD_TIMESTAMP"
	// ErrCodeSignatureStale: signed more than 5 minutes ago, or this machine's clock is wrong.
	ErrCodeSignatureStale = "STALE"
	// ErrCodeSignatureMismatch: the signature is not that of this body and secret.
	ErrCodeSignatureMismatch = "MISMATCH"
	// ErrCodeNotAppAction: the request is from PlatformXe, but is something else,
	// such as a webhook event of the same endpoint.
	ErrCodeNotAppAction = "NOT_APP_ACTION"
)

var appActionMessages = map[string]string{
	ErrCodeSignatureMissing:      "the request has no X-Caldera-Signature or no X-Caldera-Timestamp header",
	ErrCodeSignatureBadTimestamp: "X-Caldera-Timestamp is not a time in seconds",
	ErrCodeSignatureStale:        "the request was signed more than 5 minutes ago, or this machine's clock is wrong",
	ErrCodeSignatureMismatch:     "the signature is not that of this body and secret; pass the body as it arrived, not one written again",
	ErrCodeNotAppAction:          "the request is signed, but it is not an APP_ACTION that this version of the SDK knows",
}

// AppActionError says why a request is not an APP_ACTION to act on.
type AppActionError struct {
	Code string
}

func (e *AppActionError) Error() string {
	return "platformxe: " + e.Code + ": " + appActionMessages[e.Code]
}

// VerifyAppAction answers the APP_ACTION request, once it is known to be from
// PlatformXe. rawBody is the body as it arrived (io.ReadAll of r.Body). secrets is the
// secret of the endpoint the action names, or several while you rotate it. A
// refusal is an *AppActionError.
//
// The same request can arrive more than once: keep its DeliveryID with the work you
// did, and answer AppActionAlreadyDone when it comes again.
func VerifyAppAction(rawBody []byte, headers http.Header, secrets ...string) (*AppActionRequest, error) {
	return verifyAppActionAt(time.Now().Unix(), rawBody, headers, secrets)
}

func verifyAppActionAt(now int64, rawBody []byte, headers http.Header, secrets []string) (*AppActionRequest, error) {
	usable := make([]string, 0, len(secrets))
	for _, secret := range secrets {
		if secret != "" {
			usable = append(usable, secret)
		}
	}
	if len(usable) == 0 {
		return nil, errors.New("platformxe: secret is empty: pass the secret of your webhook endpoint")
	}

	signature, sentAt := headers.Get("X-Caldera-Signature"), headers.Get("X-Caldera-Timestamp")
	if signature == "" || sentAt == "" {
		return nil, &AppActionError{Code: ErrCodeSignatureMissing}
	}
	timestamp, err := strconv.ParseUint(strings.TrimSpace(sentAt), 10, 53)
	if err != nil {
		return nil, &AppActionError{Code: ErrCodeSignatureBadTimestamp}
	}
	if age := now - int64(timestamp); age > appActionToleranceSeconds || age < -appActionToleranceSeconds {
		return nil, &AppActionError{Code: ErrCodeSignatureStale}
	}

	matched := false
	for _, secret := range usable {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(strconv.FormatUint(timestamp, 10) + "."))
		mac.Write(rawBody)
		// Every secret is tried, so the time taken does not say which one it was.
		if hmac.Equal([]byte("sha256="+hex.EncodeToString(mac.Sum(nil))), []byte(signature)) {
			matched = true
		}
	}
	if !matched {
		return nil, &AppActionError{Code: ErrCodeSignatureMismatch}
	}

	var request AppActionRequest
	if json.Unmarshal(rawBody, &request) != nil ||
		request.ContractVersion != appActionContractVersion || request.DeliveryID == "" || request.Action == "" {
		return nil, &AppActionError{Code: ErrCodeNotAppAction}
	}
	return &request, nil
}
