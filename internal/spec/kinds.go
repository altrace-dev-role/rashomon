package spec

import (
	"io/fs"
	"strings"
)

// The predicates a decision rule may name in Predicate. Data only: Parse
// checks Predicate's shape, not membership; the check against this list
// lands with the compiler that writes the field.
const (
	PredicatePathsUntouched = "paths_untouched"
	PredicateSymbolPresent  = "symbol_present"
)

// RulePredicates is the closed list of decision predicates.
var RulePredicates = []string{PredicatePathsUntouched, PredicateSymbolPresent}

// UnenforcedRuleKinds is a known limit, defined on one source: the kinds
// Parse accepts whose rule, written in a spec file, changes no verdict,
// ledger row or finding at any record scope. The prompt reader names such
// a rule only when its Paths cover the prompt's file, as for any path rule.
// A decision compiled from an approved knowledge row is outside the list:
// it is not a spec file's rule, and the conflict and plan checks read it,
// as docs/autosteer/PLAN.md's Known limit states. Each card that enforces a
// kind for a spec file deletes it here in the same commit, and the
// milestone's close reads this list, so an accepted-but-inert kind is
// never silent (cmd/rashomon TestRuleKinds_EnforcedChangeAFinding holds
// the list to its rows, both ways).
var UnenforcedRuleKinds = []RuleKind{Decision, Reuse}

// ruleKindNames is RuleKinds as the strings Parse checks a rule's kind
// against. It converts on every call, not into a package variable, so
// RuleKinds stays the one list and nothing derived is built at load (RES-2).
func ruleKindNames() []string {
	out := make([]string, len(RuleKinds))
	for i, k := range RuleKinds {
		out[i] = string(k)
	}
	return out
}

// ruleRefs reads the fields the knowledge graph's kinds carry: from, to and
// applies_to as lists of graph ids, predicate and source as plain text; and a
// declared_fact's gate, a gate's id, and clause. Parse
// checks their shape only; which kind needs which field is the evaluator's
// call, as for the table's five (Rule).
func (r *reader) ruleRefs(f fields, x *Rule) {
	x.From = field(r, f, "from", false, r.words)
	x.To = field(r, f, "to", false, r.words)
	x.Predicate = field(r, f, "predicate", false, r.plain)
	x.AppliesTo = field(r, f, "applies_to", false, r.words)
	x.Source = field(r, f, "source", false, r.plain)
	x.Gate = field(r, f, "gate", false, r.id(nil))
	x.Clause = field(r, f, "clause", false, r.clause)
}

// clause reads a declared_fact rule's clause: one line of at most
// MaxClauseBytes, in the characters the note's quote takes, so a clause that
// could never be told is refused where it is written.
func (r *reader) clause(n *node) string {
	s := r.text(n, 0)
	switch {
	case r.err != nil:
	case len(s) > MaxClauseBytes:
		r.fail(ReasonTooLong, MaxClauseBytes)
	case strings.ContainsFunc(s, outsideClause):
		r.fail(ReasonClause, 0)
	default:
		return s
	}
	return ""
}

// MaxDocuments caps a rule's documented_in.
const MaxDocuments = 16

// documents reads a rule's documented_in: at most MaxDocuments paths below the
// project root, each clean, with forward slashes and no "..".
func (r *reader) documents(n *node) []string {
	if n.kind == kArray && len(n.vals) > MaxDocuments {
		r.fail(ReasonTooMany, MaxDocuments)
		return nil
	}
	return list(r, n, func(n *node) string {
		s := r.text(n, 0)
		if r.err == nil && (!fs.ValidPath(s) || s == "." || strings.ContainsFunc(s, outsideDocument)) {
			r.fail(ReasonDocument, 0)
			return ""
		}
		return s
	})
}

// outsideDocument reports a character a documented_in path may not hold.
func outsideDocument(c rune) bool {
	alnum := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
	return !alnum && !strings.ContainsRune("/._- ", c)
}

// ValidID reports whether s has the form of an id: at most MaxIDBytes of
// [a-z0-9._-], the first a letter or a digit.
func ValidID(s string) bool { return idString(s) }

// outsideClause reports a character the note's slot for a clause refuses
// (slot.Approved).
func outsideClause(c rune) bool {
	alnum := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
	return !alnum && !strings.ContainsRune(" ,.;:()_/+='-", c)
}
