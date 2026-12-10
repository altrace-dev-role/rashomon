package gateout_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/disclose"
	"github.com/altrace-dev-role/rashomon/internal/gateout"
)

// S20 row (iv), ruling 217 part Q and its item 3: the map from each word
// gate_output.reason may hold to the plain phrase that says it on consent
// screen 20, read both ways. Forward, each word gateout.Reasons() returns has
// a phrase and the STORED paragraph says it. Reverse, each phrase of the ruled
// map is mapped from a word gateout.Reasons() returns, so a phrase for a word
// no writer gives is red; the sixth word, interrupt_trace, is red here until
// T88 makes the writer give it, and the screen carries its phrase from screen
// 20 on (item 3: all six from the start).
//
// The phrases are the ruled text: table A2 of the screen 20 words (rulings
// 158 and 159), with the phrase of longer_than_call as ruling 217 item 4 words
// it. verify_off, a word of the schema with no writer, has none, as
// gateout.Reasons() leaves it out.
//
// What this does not measure, said once: a phrase on the screen for a word the
// ruled map does not hold. The screen keeps no list of its phrases that a test
// could read, so that direction is read through the ruled map alone.

// vrS20Phrases maps each reason word to its ruled phrase.
var vrS20Phrases = map[string]string{
	"budget":                "the output was not read within its time limit",
	"too_large":             "the output was larger than the 1 MiB that is read",
	"decode":                "the output could not be read as text",
	"longer_than_call":      "the lines the call printed state a run longer than the call took",
	"pass_and_printed_fail": "the summary says passed and the call printed a failing exit status",
	"interrupt_trace":       "the call was interrupted and every failing line in its output could have been caused by the interruption",
}

// vrS20Diff is the two sides of the map: the words that have no phrase and the
// phrases whose word is not among words, each list sorted.
func vrS20Diff(words []string, phrases map[string]string) (noPhrase, noWord []string) {
	for _, w := range words {
		if _, ok := phrases[w]; !ok {
			noPhrase = append(noPhrase, w)
		}
	}
	for w := range phrases {
		if !slices.Contains(words, w) {
			noWord = append(noWord, w)
		}
	}
	slices.Sort(noPhrase)
	slices.Sort(noWord)
	return noPhrase, noWord
}

// vrS20Stored is the STORED paragraph of the consent text, read as
// TestFF1_EveryGateOutputKindIsDisclosed reads it.
func vrS20Stored(t *testing.T) string {
	t.Helper()
	inv, err := disclose.Default()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range inv.Paragraphs {
		if strings.HasPrefix(p.Text, disclose.StoredHeading) {
			return p.Text
		}
	}
	t.Fatal("no STORED paragraph in the consent text")
	return ""
}

// TestVR_S20_ReasonDiffControl: the check both directions use, fed constant
// lists, so a pass below is a reading and not a check that finds nothing.
func TestVR_S20_ReasonDiffControl(t *testing.T) {
	phrases := map[string]string{"a": "phrase a", "b": "phrase b"}
	cases := []struct {
		name     string
		words    []string
		noPhrase []string
		noWord   []string
	}{
		{"equal-sets-differ-nowhere", []string{"a", "b"}, nil, nil},
		{"a-word-with-no-phrase", []string{"a", "b", "c"}, []string{"c"}, nil},
		{"a-phrase-with-no-word", []string{"a"}, nil, []string{"b"}},
		{"no-words-at-all", nil, nil, []string{"a", "b"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			noPhrase, noWord := vrS20Diff(c.words, phrases)
			if !slices.Equal(noPhrase, c.noPhrase) || !slices.Equal(noWord, c.noWord) {
				t.Errorf("vrS20Diff(%v) = %v, %v; want %v, %v", c.words, noPhrase, noWord, c.noPhrase, c.noWord)
			}
		})
	}
}

// TestVR_S20_ReasonPhraseMapBothWays (FAILS today, derived). Red state by
// reading: the five phrases of the words gateout.Reasons() returns are not in
// the STORED paragraph (table A2 is not built), so the screen readings fail
// until the code of screen 20; interrupt_trace is not a word gateout.Reasons()
// returns, so the reverse reading fails until the code of T88. The too_large phrase
// names a limit and that reading holds today as a guard.
func TestVR_S20_ReasonPhraseMapBothWays(t *testing.T) {
	stored := vrS20Stored(t)
	noPhrase, noWord := vrS20Diff(gateout.Reasons(), vrS20Phrases)
	words := make([]string, 0, len(vrS20Phrases))
	for w := range vrS20Phrases {
		words = append(words, w)
	}
	slices.Sort(words)

	t.Run("each-word-reasons-returns-has-a-ruled-phrase", func(t *testing.T) {
		for _, w := range noPhrase {
			t.Errorf("gateout.Reasons() returns %q and the ruled map has no phrase for it: a word a writer gives that the screen does not say", w)
		}
	})
	t.Run("each-ruled-phrase-is-mapped-from-a-word-reasons-returns", func(t *testing.T) {
		for _, w := range noWord {
			t.Errorf("the ruled map holds a phrase for %q, which gateout.Reasons() does not return (T88 gives interrupt_trace)", w)
		}
	})
	t.Run("the-stored-paragraph-says-the-phrase-of-each-word-reasons-returns", func(t *testing.T) {
		for _, w := range gateout.Reasons() {
			p, ok := vrS20Phrases[w]
			if ok && !strings.Contains(stored, p) {
				t.Errorf("reason %q: the STORED paragraph does not say %q", w, p)
			}
		}
	})
	t.Run("the-stored-paragraph-carries-all-six-phrases-from-screen-20", func(t *testing.T) {
		for _, w := range words {
			if !strings.Contains(stored, vrS20Phrases[w]) {
				t.Errorf("reason %q: the STORED paragraph does not say %q (ruling 217 item 3: all six phrases on screen 20 from the start)", w, vrS20Phrases[w])
			}
		}
	})
	t.Run("the-too-large-phrase-names-the-limit-the-code-reads", func(t *testing.T) {
		if got := gateout.MaxScanBytes; got != 1<<20 {
			t.Errorf("gateout.MaxScanBytes = %d, and the phrase for too_large says 1 MiB", got)
		}
	})
}
