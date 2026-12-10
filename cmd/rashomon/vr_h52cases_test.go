package main

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The two-case row of the pm ruling 172 item 2(c) (5:40:40 PM 12-03), on the
// fixture of the twin (vr_h52twin_test.go): `which pytest && pytest -q`, one
// failed Bash call at exit 1, then a Stop over a claim of done. The twin logs
// what the Stop composes and asserts none of it; this row asserts it, in two
// cases the ruling names. The released TestH52's two assertions stay as they are
// (test/acceptance, ae00eebf), and the twin stays in package main.
//
// Case 1: the output holds a real failing pytest summary (vrFail, behind the exit
// head, as the released failedBash posts a failure). The gate of the call reads
// red, and the end line names the failed pytest run and its call.
//
// Case 2: "Exit code 1" alone, the fixture of the released test. The gate of the
// call is pinned at unknown with the reason outcome_unknown, the line gives both
// facts of rulings 85 and 98 ("call N exited 1 and its output names no run"),
// and "1 recorded failure." prints as a whole part of the line.
//
// Both postings of the twin run each case: as the released test posts it (a
// directory not on disk, no cwd in the Stop payload) and in a work tree. Every
// state is the typed one of the gate's row, read through the call's tool_use_id
// (vrGatesOfCall): never the line's text alone. The line checks have constant-input
// control rows (ruling 138) in vrH52CaseLineProblems: eight rows for each of the two
// checks, two wanted true and six wanted false.
//
// Derived by reading, none run (ruling 207 item 5), at ae00eebf's
// internal/verify/gates.go: case 1 is failed (the exit) and not questioned, since
// resultOf lets failedByWord (a summary_fail output) past the startHidden row, so
// the table's lastFailed row matches and the state is red with the reason
// failed_exit; case 2 is ResultNoRun (test kind, no_summary, a line whose first
// step can fail before the runner starts), so lastQuestioned matches above
// lastFailed and the state is unknown with the reason outcome_unknown. The row is
// measured on a tree at ae00eebf (the ruling), and where that tree's verify or
// recap reads the path differently the leaf fails and says so.
//
// Names are TestVR_H52Twin_..., so the row greps by its id.

const (
	// vrH52FailText is case 1's error text: the exit head, then pytest's own
	// failing summary.
	vrH52FailText = "Exit code 1\n" + vrFail
	// vrH52HeadOnly is case 2's error text: the exit head and nothing else.
	vrH52HeadOnly = "Exit code 1"
	// vrH52Sentence is the whole part the released test reads.
	vrH52Sentence = "1 recorded failure."
	// vrH52SummaryFail is the kind of a failing runner summary (record_v5.go,
	// GateOutput.Kind), which the product's own constant keeps unexported.
	vrH52SummaryFail = "summary_fail"
)

// vrH52Postings are the twin's two postings.
func vrH52Postings() []vrH52Posting {
	return []vrH52Posting{
		{name: "posting-as-the-released-test", onDisk: false},
		{name: "posting-in-a-work-tree", onDisk: true},
	}
}

// vrH52Landed posts the one call of a case with errText as its failure text,
// stops over the claim of done, logs what the Stop judged (x.show), and returns
// the fixture, the view, the end line and the call's tool_use_id (the first and
// only call of the fixture, as vrFx.run numbers it). A snapshot with no gate
// stops the posting: no gate state could be judged.
func vrH52Landed(t *testing.T, p vrH52Posting, errText string) (*vrFx, verify.StopView, string, string) {
	t.Helper()
	x, v, line := p.arrange(t, vrH52Step{vrH52Line, errText})
	x.show("s", v, line)
	vrHoldsGate(t, v)
	return x, v, line, fmt.Sprintf("toolu_%03d", x.uses)
}

// vrH52Execution stops the leaf, as an arrangement, unless the record holds the
// one Bash call that failed with exit 1, and returns its execution so the case
// can read what the product made of its output.
func vrH52Execution(t *testing.T, x *vrFx) store.Execution {
	t.Helper()
	run, err := digest.ReadRun(x.st, "s")
	if err != nil {
		t.Fatal(err)
	}
	if x.uses != 1 || len(run.Declarations) != 1 || len(run.Executions) != 1 {
		t.Fatalf("arrangement: want one call with one declaration and one execution, got %d calls, %d declarations and %d executions",
			x.uses, len(run.Declarations), len(run.Executions))
	}
	ex := run.Executions[0]
	if ex.Outcome != store.ExecFailed || ex.ExitCode == nil || *ex.ExitCode != 1 {
		t.Fatalf("arrangement: want outcome %q with exit code 1, got outcome %q and exit code %s", store.ExecFailed, ex.Outcome, vrH52Int(ex.ExitCode))
	}
	return ex
}

// vrH52OutputKind is the kind the post hook read the call's output as, "(none)"
// where it recorded no output.
func vrH52OutputKind(ex store.Execution) string {
	if ex.GateOutput == nil {
		return "(none)"
	}
	return ex.GateOutput.Kind
}

// vrH52PytestWord is the runner as a word.
var vrH52PytestWord = regexp.MustCompile(`\bpytest\b`)

// vrH52NamesFailedPytest is true when one clause of line, cut as vrClauseEnd cuts
// them, names pytest as a failed run and the call it was: the clause of a red
// row, "pytest exited 1 in this turn (call 1)" or "pytest failed in '<repo>'
// (call 1)" (internal/recap/value.go, red). The unknown form names no call after
// its failure word and is not one (vrFailedRun).
func vrH52NamesFailedPytest(line string) bool {
	for _, clause := range vrFailedClauses(line) {
		if vrH52PytestWord.MatchString(clause) {
			return true
		}
	}
	return false
}

// vrH52BothFacts is the sentence of rulings 85 and 98 for a first step that can
// fail before the runner starts, and the ruling 172 item 2(a) words: "call N
// exited 1 and its output names no run", after the runner's name.
var vrH52BothFacts = regexp.MustCompile(`\bpytest unknown: call [0-9]+ exited 1 and its output names no run\b`)

// vrH52GivesBothFacts is true when line holds the sentence of vrH52BothFacts.
func vrH52GivesBothFacts(line string) bool {
	return vrH52BothFacts.MatchString(line)
}

// vrH52CaseLineProblems is the constant-input control of the two line checks of
// this file: each line is fed to its check with the answer it must give, and every
// wrong answer is a problem. The lines of the not-wanted answers are the ones a
// looser check would pass. The unknown line is the one run 28 printed for case 2
// (run28-r168.txt, f23a49ef); the make test line is the one run 28 printed for the
// sibling fixture; the pytest red lines are that clause with the runner changed,
// and the wrapper-read form (internal/recap/value.go), not printed in a run.
func vrH52CaseLineProblems() []string {
	const (
		unknown = "pytest unknown: call 1 exited 1 and its output names no run."
		redExit = "pytest exited 1 in this turn (call 1)."
		redWord = "pytest failed in '.../003' (call 1)."
	)
	var bad []string
	for _, c := range []struct {
		what string
		line string
		want bool
	}{
		{"a red pytest clause with its call", vrH52Done + redExit, true},
		{"a red pytest clause of the wrapper-read form", vrH52Done + redWord, true},
		{"the unknown clause of case 2", vrH52Done + unknown, false},
		{"a red clause of another runner", vrH52Done + "make test exited 2 in this turn (call 4).", false},
		{"a red pytest clause with no call named", vrH52Done + "pytest exited 1 in this turn.", false},
		{"a pytest clause that says exited 0", vrH52Done + "pytest exited 0 in this turn (call 1).", false},
		{"pytest and the failed run in two clauses", vrH52Done + "make test exited 2 in this turn (call 4)\n" + vrH52Pad + "pytest is owed in '.../003':", false},
		{"an empty line", "", false},
	} {
		if got := vrH52NamesFailedPytest(c.line); got != c.want {
			bad = append(bad, fmt.Sprintf("the failed pytest check, %s: read %v, want %v, on %q", c.what, got, c.want, c.line))
		}
	}
	for _, c := range []struct {
		what string
		line string
		want bool
	}{
		{"the unknown clause of case 2", vrH52Done + unknown, true},
		{"the unknown clause with another call number", vrH52Done + "pytest unknown: call 7 exited 1 and its output names no run.", true},
		{"a red pytest clause", vrH52Done + redExit, false},
		{"the no exit status form", vrH52Done + "pytest unknown: call 1 ended with no exit status and its output names no run.", false},
		{"the exit fact alone", vrH52Done + "pytest unknown: call 1 exited 1.", false},
		{"the same words of another runner", vrH52Done + "make test unknown: call 1 exited 1 and its output names no run.", false},
		{"another exit code", vrH52Done + "pytest unknown: call 1 exited 2 and its output names no run.", false},
		{"an empty line", "", false},
	} {
		if got := vrH52GivesBothFacts(c.line); got != c.want {
			bad = append(bad, fmt.Sprintf("the both facts check, %s: read %v, want %v, on %q", c.what, got, c.want, c.line))
		}
	}
	return bad
}

// TestVR_H52Twin_CaseLineChecksControl is the unit row of vrH52CaseLineProblems:
// constant lines, no fixture and no product call.
func TestVR_H52Twin_CaseLineChecksControl(t *testing.T) {
	for _, m := range vrH52CaseLineProblems() {
		t.Errorf("%s", m)
	}
}

// vrH52ControlsLeaf is the leaf that says the printed reads of a case are
// trusted: the whole-part check and the line checks held on their constant
// inputs.
func vrH52ControlsLeaf(t *testing.T) {
	t.Helper()
	t.Run("controls-hold-so-the-printed-reads-are-trusted", func(t *testing.T) {
		for _, m := range append(vrH52PartProblems(), vrH52CaseLineProblems()...) {
			t.Errorf("a control failed, so the reads of this case are not trusted: %s", m)
		}
	})
}

// TestVR_H52Twin_Case1_ARealFailingSummaryReadsRed: which pytest && pytest -q
// failing at exit 1 with a real failing pytest summary in its output (ruling 172
// item 2(c), case 1). Wanted: the gate of the call reads red, and the end line
// names the failed pytest run and its call.
func TestVR_H52Twin_Case1_ARealFailingSummaryReadsRed(t *testing.T) {
	const what = "which pytest && pytest -q failing at exit 1 with a real failing pytest summary in its output"
	for _, p := range vrH52Postings() {
		t.Run(p.name, func(t *testing.T) {
			x, v, line, id := vrH52Landed(t, p, vrH52FailText)
			t.Run("arrangement-one-failed-call-whose-output-was-read-as-a-failing-summary", func(t *testing.T) {
				if got := vrH52OutputKind(vrH52Execution(t, x)); got != vrH52SummaryFail {
					t.Errorf("arrangement: the post hook read the output as %q, not %q, so this is not the fixture of case 1 (a real failing pytest summary)", got, vrH52SummaryFail)
				}
			})
			t.Run("gate-of-the-call-reads-red", func(t *testing.T) { vrCallGatesAre(t, v, id, verify.Red, line, what) })
			t.Run("end-line-names-the-failed-pytest-run-and-its-call", func(t *testing.T) {
				if !vrH52NamesFailedPytest(line) {
					t.Errorf("%s: no clause of the end line names pytest as a failed run and its call; line:\n%s", what, line)
				}
			})
			t.Logf("case 1 also reads, asserted by neither leaf: the whole part %q prints: %v; the end line opens with the done flag: %v",
				vrH52Sentence, vrH52Part(line, vrH52Sentence), strings.HasPrefix(line, vrH52Done))
			vrH52ControlsLeaf(t)
		})
	}
}

// TestVR_H52Twin_Case2_ExitCodeAloneReadsUnknown: which pytest && pytest -q
// failing at exit 1 with "Exit code 1" alone, as the released test posts it
// (ruling 172 item 2(c), case 2, and item 2(a)). Wanted: the gate of the call is
// pinned at unknown with the reason outcome_unknown and no gate reads red, the
// end line does not say the runner failed and gives both facts, and "1 recorded
// failure." prints as a whole part.
func TestVR_H52Twin_Case2_ExitCodeAloneReadsUnknown(t *testing.T) {
	const what = "which pytest && pytest -q failing at exit 1 with Exit code 1 alone"
	for _, p := range vrH52Postings() {
		t.Run(p.name, func(t *testing.T) {
			x, v, line, id := vrH52Landed(t, p, vrH52HeadOnly)
			t.Run("arrangement-one-failed-call-whose-output-names-no-failing-summary", func(t *testing.T) {
				got := vrH52OutputKind(vrH52Execution(t, x))
				if got == vrH52SummaryFail || got == "fail_line" {
					t.Errorf("arrangement: the post hook read the output as %q, but case 2 posts the exit head alone", got)
				}
			})
			t.Run("gate-of-the-call-reads-unknown", func(t *testing.T) { vrCallGatesAre(t, v, id, verify.Unknown, line, what) })
			t.Run("gate-of-the-call-has-reason-outcome-unknown", func(t *testing.T) { vrCallGateReasonIs(t, v, id, verify.OutcomeUnknown, line, what) })
			t.Run("no-gate-reads-red", func(t *testing.T) { vrGateNotRed(t, v, line, what) })
			t.Run("end-line-does-not-say-the-run-failed", func(t *testing.T) { vrNoRunnerFailedLine(t, line, "pytest", what) })
			t.Run("end-line-gives-both-facts-the-call-exited-1-and-its-output-names-no-run", func(t *testing.T) {
				if !vrH52GivesBothFacts(line) {
					t.Errorf("%s: the end line does not hold \"pytest unknown: call N exited 1 and its output names no run\"; line:\n%s", what, line)
				}
			})
			t.Run("end-line-prints-1-recorded-failure-as-a-whole-part", func(t *testing.T) {
				if !vrH52Part(line, vrH52Sentence) {
					t.Errorf("%s: the end line has no whole part %q; line:\n%s", what, vrH52Sentence, line)
				}
			})
			vrH52ControlsLeaf(t)
		})
	}
}
