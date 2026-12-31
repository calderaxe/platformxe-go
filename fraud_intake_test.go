// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-19, v1.20.0 pending):
// - Created. Tokens (the shared vectors) and the two fraud event intake routes.
//
// CHANGELOG (2026-12-27, v1.25.0 pending):
// - The event catalogue decodes plainCode and the format geohash6.
// - The shared vectors refuse placeholder BVNs and NINs (one repeated digit, a run up or down); every such
//   11-digit value is refused, and the values one digit off are taken.
// =============================================================================

package platformxe

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// tokenVectorsSHA256: the same file, byte for byte, is in the PlatformXe server and in the TypeScript and Python SDKs.
// A token can never change once a customer has sent one, so neither can this file.
const tokenVectorsSHA256 = "de78338f6bf196fcb69c17da28ddbc5713593f2d746719f4297587ac32dce4d7"

type tokenVectors struct {
	Key struct {
		BytesHex string `json:"bytesHex"`
		ID       string `json:"id"`
	} `json:"key"`
	Vectors []struct {
		Type       TokenType `json:"type"`
		Raw        string    `json:"raw"`
		Normalised string    `json:"normalised"`
		Token      string    `json:"token"`
	} `json:"vectors"`
	Refused []struct {
		Type   TokenType `json:"type"`
		Raw    string    `json:"raw"`
		Reason string    `json:"reason"`
	} `json:"refused"`
}

func loadTokenVectors(t *testing.T) (tokenVectors, []byte) {
	t.Helper()
	raw, err := os.ReadFile("testdata/token-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != tokenVectorsSHA256 {
		t.Fatalf("token-vectors.json is not the shared file: SHA-256 %s", got)
	}
	var v tokenVectors
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Vectors) != 203 || len(v.Refused) != 302 {
		t.Fatalf("%d vectors, %d refused", len(v.Vectors), len(v.Refused))
	}
	key, err := hex.DecodeString(v.Key.BytesHex)
	if err != nil {
		t.Fatal(err)
	}
	return v, key
}

func mustToken(t *testing.T, tokenType TokenType, value string, key []byte) string {
	t.Helper()
	token, err := Tokenise(tokenType, value, key)
	if err != nil {
		t.Fatalf("%s %+q: %v", tokenType, value, err)
	}
	return token
}

func TestEveryTokenVector(t *testing.T) {
	v, key := loadTokenVectors(t)
	for _, c := range v.Vectors {
		for _, value := range []string{c.Raw, c.Normalised} {
			if got := mustToken(t, c.Type, value, key); got != c.Token {
				t.Errorf("%s %+q = %s, want %s", c.Type, value, got, c.Token)
			}
		}
	}
	if id, err := TokenKeyID(key); err != nil || id != v.Key.ID {
		t.Errorf("TokenKeyID = %q, %v", id, err)
	}
}

func TestEveryTokenRefusal(t *testing.T) {
	v, key := loadTokenVectors(t)
	for _, c := range v.Refused {
		token, err := Tokenise(c.Type, c.Raw, key)
		if !errors.Is(err, ErrTokenValue) || token != "" {
			t.Errorf("%s %+q (%s) = %q, %v", c.Type, c.Raw, c.Reason, token, err)
		}
	}
}

// Every 11-digit placeholder (one repeated digit, a run up with 0 after 9, a run down with 9 after 0) is refused as a
// BVN and as a NIN; a value one digit off any of them is taken.
func TestPlaceholderBVNAndNINAreRefused(t *testing.T) {
	_, key := loadTokenVectors(t)
	for start := 0; start < 10; start++ {
		for _, step := range []int{0, 1, 9} {
			digits := make([]byte, 11)
			for i := range digits {
				digits[i] = byte('0' + (start+i*step)%10)
			}
			for _, tt := range []TokenType{TokenBVN, TokenNIN} {
				if token, err := Tokenise(tt, string(digits), key); !errors.Is(err, ErrTokenValue) || token != "" {
					t.Errorf("%s %s = %q, %v", tt, digits, token, err)
				}
				off := append([]byte(nil), digits...)
				off[10] = byte('0' + (int(off[10]-'0')+5)%10)
				if _, err := Tokenise(tt, string(off), key); err != nil {
					t.Errorf("%s %s: %v", tt, off, err)
				}
			}
		}
	}
}

func TestTextThatIsNotUTF8IsRefused(t *testing.T) {
	v, key := loadTokenVectors(t)
	seen := map[TokenType]bool{}
	for _, c := range v.Vectors {
		if seen[c.Type] {
			continue
		}
		seen[c.Type] = true
		// A stray byte, a cut character, an overlong slash, and each half of a surrogate pair written as UTF-8.
		for _, bad := range []string{"\xff", "\xc3", "\xc0\xaf", "\xed\xa0\x80", "\xed\xbf\xbf"} {
			if _, err := Tokenise(c.Type, c.Normalised[:1]+bad+c.Normalised[1:], key); !errors.Is(err, ErrTokenValue) {
				t.Errorf("%s with %+q: %v", c.Type, bad, err)
			}
		}
	}
	if len(seen) != 12 {
		t.Errorf("%d token types", len(seen))
	}
}

// The server's helper and the TypeScript and Python SDKs hold their own copy of the table to the same digest.
func TestAssignedTableIsTheSharedOne(t *testing.T) {
	text := make([]string, len(unicode13Assigned))
	for i, r := range unicode13Assigned {
		text[i] = strconv.FormatInt(int64(r), 16)
	}
	sum := sha256.Sum256([]byte(strings.Join(text, ",")))
	if got := hex.EncodeToString(sum[:]); got != "fe4e6af99ff8a8d206003d38aa2678fda6ac8e31013b297bf0db36877c7d8dd7" {
		t.Errorf("digest %s", got)
	}
}

func TestCodePointNotInUnicode13IsRefused(t *testing.T) {
	v, key := loadTokenVectors(t)
	seen := map[TokenType]bool{}
	for _, c := range v.Vectors {
		if seen[c.Type] {
			continue
		}
		seen[c.Type] = true
		// New in Unicode 14, 15, 16 and 17, a letter with a lower case from 14, and one no version has assigned.
		for _, r := range "\u1ac1\U00010efd\u0897\u1acf\ua7c0\u0378" {
			if _, err := Tokenise(c.Type, c.Normalised[:1]+string(r)+c.Normalised[1:], key); !errors.Is(err, ErrTokenValue) {
				t.Errorf("%s with U+%04X: %v", c.Type, r, err)
			}
		}
	}
}

// Cases the comparison of the three SDKs on generated values looked at, where the languages differ.
func TestTokensWhereLanguagesDiffer(t *testing.T) {
	_, key := loadTokenVectors(t)
	same := []struct {
		tokenType TokenType
		a, b      string
		want      bool
	}{
		// More than 30 combining marks in a row are put in order, and nothing is put between them.
		{"person", "a" + strings.Repeat("\u0301\u0323", 40), "a" + strings.Repeat("\u0323", 40) + strings.Repeat("\u0301", 40), true},
		// A mark after a letter that only composes stays after it.
		{"person", "a\u09be\u0301\u0334", "a\u09be\u0334\u0301", true},
		{"person", "a\u09be\u0301\u0334", "\u00e1\u09be\u0334", false},
		// U+10041 is not the letter A.
		{"person", "\U00010041\u0301", "\u00c1", false},
		// Hangul is composed from its parts.
		{"person", "\u1112\u1161\u11ab", "\ud55c", true},
		// A capital I with a dot keeps its dot and its case.
		{"email", "\u0130A@x.ng", "\u0130a@x.ng", true},
		{"email", "\u0130a@x.ng", "ia@x.ng", false},
		{"ip", "10.0.0.1\n", "10.0.0.1", true},
	}
	for _, c := range same {
		if got := mustToken(t, c.tokenType, c.a, key) == mustToken(t, c.tokenType, c.b, key); got != c.want {
			t.Errorf("%s: %+q and %+q share a token: %v", c.tokenType, c.a, c.b, got)
		}
	}
	// The Kelvin sign is K to NFC, so the first is the placeholder "unknown"; only 0 to 9 are digits.
	refused := map[TokenType]string{
		"person": "un\u212anown",
		"bvn":    "\uff12\uff12\uff11\uff12\uff13\uff14\uff15\uff16\uff17\uff18\uff19",
		"device": "\u0085A1",
	}
	for tokenType, value := range refused {
		if _, err := Tokenise(tokenType, value, key); !errors.Is(err, ErrTokenValue) {
			t.Errorf("%s %+q: %v", tokenType, value, err)
		}
	}
}

func TestIPv6GrammarIsOurOwn(t *testing.T) {
	_, key := loadTokenVectors(t)
	// Parsers differ: netip of Go 1.22 takes a group of five digits.
	for _, c := range [][2]string{
		{"1:2:3:4:5:6:1.2.3.4", "1:2:3:4:5:6:102:304"},
		{"::2:3:4:5:6:7:8", "0:2:3:4:5:6:7:8"},
		{"1:2:3:4:5:6:7::", "1:2:3:4:5:6:7:0"},
		{"1::", "1:0:0:0:0:0:0:0"},
		{"AbCd::", "abcd:0000::"},
		{"::ffff:1.2.3.4", "1.2.3.4"},
	} {
		if mustToken(t, TokenIP, c[0], key) != mustToken(t, TokenIP, c[1], key) {
			t.Errorf("%s and %s have two tokens", c[0], c[1])
		}
	}
	for _, bad := range []string{
		"1:2:3:4::5:6:7:8", "1:2:3:4:5:6:7:8:9", "1:2:3:4:5:6:7", ":1:2:3:4:5:6:7", "1:2:3:4:5:6:7:", "1::2::3", ":::", "1.2.3.4::",
		"1:1.2.3.4:2::", "::1.2.3", "::1.2.3.04", "::1.2.3.256", "::00001", "00000::1", "12345::", "::g",
		"1:2:3:4:5:6:7:1.2.3.4", "1:2:3:4:5:6::1.2.3.4", "::1%0", "::+1", "::0x1", "::\uff11",
	} {
		if _, err := Tokenise(TokenIP, bad, key); !errors.Is(err, ErrTokenValue) {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

// The digest is of the same text made by JavaScript's normalize('NFC') and by Python's unicodedata, which agree.
func TestNFCOfEveryUnicode13CodePoint(t *testing.T) {
	h := sha256.New()
	for c := rune(0); c <= 0x10FFFF; c++ {
		if (c >= 0xD800 && c <= 0xDFFF) || !inUnicode13(c) {
			continue
		}
		s := string(c)
		for _, text := range []string{s, "a" + s + "\u0301\u0334", "a\u0345" + s, "\u1100" + s + "\u11a8"} {
			h.Write([]byte(nfc(text) + "\n"))
		}
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != "f373b2670321b373c8eece662f3b5988ec1df90171371c3dcf0584cf5044a6dd" {
		t.Errorf("digest %s", got)
	}
}

func TestTokenKeyForm(t *testing.T) {
	use := func(key []byte) []error {
		_, a := Tokenise("person", "x1", key)
		_, b := TokenKeyID(key)
		return []error{a, b}
	}
	for _, err := range use(bytes.Repeat([]byte{1}, 32)) {
		if err != nil {
			t.Errorf("32 bytes: %v", err)
		}
	}
	short := []string{"", strings.Repeat("\x01", 31)}
	// Any text is refused: decoded elsewhere, the same key would give other tokens.
	raw := bytes.Repeat([]byte{200, 0, 255}, 22)
	texts := []string{
		strings.Repeat("ab", 32), strings.Repeat("AB", 16), strings.Repeat("ab", 32) + "\n", "0x" + strings.Repeat("ab", 32),
		strings.Repeat("ab:", 31) + "ab", strings.Repeat("ab ", 32), "correct horse battery staple and more", strings.Repeat(" ~\t\r\n", 7),
		base64.RawURLEncoding.EncodeToString(raw[:32]), base64.RawURLEncoding.EncodeToString(raw[:64]),
	}
	for _, n := range []int{32, 33, 36, 48, 66} {
		texts = append(texts, base64.StdEncoding.EncodeToString(raw[:n]))
	}
	for _, key := range append(short, texts...) {
		for _, err := range use([]byte(key)) {
			if !errors.Is(err, ErrTokenKey) {
				t.Errorf("a key of %d bytes: %v", len(key), err)
			}
		}
	}
	// One byte that is not text makes it a key.
	for _, b := range []byte{0x00, 0x08, 0x0B, 0x0C, 0x1F, 0x7F, 0x80, 0xFF} {
		for _, err := range use(append(bytes.Repeat([]byte("a"), 31), b)) {
			if err != nil {
				t.Errorf("a key with the byte %#x: %v", b, err)
			}
		}
	}
}

func TestTokenErrorsHoldNoValue(t *testing.T) {
	_, key := loadTokenVectors(t)
	const secret = "08031234567890123"
	keyText := strings.Repeat("c0ffee", 12)
	_, value := Tokenise("phone", secret, key)
	_, ip := Tokenise("ip", "1:2:"+secret, key)
	_, swapped := Tokenise(TokenType(secret), "phone", key)
	_, short := Tokenise("phone", "08031234567", []byte(secret))
	_, text := TokenKeyID([]byte(keyText))
	if !errors.Is(swapped, ErrTokenType) {
		t.Errorf("an unknown type: %v", swapped)
	}
	for _, err := range []error{value, ip, swapped, short, text} {
		if err == nil {
			t.Fatal("no error")
		}
		for e := err; e != nil; e = errors.Unwrap(e) {
			if strings.Contains(e.Error(), secret) || strings.Contains(e.Error(), keyText) {
				t.Errorf("an error holds a value")
			}
		}
	}
}

func fraudEventsBody() FraudEventsRequest {
	amount := int64(4500000)
	return FraudEventsRequest{
		SourceID:   "fds_1",
		TokenKeyID: "k_133170fa",
		Events: []FraudIntakeEvent{{
			EventType: "bank.transfer", SourceEventID: "TRX-1", OccurredAt: "2026-12-18T09:14:03Z", AmountMinor: &amount, Currency: "NGN",
			EntityRefs: []FraudIntakeEntityRef{{Role: "debtor", EntityType: "bank.account", ExternalRef: "pxt1_x"}},
			Attributes: map[string]interface{}{"channel": "mobile"},
		}},
	}
}

// connectedClient is past its license check, which fraud_license_test.go tests.
func connectedClient(config ClientConfig) *Client {
	config.APIKey, config.FraudLicensee = "test", "org_1"
	c := NewClient(config)
	c.Fraud.connection.kept = &FraudLicensePosition{Licensee: FraudLicensee{OrganizationID: "org_1"}, Ready: true}
	c.Fraud.connection.until = time.Now().Add(time.Minute)
	return c
}

func TestFraudIngestEvents(t *testing.T) {
	srv := fixtureServer(t,
		json.RawMessage(`{"accepted":1,"duplicates":2,"rejected":1,"dryRun":false,"issues":[{"list":"events","index":17,"code":"OCCURRED_IN_FUTURE","field":"occurredAt"}]}`),
		nil,
		func(r *http.Request, body []byte) {
			if r.Method != "POST" || r.URL.Path != "/api/v1/fraud/events" {
				t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			}
			assertSameJSON(t, "events body", body, json.RawMessage(`{"sourceId":"fds_1","tokenKeyId":"k_133170fa","events":[{"eventType":"bank.transfer","sourceEventId":"TRX-1","occurredAt":"2026-12-18T09:14:03Z","amountMinor":4500000,"currency":"NGN","entityRefs":[{"role":"debtor","entityType":"bank.account","externalRef":"pxt1_x"}],"attributes":{"channel":"mobile"}}]}`))
		})
	c := connectedClient(ClientConfig{BaseURL: srv.URL})
	res, err := c.Fraud.IngestEvents(fraudEventsBody())
	if err != nil {
		t.Fatalf("IngestEvents: %v", err)
	}
	want := FraudIntakeIssue{List: "events", Index: 17, Code: "OCCURRED_IN_FUTURE", Field: "occurredAt"}
	if res.Accepted != 1 || res.Duplicates != 2 || res.Rejected != 1 || res.DryRun || len(res.Issues) != 1 || res.Issues[0] != want {
		t.Errorf("result = %+v", res)
	}
}

func TestFraudIngestEventsRefusal(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":"TOKEN_KEY_MISMATCH","message":"tokenKeyId is not the token key"}}`))
	}))
	defer srv.Close()
	c := connectedClient(ClientConfig{BaseURL: srv.URL})
	_, err := c.Fraud.IngestEvents(fraudEventsBody())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "TOKEN_KEY_MISMATCH" || apiErr.StatusCode != http.StatusConflict || calls != 1 {
		t.Errorf("err = %v after %d calls", err, calls)
	}
}

// With FailOpen a lost call answers an empty result: events that were never stored would look sent.
func TestFraudIntakeNeverFailsOpen(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	c := connectedClient(ClientConfig{BaseURL: srv.URL, FailOpen: true, DisableRetries: true})
	if res, err := c.Fraud.IngestEvents(fraudEventsBody()); err == nil {
		t.Errorf("IngestEvents = %+v", res)
	}
	if res, err := c.Fraud.EventCatalog(); err == nil {
		t.Errorf("EventCatalog = %+v", res)
	}
}

func TestFraudEventCatalog(t *testing.T) {
	srv := fixtureServer(t,
		json.RawMessage(`{"packs":["banking"],"addons":[],"entities":[{"type":"bank.account","ref":"account","fields":[{"name":"rate","type":"number","maxDecimals":0,"usedBy":["record-only"],"description":"A rate."}]}],"events":[{"type":"bank.transfer","amount":"required","roles":[{"role":"debtor","entityTypes":["bank.account"],"required":true}],"fields":[{"name":"phones","type":"token","tokenType":"phone","list":true,"maxItems":10,"usedBy":["D1"],"description":"Phones."}]}]}`),
		nil,
		func(r *http.Request, _ []byte) {
			if r.Method != "GET" || r.URL.Path != "/api/v1/fraud/event-catalog" {
				t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			}
		})
	c := connectedClient(ClientConfig{BaseURL: srv.URL})
	cat, err := c.Fraud.EventCatalog()
	if err != nil {
		t.Fatalf("EventCatalog: %v", err)
	}
	rate := cat.Entities[0].Fields[0]
	if cat.Packs[0] != "banking" || cat.Entities[0].Ref != "account" || rate.MaxDecimals == nil || *rate.MaxDecimals != 0 {
		t.Errorf("entities = %+v", cat.Entities)
	}
	if e := cat.Events[0]; e.Amount != "required" || !e.Roles[0].Required || e.Fields[0].TokenType != "phone" || !e.Fields[0].List || e.Fields[0].MaxItems != 10 {
		t.Errorf("events = %+v", cat.Events)
	}
}

func TestFraudEventCatalogPlainCodeAndGeohash6(t *testing.T) {
	srv := fixtureServer(t,
		json.RawMessage(`{"packs":["banking"],"addons":["banking.microfinance"],"entities":[{"type":"bank.agent","ref":"plain","fields":[{"name":"registeredCell","type":"string","format":"geohash6","usedBy":["D1"],"description":"A cell."}]}],"events":[{"type":"bank.collection","amount":"required","roles":[],"fields":[{"name":"receiptRef","type":"string","maxLength":32,"plainCode":true,"required":true,"usedBy":["D1"],"description":"A receipt."}]}]}`),
		nil, nil)
	c := connectedClient(ClientConfig{BaseURL: srv.URL})
	cat, err := c.Fraud.EventCatalog()
	if err != nil {
		t.Fatalf("EventCatalog: %v", err)
	}
	if f := cat.Entities[0].Fields[0]; f.Format != "geohash6" || f.PlainCode {
		t.Errorf("cell = %+v", f)
	}
	if f := cat.Events[0].Fields[0]; !f.PlainCode || f.MaxLength != 32 || !f.Required {
		t.Errorf("receiptRef = %+v", f)
	}
}
