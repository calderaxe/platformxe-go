// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-19, v1.20.0 pending):
// - Created. Tokenise and TokenKeyID for fraud event intake.
//
// CHANGELOG (2026-12-27, v1.25.0 pending, placeholder BVN and NIN):
// - A BVN or NIN of one repeated digit, or a run up or down (0 after 9, 9 after 0), is refused as a placeholder
//   (placeholderIDDigits), as testdata/token-vectors.json now says. 00000000001 is still taken. No token changes.
// =============================================================================

package platformxe

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// token = "pxt1_" + base64url without padding of HMAC-SHA256(key, type + NUL + normalised value). The rules are in words
// in testdata/token-vectors.json. They can never change: one person or account would then have two tokens. The TypeScript
// and Python SDKs must give the same token for the same value and key, so a change here is a change in all three.

// TokenType is what a token stands for. It is part of what is signed, so the same digits as a BVN and as a NIN are two
// tokens.
type TokenType string

// The types a token can have.
const (
	TokenAccount   TokenType = "account"
	TokenPhone     TokenType = "phone"
	TokenEmail     TokenType = "email"
	TokenBVN       TokenType = "bvn"
	TokenNIN       TokenType = "nin"
	TokenDevice    TokenType = "device"
	TokenCard      TokenType = "card"
	TokenAddress   TokenType = "address"
	TokenIP        TokenType = "ip"
	TokenPerson    TokenType = "person"
	TokenDocument  TokenType = "document"
	TokenReference TokenType = "reference"
)

// The errors of Tokenise and TokenKeyID, for errors.Is. None of them holds the value or the key.
var (
	// ErrTokenKey: the key is under 32 bytes, or is text and not the raw bytes of a key.
	ErrTokenKey = errors.New("platformxe: not a token key")
	// ErrTokenType: the type is not one of the Token constants.
	ErrTokenType = errors.New("platformxe: unknown token type")
	// ErrTokenValue: the value is not one of its type, says there is none ("N/A", "0000"), or holds a character newer than
	// Unicode 13.0.
	ErrTokenValue = errors.New("platformxe: this value cannot be tokenised")
)

// Every class is spelled out: strings.TrimSpace, strings.ToLower and unicode.IsSpace take characters the rules do not.

func isTokenSpace(r rune) bool { return (r >= '\t' && r <= '\r') || r == ' ' || r == 0xA0 }

func trimTokenEdges(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return isTokenSpace(r) || r == 0xFEFF })
}

// tokenRefusedRunes are the other spaces, the invisible characters and U+FFFD: a fixed list, not a Unicode property.
var tokenRefusedRunes = [][2]rune{
	{0x1680, 0x1680}, {0x2000, 0x200A}, {0x2028, 0x2029}, {0x202F, 0x202F}, {0x205F, 0x205F}, {0x3000, 0x3000},
	{0xAD, 0xAD}, {0x34F, 0x34F}, {0x61C, 0x61C}, {0x115F, 0x1160}, {0x17B4, 0x17B5}, {0x180B, 0x180F}, {0x200B, 0x200F},
	{0x202A, 0x202E}, {0x2060, 0x206F}, {0x3164, 0x3164}, {0xFE00, 0xFE0F}, {0xFEFF, 0xFEFF}, {0xFFA0, 0xFFA0},
	{0xFFF9, 0xFFFB}, {0xE0000, 0xE0FFF}, {0xFFFD, 0xFFFD},
}

func isTokenRefused(r rune) bool {
	for _, span := range tokenRefusedRunes {
		if r >= span[0] && r <= span[1] {
			return true
		}
	}
	return false
}

func isTokenControl(r rune) bool { return r < 0x20 || (r >= 0x7F && r <= 0x9F) }

func lowerASCII(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, s)
}

func upperASCII(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r - 'a' + 'A'
		}
		return r
	}, s)
}

// singleSpaces turns each run of white space into one space.
func singleSpaces(s string) string {
	var b strings.Builder
	inRun := false
	for _, r := range s {
		space := isTokenSpace(r)
		if !space {
			b.WriteRune(r)
		} else if !inRun {
			b.WriteByte(' ')
		}
		inRun = space
	}
	return b.String()
}

// without removes white space and the given ASCII characters.
func without(s, characters string) string {
	return strings.Map(func(r rune) rune {
		if isTokenSpace(r) || strings.ContainsRune(characters, r) {
			return -1
		}
		return r
	}, s)
}

// tokenPlaceholder is text that says there is no value. Every "N/A" would make one token, and unrelated records would
// look like one.
var tokenPlaceholder = regexp.MustCompile(`^(?:n/a|na|n\.a\.|n\.a|none|nil|null|unknown|not applicable|not available|no report|pending|tbc|tba|tbd|x|xx|xxx|[ \-_./\\#*0]*)$`)

func isTokenPlaceholder(s string) bool {
	return tokenPlaceholder.MatchString(lowerASCII(singleSpaces(trimTokenEdges(s))))
}

var (
	phoneNigerianNoPlus = regexp.MustCompile(`^234[1-9][0-9]{7,9}$`)
	phoneNigerian       = regexp.MustCompile(`^\+234[1-9][0-9]{7,9}$`)
	phoneInternational  = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
	elevenDigits        = regexp.MustCompile(`^[0-9]{11}$`)
	accountNIP          = regexp.MustCompile(`^([0-9]{6}):([0-9]{10})$`)
	accountIBAN         = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[A-Z0-9]{11,30}$`)
	accountBIC          = regexp.MustCompile(`^([A-Z]{6}[A-Z0-9]{2})(?:[A-Z0-9]{3})?:([A-Z0-9]{4,34})$`)
)

// A rule answers the one form every spelling of a value takes, and false for a value it refuses.

func phoneRule(s string) (string, bool) {
	n := strings.TrimLeftFunc(s, func(r rune) bool { return isTokenSpace(r) || strings.ContainsRune("-().", r) })
	if strings.HasPrefix(n, "+") || strings.HasPrefix(n, "00") {
		n = strings.Replace(n, "(0)", "", 1)
	}
	n = without(n, "-().")
	switch {
	case strings.HasPrefix(n, "009"):
		return "", false
	case strings.HasPrefix(n, "00"):
		n = "+" + n[2:]
	case strings.HasPrefix(n, "0"):
		n = "+234" + n[1:]
	case phoneNigerianNoPlus.MatchString(n):
		n = "+" + n
	}
	if strings.HasPrefix(n, "+2340") {
		n = "+234" + n[5:]
	}
	shape := phoneInternational
	if strings.HasPrefix(n, "+234") {
		shape = phoneNigerian
	}
	return n, shape.MatchString(n)
}

func elevenDigitsRule(s string) (string, bool) {
	n := without(s, "-")
	return n, elevenDigits.MatchString(n) && !placeholderIDDigits(n)
}

// placeholderIDDigits reports whether a BVN's or NIN's digits are a placeholder a core system writes where it has no
// number: every digit the same (11111111111), each digit one more than the one before with 0 after 9 (12345678901), or
// each one less with 9 after 0 (98765432109). n holds the digits 0 to 9 only.
func placeholderIDDigits(n string) bool {
	if len(n) < 2 {
		return false
	}
	step := (int(n[1]) - int(n[0]) + 10) % 10
	if step != 0 && step != 1 && step != 9 {
		return false
	}
	for i := 2; i < len(n); i++ {
		if (int(n[i])-int(n[i-1])+10)%10 != step {
			return false
		}
	}
	return true
}

func emailRule(s string) (string, bool) {
	n := lowerASCII(s)
	at := strings.IndexByte(n, '@')
	ok := at > 0 && at < len(n)-1 && strings.Count(n, "@") == 1 && strings.IndexFunc(n, isTokenSpace) < 0
	return n, ok
}

// accountRule takes <NIP code>:<ten digits>, an IBAN alone, or a foreign BIC, of which it keeps the first 8 characters,
// and an account that is no IBAN.
func accountRule(s string) (string, bool) {
	if _, after, found := strings.Cut(s, ":"); found && isTokenPlaceholder(after) {
		return "", false
	}
	n := upperASCII(without(s, "-"))
	if accountIBAN.MatchString(n) {
		return n, !strings.HasPrefix(n, "NG")
	}
	m := accountNIP.FindStringSubmatch(n)
	if m != nil && m[1] == "000000" {
		return "", false
	}
	if m == nil {
		m = accountBIC.FindStringSubmatch(n)
		if m == nil || m[1][4:6] == "NG" {
			return "", false
		}
	}
	return m[1] + ":" + m[2], !isTokenPlaceholder(m[2]) && !accountIBAN.MatchString(m[2])
}

const ipv4Part = `(?:25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9]?[0-9])`

var (
	ipv4Shape = regexp.MustCompile(`^` + ipv4Part + `(?:\.` + ipv4Part + `){3}$`)
	ipv6Group = regexp.MustCompile(`^[0-9A-Fa-f]{1,4}$`)
)

// ipv6Groups answers the eight groups of an IPv6 address, each four lower-case hex digits; nil when it is not one.
func ipv6Groups(s string) []string {
	sides := strings.Split(s, "::")
	if len(sides) > 2 {
		return nil
	}
	var read [2][]string
	for i, side := range sides {
		if side == "" {
			continue
		}
		parts := strings.Split(side, ":")
		for j, part := range parts {
			if ipv6Group.MatchString(part) {
				read[i] = append(read[i], strings.Repeat("0", 4-len(part))+strings.ToLower(part))
				continue
			}
			// Only the end of the address may be dotted: it is two groups.
			if i < len(sides)-1 || j < len(parts)-1 || !ipv4Shape.MatchString(part) {
				return nil
			}
			var b [4]int
			for k, n := range strings.Split(part, ".") {
				b[k], _ = strconv.Atoi(n)
			}
			read[i] = append(read[i], fmt.Sprintf("%02x%02x", b[0], b[1]), fmt.Sprintf("%02x%02x", b[2], b[3]))
		}
	}
	missing := 8 - len(read[0]) - len(read[1])
	// "::" stands for one group or more.
	if (len(sides) == 1 && missing != 0) || (len(sides) == 2 && missing < 1) {
		return nil
	}
	all := read[0]
	for ; missing > 0; missing-- {
		all = append(all, "0000")
	}
	return append(all, read[1]...)
}

// ipRule takes IPv4 as it is, IPv6 in full and lower case, and an IPv4-mapped IPv6 address as its IPv4 address; never the
// unspecified one. The grammar of both is written out here, because parsers differ: netip of Go 1.22 takes a group of five
// digits.
func ipRule(s string) (string, bool) {
	n := s
	if !ipv4Shape.MatchString(s) {
		groups := ipv6Groups(s)
		if groups == nil {
			return "", false
		}
		n = strings.Join(groups, ":")
		if strings.HasPrefix(n, "0000:0000:0000:0000:0000:ffff:") {
			b, err := hex.DecodeString(groups[6] + groups[7])
			if err != nil {
				return "", false
			}
			n = fmt.Sprintf("%d.%d.%d.%d", b[0], b[1], b[2], b[3])
		}
	}
	return n, n != "0.0.0.0" && n != "0000:0000:0000:0000:0000:0000:0000:0000"
}

// deviceRule refuses an id that is nothing but zeros and punctuation.
func deviceRule(s string) (string, bool) {
	for _, r := range s {
		punctuation := (r >= '!' && r <= '/') || (r >= ':' && r <= '@') || (r >= '[' && r <= '`') || (r >= '{' && r <= '~')
		if r != '0' && !isTokenSpace(r) && !punctuation {
			return s, true
		}
	}
	return "", false
}

func asItIsRule(s string) (string, bool) { return s, true }

type tokenRule struct {
	// dropsSpace: the rule removes the white space among the control characters.
	dropsSpace bool
	normalise  func(string) (string, bool)
}

var tokenRules = map[TokenType]tokenRule{
	TokenAccount:   {true, accountRule},
	TokenPhone:     {true, phoneRule},
	TokenEmail:     {false, emailRule},
	TokenBVN:       {true, elevenDigitsRule},
	TokenNIN:       {true, elevenDigitsRule},
	TokenDevice:    {false, deviceRule},
	TokenCard:      {false, asItIsRule},
	TokenAddress:   {true, asItIsRule},
	TokenIP:        {false, ipRule},
	TokenPerson:    {false, asItIsRule},
	TokenDocument:  {false, asItIsRule},
	TokenReference: {false, asItIsRule},
}

func normaliseForToken(tokenType TokenType, rule tokenRule, value string) (string, bool) {
	if !utf8.ValidString(value) {
		return "", false
	}
	// First: what is left normalises to the same text in every language and runtime.
	for _, r := range value {
		if !inUnicode13(r) {
			return "", false
		}
	}
	s := trimTokenEdges(value)
	for _, r := range s {
		if isTokenRefused(r) || (isTokenControl(r) && !(rule.dropsSpace && isTokenSpace(r))) {
			return "", false
		}
	}
	s = nfc(s)
	if tokenType == TokenAddress {
		s = singleSpaces(lowerASCII(s))
	}
	if isTokenPlaceholder(s) {
		return "", false
	}
	return rule.normalise(s)
}

const howToKey = "Make one with crypto/rand, or decode the text you keep it as, for example with hex.DecodeString"

func checkTokenKey(key []byte) error {
	if len(key) < 32 {
		return fmt.Errorf("%w: it must be at least 32 bytes. %s", ErrTokenKey, howToKey)
	}
	for _, b := range key {
		if (b < 0x20 || b > 0x7E) && b != '\t' && b != '\n' && b != '\r' {
			return nil
		}
	}
	// Printable ASCII and white space alone: the text of a key, in hex, base64 or any other form. 32 random bytes are all
	// such with a chance of about 1 in 10^13.
	return fmt.Errorf("%w: it is text, not the raw bytes of a key. %s", ErrTokenKey, howToKey)
}

func tokenHMAC(key []byte, message string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(message))
	return mac.Sum(nil)
}

// Tokenise answers the token of a value: "pxt1_" and 43 characters. Equal values give equal tokens, however they are
// written, for one key and type. The key is at least 32 random bytes that only you hold: the raw bytes, never a text
// of them. It makes no request and reads no license. A token is of use only to the licensed organisation whose key made it.
//
// The error is ErrTokenKey, ErrTokenType or ErrTokenValue (errors.Is), and never holds the value.
func Tokenise(tokenType TokenType, value string, key []byte) (string, error) {
	if err := checkTokenKey(key); err != nil {
		return "", err
	}
	rule, ok := tokenRules[tokenType]
	if !ok {
		// Never the type sent: with the arguments the wrong way round it is the value.
		return "", ErrTokenType
	}
	normalised, ok := normaliseForToken(tokenType, rule, value)
	if !ok {
		return "", fmt.Errorf("%w as %s", ErrTokenValue, tokenType)
	}
	return "pxt1_" + base64.RawURLEncoding.EncodeToString(tokenHMAC(key, string(tokenType)+"\x00"+normalised)), nil
}

// TokenKeyID answers the id of a key, for FraudEventsRequest.TokenKeyID: safe to send, and says nothing of the key.
func TokenKeyID(key []byte) (string, error) {
	if err := checkTokenKey(key); err != nil {
		return "", err
	}
	return "k_" + hex.EncodeToString(tokenHMAC(key, "platformxe-token-key-id"))[:8], nil
}
