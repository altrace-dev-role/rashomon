package brief

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// declared is how many rules, checks and facts the source src declares. The
// spec holds every source's declarations merged, each carrying the index of
// the source it came from, so the counts need no second read. A rule the tool
// implies, a task file's, carries spec.SourceImplied, which no source's index
// equals, so it is not counted.
func declared(sp *spec.Compiled, src int) (rules, checks, facts int) {
	for _, r := range sp.Rules {
		if r.Source == src {
			rules++
		}
	}
	for _, g := range sp.Gates {
		if g.Source == src {
			checks++
		}
	}
	for _, f := range sp.Facts {
		if f.Source == src {
			facts++
		}
	}
	return rules, checks, facts
}

// heldBack is what the untrusted source src declares, as counts and never
// names: "3 rules, 1 check", each kind only when it is not zero, and "" when
// the source declares none.
func heldBack(sp *spec.Compiled, src int) string {
	rules, checks, facts := declared(sp, src)
	var parts []string
	for _, c := range []struct {
		n    int
		noun string
	}{{rules, "rule"}, {checks, "check"}, {facts, "fact"}} {
		if c.n > 0 {
			parts = append(parts, count(c.n, c.noun))
		}
	}
	return strings.Join(parts, ", ")
}

// entries is a count of declarations of any kind: "1 entry", "6 entries".
func entries(n int) string {
	if n == 1 {
		return "1 entry"
	}
	return strconv.Itoa(n) + " entries"
}

// untrustedText is what the spec line says after an untrusted source's path
// and trust word, part: what the source holds back, or that it declares
// nothing. It states a count the spec holds, not a request, and the command
// that releases it is the line's Next. Render cuts a line at Width with "...",
// which Build's texts are sized not to need, so when part and the counts by
// kind would pass the room a spec line has, the line says the total instead:
// "6 entries held back". The measure is the width, not the number of kinds.
func untrustedText(sp *spec.Compiled, src int, part string) string {
	rules, checks, facts := declared(sp, src)
	n := rules + checks + facts
	if n == 0 {
		return ": nothing declared"
	}
	text := ": " + heldBack(sp, src) + " held back"
	if utf8.RuneCountInString(part+text) > room(KindSpec) {
		text = ": " + entries(n) + " held back"
	}
	return text
}

// trustNext is the command that trusts a spec, by the path this binary runs
// as (self), so it runs for a plugin install, whose binary is off PATH, as it
// does for a settings install. Where that path cannot be shown it is the verb
// by name, and the line says why.
func trustNext() string {
	cmd, ok := self()
	if !ok {
		return cmd + " spec trust" + unsafePath
	}
	return cmd + " spec trust"
}

// withTrustNext is the spec line f with the trust command under it when any
// source the line names is untrusted, so the person reads what is held back
// and how to release it in one place. Render prints a Next whole, so the
// command is never cut to the line's width.
func withTrustNext(f Fact, sp *spec.Compiled) Fact {
	if slices.ContainsFunc(sp.Sources, func(s spec.Source) bool { return s.Trust == spec.Untrusted }) {
		f.Next = trustNext()
	}
	return f
}
