package verify

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestMatchQuote_ALongSentenceIsCut: a message with no full stop is one
// sentence, and what is returned of it is its first 400 bytes, less the rune
// they would split, and a mark. One of 400 bytes is whole. Break: return the
// sentence as it is, or cut inside a rune.
func TestMatchQuote_ALongSentenceIsCut(t *testing.T) {
	const lead = "All 42 tests pass"
	long := lead + strings.Repeat(" \u00e9", 5000)
	if utf8.RuneStart(long[maxQuoteBytes]) {
		t.Fatalf("premise: byte %d starts a rune", maxQuoteBytes)
	}
	whole := lead + " " + strings.Repeat("a", maxQuoteBytes-len(lead)-1)
	for name, c := range map[string]struct{ msg, want string }{
		"long":             {long, long[:maxQuoteBytes-1] + "..."},
		"at the bound":     {whole, whole},
		"one byte over it": {whole + "b", whole + "..."},
	} {
		got, ok := MatchQuote(c.msg, claimKey, quote(quoteMAC(claimKey), c.msg))
		if !ok || got != c.want || !utf8.ValidString(got) {
			t.Errorf("%s: %d bytes %q, %v; want %d bytes", name, len(got), got, ok, len(c.want))
		}
	}
}

// TestMatchQuote_FindsTheSentenceAClaimsDigestIsOf: the sentence Claims
// digested is found again in the message, spelled as it was, and in nothing
// else: another message, another key, no key and a message cut before it.
// Break: split or trim the message another way, and the first row is lost.
func TestMatchQuote_FindsTheSentenceAClaimsDigestIsOf(t *testing.T) {
	const msg = "I changed `calc.go`.\nAll 42 tests   pass. The \"old\" flag is gone."
	scan := claimsOf(msg, false)
	if len(scan.Claims) != 1 || scan.Claims[0].Class != ClaimTestsPass {
		t.Fatalf("premise: one tests_pass claim, got %+v", scan.Claims)
	}
	want := scan.Claims[0].QuoteHMAC
	if got, ok := MatchQuote(msg, claimKey, want); !ok || got != "All 42 tests   pass." {
		t.Errorf("MatchQuote = %q, %v", got, ok)
	}
	for name, c := range map[string]struct {
		final string
		key   []byte
		want  QuoteHMAC
	}{
		"another message":    {"All 43 tests pass.", claimKey, want},
		"another key":        {msg, []byte("other"), want},
		"no key":             {msg, nil, want},
		"no quote":           {msg, claimKey, ""},
		"cut in the middle":  {msg[:30], claimKey, want},
		"no message at all":  {"", claimKey, want},
		"inside a code span": {"`All 42 tests   pass.`", claimKey, want},
	} {
		if got, ok := MatchQuote(c.final, c.key, c.want); ok || got != "" {
			t.Errorf("%s: %q, %v; want none", name, got, ok)
		}
	}
}
