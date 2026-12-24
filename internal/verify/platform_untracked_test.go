package verify

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestPL12d_AnUntrackedFileOwesAnUnknownRow (PF-PL12): a package with a
// written file no tracked build configuration compiles owes one row, unknown
// with no evidence under its own family id, whatever ran and whether or not
// it has a test file: never none, never met. The row still says whether a go
// test passed since the edit. The first case is the control: the same green
// run meets the row of a package whose files are all tracked. Break: judge
// the family as any other, and the green run meets it.
func TestPL12d_AnUntrackedFileOwesAnUnknownRow(t *testing.T) {
	green := plwRun{line: "go test ./pkg", dir: ".", outcome: store.ExecOK}
	red := plwRun{line: "go test ./pkg", dir: ".", outcome: store.ExecFailed}
	for _, c := range []struct {
		name   string
		facts  FactsState
		tests  bool
		runs   []plwRun
		want   ObligationState
		noPass bool
	}{
		{"tracked, run green", FactsNew, true, []plwRun{green}, ObligationMet, false},
		{"run green", FactsUntracked, true, []plwRun{green}, ObligationUnknown, false},
		{"run red alone", FactsUntracked, true, []plwRun{red}, ObligationUnknown, true},
		{"not run", FactsUntracked, true, nil, ObligationUnknown, true},
		{"no test file, run green", FactsUntracked, false, []plwRun{green}, ObligationUnknown, false},
		{"no test file, not run", FactsUntracked, false, nil, ObligationUnknown, false},
	} {
		f := PlatformFamily{Package: "example.com/m/pkg", Dir: "pkg", ModuleDir: ".", Facts: c.facts, Tests: c.tests}
		if c.facts == FactsUntracked {
			f.UntrackedFiles = []string{"pkg/a.go"}
		}
		read := PlatformRead{Log: LogRead, Families: []PlatformFamily{f}, TrackedConfigs: []string{"darwin/arm64/cgo=0/tags="}}
		rows := platformRows(plwStop(plwRecord(t, false, c.runs...), nil, ciGoTest, read, nil))
		if len(rows) != 1 {
			t.Errorf("%s: rows %+v, want one", c.name, rows)
			continue
		}
		o := rows[0]
		if o.State != c.want || o.NoPassSince != c.noPass || o.ID != ObligationID(ScopeSession, PlatformImpact, "example.com/m/pkg@"+string(c.facts)) {
			t.Errorf("%s: row %+v, want %s, no pass since %v, over pkg@%s", c.name, o, c.want, c.noPass, c.facts)
		}
		if c.want == ObligationUnknown && (o.Evidence == nil || len(o.Evidence) != 0) {
			t.Errorf("%s: evidence %v, want an empty list", c.name, o.Evidence)
		}
	}
}
