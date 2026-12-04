package knowledge

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// fromSource is a decision row of id read from file, with one
// paths_untouched predicate on path.
func fromSource(id, file, path string) Row {
	r := declRow(id, StatusApproved, TierDeclared, Predicate{Kind: spec.PredicatePathsUntouched, Arg: path})
	r.Source = Source{File: file, Row: id}
	return r
}

func ruleIDs(rules []spec.Rule) []string {
	var ids []string
	for _, r := range rules {
		ids = append(ids, r.ID)
	}
	return ids
}

// TestRules_IDsUnchangedWithoutCollision pins today's ids: a row whose
// rule ids no earlier row holds compiles to "k-", its id lowercased with
// other characters a hyphen, cut to fit, and "-<index>".
func TestRules_IDsUnchangedWithoutCollision(t *testing.T) {
	long := "ADR-0007 Some/Long " + strings.Repeat("x", 80)
	rows := []Row{
		declRow("D161", StatusApproved, TierDeclared, Predicate{Kind: spec.PredicateSymbolPresent, Arg: "F"}),
		fromSource("ADR-0007", "adr/0007-ledger.md", "db/**"),
		declRow("D161-amended", StatusApproved, TierDeclared, Predicate{Kind: spec.PredicatePathsUntouched, Arg: "a/**"}, Predicate{Kind: spec.PredicateSymbolPresent, Arg: "G"}),
		declRow(long, StatusApproved, TierDeclared, Predicate{Kind: spec.PredicateSymbolPresent, Arg: "H"}),
	}
	got, refused := Rules(rows)
	want := []string{"k-d161-0", "k-adr-0007-0", "k-d161-amended-0", "k-d161-amended-1", "k-adr-0007-some-long-xxxxxxxxxxxxxxxxxxxxxxxxx-0"}
	if len(refused) != 0 || strings.Join(ruleIDs(got), " ") != strings.Join(want, " ") {
		t.Errorf("ids %q refusals %v\nwant %q", ruleIDs(got), refused, want)
	}
}

// TestRules_CollidingRowsCompileToDistinctIDs: two rows whose rule ids
// would be the same (one id from two record directories, ids differing
// only in case, ids alike once cut to fit) compile to distinct ids that
// spec.Parse accepts together. The first row keeps the id it compiles to
// alone; the later one carries a tag from its own id and source, so the
// result is the same on every call and a row that collides with nothing
// keeps its id.
func TestRules_CollidingRowsCompileToDistinctIDs(t *testing.T) {
	long := strings.Repeat("a", 60)
	cases := []struct {
		name string
		a, b Row
	}{
		{"same id from two directories", fromSource("ADR-0007", "adr/0007-ledger.md", "db/**"), fromSource("ADR-0007", "decisions/0007-append.md", "db/migrations/**")},
		{"ids differing only in case", fromSource("ADR-0007", "adr/0007-ledger.md", "db/**"), fromSource("adr-0007", "notes.md", "db/migrations/**")},
		{"ids alike once cut", fromSource(long+"1", "a.md", "db/**"), fromSource(long+"2", "a.md", "db/migrations/**")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			alone, _ := Rules([]Row{c.a})
			other := fromSource("D1", "n.md", "x/**")
			got, refused := Rules([]Row{c.a, other, c.b})
			if len(refused) != 0 || len(got) != 3 {
				t.Fatalf("rules %q refusals %v", ruleIDs(got), refused)
			}
			if got[0].ID != alone[0].ID || got[1].ID != "k-d1-0" {
				t.Errorf("ids %q: the first row and a row colliding with nothing must keep %q and k-d1-0", ruleIDs(got), alone[0].ID)
			}
			if got[2].ID == got[0].ID || got[2].Source != c.b.ID {
				t.Errorf("ids %q: the later row shares the first row's id", ruleIDs(got))
			}
			again, _ := Rules([]Row{c.a, other, c.b})
			ja, _ := json.Marshal(got)
			jb, _ := json.Marshal(again)
			if string(ja) != string(jb) {
				t.Error("output changed between calls")
			}
			parseCompiled(t, got)
		})
	}
}

// TestRules_TagFollowsTheRowNotItsPlace: a later row's ids come from its
// own id and source, so a third source of the same id read between them
// leaves them as they were, and a tagged row's two predicates keep
// distinct ids.
func TestRules_TagFollowsTheRowNotItsPlace(t *testing.T) {
	a := fromSource("ADR-0007", "adr/0007-ledger.md", "db/**")
	b := fromSource("ADR-0007", "decisions/0007-append.md", "db/migrations/**")
	b.Predicates = append(b.Predicates, Predicate{Kind: spec.PredicateSymbolPresent, Arg: "F"})
	c := fromSource("ADR-0007", "records/0007-other.md", "x/**")
	two, _ := Rules([]Row{a, b})
	three, _ := Rules([]Row{a, c, b})
	if len(two) != 3 || len(three) != 4 || two[1].ID != three[2].ID || two[2].ID != three[3].ID || two[1].ID == two[2].ID {
		t.Errorf("ids %q then %q: row b's ids must not move when c is read first", ruleIDs(two), ruleIDs(three))
	}
	parseCompiled(t, three)
}

// TestRules_IdenticalRowsStillDistinct: the same row twice (same id and
// source) still compiles to distinct ids.
func TestRules_IdenticalRowsStillDistinct(t *testing.T) {
	r := fromSource("ADR-0007", "adr/0007-ledger.md", "db/**")
	got, _ := Rules([]Row{r, r, r})
	if len(got) != 3 || got[0].ID != "k-adr-0007-0" {
		t.Fatalf("ids %q", ruleIDs(got))
	}
	parseCompiled(t, got)
}
