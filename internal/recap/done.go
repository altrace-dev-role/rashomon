package recap

import (
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// doneLead opens the done flag's sentence. It names the claim class "done",
// which FUN-15 keeps off the value line's templates, so it lives here and not
// in value.go.
const doneLead = "done was claimed; the record shows "

// noRunSentence is the done flag's value sentence where the row names no gate
// run: RowNone, and no_gate where the line is not the pending gate's
// (pendingLine).
const noRunSentence = "no test or build run is recorded for this turn"

// DoneFlag renders the done flag (PF-PG9; card 2.4 R7): a strict claim in the
// final message whose verdict is a state other than green, on a turn whose
// row is not verified, takes the value line's place with the row's sentence.
// no_gate_known is no state and does not fire it: a claim no gate speaks to
// contradicts nothing (D79), as steer's claim kinds read it. A strict done
// claim with an expected evidence kind unmet fires it too, on any row (card
// 3.3, Gate B 1), and each unmet kind's sentence follows the row's. The
// git-ignored files' lines follow the sentence, as they follow the value
// line's state line (ignoredLine), so the flag carries them too. DoneFlag
// carries no AutoSteer clause: it is DoneFlagWith with none.
func DoneFlag(v verify.StopView, sessionID string, fromPlugin bool) (string, bool) {
	return DoneFlagWith(v, Impact{}, sessionID, fromPlugin)
}

// DoneFlagWith is DoneFlag with im's AutoSteer clause on the line above the
// pointer, where ValueLine puts it, so a flagged turn end tells the notes
// the agent was given as the value line does (DONECLAUSE1). The caller
// passes im by the value line's own rule: the summary switch on, and counts
// that are not empty and differ from the last printed; Impact{} for none,
// which prints DoneFlag's bytes.
func DoneFlagWith(v verify.StopView, im Impact, sessionID string, fromPlugin bool) (string, bool) {
	s, v, ok := doneSentence(v)
	if !ok {
		return "", false
	}
	head := prefix + s + "\n" + owedLines(v) + ignoredLine(v) + declareLines(v) + ruleLines(v) + unboundLines(v) + platformLines(v, fromPlugin)
	tail := pointer(sessionID, fromPlugin)
	if c := clause(im); c != "" {
		tail = continuation() + c + "\n" + tail
	}
	return head + conflictLines(v, fromPlugin, head+tail) + tail, true
}

// doneSentence is the done flag's sentence as DoneFlag writes it between the
// prefix and the newline, each unmet expected kind's sentence included, and
// the view the flag's lines read (doneRead's: the done window's for a turn
// that wrote nothing); ok is false where the flag does not fire. The end
// line's part 1 is these words (EndParts.Fill, card ENDLINE1).
func doneSentence(v verify.StopView) (string, verify.StopView, bool) {
	v, unmet, quiet := doneRead(v)
	if quiet {
		return "", v, false
	}
	s := noRunSentence
	if (v.Summary.Row != verify.RowNone && v.Summary.Row != verify.RowNoGate) || pendingLine(v) {
		// A row whose sentence is silent says nothing here either: "no
		// test or build run" is the no-gate rows' sentence, false on a turn
		// that ran one no gate bound (INFER-FALSE1, B303), and false on the
		// no-gate row whose line is the pending gate's, which the flag then
		// prints as the value line does (card HANDOVER1, the PM's word of
		// 4:42:03 PM 11-28).
		if s = fitted(v, prefix+doneLead); s == "" {
			return "", v, false
		}
	}
	return doneLead + s + "." + expectedClause(unmet), v, true
}

// pendingLine reports whether v's sentence is its pending gate's line
// (StopView.PendingView, card HANDOVER1): the no-gate row with no spec gate
// that does not count (notCounted). sentence swaps that line in and DoneFlag
// prints it, by this one predicate. DoneFlag reads it after doneRead, so the
// row read here is the turn's own or its done window's, each beside the
// pending view built for it: verify builds the turn's only on the turn's
// no-gate row, which needs a write (TurnSummary), and the window's only on
// the window's, which is read for a turn that wrote nothing (doneWindow).
func pendingLine(v verify.StopView) bool {
	return v.PendingView != nil && v.Summary.Row == verify.RowNoGate && len(v.Untrusted) == 0
}

// DoneBacked reports whether the final message makes a strict claim and the
// record backs it, by DoneFlag's own reading: a verified row or no strict
// verdict other than green, and no expected kind unmet. A claim the flag
// leaves silent only because its row's sentence is silent is not backed. A
// strict claim no gate speaks to (no_gate_known) reads as backed, as it
// fires no flag (D79). A claim the Stop did not read is in no scan. A
// strict done claim only the expected route reads (DoneExpected) reads as
// backed where the flag stays quiet, as it did at ba0c4199, unless a
// required gate reads not green, one that owes the claim nothing included
// (verify.RequiredNotGreen): that gate may have flagged an earlier Stop of
// the prompt, whose flag the mark clears (ClaimStop), the PM's words of
// 5:48 PM and 6:04 PM 11-28. The guard holds whatever other strict claims
// the scan holds, so it is read before them: "Tests pass." beside "Done.",
// with no gate of the turn to answer it, fires no flag and would otherwise
// back the mark (the PM's word of 7:18 PM 11-28). Where DoneExpected is not
// set, any strict claim left in the scan reads as backed.
func DoneBacked(v verify.StopView) bool {
	v, _, quiet := doneRead(v)
	if !quiet {
		return false
	}
	if v.DoneExpected {
		return !verify.RequiredNotGreen(v.Snap.Gates)
	}
	for _, c := range v.Scan.Claims {
		if c.Strict {
			return true
		}
	}
	return false
}

// doneRead is the view the done flag judges, the expected kinds unmet, and
// whether the flag stays quiet on the row, the claims and those kinds.
func doneRead(v verify.StopView) (verify.StopView, []verify.Expected, bool) {
	if v.Done != nil {
		// A done claim answers to the evidence since the last edit in the
		// gates' projects, whichever turn holds it, on every branch of
		// DoneFlag (BG-OUTCOME phase 2a): a turn that only read a background
		// job's log is judged with the edit and the run it rests on. The
		// pending view moves with the row: the window's is the one built
		// over the window (DoneWindow.PendingView, the PM's word of 5:10:13
		// PM 11-28).
		v.Summary, v.Turn, v.PendingView, v.Owed = v.Done.Summary, v.Done.Turn, v.Done.PendingView, v.Done.Owed
	}
	unmet := unmetExpected(v)
	if (v.Summary.Row == verify.RowVerified || !unbacked(v.Scan.Claims)) && len(unmet) == 0 {
		return v, unmet, true
	}
	return v, unmet, false
}

// thisTurn is the first seq of the Stop's own turn, the turn "in this turn"
// names (card STOP-PROJECT1 C2): where the done flag reads the window's
// counts in the turn's place (doneRead), the window's FirstSeq is an
// earlier turn's, so the Stop's is read from Done; a view with no Done, or
// one built without the turn's first seq, keeps its own.
func thisTurn(v verify.StopView) int64 {
	if v.Done != nil && v.Done.TurnFirstSeq > 0 {
		return v.Done.TurnFirstSeq
	}
	return v.Turn.FirstSeq
}

// unbacked reports whether a claim of claims is unbacked by ClaimUnbacked, the
// one predicate the report's strict-claims line also reads: strict, with a
// gate state other than green as its verdict.
func unbacked(claims []verify.ClaimVerdict) bool {
	return slices.ContainsFunc(claims, ClaimUnbacked)
}

// unmetExpected is the expected evidence rows the ledger holds unmet when the
// final message makes a strict done claim, and none otherwise: an unmet kind
// alone, with no claim of done, raises no "done was claimed" flag (Gate B 1).
// A claim only the expected route reads (StopView.DoneExpected) is one.
// The state is the ledger's, so the clause and the ledger cannot disagree.
func unmetExpected(v verify.StopView) []verify.Expected {
	if v.DoneExpected {
		return verify.UnmetExpected(v.Expected, v.Obligations)
	}
	for _, c := range v.Scan.Claims {
		if c.Strict && c.Class == verify.ClaimDone {
			return verify.UnmetExpected(v.Expected, v.Obligations)
		}
	}
	return nil
}

// expectedClause is one sentence per unmet kind, in order (card 3.3, D-A5):
// " expected evidence <kind> is not on the record (<reason>)."
func expectedClause(unmet []verify.Expected) string {
	var b strings.Builder
	for _, e := range unmet {
		b.WriteString(" expected evidence " + e.Kind + " is not on the record (" + e.Reason + ").")
	}
	return b.String()
}
