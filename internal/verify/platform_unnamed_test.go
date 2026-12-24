package verify

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestPL11_BoundaryPackageOwesUnknownRow (PF-PL11): a package with a call the
// log cannot follow owes one row, unknown with no evidence under its own
// family id, whatever ran and whether or not it has a test file: never none,
// never met. The row still says whether a go test passed since the edit. The
// first case is the control: the same green run meets the row of a package
// with no boundary. Break: judge the family as any other, and the green run
// meets it.
func TestPL11_BoundaryPackageOwesUnknownRow(t *testing.T) {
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
		{"no boundary, run green", FactsNew, true, []plwRun{green}, ObligationMet, false},
		{"run green", FactsBoundary, true, []plwRun{green}, ObligationUnknown, false},
		{"run red alone", FactsBoundary, true, []plwRun{red}, ObligationUnknown, true},
		{"not run", FactsBoundary, true, nil, ObligationUnknown, true},
		{"no test file, run green", FactsBoundary, false, []plwRun{green}, ObligationUnknown, false},
	} {
		f := PlatformFamily{Package: "example.com/m/pkg", Dir: "pkg", ModuleDir: ".", Facts: c.facts, Tests: c.tests}
		if c.facts == FactsBoundary {
			f.Boundary, f.BoundaryFiles = "reflect,cgo", []string{"pkg/c.go"}
		}
		read := PlatformRead{Log: LogRead, Families: []PlatformFamily{f}}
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

// TestPL11_UnnamedWriteOwesUnknownPlatformRow (PF-PL11): a shell write whose
// path the record does not hold owes one unknown row in a Go project's
// ledger, after every row with a family, however many such writes there are:
// where a package was written too, and where a go test gate alone says the
// project is one. It owes none where nothing says so, where the Stop reads no
// platform graph, where the write ran in another repository, and where the
// call is only a script the record cannot see into. Break: make rows from the
// named paths alone, and a ledger after `sed -i` of a file nobody can name
// says no package changed.
func TestPL11_UnnamedWriteOwesUnknownPlatformRow(t *testing.T) {
	none := PlatformRead{Log: LogNone, Families: []PlatformFamily{}}
	sibling := func(r *store.Run) {
		other := "/other"
		r.Declarations[0].Project = &other
	}
	script := func(r *store.Run) {
		prog, complete := "python", false
		d := &r.Declarations[0]
		d.Shape.Program, d.Shape.MayWrite, d.WrittenPathsComplete = &prog, false, &complete
	}
	for _, c := range []struct {
		name  string
		calls []call
		set   func(*store.Run)
		inf   *InferredGate
		read  PlatformRead
		want  []string
	}{
		{"a named write alone", []call{edit(1, "pkg/a.go")}, nil, ciGoTest, pkgFamily, []string{"example.com/m/pkg@h0"}},
		{"beside a named write", []call{edit(1, "pkg/a.go"), unnamedWrite(2)}, nil, nil, pkgFamily, []string{"example.com/m/pkg@h0", PlatformUnnamed}},
		{"before it, and twice", []call{unnamedWrite(1), unnamedWrite(2), edit(3, "pkg/a.go")}, nil, nil, pkgFamily, []string{"example.com/m/pkg@h0", PlatformUnnamed}},
		{"alone under a go test gate", []call{unnamedWrite(1)}, nil, ciGoTest, none, []string{PlatformUnnamed}},
		{"alone with no go test gate", []call{unnamedWrite(1)}, nil, nil, none, nil},
		{"beside a write that is no Go file", []call{edit(1, "README.md"), unnamedWrite(2)}, nil, nil, none, nil},
		{"in another repository", []call{unnamedWrite(1), edit(2, "pkg/a.go")}, sibling, ciGoTest, pkgFamily, []string{"example.com/m/pkg@h0"}},
		{"a script and no write", []call{unnamedWrite(1), edit(2, "pkg/a.go")}, script, ciGoTest, pkgFamily, []string{"example.com/m/pkg@h0"}},
	} {
		r := runOf(t, c.calls...)
		ranIn(r, "/repo", "")
		if c.set != nil {
			c.set(r)
		}
		rows := platformRows(plwStop(inPrompt(r, "p1"), nil, c.inf, c.read, nil))
		ok := len(rows) == len(c.want)
		for i := 0; ok && i < len(rows); i++ {
			ok = rows[i].ID == ObligationID(ScopeSession, PlatformImpact, c.want[i])
		}
		if !ok {
			t.Errorf("%s: rows %+v, want those of %q", c.name, rows, c.want)
			continue
		}
		if n := len(rows); n > 0 && c.want[n-1] == PlatformUnnamed {
			if o := rows[n-1]; o.State != ObligationUnknown || o.Evidence == nil || len(o.Evidence) != 0 {
				t.Errorf("%s: the unnamed row %+v, want unknown with an empty list of evidence", c.name, o)
			}
		}
	}

	r := runOf(t, unnamedWrite(1))
	ranIn(r, "/repo", "")
	v := EvaluateStop(inPrompt(r, "p1"), nil, nil, Point{Kind: PointStop, Seq: lastSeqOf(r), SessionID: "s1"}, stopNow,
		StopInput{PromptID: "p1", Key: dgKey, Inferred: ciGoTest})
	if rows := platformRows(v); len(rows) != 0 {
		t.Errorf("a Stop that reads no platform graph: rows %+v, want none", rows)
	}
}
