package recap

import (
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The wrapper wording (WRAPPER-RUN1): what a line says of a gate whose last
// run a wrapper's call carried (a script, a shell, a delegate such as make
// or npm), or may have carried. A wrapped red's sentence stays with its row
// in value.go, a wrapped green's with the greens in gateset_greens.go; the unknown
// row's are here.

// unknownWrapped is the unknown row's sentence for a gate whose last run a
// wrapper's call bound by its runner's read (WrapRead), or one the gate may
// have run in that bound nothing of it (WrapUnread, or WrapBackground where
// that call was launched in the background, WrapLonger or WrapPrintedFail
// where the gate's runner's row read a summary the call's line refuses,
// WrapDoubt where a test run failed in it);
// ok is false for any other last run, whose sentence is the row's own.
func unknownWrapped(t gateSet, g *verify.GateState) (s string, ok bool) {
	switch wrap(g) {
	case verify.WrapUnread:
		if printedStatus(g.LastRun) {
			// The call printed its runner's exit status, which the record
			// keeps as the call's outcome over any summary in its output
			// (STATUS-PROBE): its output was not read for the gate's run,
			// so the line says only the status was, never that the output
			// named no run (#234, a make that ran go test).
			return t.subject(g) + " unknown: only call " + seqOf(g) + "'s exit status was read", true
		}
		return t.subject(g) + " unknown: call " + seqOf(g) + "'s output names no run", true
	case verify.WrapDoubt:
		// A test run failed in a call the gate, a delegate's, does not bind:
		// never that the gate failed, since its steps are not in the record.
		return t.subject(g) + " not verified: a later test run failed (call " + seqOf(g) + ")", true
	case verify.WrapLonger:
		// The gate's runner's row read a summary in the call's output whose
		// lines state a run longer than the call took: an earlier run's log,
		// printed, and no run of the call (gateout.ReasonLongerThanCall).
		return longerThanCall(t, g), true
	case verify.WrapPrintedFail:
		// The gate's runner's row read a pass in the call's output, and the
		// line printed the exit status of the script or target it launched,
		// not 0 (gateout.ReasonPassAndPrintedFail): both are said, in no
		// order, one form for a script and a target (the PM's ruling of
		// 2:10 AM).
		return t.subject(g) + " unknown: its summary says passed and call " + seqOf(g) + " printed a failing exit status", true
	case verify.WrapRead:
		if g.LastRun.PassedInFailedCall() {
			// The summary said passed and the call did not end ok: the result
			// is in the record, and the call's end is named beside it, as the
			// red row names an end (item 11b words, the PM's point 4). A call
			// with no exit status says so, as the plain stopped line does
			// (stoppedEnd), and is never said to have failed (rulings 146 (c)
			// and (d), ruling 225).
			end, _ := stoppedEnd(g)
			return t.subject(g) + " unknown: its summary says passed and " + end, true
		}
		return t.subject(g) + " ran in " + ranIn(g) + " (call " + seqOf(g) + "); its result is not in the record", true
	case verify.WrapBackground:
		// Launched in the background, the call's post saw no output, and the
		// record holds no read of it the hook can show: the line names the
		// call and says nothing of its output (BG-OUTCOME phase 2a, the
		// manager's ruling of 11-03: never "not read" unless shown). Nor
		// can the record show the gate ran in it, so the call may have run
		// it, WrapUnread's hedge (the ruling of 11-03 09:3x).
		return t.subject(g) + " unknown: background call " + seqOf(g) + " may have run it", true
	}
	return "", false
}

// declareLines is the two lines under a state line, or a done flag's, that
// left the turn's checks open over a script no gate reads (issue 383, ask
// 4): how to make that call count. The call is the one the unknown row names
// (WrapUnread), or on the no-gate row the last launched after the last edit
// (StopView.Launched). The line does not know that the call ran a test, so
// it says "if". "" on every other row; where the call's printed status was
// read, since its line says that; and where the project has a spec that
// declares a gate, trusted or not: its owner knows the file, and an
// untrusted or an edited one has its own line.
func declareLines(v verify.StopView) string {
	if pendingLine(v) {
		v = *v.PendingView
	}
	if len(v.Untrusted) > 0 || len(v.Unbound) > 0 || slices.ContainsFunc(v.Snap.Gates, func(g verify.GateState) bool {
		return strings.HasPrefix(g.Gate, specPrefix)
	}) {
		return ""
	}
	call := ""
	switch v.Summary.Row {
	case verify.RowNoGate:
		if v.Launched > 0 {
			call = strconv.FormatInt(v.Launched, 10)
		}
	case verify.RowUnknown:
		t := turnGates(v)
		if g := t.first(verify.Unknown); g != nil && wrap(g) == verify.WrapUnread && !printedStatus(g.LastRun) {
			call = seqOf(g)
		}
	}
	if call == "" {
		return ""
	}
	return continuation() + "If call " + call + " runs your tests, declare it as a gate in\n" +
		continuation() + ".claude/rashomon/spec.json, then run rashomon spec trust.\n"
}

// longerThanCall is the refusal's sentence: g's last call's lines state a run
// longer than the call took (ruling 217 item 4), in the form its siblings use
// ("call N's output names no run"; ruling 189 item 10). A wrapped gate's line
// (WrapLonger) and a test-kind delegate's own line (RunRef.RefusedOwnRun) say
// it alike.
func longerThanCall(t gateSet, g *verify.GateState) string {
	return t.subject(g) + " unknown: call " + seqOf(g) + "'s lines state a run longer than the call took"
}

// unknownQuestioned is the line of a gate whose last run failed by its exit
// where the record questions whose exit it was (verify.RunRef.Questioned,
// rulings 84, 85, 98 and 99): both facts, and never that the tests failed.
// The call is the subject of both, as in WrapPrintedFail's line.
func unknownQuestioned(t gateSet, g *verify.GateState) (string, bool) {
	if g.LastRun == nil {
		return "", false
	}
	switch g.LastRun.Questioned {
	case verify.ResultPassWord:
		if o := g.LastRun.GateOutput; o != nil && o.Kind == gateout.KindPrintedPass {
			return t.subject(g) + " unknown: call " + seqOf(g) + " printed a passing exit status and " + exitWords(g.LastRun), true
		}
		return t.subject(g) + " unknown: its summary says passed and " + endedBy(g), true
	case verify.ResultNoRun:
		return t.subject(g) + " unknown: " + endedBy(g) + " and its output names no run", true
	case verify.ResultStopped:
		// Something other than the program ended the run (rows T83 and T86):
		// an interrupt with a code takes the line "ran (call N); its result
		// is not in the record"; a call with no exit status says so; a
		// timeout's 124 or a background end at a signal gives its code. A
		// pass in the runner's own words is said beside the stop, as
		// ResultPassWord says it beside the exit, and never "names no run"
		// (ruling 146 (c)). A printed pass under a call with no exit status
		// says the status was not the call's own (ruling 147 item 8); under
		// a code it reads as ResultPassWord's line does.
		if g.LastRun.ExitCode != nil && g.LastRun.Outcome == store.ExecInterrupted {
			return "", false
		}
		end, words := stoppedEnd(g)
		switch o := g.LastRun.GateOutput; {
		case o != nil && o.Kind == gateout.KindPrintedPass && g.LastRun.ExitCode == nil:
			return t.subject(g) + " unknown: call " + seqOf(g) + " printed a passing exit status but ended with no exit status of its own", true
		case o != nil && o.Kind == gateout.KindPrintedPass:
			return t.subject(g) + " unknown: call " + seqOf(g) + " printed a passing exit status and " + words, true
		case o != nil && o.Kind == summaryPass:
			return t.subject(g) + " unknown: its summary says passed and " + end, true
		}
		return t.subject(g) + " unknown: " + end + " and its output names no run", true
	}
	return "", false
}

// summaryPass is the gate_output kind of a runner's summary that says passed
// (gateout.Kinds; verify's outSummaryPass).
const summaryPass = "summary_pass"

// stoppedEnd is how a stopped run's call ended (ResultStopped), with the call
// named as endedBy names it, and the same end without the call: "call 4
// exited 124" and "exited 124" where the record holds the code, "call 4 ended
// with no exit status" and "ended with no exit status" where it holds none.
func stoppedEnd(g *verify.GateState) (end, words string) {
	if g.LastRun.ExitCode == nil {
		return "call " + seqOf(g) + " ended with no exit status", "ended with no exit status"
	}
	return endedBy(g), exitWords(g.LastRun)
}

// ranIn is the call a wrapped run was read in, as a line names it: "tox" or
// "nox" for a call of either (RunRef.Wrapper), "another command" for a line no
// list of ours reads (RunRef.Other), else "a wrapper" (item 11b words, the
// PM's point 1).
func ranIn(g *verify.GateState) string {
	if g.LastRun != nil && g.LastRun.Wrapper != 0 {
		return g.LastRun.Wrapper.String()
	}
	if g.LastRun != nil && g.LastRun.Other {
		return "another command"
	}
	return "a wrapper"
}

// endedBy is how g's last call ended, with the call named: "tox exited 1
// (call 4)" for a tox or nox call, "call 4 exited 1" for any other.
func endedBy(g *verify.GateState) string {
	if g.LastRun != nil && g.LastRun.Wrapper != 0 {
		return ranIn(g) + " " + exitWords(g.LastRun) + " (call " + seqOf(g) + ")"
	}
	return "call " + seqOf(g) + " " + exitWords(g.LastRun)
}

// exitWords is a call's end as the red row words it: "exited N" where the
// record holds its code, an interrupted call's too, else "failed".
func exitWords(r *verify.RunRef) string {
	if r != nil && r.ExitCode != nil {
		return "exited " + strconv.Itoa(*r.ExitCode)
	}
	return "failed"
}

// wrap is how g's last run was bound by a wrapper's call (RunRef.Wrapped),
// WrapNone with no last run.
func wrap(g *verify.GateState) verify.WrapWord {
	if g.LastRun == nil {
		return verify.WrapNone
	}
	return g.LastRun.Wrapped
}

// printedStatus reports a run whose record keeps the exit status its line
// printed (gate_output printed_pass or printed_fail, shape.PrintedStatus).
func printedStatus(r *verify.RunRef) bool {
	return r != nil && r.GateOutput != nil &&
		(r.GateOutput.Kind == gateout.KindPrintedPass || r.GateOutput.Kind == gateout.KindPrintedFail)
}
