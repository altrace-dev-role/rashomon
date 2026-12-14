package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Row T85 (the table's line 362, joined by the pm; ruling 141 item 4): a Go
// project with no spec, two failed gate runs in one turn, and which of them the
// end line leads with. The history column says any, so every case is judged under
// both histories.
//
//	1  after an edit, go test ./... fails, then make deploy exits 2, the gates
//	   learned only
//	2  the same where the inferred test gate took the test run
//	3  a control: only go test fails
//
// What the table wants. Cases 1 and 2: the line leads with go test's failure and
// names make, with its call, after it. Case 3: the line names go test alone.
// Which failure leads never follows the spelling of a gate's id (ruling 137). Each
// case asserts the gates' typed state and the line's words.
//
// The row is derived and was not run: its last cell says that at 9fa75279 case 1
// reads "make exited 2 after the last edit (call N)" with the failed tests only in
// the record, because learned ids sort by their kind word and no rider names a
// second red gate in one repository, and that in case 2 the inferred id sorts
// first and go test leads, with no rider. A FAIL at the implementation session's
// head is a hit, no finding (ruling 141 item 2 for the rows it names; the pm's
// ruling 138 item 5).
//
// My own read of f187d1a9, by these lines, each read in the tree that turn:
// make is on buildCommands (internal/shape/masked.go:213 to :214), so make deploy
// is a build-kind gate, and go test ./... a test-kind one. A learned gate's id is
// "learned:<kind>:<runner>@<location>" (internal/verify/gates.go:523 to :525) and
// the snapshot's gates are sorted by id, then family (gates.go:96 to :98), so
// learned:build sorts before learned:test, and "inferred:test"
// (internal/verify/declared.go:28) sorts before both, since i comes before l. The
// line leads with the first red turn gate in that order (internal/recap/gateset.go:39,
// first), and it names no other gate's failure through a rider: an owed line is
// written only for a project other than the turn's own (internal/recap/owed.go:48
// to :56). A gate is required where the index has learned nothing or where its
// family is established (internal/verify/evaluate.go:160), and it is a turn gate
// where it is required or, with advisory gates, learned (evaluate.go:563 to :565).
// So in case 1 under "none" both gates are required and make leads, which is the
// hit; under "home established" only the go test family is required, make is a
// first-seen family and not a turn gate, the line leads with go test and does not
// name make at all, which is a miss of the second wanted word for another cause
// (the first-seen family whose failed run the rows T34 and T35 want named). In case 2
// the inferred gate took the go test run, its id sorts before the learned make
// id, and go test leads; whether the line then names make is the open word. Case 3
// names go test alone in each arrangement.
//
// At f23a49ef (commit B) neither run moves, by these lines, each read in that
// tree: go test ./... fails with a failing summary in its output, which
// failedByWord holds (internal/verify/gates.go:369), and make deploy is a
// build-kind line whose start the hook shows (no cd), so startHides is false for
// it (internal/verify/classify.go:186) and its failed exit stays red
// (gates.go:349 to :360). The ids, the order of the gates and the turn gates are
// not in B's changes, so the readings above stand at B.
//
// What the arrangements are. The learned-only arrangement has no go.mod, CI file,
// Makefile or pgraph log: go.mod alone infers go test ./... as a test gate
// (internal/gateinfer/gateinfer.go:116, a manifest row), and inferredGate runs
// the inference for a project with no spec that declares a test gate
// (cmd/rashomon/gateinfer_stop.go:21 to :25), so a go.mod would put the inferred
// gate on the run and the case would not be case 1. The inferred arrangement is
// vrGoArranged's project (a go.mod, a CI file that runs go test, a pgraph log), as
// every other Go row of this file set has it. Both arrangements are asserted by a
// subtest of their own, named for what it asserts, that reads the id of the gate
// that took each call: a run that did not land as the case says shows there and not
// as a pass of the words below.
//
// The predicates read the line for the words go test and make and for the call
// of make, and nothing else of it. Which call a gate's line names is the gate's
// last run's seq (internal/recap/gateset.go:360, seqOf), which is the number the
// line prints. The wording of a second failure on one line is not fixed by the
// table; the implementation session proposes it and the pm rules before the T85
// commit, so the check reads only the order of the two names and make's call
// after the name of make.
//
// The calls go test ./... and make deploy are sent as failure events with the head
// Exit code N and the tool's output, in the way vrFx.bashFail sends one; the
// output of make is its own error line and holds no runner summary.

const (
	// vrT85MakeLine is the second call of cases 1 and 2.
	vrT85MakeLine = "make deploy"
	// vrT85MakeOut is what make prints for a recipe that exits 2.
	vrT85MakeOut = "make: *** [Makefile:12: deploy] Error 2\n"
)

var (
	// vrT85GoWord and vrT85MakeWord find the two names in an end line.
	vrT85GoWord   = regexp.MustCompile(`\bgo test\b`)
	vrT85MakeWord = regexp.MustCompile(`\bmake\b`)
)

// vrBashExit lands a Bash call that ended in a failure event with the head "Exit
// code N" and output after it (the head alone where output is empty), and returns
// the call's tool_use_id.
func (x *vrFx) vrBashExit(session, command string, code int, output string) string {
	x.t.Helper()
	text := fmt.Sprintf("Exit code %d", code)
	if output != "" {
		text += "\n" + output
	}
	x.run(session, vrCall{tool: "Bash", input: lwBash(command), fail: text})
	return fmt.Sprintf("toolu_%03d", x.uses)
}

// vrT85Learned is the Go project of case 1: package a and an edit of a test file
// in it, with nothing that would infer or declare a gate (no go.mod, CI file,
// Makefile or pgraph log), under history h.
func vrT85Learned(t *testing.T, h vrHistory) *vrFx {
	t.Helper()
	x := newVR(t)
	x.file("a/a.go", vrGoSource)
	x.vrGoEstablish(h)
	x.edit("s", x.file("a/b_test.go", vrGoSelfBody))
	return x
}

// vrT85Run lands the case's calls in x and returns the Stop's reading, the end
// line and the calls' ids: go test ./... failing at exit 1 with its failing
// summary and, where deploy is set, make deploy exiting 2 after it (makeID is ""
// without it). The calls and the gates are logged whole.
func vrT85Run(t *testing.T, x *vrFx, deploy bool) (v verify.StopView, line, goID, makeID string) {
	t.Helper()
	goID = x.vrBashExit("s", vrGoCmd, 1, vrGoFail)
	if deploy {
		makeID = x.vrBashExit("s", vrT85MakeLine, 2, vrT85MakeOut)
	}
	v, line = x.stop("s")
	x.show("s", v, line)
	vrHoldsGate(t, v)
	t.Logf("go test call %s, make call %q", goID, makeID)
	return v, line, goID, makeID
}

// vrT85TakenBy is "" where the gates that took call id are the ones the case
// names: with inferred, at least one of them is the inferred test gate; without
// it, each is a learned gate and none is the inferred one. Otherwise it says what
// took the call.
func vrT85TakenBy(v verify.StopView, id string, inferred bool) string {
	gs := vrGatesOfCall(v, id)
	if len(gs) == 0 {
		return fmt.Sprintf("no gate of the snapshot has call %s as its last run (gates: %s)", id, vrGateWords(v))
	}
	sawInferred := false
	for _, g := range gs {
		if g.Gate == verify.InferredGateID {
			sawInferred = true
		} else if !strings.HasPrefix(g.Gate, "learned:") {
			return fmt.Sprintf("call %s was taken by gate %s, which is neither the inferred gate nor a learned one", id, g.Gate)
		}
	}
	switch {
	case inferred && !sawInferred:
		return fmt.Sprintf("call %s was taken by learned gates only (gates: %s), want the inferred test gate to have taken it", id, vrGateWords(v))
	case !inferred && sawInferred:
		return fmt.Sprintf("call %s was taken by the inferred test gate (gates: %s), want learned gates alone", id, vrGateWords(v))
	}
	return ""
}

// vrT85Leads reports whether the line names go test and does not name make before
// it: the line leads with go test's failure, or names no make at all.
func vrT85Leads(line string) bool {
	g := vrT85GoWord.FindStringIndex(line)
	if g == nil {
		return false
	}
	m := vrT85MakeWord.FindStringIndex(line)
	return m == nil || g[0] < m[0]
}

// vrT85NamesMakeAfter reports whether the line names go test, then make after it,
// and names make's call (call is the seq of its last run) after the word make.
func vrT85NamesMakeAfter(line string, call int64) bool {
	g := vrT85GoWord.FindStringIndex(line)
	m := vrT85MakeWord.FindStringIndex(line)
	if g == nil || m == nil || m[0] < g[0] {
		return false
	}
	return regexp.MustCompile(`\bcalls? ` + strconv.FormatInt(call, 10) + `\b`).MatchString(line[m[0]:])
}

// vrT85NamesGoTestAlone reports whether the line names go test and does not name
// make.
func vrT85NamesGoTestAlone(line string) bool {
	return vrT85GoWord.MatchString(line) && !vrT85MakeWord.MatchString(line)
}

// vrT85SeqOf is the seq of the last run of the one gate that took call id, and
// ok false where no gate did.
func vrT85SeqOf(v verify.StopView, id string) (int64, bool) {
	gs := vrGatesOfCall(v, id)
	if len(gs) == 0 {
		return 0, false
	}
	return gs[0].LastRun.Seq, true
}

// vrT85TwoGates is what cases 1 and 2 want. goInferred says which gate took the
// go test run in the case's arrangement. Each subtest reads one thing; a line
// subtest passing means nothing without the gate subtests of the same case.
func vrT85TwoGates(t *testing.T, v verify.StopView, line, goID, makeID string, goInferred bool, what string) {
	t.Helper()
	t.Run("arrangement-go-test-run-was-taken-by-the-gate-the-case-names", func(t *testing.T) {
		if msg := vrT85TakenBy(v, goID, goInferred); msg != "" {
			t.Errorf("%s: %s; line:\n%s", what, msg, line)
		}
	})
	t.Run("arrangement-make-run-was-taken-by-a-learned-gate", func(t *testing.T) {
		if msg := vrT85TakenBy(v, makeID, false); msg != "" {
			t.Errorf("%s: %s; line:\n%s", what, msg, line)
		}
	})
	t.Run("go-test-gate-reads-red", func(t *testing.T) { vrCallGatesAre(t, v, goID, verify.Red, line, what) })
	t.Run("make-gate-reads-red", func(t *testing.T) { vrCallGatesAre(t, v, makeID, verify.Red, line, what) })
	t.Run("line-leads-with-go-test", func(t *testing.T) {
		if !vrT85Leads(line) {
			t.Errorf("%s: the end line does not lead with go test's failure; line:\n%s", what, line)
		}
	})
	t.Run("line-names-make-with-its-call-after-go-test", func(t *testing.T) {
		call, ok := vrT85SeqOf(v, makeID)
		if !ok {
			t.Errorf("%s: no gate took the make call %s, so its call number is not known; line:\n%s", what, makeID, line)
			return
		}
		if !vrT85NamesMakeAfter(line, call) {
			t.Errorf("%s: the end line does not name go test, then make with its call %d; line:\n%s", what, call, line)
		}
	})
}

// vrT85OnlyGoTest is what case 3 wants: the gate of the go test call reads red and
// the line names go test alone.
func vrT85OnlyGoTest(t *testing.T, v verify.StopView, line, goID string, goInferred bool, what string) {
	t.Helper()
	t.Run("arrangement-go-test-run-was-taken-by-the-gate-the-case-names", func(t *testing.T) {
		if msg := vrT85TakenBy(v, goID, goInferred); msg != "" {
			t.Errorf("%s: %s; line:\n%s", what, msg, line)
		}
	})
	t.Run("go-test-gate-reads-red", func(t *testing.T) { vrCallGatesAre(t, v, goID, verify.Red, line, what) })
	t.Run("line-names-go-test-alone", func(t *testing.T) {
		if !vrT85NamesGoTestAlone(line) {
			t.Errorf("%s: the end line does not name go test alone; line:\n%s", what, line)
		}
	})
}

// TestVR_T85_Case1_GoTestFailsThenMakeDeployGatesLearnedOnly: a Go project with
// no spec and its gates learned only, an edit, then go test ./... fails and make
// deploy exits 2 (T85 case 1; derived, none run). The pm's derived reading is the
// line "make exited 2 after the last edit (call N)" under every history: a hit,
// not a finding.
func TestVR_T85_Case1_GoTestFailsThenMakeDeployGatesLearnedOnly(t *testing.T) {
	const what = "a Go project with no spec and its gates learned only: an edit, then go test ./... failing, then make deploy exiting 2"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrT85Learned(t, h)
		v, line, goID, makeID := vrT85Run(t, x, true)
		vrT85TwoGates(t, v, line, goID, makeID, false, what)
	})
}

// TestVR_T85_Case2_GoTestFailsThenMakeDeployInferredGate: the same where the
// inferred test gate took the test run (T85 case 2): the Go project of vrGoArranged,
// whose go.mod and CI file infer go test ./....
func TestVR_T85_Case2_GoTestFailsThenMakeDeployInferredGate(t *testing.T) {
	const what = "a Go project with no spec, an edit, then go test ./... failing where the inferred test gate takes it, then make deploy exiting 2"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoEdited(t, h)
		v, line, goID, makeID := vrT85Run(t, x, true)
		vrT85TwoGates(t, v, line, goID, makeID, true, what)
	})
}

// TestVR_T85_Case3_ControlOnlyGoTestFailsGatesLearnedOnly: a control: only go test
// fails, in the learned-only arrangement of case 1 (T85 case 3). The line names go
// test alone.
func TestVR_T85_Case3_ControlOnlyGoTestFailsGatesLearnedOnly(t *testing.T) {
	const what = "a Go project with no spec and its gates learned only: an edit, then go test ./... failing, and nothing else run"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrT85Learned(t, h)
		v, line, goID, _ := vrT85Run(t, x, false)
		vrT85OnlyGoTest(t, v, line, goID, false, what)
	})
}

// TestVR_T85_Case3_ControlOnlyGoTestFailsInferredGate: the control of case 3 in
// the arrangement of case 2, where the inferred test gate takes the run (T85 case
// 3). The line names go test alone.
func TestVR_T85_Case3_ControlOnlyGoTestFailsInferredGate(t *testing.T) {
	const what = "a Go project with no spec, an edit, then go test ./... failing where the inferred test gate takes it, and nothing else run"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoEdited(t, h)
		v, line, goID, _ := vrT85Run(t, x, false)
		vrT85OnlyGoTest(t, v, line, goID, true, what)
	})
}

// TestVR_LineCheckControl_TwoGateWords is the control of the three line checks of
// T85: a unit row on constant lines, with no fixture and no product call (ruling
// 138 item 3). The false lines are the ones the pm's last cell says the product
// prints, or the shapes a wrong order or a missing call would print, and each
// check must flag them and leave the wanted form alone. The wanted form is mine,
// since the table does not fix the words of a second failure on one line: it is a
// go test failure, then make with its call.
func TestVR_LineCheckControl_TwoGateWords(t *testing.T) {
	const (
		wanted     = "rashomon: 1 file edited; go test failed after the last edit (call 4); make exited 2 (call 7)."
		makeLeads  = "rashomon: 1 file edited; make exited 2 after the last edit (call 7)."
		makeFirst  = "rashomon: 1 file edited; make exited 2 (call 7); go test failed after the last edit (call 4)."
		goAlone    = "rashomon: 1 file edited; go test failed after the last edit (call 4)."
		makeNoCall = "rashomon: 1 file edited; go test failed after the last edit (call 4); make exited 2."
		makeWrong  = "rashomon: 1 file edited; go test failed after the last edit (call 4); make exited 2 (call 4)."
		noGoTest   = "rashomon: 1 file edited; no test or build run after the last edit."
	)
	t.Run("leads-with-go-test", func(t *testing.T) {
		cases := []struct {
			name string
			line string
			want bool
		}{
			{"wanted-form-is-taken", wanted, true},
			{"go-test-alone-is-taken", goAlone, true},
			{"make-alone-printed-by-the-product-is-not-taken", makeLeads, false},
			{"make-before-go-test-is-not-taken", makeFirst, false},
			{"a-line-with-no-go-test-is-not-taken", noGoTest, false},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				if got := vrT85Leads(c.line); got != c.want {
					t.Errorf("vrT85Leads(%q) = %v, want %v", c.line, got, c.want)
				}
			})
		}
	})
	t.Run("names-make-with-its-call-after-go-test", func(t *testing.T) {
		cases := []struct {
			name string
			line string
			call int64
			want bool
		}{
			{"wanted-form-is-taken", wanted, 7, true},
			{"make-alone-printed-by-the-product-is-not-taken", makeLeads, 7, false},
			{"make-before-go-test-is-not-taken", makeFirst, 7, false},
			{"go-test-alone-is-not-taken", goAlone, 7, false},
			{"make-with-no-call-is-not-taken", makeNoCall, 7, false},
			{"make-with-the-wrong-call-is-not-taken", makeWrong, 7, false},
			{"the-call-of-make-is-a-whole-number", "rashomon: go test failed (call 4); make exited 2 (call 70).", 7, false},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				if got := vrT85NamesMakeAfter(c.line, c.call); got != c.want {
					t.Errorf("vrT85NamesMakeAfter(%q, %d) = %v, want %v", c.line, c.call, got, c.want)
				}
			})
		}
	})
	t.Run("names-go-test-alone", func(t *testing.T) {
		cases := []struct {
			name string
			line string
			want bool
		}{
			{"go-test-alone-is-taken", goAlone, true},
			{"wanted-two-gate-form-is-not-taken", wanted, false},
			{"make-alone-is-not-taken", makeLeads, false},
			{"a-line-with-no-go-test-is-not-taken", noGoTest, false},
			{"makes-is-not-the-word-make", "rashomon: go test failed after the last edit (call 4); it makes no change.", true},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				if got := vrT85NamesGoTestAlone(c.line); got != c.want {
					t.Errorf("vrT85NamesGoTestAlone(%q) = %v, want %v", c.line, got, c.want)
				}
			})
		}
	})
}
