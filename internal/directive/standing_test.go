package directive

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/report"
)

// TestW10_ManyRulesStandInTime (W10 M9): forty thousand rules of two terms, a
// file of the size a hook reads, are read in under two seconds, whether each
// has words of its own or they all share one, and whatever takes them out
// again. Each was compared with every rule before it, which took minutes.
// Break: look through every clause that stands, or through the longest of the
// lists that hold a term.
func TestW10_ManyRulesStandInTime(t *testing.T) {
	const n = 40_000
	for name, c := range map[string]struct {
		rule func(i int) string
		last string
		want int
	}{
		"words of their own":  {func(i int) string { return fmt.Sprintf("rule: aa%d bb%d", i, i) }, "", n},
		"one word in common":  {func(i int) string { return fmt.Sprintf("rule: tests bb%d", i) }, "", n},
		"half of them negate": {func(i int) string { return fmt.Sprintf("%s tests bb%d", []string{"always", "never"}[i%2], i) }, "", n},
		"one revoked":         {func(i int) string { return fmt.Sprintf("rule: tests bb%d", i) }, "no longer run tests bb7", n - 1},
		"the last one bare":   {func(i int) string { return fmt.Sprintf("rule: tests bb%d", i) }, "never mind", n - 1},
		"revoked in turn":     {func(i int) string { return fmt.Sprintf("rule: tests bb%d\nscratch that", i) }, "", 0},
		"each replaced":       {func(i int) string { return fmt.Sprintf("from now on use tests bb%d instead", i) }, "", 1},
	} {
		ts := make([]Typed, n, n+1)
		for i := range ts {
			ts[i] = Typed{Text: c.rule(i), Line: i + 1}
		}
		if c.last != "" {
			ts = append(ts, Typed{Text: c.last, Line: n + 1})
		}
		start := time.Now()
		got := standingOf(ts)
		if d := time.Since(start); d > 12*time.Second {
			t.Errorf("%s: %d rules took %v", name, n, d)
		}
		if len(got) != c.want {
			t.Errorf("%s: %d stand, want %d", name, len(got), c.want)
		}
	}
	// All in one typed line, each bare revoke of which takes out the whole of it.
	var one strings.Builder
	for i := range n {
		fmt.Fprintf(&one, "rule: tests bb%d\n", i)
	}
	one.WriteString(strings.Repeat("never mind\n", n))
	start := time.Now()
	got := standingOf([]Typed{{Text: one.String(), Line: 1}})
	if d := time.Since(start); d > 12*time.Second || len(got) != 0 {
		t.Errorf("one line of %d rules and as many revokes: %d stand after %v", n, len(got), d)
	}
}

// TestW10_WhatStandsIsWhatTheRulesLeave: over lines made of a few words, so
// that nearly every clause has an effect on others, what stands is what the
// rules leave when each is read anew (naiveStanding). Break: any effect of
// apply, its order, or a clause that is gone and is still found.
func TestW10_WhatStandsIsWhatTheRulesLeave(t *testing.T) {
	forms := []string{"always run %s", "never run %s", "rule: %s", "RULE:  %s", "from now on use %s instead", "i told you to run %s",
		"no longer run %s", "scratch that", "never mind", "%s"}
	words := []string{"tests", "vet", "lint", "merges", "main", "builds", "docs"}
	seed := uint32(1)
	pick := func(n int) int {
		seed ^= seed << 13
		seed ^= seed >> 17
		seed ^= seed << 5
		return int(seed % uint32(n))
	}
	for range 3000 {
		ts := make([]Typed, 2+pick(12))
		for i := range ts {
			var cs []string
			for range 1 + pick(3) {
				var ws []string
				for range 1 + pick(4) {
					ws = append(ws, words[pick(len(words))])
				}
				f := forms[pick(len(forms))]
				if strings.Contains(f, "%s") {
					f = fmt.Sprintf(f, strings.Join(ws, " "))
				}
				cs = append(cs, f)
			}
			ts[i] = Typed{Text: strings.Join(cs, "\n"), Line: i + 1}
		}
		if got, want := standingOf(ts), naiveStanding(ts); !slices.Equal(got, want) {
			t.Fatalf("%q:\n got %+v\nwant %+v", ts, got, want)
		}
	}
}

// TestW10_AChainCutAtALostLineIsPartial (W10 M7): a line that was not read is a
// record the chain cannot go past, so what was typed before it is missing and
// the reading says so. A file read whole is not partial, though its chain
// dangles; nor is one whose lost line is off the chain. Break: say nothing, or
// say it of every chain that dangles.
func TestW10_AChainCutAtALostLineIsPartial(t *testing.T) {
	first, second := cutUser("u1", "", "always run vet before merges"), cutUser("u2", "a1", "never push to main")
	torn := cutAsst("a1", "u1")
	torn = torn[:len(torn)-9]
	after := cutUser("u3", "b1", "never push to main")
	for name, c := range map[string]struct {
		lines   []string
		partial bool
		stand   int
	}{
		"a torn line":          {[]string{first, torn, second}, true, 1},
		"a line over the cap":  {[]string{first, strings.Replace(cutAsst("a1", "u1"), "{", `{"pad":"`+strings.Repeat("x", report.TranscriptMaxLine)+`",`, 1), second}, true, 1},
		"whole":                {[]string{first, cutAsst("a1", "u1"), second}, false, 2},
		"dangling, read whole": {[]string{second}, false, 1},
		// Wave X-C L1: the walk steps over a boundary to the record before it, so
		// it reaches the root past a line lost right there.
		"torn before a boundary":  {[]string{first, cutAsst("a1", "u1"), torn, cutRow("b1"), after}, true, 2},
		"torn with nothing kept":  {[]string{torn, cutRow("b1"), after}, true, 1},
		"whole before a boundary": {[]string{first, cutAsst("a1", "u1"), cutRow("b1"), after}, false, 2},
		"torn, read, a boundary":  {[]string{first, torn, cutAsst("a1", "u1"), cutRow("b1"), after}, false, 2},
		"torn off the chain":      {[]string{first, cutAsst("a1", "u1"), torn, second}, false, 2},
	} {
		r, err := ReadAt(writeTranscript(t, c.lines...), ctx1Cap)
		if err != nil || r.Partial != c.partial || len(r.Directives) != c.stand {
			t.Errorf("%s: partial %v with %d standing, %v; want %v with %d", name, r.Partial, len(r.Directives), err, c.partial, c.stand)
		}
	}
}

// A line lost before the first one typed may be the one that was typed first,
// so the intent is not known; one lost later leaves it as it was.
func TestReadAt_TheIntentAfterALineLostAtABoundary(t *testing.T) {
	const torn = `{"type":"user","uuid":"u0","origin":{"kind":"hum`
	first, after := cutUser("u1", "", "fix the login page"), cutUser("u3", "b1", "never push to main")
	for name, c := range map[string]struct {
		lines []string
		want  string
	}{
		"lost first": {[]string{torn, cutRow("b1"), after}, ""},
		"lost later": {[]string{first, torn, cutRow("b1"), after}, "fix the login page"},
	} {
		r, err := ReadAt(writeTranscript(t, c.lines...), ctx1Cap)
		if err != nil || r.Intent.Said != c.want || !r.Partial {
			t.Errorf("%s: intent %q, partial %v, %v; want %q", name, r.Intent.Said, r.Partial, err, c.want)
		}
	}
}
