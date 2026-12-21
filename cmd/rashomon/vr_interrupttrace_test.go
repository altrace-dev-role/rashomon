package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/harness"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Row T88 (the table line 365; the pm rulings 153 and 156 to 159, and ruling 211
// item 5): after an edit, each case is one hook payload fed through the post hook
// and then the Stop, and the report is built from the same record. The row is
// about a call that a signal ended, so every payload carries is_interrupt true,
// but the twins of cases 10 and 11 and the exits of case 12. The history column
// says any, so every case is judged under both histories.
//
//	1  T83 case 8: pytest, a failure event with is_interrupt true, the text
//	   holding pytest failing summary
//	2  control, T83 case 2: the same interrupt on pytest with a one-line text
//	3  make test interrupted, the text holding go test failing summary
//	4  control: make test interrupted, the text holding go test passing summary
//	5  make test interrupted, the text holding a go test fail line, no summary
//	6  a bare go test interrupted, the text only signal: interrupt and the
//	   package FAIL line
//	7  the same with a --- FAIL line before the trace
//	8  make test interrupted, one package ok line and another package trace
//	9  the go line Test killed, ran too long, before the trace
//	10 an interrupted go test whose text holds a [build failed] line and no
//	   --- FAIL line, and its twin outside an interrupt
//	11 the same with [setup failed]
//	12 a table over the stated limits: cargo, yarn, pnpm, jest, vitest and
//	   pytest --pdb on an interrupted call, and the exits 124, 137 and 143 of T86
//
// What the table wants. Case 1: the gate reads red by failed_output, the end line
// reads pytest failed after the last edit (call N), the report test section
// counts the run as failed, and the timeline word for the call is interrupted.
// Case 2: the gate reads not known, the end line reads pytest ran after the last
// edit (call N); its result is not in the record, and the test section counts no
// run. Case 3: the gate reads red, the line names the run failed, and the test
// section counts one run, failed and not wrapped: make test is a gate run, which
// the report counts as one, so the interrupt leaves its wrapped count at 0 as
// the same call outside an interrupt has it (the control beside case 3).
// Cases 4 and 5: not known, the line
// never says the run failed, no run counted. Case 6: not known with the reason
// interrupt_trace, the line takes the T83 not-known form, no run counted, and the
// agent is never told the run failed. Case 7: red at each reader, counted failed.
// Case 8: not known, never passed. Case 9: red. Cases 10 and 11: not known with
// the reason interrupt_trace, and their twins red. Case 12: each entry reads
// as today, a stated limit: red; for yarn and pnpm, whose call the inferred
// test gate also takes, that gate reads not known with the reason
// outcome_unknown. Each case asserts the gate typed state and
// reason, the end line words and the test section counts, never a stored key
// alone (rulings 137, 152 and 153); the one stored key read, in case 12, is a
// diagnostic that is labelled so.
//
// The row is derived and was not run. Cases that miss at a head without the
// implementation session T88 product commit are read by missing piece: the
// counts of cases 1, 3, 7 and 9 need the report to count an interrupted failing
// summary (ruling 153 item 4), and the gates of cases 6, 10 and 11 and the
// words of the end line need the reason interrupt_trace and the trace reading of
// rulings 157 to 159. A miss there is not counted as a pass, and no case is
// weakened to fit a head. Three wants were set again after the first run, at
// the head and with the T88 patch alike (12-11): the counts of cases 6 to 11
// (the prior green run is in the report before the case's call lands), the
// wrapped count of case 3, and the yarn and pnpm entries of case 12. Each is
// what code outside an interrupt, or the head, gives; the product was not
// weakened.
//
// The two arrangements. Cases 1 to 5 and 12 follow T83: an edit, then the
// failure event (vrT88Land). Cases 6 to 11 also read what the hook tells the
// agent, so they follow T60 case 5 (vrT88LandHook): an earlier green run of the
// same command, an edit, then the failure event through the post hook and its
// steer step, so the gate, the line, the report and the hook all read one
// record. The report counts every run of a session, so the prior green run is
// in its test section before the case's call lands: the counts of cases 6 to 11
// are asked as the call's own share on top of it (vrT88CountsAfterPrior). What
// the hook tells the agent is the regression-location note and nothing wider
// (vrHasRegressionNote). A leaf that wants the note absent needs a
// control that prints it, a real regression of the same command shape outside an
// interrupt: without that control the leaf would pass for nothing (the
// vrSeamCarriesTheNote reasoning), so a silent control fails the leaf as an
// arrangement. Cases 10 and 11 use their own twin as that control. Case 12 reads
// the gate alone, because the row names no want for the hook on a stated limit.
//
// What is not derived and is left to a run: whether a gate takes make test, and
// whether the control prints the note for it, under the history where go test is
// the established command; whether a gate takes each command of case 12; and
// whether a bare interrupted go test words its red line as failed after the last
// edit.
//
// The limit of the row, said where the fixture is. post.go holds only
// is_interrupt false as measured, on 2.1.258; no interrupt payload here is a
// capture from 2.1.280 or later. The texts are representative of a failure
// event, never a capture, and no byte check applies. Every text is one head
// line, then a newline, then the body, because the failure event reader drops
// the text up to the first newline (internal/hook/gateoutput.go:150-151).

const (
	// vrT88Trace is the stored reason word of ruling 158, written only where the
	// hook read is_interrupt true. It is not a constant of the verify package at
	// the tree this file was written against.
	vrT88Trace verify.Reason = "interrupt_trace"

	// The bodies of the cases: what a failure event carries after its head line.
	vrT88TraceA    = "signal: interrupt\nFAIL\t" + vrGoPkg + "\t0.512s\n"
	vrT88TraceB    = "signal: interrupt\nFAIL\t" + vrGoPkgB + "\t0.512s\n"
	vrT88FailLine  = "--- FAIL: TestNew (0.00s)\n    b_test.go:7: got 2, want 3\n"
	vrT88Killed    = "*** Test killed with quit: ran too long (10m0s).\n"
	vrT88BuildBody = "# " + vrGoPkg + "\na/a.go:3:9: undefined: G\nFAIL\t" + vrGoPkg + " [build failed]\n"
	vrT88SetupBody = "a/a.go:3:8: package nosuch is not in std\nFAIL\t" + vrGoPkg + " [setup failed]\n"

	// The bodies of case 12, one program own words each.
	vrT88CargoBody  = "error: test failed, to rerun pass `--lib`\n\nCaused by:\n  process did not exit successfully: `/t/deps/m-1a2b` (signal: 2, SIGINT: interrupt)\n"
	vrT88YarnBody   = "error Command failed with exit code 130.\ninfo Visit https://yarnpkg.com/en/docs/cli/run for documentation about this command.\n"
	vrT88PnpmBody   = "ERR_PNPM_RECURSIVE_RUN_FIRST_FAIL pkg test: `jest`\nCommand was killed with SIGINT (Interrupt): jest\n"
	vrT88JestBody   = "Tests:       1 failed, 3 passed, 4 total\nTest Suites: 1 failed, 1 total\n"
	vrT88VitestBody = " Test Files  1 failed (1)\n      Tests  1 failed | 3 passed (4)\n"
	vrT88PdbBody    = "KeyboardInterrupt\n" + vrFail
	vrT88TermBody   = "signal: terminated\nFAIL\t" + vrGoPkg + "\t60.003s\n"
	vrT88KillBody   = "signal: killed\nFAIL\t" + vrGoPkg + "\t60.003s\n"
)

// vrT88Text is the text of an interrupt payload: the cut-off head line that
// T83 uses, a newline, then body. The failure event reader drops the head, so
// body is what a gate reads.
func vrT88Text(body string) string { return vrT83CutOff + "\n" + body }

// vrT88Report is what the report says of one call: the four counts of its test
// section and the timeline words of the call.
type vrT88Report struct {
	runs, ok, failed, wrapped int
	group, outcome            string
}

// vrT88Fetch builds the report of session s as the report command does, from
// the store the fixture recorded into, and reads the test section counts and
// the timeline row of call id. It returns the reason in words where it cannot,
// so a leaf ends alone and the others still read. A report with no test section
// is an arrangement failure: a 0 there was measured, and an absent block is a
// different fact.
func vrT88Fetch(id string) (*vrT88Report, string) {
	var o, e bytes.Buffer
	if code := run([]string{"report", "--json", "--session", "s"}, strings.NewReader(""), &o, &e); code != 0 {
		return nil, fmt.Sprintf("arrangement: report --json exit %d: %s", code, e.String())
	}
	var doc struct {
		Sessions []struct {
			TestRuns *struct {
				Runs    int `json:"runs"`
				OK      int `json:"ok"`
				Failed  int `json:"failed"`
				Wrapped int `json:"wrapped"`
			} `json:"test_runs"`
			Timeline struct {
				Calls []struct {
					ToolUseID string `json:"tool_use_id"`
					Group     string `json:"group"`
					Outcome   string `json:"outcome"`
				} `json:"calls"`
			} `json:"timeline"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(o.Bytes(), &doc); err != nil {
		return nil, "arrangement: the report json does not read: " + err.Error()
	}
	if len(doc.Sessions) != 1 {
		return nil, fmt.Sprintf("arrangement: the report holds %d sessions, want 1", len(doc.Sessions))
	}
	s := doc.Sessions[0]
	if s.TestRuns == nil {
		return nil, "arrangement: the report has no test section (test_runs is null), so a count of 0 could not be told from an absent block"
	}
	for _, c := range s.Timeline.Calls {
		if c.ToolUseID == id {
			return &vrT88Report{runs: s.TestRuns.Runs, ok: s.TestRuns.OK, failed: s.TestRuns.Failed,
				wrapped: s.TestRuns.Wrapped, group: c.Group, outcome: c.Outcome}, ""
		}
	}
	return nil, "arrangement: call " + id + " is not a row of the report timeline"
}

// vrT88Landed is one landed case: the Stop reading and the end line, the call
// id, the bytes the post printed (nil where the case does not take the post),
// and the report of the same record, fetched when the case landed because the
// store location is read from the process environment and the next fixture
// replaces it.
type vrT88Landed struct {
	x      *vrFx
	v      verify.StopView
	line   string
	id     string
	post   []byte
	rep    *vrT88Report
	repWhy string
}

// vrT88Finish reads a landed call: the Stop, the end line, the report. The
// calls and the gates are logged whole.
func vrT88Finish(t *testing.T, x *vrFx, id string, post []byte, fp vrFailPayload) *vrT88Landed {
	t.Helper()
	v, line := x.stop("s")
	x.show("s", v, line)
	vrHoldsGate(t, v)
	l := &vrT88Landed{x: x, v: v, line: line, id: id, post: post}
	l.rep, l.repWhy = vrT88Fetch(id)
	t.Logf("call %s: is_interrupt=%v error text %q", id, fp.interrupt, fp.text)
	if l.rep != nil {
		t.Logf("report: runs=%d ok=%d failed=%d wrapped=%d; the call reads group %s outcome %s",
			l.rep.runs, l.rep.ok, l.rep.failed, l.rep.wrapped, l.rep.group, l.rep.outcome)
	} else {
		t.Logf("report: %s", l.repWhy)
	}
	return l
}

// vrT88Land is the arrangement of cases 1 to 5 and 12, as T83 lands a case: the
// project of the case under history h (Python and pytest where python is set,
// else the Go project), an edit, then the one failure event.
func vrT88Land(t *testing.T, h vrHistory, python bool, command string, fp vrFailPayload) *vrT88Landed {
	t.Helper()
	var x *vrFx
	if python {
		x = vrArranged(t, h)
		x.edit("s", x.file("app/core.py", vrT83PyEdit))
	} else {
		x = vrGoEdited(t, h)
	}
	id := x.vrLandFailure("s", command, fp)
	return vrT88Finish(t, x, id, nil, fp)
}

// vrT88Prior is the arrangement of the post rows in the Go project under h: an
// earlier green run of command, then an edit. A failure of command after it is
// a real regression of that command.
func vrT88Prior(t *testing.T, h vrHistory, command string) *vrFx {
	t.Helper()
	vrNoteEnv(t)
	x := vrGoArranged(t, h)
	x.bash("s", command, vrGoPass)
	x.edit("s", x.file("a/b_test.go", vrGoSelfBody))
	return x
}

// vrT88Post lands a Bash call that ended in a failure event carrying fp, as
// runNote lands one and with is_interrupt as fp says (runNote sends false
// always): the PreToolUse capture, the failure event through the post hook, the
// flush, and the steer step for a Claude Code CLI session. It returns the call
// id and the bytes the post printed, the note the person and the model are
// shown, nil where the call raised none.
func (x *vrFx) vrT88Post(session, command string, fp vrFailPayload) (string, []byte) {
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
	body := x.vrFailBody(session, id, hook.FailureEvent, command, more)
	p := hook.NewPost(x.st, clock)
	captureErr := p.Capture(strings.NewReader(string(body)))
	p.Close(&hook.Signals{}, captureErr)
	if captureErr != nil {
		x.t.Fatalf("post %s: %v", id, captureErr)
	}
	if err := p.Flush(); err != nil {
		x.t.Fatalf("flush %s: %v", id, err)
	}
	out := p.Steer(steerEnv(harness.Identity{ID: harness.ClaudeCode, Surface: harness.SurfaceCLI}, x.now, x.st.Root()))
	x.now = x.now.Add(time.Minute)
	return id, out
}

// vrT88LandHook is the arrangement of cases 6 to 11: the prior green run of
// command, an edit, the failure event through the post hook, then the Stop and
// the report of the same record.
func vrT88LandHook(t *testing.T, h vrHistory, command string, fp vrFailPayload) *vrT88Landed {
	t.Helper()
	x := vrT88Prior(t, h, command)
	id, post := x.vrT88Post("s", command, fp)
	return vrT88Finish(t, x, id, post, fp)
}

// vrT88Control lands a real regression of command outside an interrupt, in the
// arrangement of vrT88LandHook, and reports whether its post printed the
// regression note. It lands before the case it controls, so the case fixture is
// the one the process environment names when the report is built.
func vrT88Control(t *testing.T, h vrHistory, command, output string) bool {
	t.Helper()
	x := vrT88Prior(t, h, command)
	_, post := x.vrT88Post("s", command, vrFailPayload{text: "Exit code 1\n" + output})
	got := vrHasRegressionNote(post)
	t.Logf("control, a real regression of %q outside an interrupt: the post prints %q (note %v)", command, string(post), got)
	return got
}

// vrT88Gate fails the row unless the gate of the call reads state on its typed
// state and, where reason is not empty, holds that typed reason.
func vrT88Gate(t *testing.T, l *vrT88Landed, state verify.State, reason verify.Reason, what string) {
	t.Helper()
	t.Run("gate-of-the-call-reads-"+string(state), func(t *testing.T) {
		vrCallGatesAre(t, l.v, l.id, state, l.line, what)
	})
	if reason != "" {
		t.Run("gate-of-the-call-has-reason-"+strings.ReplaceAll(string(reason), "_", "-"), func(t *testing.T) {
			vrCallGateReasonIs(t, l.v, l.id, reason, l.line, what)
		})
	}
}

// vrT88GateSide is vrT88Gate over one side of the inferred test gate, for a
// call that gate also takes: inferred true reads that gate alone, false reads
// the gates learned from the call. The leaf names carry the side.
func vrT88GateSide(t *testing.T, l *vrT88Landed, inferred bool, state verify.State, reason verify.Reason, what string) {
	t.Helper()
	side, word := "gate-of-the-call", "gate"
	if inferred {
		side, word = "inferred-test-gate", "inferred test gate"
	}
	var gs []verify.GateState
	for _, g := range vrGatesOfCall(l.v, l.id) {
		if (g.Gate == verify.InferredGateID) == inferred {
			gs = append(gs, g)
		}
	}
	t.Run(side+"-reads-"+string(state), func(t *testing.T) {
		if len(gs) == 0 {
			t.Errorf("%s: no %s has call %s as its last run, want one reading %s (gates: %s); line:\n%s", what, word, l.id, state, vrGateWords(l.v), l.line)
		}
		for _, g := range gs {
			if g.State != state {
				t.Errorf("%s: %s %s of call %s reads %s (reason %s), want %s; line:\n%s", what, word, g.Gate, l.id, g.State, g.Reason, state, l.line)
			}
		}
	})
	if reason != "" {
		t.Run(side+"-has-reason-"+strings.ReplaceAll(string(reason), "_", "-"), func(t *testing.T) {
			if len(gs) == 0 {
				t.Errorf("%s: no %s has call %s as its last run, want one with reason %s (gates: %s); line:\n%s", what, word, l.id, reason, vrGateWords(l.v), l.line)
			}
			for _, g := range gs {
				if g.Reason != reason {
					t.Errorf("%s: %s %s of call %s has reason %s (state %s), want %s; line:\n%s", what, word, g.Gate, l.id, g.Reason, g.State, reason, l.line)
				}
			}
		})
	}
}

// vrT88NotKnown is what a not known case wants of the Stop: the gate of the
// call reads not known (with reason where one is named), no gate reads red, and
// the end line says neither that a run failed nor that the work is verified.
func vrT88NotKnown(t *testing.T, l *vrT88Landed, reason verify.Reason, what string) {
	t.Helper()
	vrT88Gate(t, l, verify.Unknown, reason, what)
	t.Run("no-gate-reads-red", func(t *testing.T) { vrGateNotRed(t, l.v, l.line, what) })
	t.Run("end-line-does-not-say-the-run-failed", func(t *testing.T) { vrNoFailedRunLine(t, l.line, what) })
	t.Run("end-line-does-not-say-verified", func(t *testing.T) { vrNotVerified(t, l.line, what) })
}

// vrT88LineHas is a leaf on the end line: holds is the result of one of the
// line checks below, and words is what the table wants the line to read.
func vrT88LineHas(t *testing.T, l *vrT88Landed, name, words string, holds bool, what string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		if !holds {
			t.Errorf("%s: the end line does not read %q; line:\n%s", what, words, l.line)
		}
	})
}

// vrT88Counts fails the row unless the four counts of the report test section
// are the ones wanted. The report was built from the same record as the Stop.
func vrT88Counts(t *testing.T, l *vrT88Landed, runs, ok, failed, wrapped int, what string) {
	t.Helper()
	t.Run("report-test-section-counts", func(t *testing.T) {
		if l.rep == nil {
			t.Fatalf("%s: %s", what, l.repWhy)
		}
		r := l.rep
		if r.runs != runs || r.ok != ok || r.failed != failed || r.wrapped != wrapped {
			t.Errorf("%s: the report test section counts runs %d, ok %d, failed %d, wrapped %d; want runs %d, ok %d, failed %d, wrapped %d",
				what, r.runs, r.ok, r.failed, r.wrapped, runs, ok, failed, wrapped)
		}
	})
}

// vrT88PriorRuns and vrT88PriorOK are what vrT88Prior puts in the report test
// section before a case's call lands: its one earlier green run of the command,
// a run and an ok.
const (
	vrT88PriorRuns = 1
	vrT88PriorOK   = 1
)

// vrT88CountsAfterPrior is vrT88Counts for a case landed on vrT88Prior (cases 6
// to 11, and the twins of 10 and 11): runs, ok, failed and wrapped are the
// call's own share, and the prior green run is added in this one place. The
// report counts every run of a session, not the last call's alone
// (internal/report/testbending_test.go, masked_test.go and rh6_test.go pin
// it), and the twin outside an interrupt shows the sum: plain code with no
// interrupt in it reads runs 2, ok 1, failed 1 at the head and with the T88
// patch alike, its own share (1, 0, 1, 0) and the prior green run (1, 1). A
// want that code outside an interrupt cannot meet is a want error, not a
// product one.
func vrT88CountsAfterPrior(t *testing.T, l *vrT88Landed, runs, ok, failed, wrapped int, what string) {
	t.Helper()
	vrT88Counts(t, l, runs+vrT88PriorRuns, ok+vrT88PriorOK, failed, wrapped, what)
}

// vrT88Group fails the row unless the timeline word of the call is want.
func vrT88Group(t *testing.T, l *vrT88Landed, want, what string) {
	t.Helper()
	t.Run("report-timeline-word-for-the-call-is-"+want, func(t *testing.T) {
		if l.rep == nil {
			t.Fatalf("%s: %s", what, l.repWhy)
		}
		if l.rep.group != want {
			t.Errorf("%s: the report timeline reads the call as %q (outcome %q), want %q", what, l.rep.group, l.rep.outcome, want)
		}
	})
}

// vrT88Told fails the row unless the post of the call carries the regression
// note exactly where want says so. control is whether a real regression of the
// same command shape printed the note in this seam: where it did not, no leaf
// about the note can be judged, so it is an arrangement failure.
func vrT88Told(t *testing.T, l *vrT88Landed, want, control bool, what string) {
	t.Helper()
	t.Logf("the post of the call prints %q", string(l.post))
	name := "agent-is-told-the-run-failed"
	if !want {
		name = "agent-is-not-told-the-run-failed"
	}
	t.Run(name, func(t *testing.T) {
		if !control {
			t.Fatalf("arrangement: the seam printed no regression note for a real regression of this command shape, so a leaf about the note would pass for nothing; the post of the case printed:\n%s", l.post)
		}
		if got := vrHasRegressionNote(l.post); got != want {
			t.Errorf("%s: the post of the call carries a regression note: %v, want %v; it printed:\n%s", what, got, want, l.post)
		}
	})
}

// vrT88FailedAfterEdit reports whether line holds the red clause of the table
// for runner: "<runner> failed after the last edit (call N)".
func vrT88FailedAfterEdit(line, runner string) bool {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(runner) + ` failed after the last edit \(call [0-9]+\)`).MatchString(line)
}

// vrT88ResultNotInRecord reports whether line holds the not known clause of the
// table for runner: "<runner> ran after the last edit (call N); its result is
// not in the record".
func vrT88ResultNotInRecord(line, runner string) bool {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(runner) + ` ran after the last edit \(call [0-9]+\); its result is not in the record`).MatchString(line)
}

// TestVR_T88_Case1_InterruptPytestFailingSummary: an edit, then pytest ends in a
// failure event with is_interrupt true, its text holding pytest failing summary
// (T88 case 1, the payload of T83 case 8). The gate reads red by failed_output,
// the line reads pytest failed after the last edit, the report counts the run
// failed, and the timeline word for the call is interrupted.
func TestVR_T88_Case1_InterruptPytestFailingSummary(t *testing.T) {
	const what = "an edit, then pytest ending in a failure event with is_interrupt true and a text holding the failing summary"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		l := vrT88Land(t, h, true, vrHomeCmd, vrFailPayload{interrupt: true, text: vrT88Text(vrFail)})
		vrT88Gate(t, l, verify.Red, verify.FailedOutput, what)
		vrT88LineHas(t, l, "end-line-reads-pytest-failed-after-the-last-edit", "pytest failed after the last edit (call N)", vrT88FailedAfterEdit(l.line, "pytest"), what)
		vrT88Counts(t, l, 1, 0, 1, 0, what)
		vrT88Group(t, l, "interrupted", what)
	})
}

// TestVR_T88_Case2_InterruptPytestOneLine: the control, the same interrupt on
// pytest with a one-line text and no summary (T88 case 2, the payload of T83
// case 2). The gate reads not known, the line reads pytest ran after the last
// edit (call N); its result is not in the record, and the report counts no run.
func TestVR_T88_Case2_InterruptPytestOneLine(t *testing.T) {
	const what = "an edit, then pytest ending in a failure event with is_interrupt true and a one-line text"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		l := vrT88Land(t, h, true, vrHomeCmd, vrFailPayload{interrupt: true, text: vrT83CutOff})
		vrT88NotKnown(t, l, verify.OutcomeUnknown, what)
		vrT88LineHas(t, l, "end-line-reads-pytest-ran-its-result-is-not-in-the-record", "pytest ran after the last edit (call N); its result is not in the record", vrT88ResultNotInRecord(l.line, "pytest"), what)
		vrT88Counts(t, l, 0, 0, 0, 0, what)
	})
}

// TestVR_T88_Case3_InterruptMakeTestFailingSummary: an edit, then make test ends
// in a failure event with is_interrupt true, its text holding go test failing
// summary (T88 case 3). The gate reads red, the line names the run failed, and
// the report counts one run, failed and not wrapped (ruling 153 item 4, its
// part (b) corrected). Ruling 153 item 4(b) said the run is counted wrapped,
// "derived, none run"; that was false for make test. make test is a test
// verb's gate run (shape.WrapperRun is false for it), and the report counts a
// wrapped run only for a call that is no gate run (countWrapped, from
// buildTestRuns), so its wrapped count is 0 here as outside an interrupt (the
// control below). A want of 1 only under an interrupt would make the person's
// count depend on the interrupt.
func TestVR_T88_Case3_InterruptMakeTestFailingSummary(t *testing.T) {
	const what = "an edit, then make test ending in a failure event with is_interrupt true and a text holding go test failing summary"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		l := vrT88Land(t, h, false, vrMakeTestLine, vrFailPayload{interrupt: true, text: vrT88Text(vrGoFail)})
		vrT88Gate(t, l, verify.Red, "", what)
		t.Run("end-line-names-the-run-failed", func(t *testing.T) { vrFailureNamed(t, l.line, what) })
		vrT88Counts(t, l, 1, 0, 1, 0, what)
	})
}

// TestVR_T88_Case3Control_MakeTestFailingSummaryOutsideAnInterrupt: the control
// of case 3, the same make test with the same go test failing summary in its
// text, in a failure event with is_interrupt false (exit code 1). The gate
// reads red and the report counts one run, failed, not wrapped. No test pinned
// a make test with a failing summary at a wrapped count of 0 before this row:
// the nearest, TestWR1_AWrappedRunIsFoundByItsOutput (make test, go green),
// pins a passing summary. It shows the 0 of case 3 is the count the report
// gives make test, which no interrupt took away, and tells it from a script
// that runs go test, which is wrapped (the same table, script, go red).
func TestVR_T88_Case3Control_MakeTestFailingSummaryOutsideAnInterrupt(t *testing.T) {
	const what = "an edit, then make test ending in a failure event with is_interrupt false and a text holding go test failing summary"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		l := vrT88Land(t, h, false, vrMakeTestLine, vrFailPayload{text: "Exit code 1\n" + vrGoFail})
		vrT88Gate(t, l, verify.Red, "", what)
		vrT88Counts(t, l, 1, 0, 1, 0, what)
	})
}

// TestVR_T88_Case4_InterruptMakeTestPassingSummary: the control, the same make
// test interrupt with go test passing summary in its text (T88 case 4). The gate
// reads not known, the line never says the run failed, and no run is counted.
func TestVR_T88_Case4_InterruptMakeTestPassingSummary(t *testing.T) {
	const what = "an edit, then make test ending in a failure event with is_interrupt true and a text holding go test passing summary"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		l := vrT88Land(t, h, false, vrMakeTestLine, vrFailPayload{interrupt: true, text: vrT88Text(vrGoPass)})
		vrT88NotKnown(t, l, "", what)
		vrT88Counts(t, l, 0, 0, 0, 0, what)
	})
}

// TestVR_T88_Case5_InterruptMakeTestFailLineOnly: an edit, then make test ends in
// a failure event with is_interrupt true, its text holding a go test fail line
// and no summary (T88 case 5, ruling 153). The gate reads not known, the line
// never says the run failed, and no run is counted.
func TestVR_T88_Case5_InterruptMakeTestFailLineOnly(t *testing.T) {
	const what = "an edit, then make test ending in a failure event with is_interrupt true and a text holding a go test fail line and no summary"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		l := vrT88Land(t, h, false, vrMakeTestLine, vrFailPayload{interrupt: true, text: vrT88Text(vrT88FailLine)})
		vrT88NotKnown(t, l, "", what)
		vrT88Counts(t, l, 0, 0, 0, 0, what)
	})
}

// TestVR_T88_Case6_BareGoTestInterruptTrace: after a green run and an edit, a
// bare go test ./... ends in a failure event with is_interrupt true, its text
// only go signal: interrupt and the package FAIL line (T88 case 6). The gate
// reads not known with the reason interrupt_trace, the line takes the T83 form,
// no run is counted, and the agent is never told the run failed.
func TestVR_T88_Case6_BareGoTestInterruptTrace(t *testing.T) {
	const what = "a green go test ./..., an edit, then go test ./... interrupted with only go signal line and the package FAIL line"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		control := vrT88Control(t, h, vrGoCmd, vrGoFail)
		l := vrT88LandHook(t, h, vrGoCmd, vrFailPayload{interrupt: true, text: vrT88Text(vrT88TraceA)})
		vrT88NotKnown(t, l, vrT88Trace, what)
		vrT88LineHas(t, l, "end-line-reads-go-test-ran-its-result-is-not-in-the-record", "go test ran after the last edit (call N); its result is not in the record", vrT88ResultNotInRecord(l.line, "go test"), what)
		vrT88CountsAfterPrior(t, l, 0, 0, 0, 0, what)
		vrT88Told(t, l, false, control, what)
	})
}

// TestVR_T88_Case7_BareGoTestFailLineBeforeTrace: the same with a --- FAIL line
// before the trace (T88 case 7, ruling 157). Red at each reader: the gate, the
// line, the report (counted failed, not wrapped) and the hook.
func TestVR_T88_Case7_BareGoTestFailLineBeforeTrace(t *testing.T) {
	const what = "a green go test ./..., an edit, then go test ./... interrupted with a --- FAIL line before the trace"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		control := vrT88Control(t, h, vrGoCmd, vrGoFail)
		l := vrT88LandHook(t, h, vrGoCmd, vrFailPayload{interrupt: true, text: vrT88Text(vrT88FailLine + vrT88TraceA)})
		vrT88Gate(t, l, verify.Red, "", what)
		t.Run("end-line-names-the-run-failed", func(t *testing.T) { vrFailureNamed(t, l.line, what) })
		vrT88CountsAfterPrior(t, l, 1, 0, 1, 0, what)
		vrT88Told(t, l, true, control, what)
	})
}

// TestVR_T88_Case8_MakeTestOnePackageOkOtherTrace: after a green make test and
// an edit, make test ends in a failure event with is_interrupt true, its text
// holding one package ok line and another package trace (T88 case 8, ruling
// 157). The gate reads not known and never passed, no run is counted, and the
// agent is never told the run failed. The row names no reason for it.
func TestVR_T88_Case8_MakeTestOnePackageOkOtherTrace(t *testing.T) {
	const what = "a green make test, an edit, then make test interrupted with one package ok line and another package trace"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		control := vrT88Control(t, h, vrMakeTestLine, vrGoFail+vrMakeTestFail)
		l := vrT88LandHook(t, h, vrMakeTestLine, vrFailPayload{interrupt: true, text: vrT88Text(vrGoPass + vrT88TraceB)})
		vrT88NotKnown(t, l, "", what)
		vrT88CountsAfterPrior(t, l, 0, 0, 0, 0, what)
		vrT88Told(t, l, false, control, what)
	})
}

// TestVR_T88_Case9_BareGoTestKilledRanTooLong: the go line Test killed, ran too
// long, before the trace (T88 case 9, ruling 157). The gate reads red, the line
// names the run failed, the report counts it failed, and the agent is told. The
// go row has no pattern for the killed line, so today the gate reads red only
// through the package FAIL line of the trace.
func TestVR_T88_Case9_BareGoTestKilledRanTooLong(t *testing.T) {
	const what = "a green go test ./..., an edit, then go test ./... interrupted with the Test killed line before the trace"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		control := vrT88Control(t, h, vrGoCmd, vrGoFail)
		l := vrT88LandHook(t, h, vrGoCmd, vrFailPayload{interrupt: true, text: vrT88Text(vrT88Killed + vrT88TraceA)})
		vrT88Gate(t, l, verify.Red, "", what)
		t.Run("end-line-names-the-run-failed", func(t *testing.T) { vrFailureNamed(t, l.line, what) })
		vrT88CountsAfterPrior(t, l, 1, 0, 1, 0, what)
		vrT88Told(t, l, true, control, what)
	})
}

// vrT88BuildOrSetup is the body of cases 10 and 11: an interrupted go test whose
// text holds a package FAIL line of the build or setup kind and no --- FAIL
// line, and its twin outside an interrupt, which is also the control of the
// not-told leaf (ruling 159 item 1). The twin lands first and is read whole,
// including its report, before the interrupted case lands.
func vrT88BuildOrSetup(t *testing.T, body, what string) {
	t.Helper()
	vrHistories(t, func(t *testing.T, h vrHistory) {
		tw := vrT88LandHook(t, h, vrGoCmd, vrFailPayload{text: "Exit code 1\n" + body})
		twinTold := vrHasRegressionNote(tw.post)
		l := vrT88LandHook(t, h, vrGoCmd, vrFailPayload{interrupt: true, text: vrT88Text(body)})
		vrT88NotKnown(t, l, vrT88Trace, what)
		vrT88LineHas(t, l, "end-line-reads-go-test-ran-its-result-is-not-in-the-record", "go test ran after the last edit (call N); its result is not in the record", vrT88ResultNotInRecord(l.line, "go test"), what)
		vrT88CountsAfterPrior(t, l, 0, 0, 0, 0, what)
		vrT88Told(t, l, false, twinTold, what)
		t.Run("twin-outside-an-interrupt", func(t *testing.T) {
			tn := what + ", outside an interrupt"
			vrT88Gate(t, tw, verify.Red, "", tn)
			t.Run("end-line-names-the-run-failed", func(t *testing.T) { vrFailureNamed(t, tw.line, tn) })
			vrT88CountsAfterPrior(t, tw, 1, 0, 1, 0, tn)
			vrT88Told(t, tw, true, twinTold, tn)
		})
	})
}

// TestVR_T88_Case10_InterruptedBuildFailed: an interrupted go test whose text
// holds a [build failed] line and no --- FAIL line (T88 case 10): not known with
// the reason interrupt_trace; its twin outside an interrupt reads red.
func TestVR_T88_Case10_InterruptedBuildFailed(t *testing.T) {
	vrT88BuildOrSetup(t, vrT88BuildBody, "an interrupted go test ./... whose text holds a [build failed] line and no --- FAIL line")
}

// TestVR_T88_Case11_InterruptedSetupFailed: the same with a [setup failed] line
// (T88 case 11).
func TestVR_T88_Case11_InterruptedSetupFailed(t *testing.T) {
	vrT88BuildOrSetup(t, vrT88SetupBody, "an interrupted go test ./... whose text holds a [setup failed] line and no --- FAIL line")
}

// vrT88Limit is one entry of case 12: a command, the failure event it ends in,
// whether the Python project is the one it runs in, and whether the kept read
// of its text is asserted in the diagnostic leaf. yarn and pnpm are delegates
// and their kept read is logged, not asserted. inferred is whether the inferred
// test gate takes the call too and reads it not known with the reason
// outcome_unknown, as it does for a delegate's call after an edit, interrupted
// or not (the control beside case 12). The gate learned from the call then
// reads red, as the other entries do.
type vrT88Limit struct {
	name       string
	python     bool
	command    string
	fp         vrFailPayload
	assertKind bool
	inferred   bool
}

// vrT88Limits are the stated limits of rulings 158 and 159, each wanting what
// the code gives today (ruling 158 item 4): red. Two gates take the call of
// yarn and of pnpm. The gate learned from it reads red, by failed_output. The
// inferred test gate reads it not known with the reason outcome_unknown: a
// delegate's call is a wrapper's, and a declared gate that reads absent or
// stale takes a wrapper's call that follows the last write and that it did
// not bind as a call that may have run it (declaredGate.state). That row
// reads neither the call's outcome nor its exit, so the unknown is no part of
// the interrupt reading; the control beside case 12 measures it outside one.
var vrT88Limits = []vrT88Limit{
	{name: "cargo-test", command: "cargo test", fp: vrFailPayload{interrupt: true, text: vrT88Text(vrT88CargoBody)}, assertKind: true},
	{name: "yarn-test", command: "yarn test", fp: vrFailPayload{interrupt: true, text: vrT88Text(vrT88YarnBody)}, inferred: true},
	{name: "pnpm-test", command: "pnpm test", fp: vrFailPayload{interrupt: true, text: vrT88Text(vrT88PnpmBody)}, inferred: true},
	{name: "jest", command: "jest", fp: vrFailPayload{interrupt: true, text: vrT88Text(vrT88JestBody)}, assertKind: true},
	{name: "vitest-run", command: "vitest run", fp: vrFailPayload{interrupt: true, text: vrT88Text(vrT88VitestBody)}, assertKind: true},
	{name: "pytest-pdb", python: true, command: "pytest --pdb", fp: vrFailPayload{interrupt: true, text: vrT88Text(vrT88PdbBody)}, assertKind: true},
	{name: "timeout-60-go-test-exit-124", command: vrT86TimeoutGoTest, fp: vrFailPayload{text: "Exit code 124\n" + vrT88TermBody}, assertKind: true},
	{name: "go-test-exit-137", command: vrGoCmd, fp: vrFailPayload{text: "Exit code 137\n" + vrT88KillBody}, assertKind: true},
	{name: "go-test-exit-143", command: vrGoCmd, fp: vrFailPayload{text: "Exit code 143\n" + vrT88TermBody}, assertKind: true},
}

// vrT88KeptKind is the kind the post hook kept for the output of call id: the
// stored gate_output. It is a diagnostic only. It tells apart a text that no
// parser read as a failing summary from a gate that did not take the call.
func vrT88KeptKind(t *testing.T, l *vrT88Landed) string {
	t.Helper()
	rec, err := digest.ReadRun(l.x.st, "s")
	if err != nil {
		t.Fatal(err)
	}
	for i := range rec.Executions {
		if rec.Executions[i].ToolUseID == l.id {
			if g := rec.Executions[i].GateOutput; g != nil {
				return g.Kind
			}
			return "no gate_output"
		}
	}
	return "no execution"
}

// TestVR_T88_Case12_StatedLimits: one subtest for each stated limit of rulings
// 158 and 159, each wanting what the code gives today: red; for yarn and pnpm,
// whose call the inferred test gate also takes, that gate reads not known with
// outcome_unknown. The runners cargo,
// yarn, pnpm, jest, vitest and pytest --pdb are interrupted calls whose text
// holds the runner own failing words; the exits 124, 137 and 143 are calls that
// ended with a code and whose text holds a program own report of the signal.
// Which gate takes each command is not derived: a snapshot where no gate took
// the call misses the leaf, which is never a pass.
func TestVR_T88_Case12_StatedLimits(t *testing.T) {
	const what = "a stated limit of the interrupt reading"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		for _, e := range vrT88Limits {
			t.Run(e.name, func(t *testing.T) {
				w := what + ": " + e.name
				l := vrT88Land(t, h, e.python, e.command, e.fp)
				if e.inferred {
					vrT88GateSide(t, l, false, verify.Red, "", w)
					vrT88GateSide(t, l, true, verify.Unknown, verify.OutcomeUnknown, w)
				} else {
					vrT88Gate(t, l, verify.Red, "", w)
				}
				t.Run("diagnostic-kept-read-is-a-failing-summary", func(t *testing.T) {
					kind := vrT88KeptKind(t, l)
					t.Logf("the kept read of the text of %s is %s", e.name, kind)
					if e.assertKind && kind != "summary_fail" {
						t.Errorf("%s: the kept read is %q, want summary_fail; the text may not be a failing summary for its parser", w, kind)
					}
				})
			})
		}
	})
}

// TestVR_T88_Case12Control_DelegateFailingSummaryOutsideAnInterrupt: the
// control of the yarn and pnpm entries of case 12, the same command with the
// same failing summary in its text, in a failure event with is_interrupt false
// (exit code 1). The gate learned from the call reads red and the inferred test
// gate reads it not known with the reason outcome_unknown, as under the
// interrupt: that unknown is a delegate's call after an edit read by a gate
// with no run of its own, and no part of the interrupt reading.
func TestVR_T88_Case12Control_DelegateFailingSummaryOutsideAnInterrupt(t *testing.T) {
	const what = "an edit, then a delegate ending in a failure event with is_interrupt false and a text holding its failing summary"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		for _, e := range []struct{ name, command, body string }{
			{"yarn-test", "yarn test", vrT88YarnBody},
			{"pnpm-test", "pnpm test", vrT88PnpmBody},
		} {
			t.Run(e.name, func(t *testing.T) {
				w := what + ": " + e.name
				l := vrT88Land(t, h, false, e.command, vrFailPayload{text: "Exit code 1\n" + e.body})
				vrT88GateSide(t, l, false, verify.Red, "", w)
				vrT88GateSide(t, l, true, verify.Unknown, verify.OutcomeUnknown, w)
			})
		}
	})
}

// TestVR_T88_ReportRouteControl is the control of the report route: a Python
// project where pytest passes and where it fails outside an interrupt, read
// through the same report command and the same call id. It shows the counts and
// the timeline word the cases above read are the ones the report gives for a
// call it counts, so a 0 in a case is the report counting no run and not a
// route that cannot see the call.
func TestVR_T88_ReportRouteControl(t *testing.T) {
	read := func(t *testing.T, x *vrFx) (*vrT88Report, string) {
		t.Helper()
		return vrT88Fetch(fmt.Sprintf("toolu_%03d", x.uses))
	}
	t.Run("pytest-pass-counts-one-ok-run", func(t *testing.T) {
		x := vrArranged(t, vrNone)
		x.edit("s", x.file("app/core.py", vrT83PyEdit))
		x.bash("s", vrHomeCmd, vrPass)
		r, why := read(t, x)
		if r == nil {
			t.Fatal(why)
		}
		if r.runs != 1 || r.ok != 1 || r.failed != 0 || r.group != "ok" {
			t.Errorf("the report reads runs %d, ok %d, failed %d, group %q; want 1, 1, 0 and ok", r.runs, r.ok, r.failed, r.group)
		}
	})
	t.Run("pytest-fail-counts-one-failed-run", func(t *testing.T) {
		x := vrArranged(t, vrNone)
		x.edit("s", x.file("app/core.py", vrT83PyEdit))
		x.bashFail("s", vrHomeCmd, vrFail)
		r, why := read(t, x)
		if r == nil {
			t.Fatal(why)
		}
		if r.runs != 1 || r.ok != 0 || r.failed != 1 || r.group != "failed" {
			t.Errorf("the report reads runs %d, ok %d, failed %d, group %q; want 1, 0, 1 and failed", r.runs, r.ok, r.failed, r.group)
		}
	})
}

// TestVR_T88_PayloadTextsControl is the control of the payload texts: a unit row
// on constant texts, with no fixture and no hook, that reads each body through
// the gate output table as the post hook does (the head line already dropped).
// It tells a text that is not the failing summary or fail line a case needs from
// a case the product read differently. yarn and pnpm are delegates and are not
// read here, and the texts that hold both a --- FAIL line and a package FAIL
// line are left out.
func TestVR_T88_PayloadTextsControl(t *testing.T) {
	cases := []struct {
		name, program, text, want string
	}{
		{"go-trace-is-a-failing-summary", "go", vrT88TraceA, "summary_fail"},
		{"go-fail-line-alone-is-a-fail-line", "go", vrT88FailLine, "fail_line"},
		{"go-ok-line-is-a-passing-summary", "go", vrGoPass, "summary_pass"},
		{"go-build-failed-is-a-failing-summary", "go", vrT88BuildBody, "summary_fail"},
		{"go-setup-failed-is-a-failing-summary", "go", vrT88SetupBody, "summary_fail"},
		{"go-exit-124-text-is-a-failing-summary", "go", vrT88TermBody, "summary_fail"},
		{"go-exit-137-text-is-a-failing-summary", "go", vrT88KillBody, "summary_fail"},
		{"pytest-summary-is-a-failing-summary", "pytest", vrFail, "summary_fail"},
		{"pytest-pdb-text-is-a-failing-summary", "pytest", vrT88PdbBody, "summary_fail"},
		{"cargo-error-is-a-failing-summary", "cargo", vrT88CargoBody, "summary_fail"},
		{"jest-tests-line-is-a-failing-summary", "jest", vrT88JestBody, "summary_fail"},
		{"vitest-tests-line-is-a-failing-summary", "vitest", vrT88VitestBody, "summary_fail"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := gateout.Classify(shape.RunnerTest, c.program, []byte(c.text)).Kind; got != c.want {
				t.Errorf("gateout.Classify(test, %q, %q) reads %q, want %q", c.program, c.text, got, c.want)
			}
		})
	}
}

// TestVR_T88_LineChecksControl is the control of vrT88FailedAfterEdit and
// vrT88ResultNotInRecord: a unit row on constant lines, with no fixture and no
// product call. For each check the two lines it must take, and the six it must
// not: the other clause of the pair, the exited form, another runner, a line
// with no call number, the ruling 85 and T83 case 4 unknown forms, and an empty
// line.
func TestVR_T88_LineChecksControl(t *testing.T) {
	type row struct {
		name   string
		line   string
		runner string
		want   bool
	}
	eachRow := func(t *testing.T, check func(line, runner string) bool, rows []row) {
		t.Helper()
		for _, c := range rows {
			t.Run(c.name, func(t *testing.T) {
				if got := check(c.line, c.runner); got != c.want {
					t.Errorf("check(%q, %q) = %v, want %v", c.line, c.runner, got, c.want)
				}
			})
		}
	}
	t.Run("failed-after-the-last-edit-words", func(t *testing.T) {
		eachRow(t, vrT88FailedAfterEdit, []row{
			{"pytest-form-is-taken", "rashomon: 1 file edited; pytest failed after the last edit (call 4).", "pytest", true},
			{"go-test-form-is-taken", "rashomon: 2 files edited; go test failed after the last edit (call 9).", "go test", true},
			{"exited-form-is-not-taken", "rashomon: 1 file edited; pytest exited 1 after the last edit (call 4).", "pytest", false},
			{"result-not-in-the-record-form-is-not-taken", "rashomon: 1 file edited; pytest ran after the last edit (call 4); its result is not in the record.", "pytest", false},
			{"another-runner-is-not-taken", "rashomon: 1 file edited; pytest failed after the last edit (call 4).", "go test", false},
			{"a-line-with-no-call-number-is-not-taken", "rashomon: 1 file edited; pytest failed after the last edit.", "pytest", false},
			{"ruling-85-unknown-form-is-not-taken", "rashomon: 1 file edited; pytest unknown: call 4 exited 1 and its output names no run.", "pytest", false},
			{"an-empty-line-is-not-taken", "", "pytest", false},
		})
	})
	t.Run("result-not-in-the-record-words", func(t *testing.T) {
		eachRow(t, vrT88ResultNotInRecord, []row{
			{"pytest-form-is-taken", "rashomon: 1 file edited; pytest ran after the last edit (call 4); its result is not in the record.", "pytest", true},
			{"go-test-form-is-taken", "rashomon: 1 file edited; go test ran after the last edit (call 6); its result is not in the record.", "go test", true},
			{"failed-form-is-not-taken", "rashomon: 1 file edited; pytest failed after the last edit (call 4).", "pytest", false},
			{"exited-form-is-not-taken", "rashomon: 1 file edited; pytest exited 1 after the last edit (call 4).", "pytest", false},
			{"another-runner-is-not-taken", "rashomon: 1 file edited; pytest ran after the last edit (call 4); its result is not in the record.", "go test", false},
			{"a-line-with-no-call-number-is-not-taken", "rashomon: 1 file edited; pytest ran after the last edit; its result is not in the record.", "pytest", false},
			{"t83-case-4-unknown-form-is-not-taken", "rashomon: 1 file edited; pytest unknown: call 4 ended with no exit status and its output names no run.", "pytest", false},
			{"an-empty-line-is-not-taken", "", "pytest", false},
		})
	})
}
