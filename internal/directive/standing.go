package directive

import (
	"cmp"
	"slices"
)

// stand is a clause that stands so far, with what the effects of 4.5 read,
// and the index of the typed line it came from. key is its words folded
// (fold), kept so that a later clause is compared with it and none folds it
// again. gone is true once a later clause took it out.
type stand struct {
	d      Directive
	key    string
	terms  map[string]bool
	prompt int
	gone   bool
}

// group is the clauses the effects of 4.5 tell apart: the directives by their
// polarity, and the corrections.
type group int

const (
	groupPlain group = iota
	groupNeg
	groupCorrection
	groups
)

// standing is what stands, in the order it was said, with the ways it is looked
// up. A transcript holds thousands of rules, and each new clause compared with
// every one of them is their square, which a hook of five seconds has no time
// for: a clause is compared with those that hold a term of its own.
type standing struct {
	all []stand
	// said is the clause that stands of each folded text.
	said map[string]int
	// with is the clauses that hold a term, oldest first. One that is gone
	// stays in it until the list is next read (holding).
	with [groups]map[string][]int
	// bare is where the clauses begin that no bare revoke has taken out: such a
	// revoke takes every clause from some place on, so none before it is asked
	// for again.
	bare int
}

func newStanding() *standing {
	s := &standing{said: map[string]int{}}
	for g := range s.with {
		s.with[g] = map[string][]int{}
	}
	return s
}

// standingOf is 4.5 and 4.6: the typed lines' clauses in line order, each
// with its effect, and what still stands at the end, in line order. An
// ADDRESSED clause leaves itself and every later clause of its typed line
// out.
func standingOf(ts []Typed) []Directive {
	ts = slices.Clone(ts)
	slices.SortStableFunc(ts, func(a, b Typed) int { return a.Line - b.Line })
	s := newStanding()
	for pi, t := range ts {
		for at, c := range promptClauses(t.Text) {
			sn := senseOf(c)
			if sn.class == classAddressed {
				break
			}
			s.apply(sn, Directive{Said: c.said, Line: t.Line, At: at}, pi)
		}
	}
	out := make([]Directive, 0, len(s.said))
	for _, c := range s.all {
		if !c.gone {
			out = append(out, c.d)
		}
	}
	return out
}

// apply is one clause's effect on what stands (4.5).
//   - A REVOKE removes every standing clause that shares two content terms
//     with it, or, with fewer than two terms of its own, every one stated
//     earlier in its typed line or in the typed line before it.
//   - A DIRECTIVE or a RULE line replaces an earlier directive that shares
//     one term with it when it holds a replacing word, three terms, or two
//     terms at the opposite polarity (M3).
//   - A CORRECTION restates the newest standing directive that shares two
//     terms with it, else none.
//   - The same clause stated twice, case and spaces folded, is one, the
//     newer.
func (s *standing) apply(sn sense, d Directive, prompt int) {
	switch sn.class {
	case classRevoke:
		if len(sn.terms) < 2 {
			s.revokeSince(prompt - 1)
			return
		}
		for g := range groups {
			s.drop(s.sharing(g, sn.terms, 2))
		}
		return
	case classRule, classDirective, classCorrection:
	default:
		return
	}
	key := fold(d.Said)
	if i, there := s.said[key]; there {
		s.drop([]int{i})
	}
	in := groupPlain
	if sn.class == classCorrection {
		d.Kind, in = KindCorrection, groupCorrection
		newest := -1
		for _, g := range [...]group{groupPlain, groupNeg} {
			for _, i := range s.sharing(g, sn.terms, 2) {
				newest = max(newest, i)
			}
		}
		if newest >= 0 {
			d.Restates, d.RestatesAt = s.all[newest].d.Line, s.all[newest].d.At
		}
	} else {
		d.Kind = KindDirective
		same, opposite := groupPlain, groupNeg
		if sn.neg {
			same, opposite = opposite, same
		}
		in = same
		if sn.replacing {
			s.drop(s.sharing(same, sn.terms, 1))
			s.drop(s.sharing(opposite, sn.terms, 1))
		} else {
			s.drop(s.sharing(same, sn.terms, 3))
			s.drop(s.sharing(opposite, sn.terms, 2))
		}
	}
	at := len(s.all)
	s.all = append(s.all, stand{d: d, key: key, terms: sn.terms, prompt: prompt})
	s.said[key] = at
	for t := range sn.terms {
		s.with[in][t] = append(s.with[in][t], at)
	}
}

// revokeSince takes out every clause of the typed lines from prompt on, which
// are the last ones said.
func (s *standing) revokeSince(prompt int) {
	for i := len(s.all) - 1; i >= s.bare && s.all[i].prompt >= prompt; i-- {
		s.drop([]int{i})
	}
	s.bare = len(s.all)
}

// drop takes the clauses at these places out.
func (s *standing) drop(at []int) {
	for _, i := range at {
		if c := &s.all[i]; !c.gone {
			c.gone = true
			delete(s.said, c.key) // one text stands once, so it is this one's
		}
	}
}

// sharing is the places of the clauses of g that stand and hold at least n of
// terms. One that does holds one of any terms left when n-1 are set aside, so
// the n-1 that most clauses hold are not looked through: every rule may say
// "the tests", and two of them are still told apart by the words that differ.
func (s *standing) sharing(g group, terms map[string]bool, n int) []int {
	if len(terms) < n {
		return nil
	}
	type held struct {
		term string
		by   []int
	}
	lists := make([]held, 0, len(terms))
	for t := range terms {
		lists = append(lists, held{t, s.with[g][t]})
	}
	slices.SortFunc(lists, func(a, b held) int { return cmp.Compare(len(a.by), len(b.by)) })
	var out []int
	for _, l := range lists[:len(lists)-(n-1)] {
		for _, i := range s.holding(g, l.term) {
			if shared(s.all[i].terms, terms) >= n {
				out = append(out, i)
			}
		}
	}
	return out
}

// holding is the clauses of g that stand and hold term, with those that are
// gone taken out of the list for good.
func (s *standing) holding(g group, term string) []int {
	by := slices.DeleteFunc(s.with[g][term], func(i int) bool { return s.all[i].gone })
	if len(by) == 0 {
		delete(s.with[g], term)
		return nil
	}
	s.with[g][term] = by
	return by
}
