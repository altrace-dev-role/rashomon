package main

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// t33MakeTestSpec is the start repository's own spec: one gate over make
// test, required (Parse's default, said here), of kind custom and not test. A
// declared gate of kind test takes the inferred gate's place (inferredGate,
// "a spec wins"), and with it the label the two histories differ by.
const t33MakeTestSpec = `{"rashomon_spec": 1, "gates": [{"id": "maketest", "kind": "custom", "argv": ["make", "test"], "required": true}]}`

// TestS1E_T33_AFoldedPassCountKeepsTheStartRepositorysOutcome is row T33's
// leaf 1 where the line is long enough that k folds the start repository's
// passes (ruling 226 item 2(c), from send-56's limit (c)): fitted lowers the
// count of names a line may carry until the line fits, and k caps the start
// repository's passes, so two checks that passed read "<one> and 1 more
// passed". The red row leads with another repository's failure, and that lead
// alone is past the line's 80 columns (internal/recap's lineColumns), so the
// fold is forced at one name whatever follows the lead.
//
// The start repository's two passes are two gates, both required and neither
// learned: the inferred pytest gate (pyproject names pytest; the run is
// vrHomeCmd, in the gate's own words) and the gate the repository's trusted
// spec declares over make test (spec:maketest). A learned row of make test
// would be no second pass: under history none retractPrior takes a learned
// row back where a required row that is not learned stands at its root (the
// inferred gate), and under history home established the index holds only
// pytest's family, so the row is not required. Either way it is no turn gate
// (verify.TurnGate) and the line never names it. The declared gate takes that
// learned row's place (withDeclared drops a learned row whose runs a declared
// gate matched), and a declared row is never retracted.
//
// The second run's output is go-shaped (vrGoPass) on purpose. A delegate's
// output is read by every table, so pytest-shaped output on make test takes
// pytest's own pass lines: the call is then a wrapper's run that readBy binds
// to the home pytest gate too, and the home's two gates read one call. A
// go-shaped pass reads Parser "go", which is not that gate's program, so only
// the spec's gate binds make test.
//
// The first name is the inferred gate's: the snapshot's gates are sorted by id
// and "inferred:test" comes before "spec:maketest". Under history none the
// index has seen no test run, so the gate's trust is inferred and its name
// carries the label; under history home established the index has
// (InferredGate.Learned, trust builtin), and it does not. Each clause is
// pinned whole, the one the product prints, so a wrong name or a lost label is
// a red and not a pattern that absorbs it.
//
// What the line must still say: the start repository's outcome word
// ("passed", after the last edit) is present, and no check is named that did
// not pass: not the failed check of the other repository, and no words of a
// failure or of a check not run in the clause that follows the lead.
// Arrangement, each a stop and never a pass: the lead's words are on the line
// in order, the lead is past 80 columns, and the rows the line reads
// (verify.LineGates, so a row that is no turn gate cannot be counted) hold two
// green required gates with no write after their run (a gate holds the writes
// after its last pass, so a check that passed after its edit holds none): the
// gates the clause of checks not run must not name. One of the two is the
// spec's, which proves the spec was trusted and its gate joined the line.
// A guard with no product change, green where it is added; its red-first is
// the four breaks of test/mutation/mutants/S1E_T33-red-row-fold.py.
// Break: let the red row's passes ignore k, drop the fold's word "passed",
// fold the passes of every repository but the start's, or let the clause of
// checks not run name a check that holds no edit after its run.
func TestS1E_T33_AFoldedPassCountKeepsTheStartRepositorysOutcome(t *testing.T) {
	inSibling := func(x *vrFx, command string) string { return "cd " + x.sibling + " && " + command }
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArrangedHome(t, h)
		// Bound after the history is built and before the first call: the
		// history's own Stops read no spec, and no file of the work tree moves
		// after a run.
		x.bind(t33MakeTestSpec)
		x.edit("s", x.cwd+"/app/core.py")
		x.bash("s", vrHomeCmd, vrPass)
		x.bash("s", vrMakeTestLine, vrGoPass)
		x.edit("s", x.sibling+"/app/core.py")
		x.bashFail("s", inSibling(x, "python -m pytest tests -q"), vrFail)
		v, line := x.stop("s")
		// The row is the line's first text line; a pointer line under it is no
		// part of the sentence fitted measures.
		row, _, _ := strings.Cut(line, "\n")
		t.Logf("MEASURE T33FOLD history=%q stored_flag=%v row=%s columns=%d line=%q", h, v.Snap.RecordGreen, v.Summary.Row,
			utf8.RuneCountInString(row), line)
		at := 0
		for _, w := range []string{"2 files edited; ", " exited 1 in '", "sibling-repo' after the last edit there (call ", "; "} {
			j := strings.Index(row[at:], w)
			if j < 0 {
				x.show("s", v, line)
				t.Fatalf("arrangement: the lead lacks %q after byte %d, so the failure the passes follow is not the one arranged: %q", w, at, row)
			}
			at += j + len(w)
		}
		if lead := utf8.RuneCountInString(row[:at]); lead <= 80 {
			x.show("s", v, line)
			t.Fatalf("arrangement: the lead is %d columns, not past the line's 80, so the passes are not forced to fold and the rule is not read: %q", lead, row)
		}
		// The rows the line reads, never every row: a green gate off the line is
		// no pass the clause names.
		quiet, declared := 0, false
		for _, g := range verify.LineGates(v.Snap.Gates) {
			if g.State == verify.Green && g.Required && g.LastWrite == nil {
				quiet++
				declared = declared || g.Gate == "spec:maketest"
			}
		}
		if quiet != 2 {
			x.show("s", v, line)
			t.Fatalf("arrangement: the line reads %d green required gates that hold no write after their run, want the start repository's two, so the passes would not fold to one name and a count and a clause of checks not run that named them would not be read: %q", quiet, row)
		}
		if !declared {
			x.show("s", v, line)
			t.Fatalf("arrangement: neither of the line's two green required gates is the spec's spec:maketest, so the trusted spec's gate did not join the line: %q", row)
		}
		// Past the lead's "; " is the passes' clause: the start repository's, by
		// the home work tree's own names, the first of them, then the count.
		clause := row[at:]
		want := "pytest and 1 more passed after the last edit."
		if h == vrNone {
			want = "pytest (inferred) and 1 more passed after the last edit."
		}
		if clause != want {
			t.Errorf("the clause after the failure is %q, want %q: one start repository check by its name, the count of one more, and its outcome word", clause, want)
		}
		for _, d := range []string{"python -m pytest", "sibling-repo", " exited", " failed", " not run"} {
			if strings.Contains(clause, d) {
				t.Errorf("the passes' clause holds %q, a check that did not pass or another repository: %q", d, clause)
			}
		}
		if v.Snap.RecordGreen || vrSaysVerified(line) {
			t.Errorf("a failed run: flag %v, says verified %v; want both false: %q", v.Snap.RecordGreen, vrSaysVerified(line), line)
		}
		if t.Failed() {
			x.show("s", v, line)
		}
	})
}
