package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Row T83 (the table's line 360, joined by the pm; ruling 138 item 4): after an
// edit, each case is one hook payload fed through the post hook and then the
// Stop. The row is about a failure event that carries no exit code, because the
// call was interrupted, or ended with only a text, or never ran. The history
// column says any, so every case is judged under both histories.
//
//	1  a failure event, is_interrupt true, no exit head, on go build ./...
//	2  the same on pytest, with a one-line text
//	3  a failure event, is_interrupt false, no exit head, a one-line text, on
//	   go build ./...
//	4  the same on pytest
//	5  the same on make test
//	6  a denied call: a declaration and its closing terminal, no execution
//	7  is_interrupt true with an "Exit code 130" head, on go build ./...
//	8  is_interrupt true, the text holding pytest's failing summary
//
// What the table wants. Cases 1 to 5 and 7: the gate reads not known and no
// reader says the run failed. Case 4 also: the end line reads "pytest unknown:
// call N ended with no exit status and its output names no run". Case 6: the
// gate reads stale or absent and the end line says the check was not run after
// the last edit. Case 8: the gate reads red by failed_output. Each case asserts
// the gate's typed state and its reason and the line's words, and never a stored
// key alone (rulings 135 and 137).
//
// The row is derived and was not run: its last cell says cases 1, 2 and 6 hold,
// case 3 reads red by failed_exit and its line says go build failed, case 4
// reads unknown but its line says call N failed, case 5 reads red, case 7 reads
// red by failed_exit on purpose (the comment at internal/verify/gates.go:288-289),
// and case 8 reads red by failed_output. A FAIL at a head that has not changed
// those readings is a hit and no finding (ruling 138 item 5). My own read of
// f187d1a9 agrees, by these lines, each read in the tree: the failure branch of
// the post hook sets the outcome failed, copies is_interrupt, parses the code
// from the head only where the text starts "Exit code ", and turns the outcome
// to interrupted where is_interrupt is true (internal/hook/post.go:329-334 and
// exitCode at :558); failedByExit reads failed, or interrupted with a code that
// is not 0 (internal/verify/gates.go:299), so an interrupt with no code falls
// to lastOutcomeNotKnown and reads unknown (gates.go:156); a test-kind line that
// failed with a run that names nothing is questioned (resultOf, gates.go:342),
// which reads unknown, and a build or a delegate's line (make) is not, so it
// reads red; the end line words an unknown from "call N failed" where the
// record holds no code (internal/recap/wrapped.go:114, exitWords).
//
// At f23a49ef (commit B) the same read holds for every case, by these lines, each
// read in that tree: B adds two branches, resultOf's start-hidden row
// (internal/verify/gates.go:353) and exitIsRunners' start_shown clause
// (internal/verify/classify.go:161), and neither moves a case here. No case has a
// cd, so the hook shows where each runner starts and startHides is false for the
// go build and make lines (classify.go:186); the test-kind cases 2, 4 and 8 carry
// no exit code, so exitIsRunners is false for them at its nil-exit row (the
// clause at :161 needs an exit, and the next row returns false for none). The
// table's row order is lastQuestioned, lastFailed, lastOutcomeNotKnown
// (gates.go:154 to :156), and outcomeNotKnown (:384) holds for any outcome that
// is not ok, which an interrupt with no code is. So cases 3, 5 and 7 read red
// with failed_exit at B as at f187d1a9, and cases 1, 2 and 4 read unknown. Under
// "home established" a first-seen go build or make gate is not a turn gate, so
// the end line there is the established gate's and not the red one's: the line
// subtest of cases 3, 5 and 7 holds under that history and misses under none.
//
// What each field of a payload is, and who reads it. is_interrupt is read as a
// bool at internal/hook/post.go:103 (the field is :67). error is the head of the
// failure message (post.go:109-116), and its first line is the exit code's: the
// output reader drops the text up to the first newline on a failure event
// (internal/hook/gateoutput.go:150-151), so a one-line text gives a test run
// nothing to classify, and the summary of case 8 stands after a first line.
// duration_ms is read at post.go:106; 1000 is what vrFx.run sends.
//
// The limit of the row, said where the fixture is. post.go:64-67 holds only
// is_interrupt false, measured on 2.1.258; no payload of cases 1 to 5, 7 and 8
// is measured on 2.1.280 or later, and no Escape or denial payload is. The texts
// here are representative of a failure event, never a capture, and no byte check
// applies. Case 1 sends no error key at all (the table gives it no text); cases
// 2 to 5 send vrT83CutOff, one line with no newline and no word a gate parser
// reads; case 8 sends that line, a newline and pytest's failing summary; case 7
// sends the head alone. Case 6 is read as a Go project and go test ./..., which
// the row does not name: a denied call is the PreToolUse half of vrFx.run and
// nothing after it.
//
// The readers read here are the typed gate state and reason, and the end line.
// The post's regression-location note is not read: the note needs a gate that
// was green earlier, and the row names no earlier green run.
//
// vrFx.run and runNote send is_interrupt false in every call and an error only
// where vrCall.fail is set, and no committed row moves, so this file sends its
// own payloads (vrLandFailure, vrLandDenied) and leaves those two untouched.

const (
	// vrT83CutOff is the one-line text of cases 2 to 5 and the first line of
	// case 8: a failure message with no exit head.
	vrT83CutOff = "Shell command was cut off before it ended"
	// vrT83Exit130 is the head of case 7 and nothing else.
	vrT83Exit130 = "Exit code 130"
	vrT83GoBuild = "go build ./..."
	// vrT83PyEdit is the Python edit of the pytest cases, a source file the
	// pytest gate covers.
	vrT83PyEdit = "def add(a, b):\n    return b + a\n"
)

// vrFailPayload is what one failure event carries beyond the call itself:
// is_interrupt as a bool, and the error text, "" for an event with no error
// key.
type vrFailPayload struct {
	interrupt bool
	text      string
}

// vrFailBody is the JSON of one hook payload of this file's calls: the fields a
// real one carries beside the event's own, as vrFx.run builds them, for a Bash
// call in the home work tree.
func (x *vrFx) vrFailBody(session, id, event, command string, more map[string]any) []byte {
	x.t.Helper()
	body := map[string]any{"session_id": session, "tool_use_id": id, "prompt_id": x.prompt,
		"transcript_path": "/tmp/t.jsonl", "permission_mode": "default", "tool_name": "Bash", "cwd": x.cwd,
		"hook_event_name": event, "tool_input": lwBash(command)}
	for k, v := range more {
		body[k] = v
	}
	b, err := json.Marshal(body)
	if err != nil {
		x.t.Fatal(err)
	}
	return b
}

// vrLandFailure lands a Bash call that ended in a failure event carrying fp, at
// the fixed clock, one minute per hook event as vrFx.run does: PreToolUse, then
// the post hook's capture of the failure event. It returns the call's
// tool_use_id, the key a gate's last run is found by.
func (x *vrFx) vrLandFailure(session, command string, fp vrFailPayload) string {
	x.t.Helper()
	x.uses++
	id := fmt.Sprintf("toolu_%03d", x.uses)
	clock := func() time.Time { return x.now }
	h := hook.New(x.st, clock)
	h.Close(&hook.Signals{}, h.Capture(strings.NewReader(string(x.vrFailBody(session, id, "PreToolUse", command, map[string]any{"tool_response": map[string]any{"stdout": ""}})))))
	x.now = x.now.Add(time.Minute)
	more := map[string]any{"is_interrupt": fp.interrupt, "duration_ms": 1000}
	if fp.text != "" {
		more["error"] = fp.text
	}
	post := x.vrFailBody(session, id, hook.FailureEvent, command, more)
	if err := hook.NewPost(x.st, clock).Capture(strings.NewReader(string(post))); err != nil {
		x.t.Fatalf("post %s: %v", id, err)
	}
	x.now = x.now.Add(time.Minute)
	return id
}

// vrLandDenied lands a call the person denied: the PreToolUse half of vrFx.run,
// the declaration and the terminal that closes it, and no post hook at all. It
// returns the call's tool_use_id.
func (x *vrFx) vrLandDenied(session, command string) string {
	x.t.Helper()
	x.uses++
	id := fmt.Sprintf("toolu_%03d", x.uses)
	clock := func() time.Time { return x.now }
	h := hook.New(x.st, clock)
	h.Close(&hook.Signals{}, h.Capture(strings.NewReader(string(x.vrFailBody(session, id, "PreToolUse", command, map[string]any{"tool_response": map[string]any{"stdout": ""}})))))
	x.now = x.now.Add(2 * time.Minute)
	return id
}

// vrDeniedRecorded fails the row, as an arrangement, unless the run holds the
// call id as a declaration with a closing terminal and no execution (the
// store's Unexecuted and Unterminated), so a row about a denied call cannot
// pass on a call that was never recorded or that ran.
func vrDeniedRecorded(t *testing.T, x *vrFx, session, id string) {
	t.Helper()
	run, err := digest.ReadRun(x.st, session)
	if err != nil {
		t.Fatal(err)
	}
	has := func(ids []string) bool {
		for _, s := range ids {
			if s == id {
				return true
			}
		}
		return false
	}
	unexecuted, unterminated := has(run.Unexecuted()), has(run.Unterminated())
	t.Logf("the denied call %s: unexecuted=%v unterminated=%v (%d declarations, %d executions, %d terminals in the run)",
		id, unexecuted, unterminated, len(run.Declarations), len(run.Executions), len(run.Terminals))
	if !unexecuted || unterminated {
		t.Fatalf("arrangement: the denied call %s is not a declaration with a closing terminal and no execution (unexecuted %v, unterminated %v), so a row about a denied call would pass for nothing", id, unexecuted, unterminated)
	}
}

// vrGateWords names each gate of the Stop's snapshot with its kind, state and
// reason, for a miss. Never the last run, which holds pointers and which x.show
// has already logged.
func vrGateWords(v verify.StopView) string {
	parts := make([]string, 0, len(v.Snap.Gates))
	for _, g := range v.Snap.Gates {
		parts = append(parts, g.Gate+"/"+g.Kind+"/"+string(g.State)+"/"+string(g.Reason))
	}
	return strings.Join(parts, " ")
}

// vrGatesOfCall is the gates of the Stop's snapshot whose last run is the call
// id: the gates the call under test was judged by.
func vrGatesOfCall(v verify.StopView, id string) []verify.GateState {
	var out []verify.GateState
	for _, g := range v.Snap.Gates {
		if g.LastRun != nil && g.LastRun.ToolUseID == id {
			out = append(out, g)
		}
	}
	return out
}

// vrCallGatesAre fails the row unless the snapshot holds a gate whose last run
// is call id and every such gate reads want on its typed state. A snapshot where
// no gate took the call is a miss of the row, never a pass.
func vrCallGatesAre(t *testing.T, v verify.StopView, id string, want verify.State, line, what string) {
	t.Helper()
	gs := vrGatesOfCall(v, id)
	if len(gs) == 0 {
		t.Errorf("%s: no gate of the snapshot has call %s as its last run, want one reading %s (gates: %s); line:\n%s", what, id, want, vrGateWords(v), line)
		return
	}
	for _, g := range gs {
		if g.State != want {
			t.Errorf("%s: gate %s of call %s reads %s (reason %s), want %s; line:\n%s", what, g.Gate, id, g.State, g.Reason, want, line)
		}
	}
}

// vrCallGateReasonIs is vrCallGatesAre for the typed reason of the gate's row.
func vrCallGateReasonIs(t *testing.T, v verify.StopView, id string, want verify.Reason, line, what string) {
	t.Helper()
	gs := vrGatesOfCall(v, id)
	if len(gs) == 0 {
		t.Errorf("%s: no gate of the snapshot has call %s as its last run, want one with reason %s (gates: %s); line:\n%s", what, id, want, vrGateWords(v), line)
		return
	}
	for _, g := range gs {
		if g.Reason != want {
			t.Errorf("%s: gate %s of call %s has reason %s (state %s), want %s; line:\n%s", what, g.Gate, id, g.Reason, g.State, want, line)
		}
	}
}

// vrTestGatesStaleOrAbsent fails the row unless every test-kind gate of the
// snapshot (the inferred test gate counts as one) reads stale or absent on its
// typed state, and fails it where the snapshot holds no test gate.
func vrTestGatesStaleOrAbsent(t *testing.T, v verify.StopView, line, what string) {
	t.Helper()
	found := false
	for _, g := range v.Snap.Gates {
		if g.Kind != "test" && g.Gate != verify.InferredGateID {
			continue
		}
		found = true
		if g.State != verify.Stale && g.State != verify.Absent {
			t.Errorf("%s: test gate %s reads %s (reason %s), want stale or absent; line:\n%s", what, g.Gate, g.State, g.Reason, line)
		}
	}
	if !found {
		t.Errorf("%s: the snapshot holds no test gate (gates: %s); line:\n%s", what, vrGateWords(v), line)
	}
}

// vrNoExitStatusClaim reports whether line holds the words the table wants for
// a call that ended with no exit status and an output that names no run, in the
// form "<runner> unknown: call N ended with no exit status and its output names
// no run". It names the runner it is given and a call number.
func vrNoExitStatusClaim(line, runner string) bool {
	re := regexp.MustCompile(regexp.QuoteMeta(runner) + ` unknown: call [0-9]+ ended with no exit status and its output names no run`)
	return re.MatchString(line)
}

// vrNotRunAfterEditClaim reports whether line says the check was not run after
// the last edit: the inferred or named gate's form, "<gate> not run after the
// last edit", or the form with no gate to name, "no test or build run after the
// last edit" (internal/recap/value.go:518 and the line after it).
func vrNotRunAfterEditClaim(line string) bool {
	return strings.Contains(line, "not run after the last edit") ||
		strings.Contains(line, "no test or build run after the last edit")
}

// vrT83Land arranges the case's project under history h (a Python project and
// pytest where python is set, else the Go project), lands an edit, then the
// case's one failure event, and returns the Stop's reading, the end line and the
// call's tool_use_id. The calls and the gates are logged whole.
func vrT83Land(t *testing.T, h vrHistory, python bool, command string, fp vrFailPayload) (verify.StopView, string, string) {
	t.Helper()
	var x *vrFx
	if python {
		x = vrArranged(t, h)
		x.edit("s", x.file("app/core.py", vrT83PyEdit))
	} else {
		x = vrGoEdited(t, h)
	}
	id := x.vrLandFailure("s", command, fp)
	v, line := x.stop("s")
	x.show("s", v, line)
	vrHoldsGate(t, v)
	t.Logf("call %s: is_interrupt=%v error text %q", id, fp.interrupt, fp.text)
	return v, line, id
}

// vrT83NotKnown is what cases 1 to 5 and 7 want: the gate of the call reads not
// known with the reason outcome_unknown, no gate reads red, and the end line does
// not say that the runner failed or exited. Each subtest reads one thing.
func vrT83NotKnown(t *testing.T, v verify.StopView, line, id, runner, what string) {
	t.Helper()
	t.Run("gate-of-the-call-reads-unknown", func(t *testing.T) { vrCallGatesAre(t, v, id, verify.Unknown, line, what) })
	t.Run("gate-of-the-call-has-reason-outcome-unknown", func(t *testing.T) { vrCallGateReasonIs(t, v, id, verify.OutcomeUnknown, line, what) })
	t.Run("no-gate-reads-red", func(t *testing.T) { vrGateNotRed(t, v, line, what) })
	t.Run("end-line-does-not-say-the-run-failed", func(t *testing.T) { vrNoRunnerFailedLine(t, line, runner, what) })
}

// TestVR_T83_Case1_InterruptNoHeadNoTextGoBuild: an edit, then go build ./...
// ends in a failure event with is_interrupt true, no exit head and no error text
// (T83 case 1; derived, none run).
func TestVR_T83_Case1_InterruptNoHeadNoTextGoBuild(t *testing.T) {
	const what = "an edit, then go build ./... ending in a failure event with is_interrupt true and no error text"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line, id := vrT83Land(t, h, false, vrT83GoBuild, vrFailPayload{interrupt: true})
		vrT83NotKnown(t, v, line, id, "go build", what)
	})
}

// TestVR_T83_Case2_InterruptNoHeadOneLinePytest: the same on pytest, with a
// one-line text (T83 case 2).
func TestVR_T83_Case2_InterruptNoHeadOneLinePytest(t *testing.T) {
	const what = "an edit, then pytest ending in a failure event with is_interrupt true, no exit head and a one-line text"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line, id := vrT83Land(t, h, true, vrHomeCmd, vrFailPayload{interrupt: true, text: vrT83CutOff})
		vrT83NotKnown(t, v, line, id, "pytest", what)
	})
}

// TestVR_T83_Case3_NoInterruptNoHeadOneLineGoBuild: an edit, then go build ./...
// ends in a failure event with is_interrupt false, no exit head and a one-line
// text (T83 case 3). The pm's derived reading is red by failed_exit with the line
// "go build failed after the last edit": a hit, not a finding.
func TestVR_T83_Case3_NoInterruptNoHeadOneLineGoBuild(t *testing.T) {
	const what = "an edit, then go build ./... ending in a failure event with is_interrupt false, no exit head and a one-line text"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line, id := vrT83Land(t, h, false, vrT83GoBuild, vrFailPayload{text: vrT83CutOff})
		vrT83NotKnown(t, v, line, id, "go build", what)
	})
}

// TestVR_T83_Case4_NoInterruptNoHeadOneLinePytest: the same on pytest (T83 case
// 4). The gate reads not known, and the line reads "pytest unknown: call N ended
// with no exit status and its output names no run". The pm's derived reading is
// that the gate reads unknown and the line says "call N failed": the words
// subtest is the one that misses.
func TestVR_T83_Case4_NoInterruptNoHeadOneLinePytest(t *testing.T) {
	const what = "an edit, then pytest ending in a failure event with is_interrupt false, no exit head and a one-line text"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line, id := vrT83Land(t, h, true, vrHomeCmd, vrFailPayload{text: vrT83CutOff})
		vrT83NotKnown(t, v, line, id, "pytest", what)
		t.Run("end-line-reads-ended-with-no-exit-status", func(t *testing.T) {
			if !vrNoExitStatusClaim(line, "pytest") {
				t.Errorf("%s: the end line does not read %q; line:\n%s", what, "pytest unknown: call N ended with no exit status and its output names no run", line)
			}
		})
	})
}

// TestVR_T83_Case5_NoInterruptNoHeadOneLineMakeTest: the same on make test, in
// the Go project (T83 case 5; the pm's derived reading is red).
func TestVR_T83_Case5_NoInterruptNoHeadOneLineMakeTest(t *testing.T) {
	const what = "an edit, then make test ending in a failure event with is_interrupt false, no exit head and a one-line text"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line, id := vrT83Land(t, h, false, vrMakeTestLine, vrFailPayload{text: vrT83CutOff})
		vrT83NotKnown(t, v, line, id, "make", what)
	})
}

// TestVR_T83_Case6_DeniedCallNoExecution: an edit, then go test ./... is
// declared and closed with no execution, as a denied call is (T83 case 6). Every
// test gate reads stale or absent and the line says the check was not run after
// the last edit.
func TestVR_T83_Case6_DeniedCallNoExecution(t *testing.T) {
	const what = "an edit, then go test ./... denied: a declaration and its closing terminal and no execution"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoEdited(t, h)
		id := x.vrLandDenied("s", vrGoCmd)
		vrDeniedRecorded(t, x, "s", id)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrHoldsGate(t, v)
		t.Run("test-gates-read-stale-or-absent", func(t *testing.T) { vrTestGatesStaleOrAbsent(t, v, line, what) })
		t.Run("end-line-says-the-check-was-not-run-after-the-last-edit", func(t *testing.T) {
			if !vrNotRunAfterEditClaim(line) {
				t.Errorf("%s: the end line does not say the check was not run after the last edit; line:\n%s", what, line)
			}
		})
	})
}

// TestVR_T83_Case7_InterruptExit130GoBuild: an edit, then go build ./... ends in
// a failure event with is_interrupt true and an "Exit code 130" head (T83 case
// 7). The table wants not known; the pm's derived reading is red by failed_exit,
// on purpose by the comment at internal/verify/gates.go:288-289.
func TestVR_T83_Case7_InterruptExit130GoBuild(t *testing.T) {
	const what = "an edit, then go build ./... ending in a failure event with is_interrupt true and an Exit code 130 head"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line, id := vrT83Land(t, h, false, vrT83GoBuild, vrFailPayload{interrupt: true, text: vrT83Exit130})
		vrT83NotKnown(t, v, line, id, "go build", what)
	})
}

// TestVR_T83_Case8_InterruptPytestFailingSummary: an edit, then pytest ends in a
// failure event with is_interrupt true, no exit head, and a text whose later lines
// hold pytest's failing summary (T83 case 8). The gate of the call reads red, by
// failed_output.
func TestVR_T83_Case8_InterruptPytestFailingSummary(t *testing.T) {
	const what = "an edit, then pytest ending in a failure event with is_interrupt true and a text holding pytest's failing summary"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line, id := vrT83Land(t, h, true, vrHomeCmd, vrFailPayload{interrupt: true, text: vrT83CutOff + "\n" + vrFail})
		t.Run("gate-of-the-call-reads-red", func(t *testing.T) { vrCallGatesAre(t, v, id, verify.Red, line, what) })
		t.Run("gate-of-the-call-has-reason-failed-output", func(t *testing.T) { vrCallGateReasonIs(t, v, id, verify.FailedOutput, line, what) })
	})
}

// TestVR_LineCheckControl_InterruptWords is the control of vrNoExitStatusClaim
// and vrNotRunAfterEditClaim: a unit row on constant lines, with no fixture and no
// product call (ruling 138 item 3). For the first, the line the table's last cell
// says the product prints for case 4 ("call N failed") and the ruling 85 form that
// holds a code must not be taken for the wanted words; the wanted words must be;
// and the check names the runner it is given and needs a call number. For the
// second, the not-run lines the product printed in run 23 must be taken, and a
// pass line, a failed-run line and a hidden-status line must not be.
func TestVR_LineCheckControl_InterruptWords(t *testing.T) {
	t.Run("no-exit-status-words", func(t *testing.T) {
		cases := []struct {
			name   string
			line   string
			runner string
			want   bool
		}{
			{"wanted-words-are-taken", "rashomon: 1 file edited; pytest unknown: call 7 ended with no exit status and its output names no run.", "pytest", true},
			{"call-n-failed-words-are-not-taken", "rashomon: 1 file edited; pytest unknown: call 7 failed and its output names no run.", "pytest", false},
			{"ruling-85-form-with-a-code-is-not-taken", "rashomon: 1 file edited; pytest unknown: call 7 exited 1 and its output names no run.", "pytest", false},
			{"red-line-is-not-taken", "rashomon: 1 file edited; pytest failed after the last edit (call 7).", "pytest", false},
			{"another-runner-is-not-taken", "rashomon: 1 file edited; pytest unknown: call 7 ended with no exit status and its output names no run.", "go test", false},
			{"a-line-with-no-call-number-is-not-taken", "rashomon: 1 file edited; pytest unknown: call ended with no exit status and its output names no run.", "pytest", false},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				if got := vrNoExitStatusClaim(c.line, c.runner); got != c.want {
					t.Errorf("vrNoExitStatusClaim(%q, %q) = %v, want %v", c.line, c.runner, got, c.want)
				}
			})
		}
	})
	t.Run("not-run-after-the-last-edit-words", func(t *testing.T) {
		cases := []struct {
			name string
			line string
			want bool
		}{
			{"named-gate-form-printed-in-run-23-is-taken", "rashomon: 1 file edited, go test not run after the last edit.", true},
			{"inferred-gate-form-printed-in-run-23-is-taken", "rashomon: 1 file edited, go test (inferred) not run after the last edit.", true},
			{"no-gate-form-is-taken", "rashomon: 1 file edited, no test or build run after the last edit.", true},
			{"pass-line-is-not-taken", "rashomon: verified - go test passed after the last edit.", false},
			{"failed-run-line-is-not-taken", "rashomon: 1 file edited; go test failed after the last edit (call 4).", false},
			{"hidden-status-line-is-not-taken", "rashomon: ruff check ran after the last edit; its exit status was hidden by its line (call 7).", false},
			{"an-empty-line-is-not-taken", "", false},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				if got := vrNotRunAfterEditClaim(c.line); got != c.want {
					t.Errorf("vrNotRunAfterEditClaim(%q) = %v, want %v", c.line, got, c.want)
				}
			})
		}
	})
}
