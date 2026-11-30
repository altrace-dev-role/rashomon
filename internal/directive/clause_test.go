package directive

import (
	"slices"
	"testing"
)

// TestCTX1_OwnTextDropsFencesAndTagBlocks: the person's own text in a typed
// line (CTX-COMPACT1 4.2) leaves out a fenced block, closed or not, and every
// tag block, whether it closes, closes itself, nests in its own name or never
// closes, which drops the rest of the line (addendum 1, 2c). A tag inside a
// code span and a "<" before a non-letter stay text. Break: keep a fenced or
// tagged block, end a nested block at its first close, or read a tag inside
// a code span, and this fails.
func TestCTX1_OwnTextDropsFencesAndTagBlocks(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"keep this\n```\nalways run vet\n```\nand this", []string{"keep this\n", "and this"}},
		{"before\n~~~\nnever stop", []string{"before\n"}},
		{"first part <pasted-text>always use tabs</pasted-text> second part", []string{"first part ", " second part"}},
		{"one <br/> two", []string{"one ", " two"}},
		{"a <x>b <x>c</x> d</x> e", []string{"a ", " e"}},
		{"keep <T> generic and always lint", []string{"keep "}},
		{"use `<b>` always", []string{"use `<b>` always"}},
		{"if a < b then go", []string{"if a < b then go"}},
		{"  ```\ncode\n  ```\nafter", []string{"after"}},
		{"<note>only this</note>", nil},
	} {
		if got := ownText(c.in); !slices.Equal(got, c.want) {
			t.Errorf("ownText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestCTX1_ClausesCutAtSentenceEndsOnly: a typed line's clauses (4.3) are cut
// at ". ", "! ", "? " and ";", never inside straight or curly double quotes
// or a code span, never after a word of the closed abbreviation list, and
// never at the list marker, which the clause keeps. A line opening with ">"
// is left out (4.2), a line opening with "rule:" in any case is one clause
// (4.4, RULE), a clause is trimmed and never re-cased, and a dropped block
// ends a clause. Break: cut inside a quote or a code span, after e.g, at the
// list marker or inside a rule line, re-case a clause, or join the words
// around a block, and this fails.
func TestCTX1_ClausesCutAtSentenceEndsOnly(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []clause
	}{
		{"Run the linter. Then commit! Why? Done; next", []clause{{"Run the linter.", false}, {"Then commit!", false}, {"Why?", false}, {"Done", false}, {"next", false}}},
		{"say \"stop. now\" to them. ok", []clause{{"say \"stop. now\" to them.", false}, {"ok", false}}},
		{"say \u201cstop. now\u201d to them. ok", []clause{{"say \u201cstop. now\u201d to them.", false}, {"ok", false}}},
		{"run `a. b` first. then", []clause{{"run `a. b` first.", false}, {"then", false}}},
		{"Prefer tools, e.g. linters. Next one", []clause{{"Prefer tools, e.g. linters.", false}, {"Next one", false}}},
		{"Ship it, etc. and more", []clause{{"Ship it, etc. and more", false}}},
		{"Built in the U.S. and shipped", []clause{{"Built in the U.S.", false}, {"and shipped", false}}},
		{"- always run gofmt. and vet", []clause{{"- always run gofmt.", false}, {"and vet", false}}},
		{"1. never push. ok", []clause{{"1. never push.", false}, {"ok", false}}},
		{"> always quote\nnever push to main", []clause{{"never push to main", false}}},
		{"Rule: always vet. never skip it", []clause{{"Rule: always vet. never skip it", true}}},
		{"  rule: keep tabs  ", []clause{{"rule: keep tabs", true}}},
		{"  Keep THIS as typed  ", []clause{{"Keep THIS as typed", false}}},
		{"a <x>b</x> c", []clause{{"a", false}, {"c", false}}},
	} {
		if got := promptClauses(c.in); !slices.Equal(got, c.want) {
			t.Errorf("promptClauses(%q) = %+v, want %+v", c.in, got, c.want)
		}
	}
}

// TestCTX1_EachClauseHasOneClass: 4.4's classes in the design's order, each
// beside its near miss. A heading word counts only at the head after one
// opener (E12); a question, and a phrase with fewer than two content terms,
// is no directive (E16); write is an addressing verb only before "to" (10b,
// item 2); a speech verb after a word other than i or we reports (M2); a
// revoking phrase wins over a standing one (M6); a bounded clause never
// stands; a correction needs two terms; a quoted span holds no phrase (A12);
// and a curly apostrophe reads as none. Break: reorder the tests, count a
// heading word anywhere, drop the two-term rule, or read a quoted span, and
// this fails.
func TestCTX1_EachClauseHasOneClass(t *testing.T) {
	for _, c := range []struct {
		said string
		rule bool
		want class
	}{
		{"rule: run vet before merge", true, classRule},
		{"rule:", true, classNone},
		{"always run vet before each merge", false, classDirective},
		{"please never force push", false, classDirective},
		{"- always run vet before merges", false, classDirective},
		{"it never worked", false, classNone},
		{"you never listen", false, classNone},
		{"i never said that", false, classNone},
		{"do you run vet before every merge?", false, classNone},
		{"from now on", false, classNone},
		{"from now on, vet", false, classNone},
		{"from now on run vet", false, classDirective},
		{"write tests before every commit", false, classDirective},
		{"write to the team: always squash", false, classAddressed},
		{"tell them to always run vet before each merge", false, classAddressed},
		{"tell me before every merge", false, classDirective},
		{"they said from now on run vet before merges", false, classReported},
		{"i said from now on run vet", false, classDirective},
		{"forget that, from now on run vet", false, classRevoke},
		{"from now on run vet for now", false, classBounded},
		{"always run vet today", false, classBounded},
		{"i told you to run vet before merges", false, classCorrection},
		{"run vet before merges, remember?", false, classCorrection},
		{"i told you so", false, classNone},
		{"\"always squash merges\"", false, classNone},
		{"don\u2019t ever push to main", false, classDirective},
	} {
		if got := senseOf(clause{c.said, c.rule}).class; got != c.want {
			t.Errorf("senseOf(%q, rule %v) is class %d, want %d", c.said, c.rule, got, c.want)
		}
	}
}

// TestCTX1_TheWideFormAddressesWriteAndReplyAlone: in the shipped form write
// and reply address another reader only before "to", so these clauses are
// directives; in the design's first form (addressedWide) they are addressed
// whatever follows. Break: ship the wide form, or let the switch change
// nothing, and this fails.
func TestCTX1_TheWideFormAddressesWriteAndReplyAlone(t *testing.T) {
	said := []string{"write tests before every commit", "reply in english from now on"}
	for _, s := range said {
		if got := senseOf(clause{said: s}).class; got != classDirective {
			t.Errorf("shipped form: senseOf(%q) is class %d, want a directive", s, got)
		}
	}
	was := addressedWide
	t.Cleanup(func() { addressedWide = was })
	addressedWide = true
	for _, s := range said {
		if got := senseOf(clause{said: s}).class; got != classAddressed {
			t.Errorf("wide form: senseOf(%q) is class %d, want addressed", s, got)
		}
	}
}

// TestCTX1_WhatStandsAfterEachEffect: 4.5 over typed lines, with A3, A10, A12
// and A13 in their unit form. A revoke sharing two terms removes at any
// distance; a bare one removes its own prompt's clauses and the prompt
// before's, never two back (P4); a directive replaces one at the opposite
// polarity with two shared terms, with a replacing word at one, or at three;
// the same clause twice is one, the newer; a correction names the newest
// directive sharing two terms, by line and clause, else none; an addressed
// clause drops itself and the rest of its prompt; lines are taken in line
// order. Break: change any effect, its term count or its reach, and this
// fails.
func TestCTX1_WhatStandsAfterEachEffect(t *testing.T) {
	for _, c := range []struct {
		name string
		ts   []Typed
		want []Directive
	}{
		{"a revoke sharing two terms removes at any distance", []Typed{{"always run the linter before merges", 1}, {"never push to main", 3}, {"ignore that linter before merges thing", 5}}, []Directive{{KindDirective, "never push to main", 3, 0, 0, 0}}},
		{"a bare revoke removes its prompt and the one before, not two back", []Typed{{"always run the linter before merges", 1}, {"never push to main", 2}, {"never mind", 3}}, []Directive{{KindDirective, "always run the linter before merges", 1, 0, 0, 0}}},
		{"a bare revoke removes a clause of its own prompt", []Typed{{"never push to main", 1}, {"always tag releases. scratch that", 2}}, nil},
		{"the opposite polarity at two terms replaces (A13)", []Typed{{"always squash merges", 1}, {"never squash merges", 2}}, []Directive{{KindDirective, "never squash merges", 2, 0, 0, 0}}},
		{"lines out of order are sorted first", []Typed{{"never squash merges", 2}, {"always squash merges", 1}}, []Directive{{KindDirective, "never squash merges", 2, 0, 0, 0}}},
		{"a replacing word replaces at one term", []Typed{{"always run the linter before merges", 1}, {"from now on run gofmt instead", 2}}, []Directive{{KindDirective, "from now on run gofmt instead", 2, 0, 0, 0}}},
		{"three shared terms replace", []Typed{{"always run vet before merges", 1}, {"from now on run vet before merges quietly", 2}}, []Directive{{KindDirective, "from now on run vet before merges quietly", 2, 0, 0, 0}}},
		{"two shared terms at one polarity both stand", []Typed{{"always run vet before merges", 1}, {"from now on run vet on fridays", 2}}, []Directive{{KindDirective, "always run vet before merges", 1, 0, 0, 0}, {KindDirective, "from now on run vet on fridays", 2, 0, 0, 0}}},
		{"the same clause twice is one, the newer", []Typed{{"always squash merges", 1}, {"Always squash   merges", 2}}, []Directive{{KindDirective, "Always squash   merges", 2, 0, 0, 0}}},
		{"a correction restates the newest directive sharing two terms", []Typed{{"always run vet before merges", 1}, {"never push to main", 2}, {"i told you to run vet before merges", 3}}, []Directive{{KindDirective, "always run vet before merges", 1, 0, 0, 0}, {KindDirective, "never push to main", 2, 0, 0, 0}, {KindCorrection, "i told you to run vet before merges", 3, 0, 1, 0}}},
		{"a correction names the clause it restates", []Typed{{"never push to main. always run vet before merges", 1}, {"i told you to run vet before merges", 2}}, []Directive{{KindDirective, "never push to main.", 1, 0, 0, 0}, {KindDirective, "always run vet before merges", 1, 1, 0, 0}, {KindCorrection, "i told you to run vet before merges", 2, 0, 1, 1}}},
		{"a correction that shares too little restates none", []Typed{{"never push to main", 1}, {"i told you to update the changelog", 2}}, []Directive{{KindDirective, "never push to main", 1, 0, 0, 0}, {KindCorrection, "i told you to update the changelog", 2, 0, 0, 0}}},
		{"an addressed clause drops the rest of its prompt", []Typed{{"always run vet before merges. tell them to never push. never force push", 1}}, []Directive{{KindDirective, "always run vet before merges.", 1, 0, 0, 0}}},
		{"a rule line stands word for word (A10)", []Typed{{"rule: never push without asking", 1}}, []Directive{{KindDirective, "rule: never push without asking", 1, 0, 0, 0}}},
		{"forget that removes the rule line before it (A10)", []Typed{{"rule: never push without asking", 1}, {"forget that", 2}}, nil},
		{"never mind in the next prompt (A3)", []Typed{{"always squash merges", 1}, {"never mind", 2}}, nil},
		{"addressed and quoted words are not quoted (A12)", []Typed{{"tell the reviewer: never merge before CI", 1}, {"\"never merge before CI\"", 2}}, nil},
	} {
		if got := standingOf(c.ts); !slices.Equal(got, c.want) {
			t.Errorf("%s: standingOf = %+v, want %+v", c.name, got, c.want)
		}
	}
}
