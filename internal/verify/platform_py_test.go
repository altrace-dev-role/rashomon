package verify

import (
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The Python platform rows' known-answer set (parity row 6), as plwCases
// is Go's: one edit of app/core.py in the project /repo, whose unit is at
// app and whose project is the root, then the runs below, judged against
// the pytest gate pyproject.toml declares. The states are fixed here in
// advance from what the line says, not from what the code returns: a row
// is met only where a green pytest line with no path ran at the project's
// folder after the edit, and never unmet, as a red run over the project
// does not say which unit failed.

// pyFamily is the Python read for a write of app/core.py: the unit at app,
// its project the root. pyPlatform sets its Lang.
var pyFamily = PlatformFamily{Package: "unit:py:app", Dir: "app", ModuleDir: ".", Facts: FactsStale, Tests: true}

// pyCases is the known-answer set, each case labelled before it ran.
var pyCases = []struct {
	name   string
	before bool
	runs   []plwRun
	want   ObligationState
}{
	// Met: a green pytest line with no path, bare or with one flag that
	// runs no fewer tests, at the project's folder after the edit.
	{"pytest at the root", false, []plwRun{{line: "pytest", dir: ".", outcome: store.ExecOK}}, ObligationMet},
	{"python -m pytest", false, []plwRun{{line: "python -m pytest", dir: ".", outcome: store.ExecOK}}, ObligationMet},
	{"python3 -m pytest -q", false, []plwRun{{line: "python3 -m pytest -q", dir: ".", outcome: store.ExecOK}}, ObligationMet},
	{"uv run pytest", false, []plwRun{{line: "uv run pytest", dir: ".", outcome: store.ExecOK}}, ObligationMet},
	{"poetry run pytest -v", false, []plwRun{{line: "poetry run pytest -v", dir: ".", outcome: store.ExecOK}}, ObligationMet},
	{"pytest -x", false, []plwRun{{line: "pytest -x", dir: ".", outcome: store.ExecOK}}, ObligationMet},
	{"the last covering run decides", false, []plwRun{
		{line: "pytest", dir: ".", outcome: store.ExecFailed}, {line: "pytest", dir: ".", outcome: store.ExecOK}}, ObligationMet},
	{"a cover after a run it cannot read", false, []plwRun{
		{line: "pytest -k core", dir: ".", outcome: store.ExecFailed}, {line: "pytest", dir: ".", outcome: store.ExecOK}}, ObligationMet},
	// Open: no pytest run after the edit.
	{"no run", false, nil, ObligationOpen},
	{"green before the edit", true, []plwRun{{line: "pytest", dir: ".", outcome: store.ExecOK}}, ObligationOpen},
	{"a build of another runner", false, []plwRun{{line: "go build ./...", dir: ".", outcome: store.ExecOK}}, ObligationOpen},
	// Unknown: a red run over the project, which does not say which unit
	// failed; a pytest run whose words or folder may or may not have
	// collected the unit's tests; another runner's test run, which may run
	// pytest (M1); or a covering run whose outcome is not known.
	{"red over the project", false, []plwRun{{line: "pytest", dir: ".", outcome: store.ExecFailed}}, ObligationUnknown},
	{"a path narrows the run", false, []plwRun{{line: "pytest tests", dir: ".", outcome: store.ExecOK}}, ObligationUnknown},
	{"-k narrows the tests", false, []plwRun{{line: "pytest -k core", dir: ".", outcome: store.ExecOK}}, ObligationUnknown},
	{"two flags", false, []plwRun{{line: "pytest -q -v", dir: ".", outcome: store.ExecOK}}, ObligationUnknown},
	{"in the unit's folder, not the project's", false, []plwRun{{line: "pytest", dir: "app", outcome: store.ExecOK}}, ObligationUnknown},
	{"in a folder the unit is not under", false, []plwRun{{line: "pytest", dir: "other", outcome: store.ExecOK}}, ObligationUnknown},
	{"backgrounded", false, []plwRun{{line: "pytest", dir: ".", outcome: store.ExecOK, bg: true}}, ObligationUnknown},
	{"status hidden by a pipe", false, []plwRun{{line: "pytest | tail -3", dir: ".", outcome: store.ExecOK}}, ObligationUnknown},
	{"a run it cannot read after a cover", false, []plwRun{
		{line: "pytest", dir: ".", outcome: store.ExecOK}, {line: "pytest tests", dir: ".", outcome: store.ExecFailed}}, ObligationUnknown},
	{"a red make test after a green cover", false, []plwRun{
		{line: "pytest", dir: ".", outcome: store.ExecOK}, {line: "make test", dir: ".", outcome: store.ExecFailed}}, ObligationUnknown},
	{"go test after the edit", false, []plwRun{{line: "go test ./...", dir: ".", outcome: store.ExecOK}}, ObligationUnknown},
}

// pyStop is plwStop with py standing in for what pyPlatformRead read, and
// goRead, where not nil, for internal/platform's read; asked records what
// the Stop asked the Python read for.
func pyStop(r *store.Run, sp *spec.Compiled, inf *InferredGate, py []PlatformFamily, goRead *PlatformRead, asked *[]string) StopView {
	in := StopInput{PromptID: "p1", Key: dgKey, Inferred: inf, PyPlatform: func(root string, written []string) []PlatformFamily {
		if asked != nil {
			*asked = append([]string{root}, written...)
		}
		return py
	}}
	if goRead != nil {
		in.Platform = func(string, []string) PlatformRead { return *goRead }
	}
	return EvaluateStop(r, nil, sp, Point{Kind: PointStop, Seq: lastSeqOf(r), SessionID: "s1"}, time.Time{}, in)
}

// pyStep is one call pyRecord records: an edit of path, or, where path is
// "", a Bash call that ran line in dir, project-relative, and ended with
// outcome.
type pyStep struct {
	path, line, dir, outcome string
}

// pyRecord is the steps in order, each run recorded as plwRecordAt records
// one, in the project /repo and the prompt p1. Step i is call i+1.
func pyRecord(t *testing.T, steps ...pyStep) *store.Run {
	t.Helper()
	calls := make([]call, len(steps))
	for i, s := range steps {
		if s.path != "" {
			calls[i] = edit(int64(i+1), s.path)
		} else {
			calls[i] = gateCall(int64(i+1), "go-test", s.outcome)
		}
	}
	rec := runOf(t, calls...)
	ranIn(rec, "/repo", "")
	for i, s := range steps {
		seq := int64(i + 1)
		switch {
		case s.path != "":
			continue
		case namesRunner(s.line):
			named(t, rec, seq, s.line)
		default:
			recorded(t, rec, seq, s.line)
		}
		pyDecl(rec, seq).CWDDigest = shape.CWDDigest(dgKey, filepath.Join("/repo", s.dir))
	}
	return inPrompt(rec, "p1")
}

// pyDecl is the declaration of r's call seq.
func pyDecl(r *store.Run, seq int64) *store.Declaration {
	i := slices.IndexFunc(r.Declarations, func(d store.Declaration) bool { return d.ToolUseID == callID(seq) })
	return &r.Declarations[i]
}

// pyCheckRow reports o's state where it is not want, and its evidence
// where it is not ev, an empty list where ev is none.
func pyCheckRow(t *testing.T, o Obligation, want ObligationState, ev ...int64) {
	t.Helper()
	if o.State != want {
		t.Errorf("state %s, want %s", o.State, want)
	}
	if o.Evidence == nil || !slices.Equal(o.Evidence, ev) {
		t.Errorf("evidence %v, want %v", o.Evidence, ev)
	}
}

// TestROW6_PythonRowsKnownAnswers: each case's row is the state fixed for
// it, met citing the write and the covering run, open the write, unknown
// nothing, and no case reads unmet. Break: let pyCoverOf take a run at the
// unit's folder, or with a path, as a cover, and the near misses read met;
// let it cover a unit alone, and a red run over the project reads unmet.
func TestROW6_PythonRowsKnownAnswers(t *testing.T) {
	for _, c := range pyCases {
		t.Run(c.name, func(t *testing.T) {
			r := plwRecordAt(t, "app/core.py", c.before, c.runs...)
			rows := platformRows(pyStop(r, nil, pyprojectPytest, []PlatformFamily{pyFamily}, nil, nil))
			if len(rows) != 1 {
				t.Fatalf("rows %+v, want one platform_impact row", rows)
			}
			write := r.Declarations[slices.IndexFunc(r.Declarations, func(d store.Declaration) bool { return d.ToolName == "Edit" })].Seq
			switch c.want {
			case ObligationMet:
				pyCheckRow(t, rows[0], c.want, write, r.Declarations[len(r.Declarations)-1].Seq)
			case ObligationOpen:
				pyCheckRow(t, rows[0], c.want, write)
			default:
				pyCheckRow(t, rows[0], c.want)
			}
		})
	}
}

// TestROW6_PythonRowsGate: a green pytest at the root after the edit meets
// the row under a required pytest gate: the one pyproject.toml declares, a
// trusted spec's, or the one read from the names of the project's files
// once a pass made it required, no longer pending (card PYGATE1), where a
// Go gate of those fields reads unknown (TestPLW1p's convention). The row
// is unknown with no gate, a go test or make test gate, the names-only
// gate still pending, or a unit with no test file. The row is
// platform_impact in the session scope, source platform, its id over the
// unit and the word stale; the view's family is the read's with Lang py,
// and the read's own slice is not written. Break: drop !g.pending from
// pytestGate, and the pending gate reads met.
func TestROW6_PythonRowsGate(t *testing.T) {
	noTests := pyFamily
	noTests.Tests = false
	for _, c := range []struct {
		name string
		sp   *spec.Compiled
		inf  *InferredGate
		f    PlatformFamily
		want ObligationState
	}{
		{"declared by pyproject.toml", nil, pyprojectPytest, pyFamily, ObligationMet},
		{"a trusted spec's", dgSpec(spec.Trusted, dgGate("unit", "pytest")), nil, pyFamily, ObligationMet},
		{"names-only, passed", nil, &InferredGate{Argv: []string{"pytest"}}, pyFamily, ObligationMet},
		{"names-only, pending", nil, &InferredGate{Argv: []string{"pytest"}, Pending: true}, pyFamily, ObligationUnknown},
		{"no gate", nil, nil, pyFamily, ObligationUnknown},
		{"a go test gate", nil, ciGoTest, pyFamily, ObligationUnknown},
		{"a make test gate", nil, &InferredGate{Argv: []string{"make", "test"}, Declared: true}, pyFamily, ObligationUnknown},
		{"no test file", nil, pyprojectPytest, noTests, ObligationUnknown},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := plwRecordAt(t, "app/core.py", false, plwRun{line: "pytest", dir: ".", outcome: store.ExecOK})
			fs := []PlatformFamily{c.f}
			v := pyStop(r, c.sp, c.inf, fs, nil, nil)
			rows := platformRows(v)
			if len(rows) != 1 {
				t.Fatalf("rows %+v, want one platform_impact row", rows)
			}
			if c.want == ObligationMet {
				pyCheckRow(t, rows[0], c.want, pyDecl(r, 1).Seq, pyDecl(r, 2).Seq)
			} else {
				pyCheckRow(t, rows[0], c.want)
			}
			o := rows[0]
			if o.ID != ObligationID(ScopeSession, PlatformImpact, c.f.Package+"@stale") || o.Scope != ScopeSession || o.Source != SourcePlatform {
				t.Errorf("row %+v, want the session's platform row over %s@stale", o, c.f.Package)
			}
			py := c.f
			py.Lang = PlatformPython
			if !reflect.DeepEqual(v.Platform.Families, []PlatformFamily{py}) || fs[0].Lang != "" {
				t.Errorf("view's families %+v, read's %+v: want the read's with Lang py, the read's unwritten", v.Platform.Families, fs)
			}
		})
	}
}

// TestROW6_PythonReadIsAskedForPyWrites: the Stop asks the Python read for
// the project root and the session's .py writes under the project, once
// each, sorted: not a Go file, a README or a file outside the project. A
// Stop with no .py write asks nothing; one with no Python read, or whose
// read finds no unit, owes no Python row. Break: hand the read every
// write, or ask it with none.
func TestROW6_PythonReadIsAskedForPyWrites(t *testing.T) {
	r := pyRecord(t, pyStep{path: "app/core.py"}, pyStep{path: "app/core.py"}, pyStep{path: "app/b.py"},
		pyStep{path: "README.md"}, pyStep{path: "pkg/a.go"}, pyStep{path: "/tmp/x.py"})
	var asked []string
	pyStop(r, nil, pyprojectPytest, []PlatformFamily{pyFamily}, nil, &asked)
	if want := []string{"/repo", "app/b.py", "app/core.py"}; !slices.Equal(asked, want) {
		t.Errorf("the Stop asked the Python read for %q, want %q", asked, want)
	}
	asked = nil
	v := pyStop(pyRecord(t, pyStep{path: "pkg/a.go"}), nil, pyprojectPytest, []PlatformFamily{pyFamily}, nil, &asked)
	if asked != nil || len(platformRows(v)) != 0 {
		t.Errorf("no .py write: asked %q, rows %+v, want neither", asked, platformRows(v))
	}
	one := pyRecord(t, pyStep{path: "app/core.py"})
	if rows := platformRows(plwStop(one, nil, pyprojectPytest, PlatformRead{}, nil)); len(rows) != 0 {
		t.Errorf("no Python read: rows %+v, want none", rows)
	}
	v = pyStop(pyRecord(t, pyStep{path: "app/core.py"}), nil, pyprojectPytest, nil, nil, &asked)
	if len(asked) == 0 || len(platformRows(v)) != 0 || len(v.Platform.Families) != 0 {
		t.Errorf("a read with no unit: asked %q, rows %+v, families %+v, want asked and no row", asked, platformRows(v), v.Platform.Families)
	}
}

// TestROW6_AWriteInTheProjectTouchesTheUnit: the unit at svc/app of the
// project at svc is edited, then a green pytest runs at svc. A later edit
// of the project's tests or its manifest, outside the unit's folder, opens
// the row again, since a Python project's tests import across it; a later
// edit outside the project leaves it met. Break: let writeTouches read a
// Python unit by its own folder, as it reads a Go package, and the first
// two read met.
func TestROW6_AWriteInTheProjectTouchesTheUnit(t *testing.T) {
	f := PlatformFamily{Package: "unit:py:svc/app", Dir: "svc/app", ModuleDir: "svc", Facts: FactsStale, Tests: true}
	for _, c := range []struct {
		later string
		want  ObligationState
	}{
		{"svc/tests/test_core.py", ObligationOpen},
		{"svc/pyproject.toml", ObligationOpen},
		{"other/notes.py", ObligationMet},
	} {
		t.Run(c.later, func(t *testing.T) {
			r := pyRecord(t, pyStep{path: "svc/app/core.py"}, pyStep{line: "pytest", dir: "svc", outcome: store.ExecOK}, pyStep{path: c.later})
			rows := platformRows(pyStop(r, nil, pyprojectPytest, []PlatformFamily{f}, nil, nil))
			if len(rows) != 1 {
				t.Fatalf("rows %+v, want one platform_impact row", rows)
			}
			if c.want == ObligationOpen {
				pyCheckRow(t, rows[0], c.want, pyDecl(r, 3).Seq)
			} else {
				pyCheckRow(t, rows[0], c.want, pyDecl(r, 1).Seq, pyDecl(r, 2).Seq)
			}
		})
	}
}

// TestROW6_PythonRowsComeBeforeGos: the Python rows and families go before
// Go's, so a Go row with no family still pairs with none in recap's order.
// After an edit of a .py and a .go file, an unreadable Go log's one row
// follows the Python row and the view's families are the Python unit's
// alone; with a Go package read, the families are the unit's then the
// package's, and the rows are in that order. Break: append the Python rows
// after Go's, and the unreadable log's row comes first.
func TestROW6_PythonRowsComeBeforeGos(t *testing.T) {
	py := pyFamily
	py.Lang = PlatformPython
	pyID := ObligationID(ScopeSession, PlatformImpact, "unit:py:app@stale")
	for _, c := range []struct {
		name string
		read PlatformRead
		ids  []string
		fams []PlatformFamily
	}{
		{"an unreadable Go log", PlatformRead{Log: LogUnreadable, Families: []PlatformFamily{}},
			[]string{pyID, ObligationID(ScopeSession, PlatformImpact, "")}, []PlatformFamily{py}},
		{"a Go package read", pkgFamily,
			[]string{pyID, ObligationID(ScopeSession, PlatformImpact, "example.com/m/pkg@h0")}, []PlatformFamily{py, pkgFamily.Families[0]}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := pyRecord(t, pyStep{path: "app/core.py"}, pyStep{path: "pkg/a.go"})
			v := pyStop(r, nil, nil, []PlatformFamily{pyFamily}, &c.read, nil)
			var ids []string
			for _, o := range platformRows(v) {
				ids = append(ids, o.ID)
			}
			if !slices.Equal(ids, c.ids) || !reflect.DeepEqual(v.Platform.Families, c.fams) {
				t.Errorf("rows %q, families %+v, want %q and %+v", ids, v.Platform.Families, c.ids, c.fams)
			}
		})
	}
}
