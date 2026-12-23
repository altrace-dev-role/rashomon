package directive

import (
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// intentOf is the person's intent among ts, the typed lines of the live
// chain (LEARNING.md section 13): the first of them by line, a queued prompt
// included. The pass keeps no summary, no line without the mark, no peer's
// line and no command among them, so none of those is ever the intent, and a
// compaction does not pick it again, since the walk crosses every boundary
// to the chain's far end. Its words are that line's opening. A first line
// with no clause of its own, a paste alone, is no intent, and no later line
// stands in for it.
func intentOf(ts []Typed) (Directive, bool) {
	if len(ts) == 0 {
		return Directive{}, false
	}
	first := ts[0]
	for _, t := range ts[1:] {
		if t.Line < first.Line {
			first = t
		}
	}
	said := opening(first.Text)
	if said == "" {
		return Directive{}, false
	}
	return Directive{Kind: KindIntent, Said: said, Line: first.Line}, true
}

// opening is the words a briefing says of an intent: the first clause of the
// typed line's own text and the whole clauses after it on its line, as typed,
// for as long as the quote keeps the line law. No clause is cut and no later
// line is joined, so the quote is a run of whole sentences, at most
// slot.MaxSaidBytes bytes. A first clause that breaks the law is returned
// whole, and the briefing counts it withheld.
func opening(text string) string {
	for _, piece := range ownText(text) {
		cs := clauses(piece)
		if len(cs) == 0 {
			continue
		}
		said := cs[0].said
		at := strings.Index(piece, said)
		if at < 0 || !keepsLineLaw(said) {
			return said
		}
		end := at + len(said)
		for _, c := range cs[1:] {
			gap := strings.Index(piece[end:], c.said)
			if gap < 0 || strings.Trim(piece[end:end+gap], " \t;") != "" {
				break
			}
			run := piece[at : end+gap+len(c.said)]
			if !keepsLineLaw(run) {
				break
			}
			said, end = run, end+gap+len(c.said)
		}
		return said
	}
	return ""
}

// keepsLineLaw reports whether a quote of w alone is one the briefing may
// say (slot.Said).
func keepsLineLaw(w string) bool { return slot.NewSaid(w, "").Validate() == nil }

// Quotable is what a briefing may say of the reading: the person's intent,
// when the pass found one, then the directives that stand, in their order.
func (r Reading) Quotable() []Directive {
	if r.Intent.Said == "" {
		return r.Directives
	}
	return append([]Directive{r.Intent}, r.Directives...)
}

// intentBefore is the person's intent in ds when it was stated before line,
// else the zero Directive, and ds without any intent and without the
// directives typed in the intent's own words, on its line and within its
// quote. Those have no line of their own in the briefing, as a directive
// that a correction restates has none.
func intentBefore(ds []Directive, line int) (Directive, []Directive) {
	var intent Directive
	found := false
	for _, d := range ds {
		if d.Kind != KindIntent {
			continue
		}
		found = true
		if d.Line > 0 && d.Line < line {
			intent = d
		}
	}
	if !found {
		return intent, ds
	}
	rest := make([]Directive, 0, len(ds))
	for _, d := range ds {
		held := intent.Said != "" && d.Line == intent.Line && strings.Contains(intent.Said, d.Said)
		if d.Kind != KindIntent && !held {
			rest = append(rest, d)
		}
	}
	return intent, rest
}

// withIntent is the briefing's quotes with the intent's: first in qs, where
// Briefing's cut to fit never drops it, and said last (intentLast). An intent
// the line law refuses is counted withheld and not quoted.
func withIntent(qs []quote, withheld int, intent Directive) ([]quote, int) {
	switch {
	case intent.Said == "":
		return qs, withheld
	case !keepsLineLaw(intent.Said):
		return qs, withheld + 1
	}
	return append([]quote{{said: intent.Said, intent: true}}, qs...), withheld
}

// intentLast is qs in the order the briefing says them: newest first, so the
// intent, the oldest words, which withIntent puts first, is said last.
func intentLast(qs []quote) []quote {
	if len(qs) == 0 || !qs[0].intent {
		return qs
	}
	return append(append(make([]quote, 0, len(qs)), qs[1:]...), qs[0])
}
