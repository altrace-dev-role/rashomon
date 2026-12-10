package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Row T84 (the table's line 361, joined by the pm; ruling 141 item 4): two
// repositories, the first holding an established required go test gate, and a
// later turn that calls nothing in the first.
//
//	1  the later turn runs only a passing pytest in the second, with no edit
//	2  the same after an edit in the second
//	3  control: the same turn with no history in the first repository
//
// The wanted cell (ruling 191 item 3, with ruling 190 item 3): (1) a line
// opens, the ran-only line ("no edits; pytest passed (call N)"), without
// "advisory only"; (2) the verified words of T13 ("verified - python -m pytest
// passed in '<repo>' after the last edit there"), never the no-gate row; (1)
// and (3) print the same line; no case's line depends on the gates of a
// repository that no call of the turn touched (ruling 137). The advisory form
// this cell had before came from the home index alone (Case 3 reading, below),
// the history dependence that T14's cell forbids. The history column says any,
// so each case sets its own history, which the cell names, and no case runs
// under vrHistories.
//
// The arrangement. The first repository is the home work tree: package a, and
// no go.mod, CI file or pgraph log, so nothing infers or declares a gate there
// and the row is about a learned gate, as T85 case 1 is. History is home
// established (vrGoEstablish: two earlier sessions ran go test ./..., which the
// index requires). Turn 1 of session s runs go test ./... there and ends in a
// Stop, which leaves a required go test gate in the session's record. Turn 2
// (prompt p2) calls only the second repository: an edit of app/handlers.py in
// case 2, and the sibling's own line, cd into it and python -m pytest tests -q
// piped to tail, which prints a passing summary with its exit status hidden by
// the pipe (T13). The hook payload still names the home work tree, as a session
// that started there records it. The second repository holds a .git folder and
// what an edit creates, and no pyproject, so no pytest gate is inferred for it.
//
// Case 3 reading. "No history in the first repository" is read here as: the
// index is the same (home established) and turn 1 holds no go test run, a
// neutral call in its place so that every later call keeps its number, since
// the line names its call. The other reading, an empty index, cannot give the
// row's own claim: indexLearned (evaluate.go:253-270) reads an index that
// requires nothing as no index with every gate required (:160), so the pytest
// gate would be required, Advisory false, and the line without "advisory
// only"; (1) and (3) could then not print the same line in any product. The
// pm is asked which reading the row means. Ruling 191 item 3 took this as the
// reason the cell moved: the advisory form came from the home index alone.
//
// The derivation, by read at f23a49ef (commit B; evaluate.go and value.go are
// the files of f187d1a9), nothing run. Required is not learned or the index
// requires the family (evaluate.go:160), so the first repository's go test gate
// is required and the second's pytest gate, a family the index has not seen, is
// not. Advisory is true only where no gate of the snapshot is required
// (:554-556), over every gate of the snapshot, the go test gate of a project no
// call of the turn touched included. TurnGate keeps a required gate that is not
// off turn, or, where Advisory holds, a learned one (:563-565); markTurn marks a
// gate off turn where no project of the turn touches its root
// (cover.go:259-269). So:
//
//	case 1: Advisory is false, the go test gate is off turn and the pytest gate
//	        is not required, so no gate is a turn gate; with no write, TurnSummary
//	        returns RowNone (evaluate.go:683-684) and no line opens.
//	case 2: the same, with a write: RowNoGate (:685-686), whose words are "no
//	        known test or build applies to these files" where the index holds
//	        entries (value.go:397-398), the case internal/verify/
//	        f2_turn_scope_test.go:138 pins for an edit in a repository with no
//	        gate. Fixed, Advisory reads the turn's gates, the pytest gate is the
//	        turn's and the row is RowUnverified, "an advisory green never
//	        verifies" (:697-698), with "advisory only" (:721-722, value.go:
//	        235-237).
//	case 3: no go test gate is in the record, so Advisory is true, the pytest
//	        gate is a turn gate, and the row is RowRanOnly (:695-696), whose
//	        words are "no edits; " + the greens + " (call N)" (value.go:384),
//	        then "; advisory only". It held under the cell before ruling 191.
//
// The derivation above is of the product at f23a49ef and holds for it. Under
// ruling 190 item 2 a gate whose root is set and is not the start repository's
// reads required whatever the home index holds, and Advisory reads the turn's
// rows only, so in all three cases the second repository's pytest gate is
// required and the turn does not read advisory: cases 1 and 3 open the ran-only
// line without "advisory only", and case 2 the verified row. The arrangement
// subtests below state that reading (ruling 191 item 3).
//
// Not read here: the root of the go test gate. A gate with no root touches
// every project (cover.go:242-245), which would keep the go test gate on the
// turn and open a go test line in case 1; offTurn is not exported, so the
// arrangement subtests below do not check it, and the row's own reading shows
// it. What a fixed product words for case 2 is not ruled beyond "advisory
// only" and not the no-gate row, so the row asks no more.
//
// The subtests ask the typed summary (Summary.Row, Summary.Advisory) and the
// line, never a stored key alone. The arrangement subtests are soft, so a
// wrong guess about which gate took a call shows beside the row's readings
// and hides none of them.
//
// Break: read Advisory over every gate of the snapshot, as TurnSummary does
// today, including the gates of a project no call of the turn touched.

// vrT84NeutralLine is the call turn 1 holds in the control, in place of go test
// in the first repository: a read that runs no gate and writes nothing.
const vrT84NeutralLine = "ls"

// vrT84Case is one fixture of the row after its second Stop: the Stop's view
// and line, the first repository's go test call (goID, "" where turn 1 ran
// none), the second repository's pytest call (pyID) and the number the record
// gives that call, which the line names.
type vrT84Case struct {
	x    *vrFx
	v    verify.StopView
	line string
	goID string
	pyID string
	call int64
}

// vrT84Build builds the row's session: firstRun is whether turn 1 runs go test
// ./... in the first repository, edit whether turn 2 edits a file in the
// second. It ends turn 1 in a Stop, as a session that went on does, then ends
// turn 2 in the Stop the case judges, and logs what that Stop was fed.
func vrT84Build(t *testing.T, firstRun, edit bool) vrT84Case {
	t.Helper()
	x := newVR(t)
	x.file("a/a.go", vrGoSource)
	x.vrGoEstablish(vrHome)
	c := vrT84Case{x: x}
	if firstRun {
		x.bash("s", vrGoCmd, vrGoPass)
		c.goID = fmt.Sprintf("toolu_%03d", x.uses)
	} else {
		x.bash("s", vrT84NeutralLine, "")
	}
	_, firstLine := x.stop("s")
	t.Logf("first turn line (%d bytes):\n%s", len(firstLine), firstLine)
	x.prompt = "p2"
	if edit {
		x.edit("s", x.sibling+"/app/handlers.py")
	}
	x.siblingRun("s", vrPass)
	c.pyID = fmt.Sprintf("toolu_%03d", x.uses)
	c.v, c.line = x.stop("s")
	x.show("s", c.v, c.line)
	c.call = vrT84SeqOf(t, x, c.pyID)
	t.Logf("the second repository's pytest call %s is call %d of the record", c.pyID, c.call)
	return c
}

// vrT84SeqOf is the number the record gives call id in session s: its
// declaration's seq, read from the declarations and not from a gate, so the
// number the line is held to is not read from what the line is read from.
func vrT84SeqOf(t *testing.T, x *vrFx, id string) int64 {
	t.Helper()
	run, err := digest.ReadRun(x.st, "s")
	if err != nil {
		t.Fatal(err)
	}
	for i := range run.Declarations {
		if d := &run.Declarations[i]; d.ToolUseID == id {
			return d.Seq
		}
	}
	t.Fatalf("arrangement: the record holds no declaration for call %s", id)
	return 0
}

// vrT84RanOnlyForm is true when line has the ran-only form's words of the
// no-edit row: "no edits; ", pytest passing, and the call, whole, that ran it.
// What lies between the words is not asked (a label word may stand there), and
// what follows the call is not asked.
func vrT84RanOnlyForm(line string, call int64) bool {
	form := regexp.MustCompile(`no edits; [^;]*pytest[^;]*passed[^;]*\(call ` + strconv.FormatInt(call, 10) + `\)`)
	return form.MatchString(line)
}

// vrT84SaysAdvisoryOnly is true when line carries the advisory words, which the
// reworded cell wants absent from every case's line (ruling 191 item 3): the
// checks negate it.
func vrT84SaysAdvisoryOnly(line string) bool {
	return strings.Contains(line, "advisory only")
}

// vrT84IsNoGateRow is true when line has the words of the no-gate row, in either
// of the two forms the row prints once it is read from the project index
// (value.go:397-400).
func vrT84IsNoGateRow(line string) bool {
	return strings.Contains(line, "no known test or build applies") ||
		strings.Contains(line, "no test or build is known")
}

// vrT84Arrangement judges, as soft subtests, what the case set up: the first
// repository's go test gate is required, no gate but the second repository's is
// required where turn 1 ran none, and the second repository's run is held by a
// gate that is required (ruling 190 item 2: a gate rooted outside the start
// repository reads required whatever the home index holds) and reads green.
func vrT84Arrangement(t *testing.T, c vrT84Case) {
	t.Helper()
	if c.goID != "" {
		t.Run("arrangement-first-repository-gate-is-required", func(t *testing.T) {
			gs := vrGatesOfCall(c.v, c.goID)
			if len(gs) == 0 {
				t.Errorf("no gate of the snapshot has the first repository's go test call %s as its last run (gates: %s)", c.goID, vrGateWords(c.v))
			}
			for _, g := range gs {
				if !g.Required {
					t.Errorf("gate %s took the first repository's go test call and is not required (gates: %s)", g.Gate, vrGateWords(c.v))
				}
			}
		})
	} else {
		t.Run("arrangement-no-gate-but-the-second-repositorys-is-required", func(t *testing.T) {
			for _, g := range c.v.Snap.Gates {
				if g.Required && (g.LastRun == nil || g.LastRun.ToolUseID != c.pyID) {
					t.Errorf("gate %s is required and did not take the second repository's pytest call %s, where turn 1 ran no gate (gates: %s)", g.Gate, c.pyID, vrGateWords(c.v))
				}
			}
		})
	}
	t.Run("arrangement-second-repository-gate-is-required", func(t *testing.T) {
		gs := vrGatesOfCall(c.v, c.pyID)
		if len(gs) == 0 {
			t.Errorf("no gate of the snapshot has the second repository's pytest call %s as its last run (gates: %s)", c.pyID, vrGateWords(c.v))
		}
		for _, g := range gs {
			if !g.Required {
				t.Errorf("gate %s took the second repository's pytest call and is not required, though its root is not the start repository's (gates: %s)", g.Gate, vrGateWords(c.v))
			}
		}
	})
	t.Run("arrangement-second-repository-run-reads-green", func(t *testing.T) {
		for _, g := range vrGatesOfCall(c.v, c.pyID) {
			if g.State != verify.Green {
				t.Errorf("gate %s took the second repository's pytest call and reads %s (reason %s), not green", g.Gate, g.State, g.Reason)
			}
		}
	})
}

// vrT84OpensRanOnlyLine is the wanted cell of cases 1 and 3 (ruling 191 item
// 3): the turn's summary is a row and does not read advisory, and a line opens
// in the ran-only form of the no-edit row, naming the pytest call and not
// saying "advisory only".
func vrT84OpensRanOnlyLine(t *testing.T, c vrT84Case) {
	t.Helper()
	t.Run("summary-row-is-not-none", func(t *testing.T) {
		if c.v.Summary.Row == verify.RowNone {
			t.Errorf("the turn's summary row is %q (none), though the turn ran a passing pytest and no gate is required (gates: %s)", c.v.Summary.Row, vrGateWords(c.v))
		}
	})
	t.Run("summary-does-not-read-advisory", func(t *testing.T) {
		if c.v.Summary.Advisory() {
			t.Errorf("the summary (row %q) is read from advisory gates, though the second repository's gate is required (gates: %s)", c.v.Summary.Row, vrGateWords(c.v))
		}
	})
	t.Run("a-line-opens", func(t *testing.T) {
		if c.line == "" {
			t.Errorf("no end line printed for a turn that ran a passing pytest in the second repository")
		}
	})
	t.Run("line-reads-no-edits-pytest-passed-with-its-call", func(t *testing.T) {
		if !vrT84RanOnlyForm(c.line, c.call) {
			t.Errorf("the line is not the no-edit form naming pytest passing at call %d; line:\n%s", c.call, c.line)
		}
	})
	t.Run("line-does-not-say-advisory-only", func(t *testing.T) {
		if vrT84SaysAdvisoryOnly(c.line) {
			t.Errorf("the line says advisory only; line:\n%s", c.line)
		}
	})
}

// TestVR_T84_Case1_PassingPytestInSecondRepositoryNoEdit: turn 2 runs only a
// passing pytest in the second repository, with no edit, the first repository
// holding an established required go test gate (T84 case 1; FAILS today, derived
// by read: Advisory reads the first repository's gate, so no line opens). Break:
// read Advisory over gates no call of the turn touched.
func TestVR_T84_Case1_PassingPytestInSecondRepositoryNoEdit(t *testing.T) {
	c := vrT84Build(t, true, false)
	vrT84Arrangement(t, c)
	vrT84OpensRanOnlyLine(t, c)
}

// TestVR_T84_Case2_PassingPytestInSecondRepositoryAfterEdit: the same after an
// edit in the second repository: the verified words of T13, with the second
// repository named, and never the no-gate row (T84 case 2; ruling 191 item 3;
// FAILS today, derived by read: RowNoGate, "no known test or build applies to
// these files"). The no-gate row is right where an edit lands in a repository
// with no gate (f2_turn_scope_test.go:138); it is false here, where a pytest
// passed after the edit.
func TestVR_T84_Case2_PassingPytestInSecondRepositoryAfterEdit(t *testing.T) {
	c := vrT84Build(t, true, true)
	vrT84Arrangement(t, c)
	t.Run("summary-row-is-not-the-no-gate-row", func(t *testing.T) {
		if c.v.Summary.Row == verify.RowNoGate {
			t.Errorf("the turn's summary row is %q, though a pytest passed in the second repository after the edit (gates: %s)", c.v.Summary.Row, vrGateWords(c.v))
		}
	})
	t.Run("summary-does-not-read-advisory", func(t *testing.T) {
		if c.v.Summary.Advisory() {
			t.Errorf("the summary (row %q) is read from advisory gates, though the second repository's gate is required and a pytest passed there after the edit (gates: %s)", c.v.Summary.Row, vrGateWords(c.v))
		}
	})
	t.Run("line-says-the-verified-words-of-t13", func(t *testing.T) {
		if !vrSiblingPassLine(c.line) {
			t.Errorf("the line does not say, in its leading clause, verified and \"after the last edit there\", with the second repository (sibling-repo) named; line:\n%s", c.line)
		}
	})
	t.Run("line-does-not-say-advisory-only", func(t *testing.T) {
		if vrT84SaysAdvisoryOnly(c.line) {
			t.Errorf("the line says advisory only; line:\n%s", c.line)
		}
	})
	t.Run("line-is-not-the-no-gate-row", func(t *testing.T) {
		if vrT84IsNoGateRow(c.line) {
			t.Errorf("the line is the no-gate row; line:\n%s", c.line)
		}
	})
}

// TestVR_T84_Case3_ControlNoRunInFirstRepository: the same turn as case 1 where
// turn 1 held no go test run in the first repository, so no gate of the first
// repository is required (T84 case 3; ruling 191 item 3; FAILS today on the
// advisory words, derived by read: the line it opens ends "advisory only"). It
// is the control of case 1: the line it opens is the line case 1 must print.
func TestVR_T84_Case3_ControlNoRunInFirstRepository(t *testing.T) {
	c := vrT84Build(t, false, false)
	vrT84Arrangement(t, c)
	vrT84OpensRanOnlyLine(t, c)
}

// TestVR_T84_Case1AndCase3PrintTheSameLine: case 1 and its control print the
// same line, so no line depends on the gates of a repository that no call of the
// turn touched (T84, ruling 137; FAILS today, derived by read: case 1 prints no
// line). The two sessions hold the same number of calls before turn 2, so the
// call the line names is the same. The control's line must be a line: two empty
// lines would be equal for nothing.
func TestVR_T84_Case1AndCase3PrintTheSameLine(t *testing.T) {
	one := vrT84Build(t, true, false)
	control := vrT84Build(t, false, false)
	t.Run("control-line-opens", func(t *testing.T) {
		if control.line == "" {
			t.Errorf("the control printed no line, so the equality below would hold for nothing (gates: %s)", vrGateWords(control.v))
		}
	})
	t.Run("lines-are-the-same", func(t *testing.T) {
		if control.line == "" || one.line != control.line {
			t.Errorf("case 1 line (%d bytes):\n%s\ncontrol line (%d bytes):\n%s", len(one.line), one.line, len(control.line), control.line)
		}
	})
}

// TestVR_LineCheckControl_AdvisoryWords feeds the three line checks of row T84
// constant lines, the false lines the pm derived for the cases included, so a
// check that is wrong is seen on its own and not through a product. It holds
// whatever the product does. Under the reworded cell (ruling 191 item 3) the
// advisory reader is the one the absence checks negate: a line that carries the
// advisory words is the false line of every case, and a row that rejects is one
// condition away from the line it reads (the call, the command, the words).
func TestVR_LineCheckControl_AdvisoryWords(t *testing.T) {
	type input struct {
		name     string
		line     string
		form     bool
		advisory bool
		gate     bool
	}
	for _, c := range []input{
		{"the old wanted line of case 1, now a false line: it says advisory only", "no edits; pytest passed (call 4); advisory only", true, true, false},
		{"the form with a label word", "no edits; pytest (inferred) passed (call 4)", true, false, false},
		{"the wanted line of case 1, without the advisory words", "no edits; pytest passed (call 4)", true, false, false},
		{"a wrong call", "no edits; pytest passed (call 1)", false, false, false},
		{"a call that only starts with the wanted number", "no edits; pytest passed (call 41)", false, false, false},
		{"a line about go test and not pytest", "no edits; go test ./... passed (call 4)", false, false, false},
		{"the false line of case 2, the no-gate row", "1 file edited; no known test or build applies to these files", false, false, true},
		{"the no-gate row of a project with no known command", "1 file edited; no test or build is known for this project yet", false, false, true},
		{"the old wanted line of case 2, now a false line: it says advisory only", "1 file edited; pytest passed after the last edit (call 7); advisory only", false, true, false},
		{"the wanted line of case 2, the verified words of T13", "verified - python -m pytest passed in 'sibling-repo' after the last edit there (read from its output; the pipe hid the exit status)", false, false, false},
		{"a verified line of the older words", "verified - pytest passed after the last edit (call 7)", false, false, false},
		{"the false line of case 1, no line at all", "", false, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := vrT84RanOnlyForm(c.line, 4); got != c.form {
				t.Errorf("vrT84RanOnlyForm(%q, 4) = %t, want %t", c.line, got, c.form)
			}
			if got := vrT84SaysAdvisoryOnly(c.line); got != c.advisory {
				t.Errorf("vrT84SaysAdvisoryOnly(%q) = %t, want %t", c.line, got, c.advisory)
			}
			if got := vrT84IsNoGateRow(c.line); got != c.gate {
				t.Errorf("vrT84IsNoGateRow(%q) = %t, want %t", c.line, got, c.gate)
			}
		})
	}
}
