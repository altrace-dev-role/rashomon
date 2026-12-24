package spec

import (
	"strings"
	"testing"
)

// TestFactClause: a declared_fact rule's gate and clause parse, the clause to
// its cap and in its charset, and nothing past either.
func TestFactClause(t *testing.T) {
	kind := kv{"kind", `"declared_fact"`}
	clause := func(s string) string { return withRule(kind, kv{"clause", q(s)}) }
	runRows(t, []row{
		ok("a clause at its cap", clause(strings.Repeat("a", MaxClauseBytes))),
		ok("every character the note takes", clause("Az09 ,.;:()_/+='-")),
		over("a clause over its cap", clause(strings.Repeat("a", MaxClauseBytes+1)), ReasonTooLong, "/rules/0/clause", MaxClauseBytes),
		bad("a backtick", clause("run `x`"), ReasonClause, "/rules/0/clause"),
		bad("a letter outside ASCII", clause("caf\u00e9"), ReasonClause, "/rules/0/clause"),
		bad("an empty clause", clause(""), ReasonEmpty, "/rules/0/clause"),
		bad("a gate that is no id", withRule(kind, kv{"gate", `"Not An Id"`}), ReasonID, "/rules/0/gate"),
	})
	f, _, err := Parse([]byte(withRule(kind, kv{"gate", `"compat"`}, kv{"clause", `"a fact"`})))
	if err != nil || f.Rules[0].Gate != "compat" || f.Rules[0].Clause != "a fact" {
		t.Errorf("parsed %+v, %v", f, err)
	}
}
