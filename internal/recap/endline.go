package recap

import (
	"strings"

	"github.com/altrace-ai/rashomon/internal/digest"
	"github.com/altrace-ai/rashomon/internal/report"
	"github.com/altrace-ai/rashomon/internal/verify"
)

// EndParts is what the end line can print (card ENDLINE1: the PM's words,
// sections 12 and 16, and rulings R1 to R5 of 11-28). The parts this
// package words beside it are read here: the problem sentences from Digest
// and Notice, the rule line's head and the rule, platform and conflict lines
// from View, the counts from Impact. The others are handed in as their own
// functions write them, "" where the turn has none; Fill sets them for the
// Stop.
type EndParts struct {
	// Digest and Notice are LineWith's: part 2 is their problem sentences.
	Digest *digest.Digest
	Notice string

	// View is the Stop view the riders read: the done window's (doneRead)
	// where Flag is set, else the turn's.
	View verify.StopView

	// Flag is part 1, the done flag's sentence as DoneFlag writes it between
	// the prefix and the newline, its expected-evidence sentences included;
	// "" where the flag does not fire or a line printed it over the same
	// evidence.
	Flag string

	// FlagOwed is the owed lines under part 1: owedLines over the done
	// window.
	FlagOwed string

	// State is part 3, the row's sentence fitted after the prefix (fitted),
	// without its period; "" for RowNone.
	State string

	// StateOwed is the owed lines under part 3: valueOwed.
	StateOwed string

	// ContinuedAt is the record seq at which a Stop continued this turn
	// (ContinuedAt), 0 where none did or a cause to continue still stands,
	// and Confirmed the line that a check has passed since (confirmedLine),
	// printed under part 3 only.
	ContinuedAt int64
	Confirmed   string

	// GitIgnored is the git-ignored lines, printed under part 1 or part 3.
	GitIgnored string

	// Untrusted is the untrusted-spec line, printed under part 3 only.
	Untrusted string

	// Declare is how to make a script's run count (declareLines), printed
	// under part 1 or part 3.
	Declare string

	// Unbound is the unbound lines (unboundLines), printed under part 1 or
	// part 3.
	Unbound string

	// Impact is the AutoSteer counts, part 5: the zero Impact where they are
	// empty or unchanged since a line last showed them.
	Impact Impact

	// Summary is the summary switch: off, parts 3 and 5 do not print (R2).
	Summary bool

	// Speaks is whether the Stop speaks (a Stop, or its catch-up).
	// StopFailure does not, and there part 2 prints alone, as in 1.0.
	Speaks bool

	// Stands is whether the coverage notice stands: then a line that is the
	// bare incomplete-record sentence and the pointer does not print
	// (BareIncomplete), as in 1.0.
	Stands bool
}

// EndLine is the end line over p (card ENDLINE1). Each part that is present
// starts a line, and the first takes the prefix: the flag's sentence (part
// 1) with its owed lines, the problem sentences (part 2), the state sentence
// (part 3, only without part 1 and with the switch on) with its owed lines
// and, on a turn a Stop continued, the check that has passed since;
// with none of the three, the rule line's head (R1). Then the riders in the
// value line's order, each where R3 lets it print: the git-ignored, declare
// and unbound lines under part 1 or 3, the untrusted-spec line under part 3,
// the rule, platform and conflict lines under any part; then the counts
// (part 5, switch on), then the pointer. The riders and the counts never
// open a line (R5), so the turns that speak are 1.0's. Nothing is said
// twice: beside the digest-unknown sentence or a coverage notice, the bare
// incomplete-record state sentence is left out; one that says what the record
// holds of the turn (unrecorded) stays. The conflict lines are
// composed last, against everything else, under Claude Code's cap.
//
// flag and counts are whether parts 1 and 5 printed: ClaimStop writes the
// flag's shown digest and the counts' fingerprint only then.
func EndLine(p EndParts, sessionID string, fromPlugin bool) (line string, flag, counts bool) {
	tail := pointer(sessionID, fromPlugin)
	sentences := problemSentences(p.Digest, p.Notice)
	if !p.Speaks {
		if sentences == "" {
			return "", false, false
		}
		return prefix + sentences + ".\n" + platformLines(p.View, fromPlugin) + tail, false, false
	}
	state := p.State
	switch {
	case p.Flag != "", !p.Summary:
		// The flag's sentence holds the state; the switch off stops part 3.
		state = ""
	case coverageSpoken(p.Digest, p.Notice) && incompleteRow(p.View) && unrecorded(p.View, false, 0) == "":
		state = ""
	}
	line, counts = p.compose(sentences, state, tail, fromPlugin)
	if p.Stands && BareIncomplete(p.View, line, sessionID, fromPlugin) {
		line, counts = p.compose("", "", tail, fromPlugin)
	}
	return line, p.Flag != "", counts
}

// Fill sets p's parts from p.View where p.Speaks. Where the done flag fires
// (doneSentence) and shown, the digest of the flag a line last printed in
// the session (StopShown), is not its evidence's, they are the flag's: part
// 1, its owed lines, and the git-ignored and unbound lines, all over the
// done window, whose view the riders then read. Else, with the summary
// switch on, they are the state's as ValueLine writes them: part 3, its owed
// lines (valueOwed), and the git-ignored, unbound and untrusted-spec lines.
// It returns the flag's evidence digest (verify.DoneEvidence) wherever the
// flag fires, printed or not, for the done marks; else "".
func (p *EndParts) Fill(shown string) (evidence string) {
	if !p.Speaks {
		return ""
	}
	v := p.View
	if s, dv, ok := doneSentence(v); ok {
		evidence = verify.DoneEvidence(v)
		if evidence != shown {
			p.Flag, p.FlagOwed, p.View = s, owedLines(dv), dv
			p.GitIgnored, p.Declare, p.Unbound = ignoredLine(dv), declareLines(dv), unboundLines(dv)
			return evidence
		}
	}
	if !p.Summary || v.Summary.Row == verify.RowNone {
		return evidence
	}
	if p.State = fitted(v, prefix); p.State == "" {
		return evidence
	}
	p.Declare, p.Confirmed = declareLines(v), confirmedLine(v, p.ContinuedAt)
	p.StateOwed, p.GitIgnored, p.Unbound, p.Untrusted = valueOwed(v), ignoredLine(v), unboundLines(v), untrustedLine(v)
	return evidence
}

// compose is p's line with sentences as part 2 and state as part 3, ""
// where none of parts 1 to 3 and no rule head prints (R5); counts is whether
// the counts printed. tail is the pointer.
func (p EndParts) compose(sentences, state, tail string, fromPlugin bool) (line string, counts bool) {
	v := p.View
	var b strings.Builder
	if p.Flag != "" {
		b.WriteString(prefix + p.Flag + "\n" + p.FlagOwed)
	}
	if sentences != "" {
		b.WriteString(endLead(b.Len()) + sentences + ".\n")
	}
	if state != "" {
		b.WriteString(endLead(b.Len()) + state + ".\n" + p.StateOwed + p.Confirmed)
	}
	if b.Len() == 0 {
		head := ruleHead(len(v.Violations), len(liveConflicts(v)))
		if head == "" {
			return "", false
		}
		b.WriteString(prefix + head + ".\n")
	}
	holds := p.Flag != "" || state != ""
	if holds {
		b.WriteString(p.GitIgnored)
	}
	if state != "" {
		b.WriteString(p.Untrusted)
	}
	if holds {
		b.WriteString(p.Declare)
	}
	b.WriteString(ruleLines(v))
	if holds {
		b.WriteString(p.Unbound)
	}
	b.WriteString(platformLines(v, fromPlugin))
	if p.Summary {
		if c := clause(p.Impact); c != "" {
			tail = continuation() + c + "\n" + tail
			counts = true
		}
	}
	b.WriteString(conflictLines(v, fromPlugin, b.String()+tail))
	b.WriteString(tail)
	return b.String(), counts
}

// endLead is the lead of a part written after n bytes of the line: the
// prefix for the first part, else the continuation, whose width is the
// prefix's, so a part fitted after the prefix fits after it too.
func endLead(n int) string {
	if n == 0 {
		return prefix
	}
	return continuation()
}

// coverageSpoken is whether problemSentences holds the digest-unknown
// sentence or a coverage notice, beside which the bare incomplete-record
// state sentence says nothing more.
func coverageSpoken(d *digest.Digest, notice string) bool {
	switch notice {
	case ChecksOff, ChecksOffRest, ChecksOn:
		return true
	}
	return d.Fired(report.DetectorDigestUnknown)
}

// incompleteRow is BareIncomplete's first two conditions, read from the
// view and never from the line's bytes: the recording is not complete and
// the row is unknown.
func incompleteRow(v verify.StopView) bool {
	return v.Snap.Recording != verify.Complete && v.Summary.Row == verify.RowUnknown
}
