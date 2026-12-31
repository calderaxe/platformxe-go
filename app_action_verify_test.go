// =============================================================================
// © 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
// VerifyAppAction and PutBundle, over the examples that every PlatformXe SDK and
// the server share.
//
// CHANGELOG (2026-12-30, v1.33.0 pending, platformxe#37): Initial.
// =============================================================================

package platformxe

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
)

// The same files, byte for byte, are in the TypeScript and Python SDKs. The
// PlatformXe server's tests check them too.
const (
	appActionVectorsSHA256 = "ce4f34ab50c35e15264b9e9b9d54d0edd4c256398e0dca0c6aaaaf624182e724"
	bundleVectorsSHA256    = "60384fc977f1c9da803d21bae1d30b2b6005554686fb9c533d67d468da5b538c"
)

func sharedExamples(t *testing.T, name, digest string, into interface{}) {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != digest {
		t.Fatalf("%s is not the shared file: SHA-256 %s", name, got)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatal(err)
	}
}

type appActionVector struct {
	Name    string            `json:"name"`
	Secrets []string          `json:"secrets"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
	Expect  struct {
		DeliveryID string `json:"deliveryId"`
		Code       string `json:"code"`
	} `json:"expect"`
}

func (v appActionVector) header() http.Header {
	headers := http.Header{}
	for name, value := range v.Headers {
		headers.Set(name, value)
	}
	return headers
}

func appActionVectors(t *testing.T) (int64, []appActionVector) {
	t.Helper()
	var file struct {
		NowSec  int64             `json:"nowSec"`
		Vectors []appActionVector `json:"vectors"`
	}
	sharedExamples(t, "app-action-vectors.json", appActionVectorsSHA256, &file)
	if len(file.Vectors) < 30 {
		t.Fatalf("only %d examples were read", len(file.Vectors))
	}
	return file.NowSec, file.Vectors
}

func TestVerifyAppActionOverTheSharedExamples(t *testing.T) {
	now, vectors := appActionVectors(t)
	for _, v := range vectors {
		t.Run(v.Name, func(t *testing.T) {
			request, err := verifyAppActionAt(now, []byte(v.Body), v.header(), v.Secrets)
			if v.Expect.Code != "" {
				var refused *AppActionError
				if !errors.As(err, &refused) || refused.Code != v.Expect.Code || request != nil {
					t.Fatalf("got %+v, %v, want %s", request, err, v.Expect.Code)
				}
				if !strings.Contains(err.Error(), v.Expect.Code+": the ") && !strings.Contains(err.Error(), v.Expect.Code+": X-Caldera") {
					t.Fatalf("the error does not say what is wrong: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if request.DeliveryID != v.Expect.DeliveryID || request.Action != "notify-desk" || request.Event.Data["total"] != float64(750000) {
				t.Fatalf("unexpected request: %+v", request)
			}
		})
	}
}

func TestVerifyAppActionReadsTheClockAndNeedsASecret(t *testing.T) {
	_, vectors := appActionVectors(t)
	good := vectors[0]
	var refused *AppActionError
	if _, err := VerifyAppAction([]byte(good.Body), good.header(), good.Secrets...); !errors.As(err, &refused) || refused.Code != ErrCodeSignatureStale {
		t.Fatalf("an example is long past: %v", err)
	}
	for _, secrets := range [][]string{nil, {""}} {
		if _, err := VerifyAppAction([]byte(good.Body), good.header(), secrets...); err == nil || errors.As(err, &refused) || !strings.Contains(err.Error(), "secret is empty") {
			t.Fatalf("no secret is a mistake of the caller: %v", err)
		}
	}
}

// leaveOutDefaults takes out what a RuleDefinition does not send because the API
// reads it the same way when it is absent.
func leaveOutDefaults(rules []interface{}) {
	for _, rule := range rules {
		fields := rule.(map[string]interface{})
		if value, sent := fields["conditions"]; sent && value == nil {
			delete(fields, "conditions")
		}
		if fields["allCustomers"] == false {
			delete(fields, "allCustomers")
		}
	}
}

func TestPutBundleSendsEverySharedBundle(t *testing.T) {
	var vectors []struct {
		Name   string                 `json:"name"`
		Bundle map[string]interface{} `json:"bundle"`
		Valid  bool                   `json:"valid"`
	}
	sharedExamples(t, "bundle-vectors.json", bundleVectorsSHA256, &vectors)
	c, seen := recordingServer(t, map[string]interface{}{"applied": true})
	sent := 0
	for _, v := range vectors {
		if !v.Valid {
			continue
		}
		sent++
		raw, err := json.Marshal(v.Bundle["rules"])
		if err != nil {
			t.Fatal(err)
		}
		var rules []RuleDefinition
		if err := json.Unmarshal(raw, &rules); err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
		var customer []string
		if ref, ok := v.Bundle["customerRef"].(string); ok {
			customer = []string{ref}
		}
		if _, err := c.Workflows.PutBundle(int(v.Bundle["revision"].(float64)), rules, customer...); err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
		leaveOutDefaults(v.Bundle["rules"].([]interface{}))
		seen.check(t, "PUT", "/api/v1/workflows/bundle", v.Bundle)
	}
	if sent < 5 {
		t.Fatalf("only %d bundles were sent", sent)
	}
}
