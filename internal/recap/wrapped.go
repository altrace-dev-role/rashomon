package recap

import (
	"strconv"

	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The wrapper wording (WRAPPER-RUN1): what a line says of a gate whose last
// run a wrapper's call carried (a script, a shell, a delegate such as make
// or npm), or may have carried. A wrapped red's sentence stays with its row
// in value.go, a wrapped green's with the greens in gateset.go; the unknown
// row's are here.

// unknownWrapped is the unknown row's sentence for a gate whose last run a
// wrapper's call bound by its runner's read (WrapRead), or one the gate may
// have run in that bound nothing of it (WrapUnread, or WrapBackground where
// that call was launched in the background, WrapLonger or WrapPrintedFail
// where the gate's runner's row read a summary the call's line refuses);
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
			return t.name(g) + " unknown: only call " + seqOf(g) + "'s exit status was read", true
		}
		return t.name(g) + " unknown: call " + seqOf(g) + "'s output names no run", true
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
		return t.name(g) + " unknown: its summary says passed and call " + seqOf(g) + " printed a failing exit status", true
	case verify.WrapRead:
		if g.LastRun.PassedInFailedCall() {
			// The summary said passed and the call did not end ok: the result
			// is in the record, and the call's end is named beside it, as the
			// red row names an end (item 11b words, the PM's point 4).
			return t.name(g) + " unknown: its summary says passed and " + endedBy(g), true
		}
		return t.name(g) + " ran in " + ranIn(g) + " (call " + seqOf(g) + "); its result is not in the record", true
	case verify.WrapBackground:
		// Launched in the background, the call's post saw no output, and the
		// record holds no read of it the hook can show: the line names the
		// call and says nothing of its output (BG-OUTCOME phase 2a, the
		// manager's ruling of 11-03: never "not read" unless shown). Nor
		// can the record show the gate ran in it, so the call may have run
		// it, WrapUnread's hedge (the ruling of 11-03 09:3x).
		return t.name(g) + " unknown: background call " + seqOf(g) + " may have run it", true
	}
	return "", false
}

// longerThanCall is the refusal's sentence: the summary g's last call printed
// states a run longer than the call took. A wrapped gate's line (WrapLonger)
// and a test-kind delegate's own line (RunRef.RefusedOwnRun) say it alike.
func longerThanCall(t gateSet, g *verify.GateState) string {
	return t.name(g) + " unknown: the summary call " + seqOf(g) + " printed states a run longer than the call took"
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
			return t.name(g) + " unknown: call " + seqOf(g) + " printed a passing exit status and " + exitWords(g.LastRun), true
		}
		return t.name(g) + " unknown: its summary says passed and " + endedBy(g), true
	case verify.ResultNoRun:
		return t.name(g) + " unknown: " + endedBy(g) + " and its output names no run", true
	}
	return "", false
}

// ranIn is the call a wrapped run was read in, as a line names it: "tox" or
// "nox" for a call of either (RunRef.Wrapper), else "a wrapper" (item 11b
// words, the PM's point 1).
func ranIn(g *verify.GateState) string {
	if g.LastRun != nil && g.LastRun.Wrapper != 0 {
		return g.LastRun.Wrapper.String()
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
