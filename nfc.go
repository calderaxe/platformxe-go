// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-19, v1.20.0 pending):
// - Created. Unicode NFC for Tokenise.
// =============================================================================

package platformxe

import (
	"sort"
	"sync"
)

// Go's standard library has no NFC. golang.org/x/text/unicode/norm is not used, because a token can never change and its
// answers differ from the standard's and between its versions: it puts U+034F into a run of more than 30 combining marks,
// and v0.17.0 moves a mark past a letter that only composes (U+09BE) and reads U+10041 as A when it composes. The version
// in use is also the caller's build's, not ours. So the tables are here, for the characters of Unicode 13.0 (nfc_tables.go).

const (
	hangulS, hangulL, hangulV, hangulT = 0xAC00, 0x1100, 0x1161, 0x11A7
	hangulLs, hangulVs, hangulTs       = 19, 21, 28
)

type runePair struct{ first, second rune }

var nfcMaps struct {
	once      sync.Once
	class     map[rune]uint8
	decompose map[rune]runePair
	compose   map[runePair]rune
}

func loadNFCMaps() {
	nfcMaps.class = make(map[rune]uint8)
	for _, span := range nfcClasses {
		for r := span.first; r <= span.last; r++ {
			nfcMaps.class[r] = span.class
		}
	}
	nfcMaps.decompose = make(map[rune]runePair, len(nfcPairs)+len(nfcOneWay))
	nfcMaps.compose = make(map[runePair]rune, len(nfcPairs))
	for _, p := range nfcPairs {
		nfcMaps.decompose[p[0]] = runePair{p[1], p[2]}
		nfcMaps.compose[runePair{p[1], p[2]}] = p[0]
	}
	for _, p := range nfcOneWay {
		nfcMaps.decompose[p[0]] = runePair{p[1], p[2]}
	}
}

func appendDecomposed(out []rune, r rune) []rune {
	if s := r - hangulS; s >= 0 && s < hangulLs*hangulVs*hangulTs {
		out = append(out, hangulL+s/(hangulVs*hangulTs), hangulV+s%(hangulVs*hangulTs)/hangulTs)
		if t := s % hangulTs; t != 0 {
			out = append(out, hangulT+t)
		}
		return out
	}
	pair, ok := nfcMaps.decompose[r]
	if !ok {
		return append(out, r)
	}
	out = appendDecomposed(out, pair.first)
	if pair.second != 0 {
		out = appendDecomposed(out, pair.second)
	}
	return out
}

func composePair(first, second rune) (rune, bool) {
	if l, v := first-hangulL, second-hangulV; l >= 0 && l < hangulLs && v >= 0 && v < hangulVs {
		return hangulS + (l*hangulVs+v)*hangulTs, true
	}
	if s, t := first-hangulS, second-hangulT; s >= 0 && s < hangulLs*hangulVs*hangulTs && s%hangulTs == 0 && t > 0 && t < hangulTs {
		return first + t, true
	}
	r, ok := nfcMaps.compose[runePair{first, second}]
	return r, ok
}

// nfc answers valid UTF-8 text, of characters assigned in Unicode 13.0, in Unicode Normalization Form C (UAX #15).
func nfc(s string) string {
	plain := true
	for i := 0; i < len(s) && plain; i++ {
		plain = s[i] < 0x80
	}
	if plain {
		return s
	}
	nfcMaps.once.Do(loadNFCMaps)

	runes := make([]rune, 0, len(s))
	for _, r := range s {
		runes = appendDecomposed(runes, r)
	}
	classes := nfcMaps.class
	// Each run of marks in the order of their classes; marks of one class keep theirs.
	for i := 0; i < len(runes); i++ {
		start := i
		for i < len(runes) && classes[runes[i]] != 0 {
			i++
		}
		if run := runes[start:i]; len(run) > 1 {
			sort.SliceStable(run, func(a, b int) bool { return classes[run[a]] < classes[run[b]] })
		}
	}
	// Each character joins the last starter, unless one kept since stands between them: one of its class or higher, or a
	// starter.
	out := runes[:0]
	starter := -1
	for _, r := range runes {
		class := classes[r]
		if starter >= 0 {
			adjacent := starter == len(out)-1
			if adjacent || (class != 0 && classes[out[len(out)-1]] < class) {
				if joined, ok := composePair(out[starter], r); ok {
					out[starter] = joined
					continue
				}
			}
		}
		if class == 0 {
			starter = len(out)
		}
		out = append(out, r)
	}
	return string(out)
}
