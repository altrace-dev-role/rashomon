// Package recap decides whether one turn's digest is worth a line on Stop,
// and renders that line.
//
// Exception-only, by the spec's own argument: a line that is the same on
// almost every turn is trained out within a week, and the whole point of
// this package is that when it DOES speak, it is worth reading. Non-goals
// carries the other half of that bargain -- "silence is not a claim" -- which
// is why this package never decides anything status cannot also see; see
// Claim and Status, which give status the fact silence itself cannot carry.
//
// It renders records, never inferences. Every sentence Line produces is
// either a count read off the digest (the recorded failures are
// SilentFailures.Counted, Failed less the failed lookups and the missing
// programs, and those set aside are named beside them, so the numbers add up
// to the turn's failed calls;
// the report counts the whole session, so it reads higher when an earlier
// turn also failed a call), one of the store's
// own fixed vocabulary of reason codes (store.Reasons, report.ReasonGap,
// digest.ReasonNoStore/ReasonRecordsSkipped/ReasonNoSessionID), or one of
// two fixed test-bending sentences with the seqs of the pair the digest
// found (see pairSentence), or one of the three fixed coverage notices (see
// LineWith) -- never a word this package invented and never
// a byte handed to it by a tool call or a transcript. The
// one caller-supplied value it prints, the session id, is sanitised before
// it is, on the same rule internal/report/account.go's sanitizeMessage sets
// for a different field: control and non-graphic runes are attacker-
// influenceable and the report renders values like this unquoted, which is a
// standing defect this package does not repeat (spec, "Sanitise every
// tool-derived value before rendering").
package recap

import (
	"fmt"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/report"
)

// mark opens every line this package renders. Bytes, not a claim: a reader
// who has never seen it before still gets a coherent sentence after it.
const mark = "※" // ※ REFERENCE MARK

// prefix is measured in runes, not assumed, because the continuation line
// aligns its arrow under the first character after it -- see Line.
var prefix = mark + " rashomon: "

// Line decides whether d is worth a line and renders it if so.
//
// The five triggers are the spec's "When it speaks" list, minus one: a
// destination new for this project needs the per-project baseline
// (internal/report/gather's novelty), and the digest this package reads
// deliberately does not open it -- Part 3's whole reason for existing
// separately from gather.Build is that the report writes baseline/ on every
// call, which this path cannot afford to do once per turn without
// reintroducing exactly the side effects H-86/H-87 exist to rule out. There is
// therefore no honest way for this package to know a destination is new, and
// it does not pretend to; see the PR description for the fuller account of
// this gap.
//
// Two triggers join them for test-bending: a failed test command that passed
// when the only recorded edits between were to files named like tests, and
// one test command that both passed and failed with no recorded file edit
// between. Each is one short sentence with the first pair's seqs, and the
// same pointer as every other sentence, `rashomon report --session <id>`.
// That report's test runs block lists the session's pairs and says that
// --timeline maps the seqs to their rows; the pointer itself does not add
// --timeline. A pair named here can be missing there: a call whose
// declaration was lost, recorded later in the session, stops every pair, and
// the block then says no pair is looked for.
//
// A masked-status trigger joins them too (maskedSentence): build or test
// calls whose line did not return the runner's exit status, with no later
// run of the same command that did, under a message that claims a pass and
// names no failure.
//
// Coverage-unverified renders no sentence of its own. What it costs the
// session, claim checks that are off, is said once per session by the Stop's
// coverage notice (ChecksOff, ChecksOffRest, ChecksOn), which the caller reads
// from the claim gate and passes to LineWith: a sentence at every turn of a
// session whose cause stays would be the line that is the same on almost
// every turn. Digest-unknown keeps its sentence, which names the coverage
// reasons: Unknown is defined as Recorded == 0 AND Coverage.State != verified
// (digest.Digest's own doc), so those reasons ARE the explanation for the
// unknown count.
//
// fromPlugin picks the command the line points at. /rashomon:report is a
// plugin skill and exists only where the plugin does; a settings install has
// the rashomon binary it was installed from instead, while a plugin's binary
// sits under the plugin's own directory rather than on PATH. Pointing either
// user at the other's command sends them to one that is not there.
func Line(d *digest.Digest, sessionID string, fromPlugin bool) (string, bool) {
	return LineWith(d, sessionID, fromPlugin, "", "")
}

// The Stop's coverage notice: what the claim checks do while the claim gate
// reads the session's record as not complete for its coverage, said at one
// Stop of the session, and the line said at the first complete Stop after it.
const (
	// ChecksOff is the notice when a later coverage record can complete the
	// record.
	ChecksOff = "claim checks are off until rashomon's record of this session is complete"
	// ChecksOffRest is the notice when no later coverage record can.
	ChecksOffRest = "claim checks are off for the rest of this session"
	// ChecksOn follows ChecksOff once the record is complete.
	ChecksOn = "claim checks are on again from this turn"
)

// LineWith is Line with notice, the Stop's coverage notice, and lines, the
// Stop's rule lines (RuleLines) and platform lines (PlatformLines), set after
// the sentences and before the pointer, so a line whose sentence counts a
// failure also names the rule the turn matched and the package it left unmet
// (STOP-PRECEDENCE1, mgr 11-02 ruling (a); card RECALL-15). lines never speak
// alone: with no sentence there is no line, and the done flag, the value line
// or RuleLine, which carry them themselves, speak instead (card 2.4 R12).
//
// notice is a sentence, and speaks alone. It is printed only if it is one of
// ChecksOff, ChecksOffRest and ChecksOn, so every sentence stays one this
// package wrote; any other value is ignored.
func LineWith(d *digest.Digest, sessionID string, fromPlugin bool, notice, lines string) (string, bool) {
	s := problemSentences(d, notice)
	if s == "" {
		return "", false
	}
	return prefix + s + ".\n" + lines + pointer(sessionID, fromPlugin), true
}

// problemSentences is the sentences LineWith prints, joined as it joins
// them, without the prefix and the closing period; "" for none. notice is
// read as LineWith reads it. They are the end line's part 2 (EndLine, card
// ENDLINE1).
func problemSentences(d *digest.Digest, notice string) string {
	var sentences []string

	if d.Fired(report.DetectorDigestUnknown) {
		sentences = append(sentences, fmt.Sprintf("digest unknown (%s)", reasonList(d.Coverage.Reasons)))
	}
	switch notice {
	case ChecksOff, ChecksOffRest, ChecksOn:
		sentences = append(sentences, notice)
	}
	if d.Fired(report.DetectorDigestTruncated) {
		sentences = append(sentences, "digest truncated (some fields were cut to stay under the size ceiling)")
	}
	if sf := d.SilentFailures; d.Fired(report.DetectorSilentFailure) {
		// The count is the failures that fired the line, in this turn only.
		// When lookups or missing programs were set aside the line says how
		// many, so its numbers add up to the turn's failed calls. The
		// report's "failed calls" counts the whole session, both included, so
		// it reads higher when an earlier turn also failed a call.
		s := fmt.Sprintf("%d recorded failure%s", sf.Counted(), plural(sf.Counted()))
		var aside []string
		if sf.FailedLookups > 0 {
			aside = append(aside, fmt.Sprintf("%d failed lookup%s", sf.FailedLookups, plural(sf.FailedLookups)))
		}
		if sf.MissingPrograms > 0 {
			aside = append(aside, fmt.Sprintf("%d missing program%s", sf.MissingPrograms, plural(sf.MissingPrograms)))
		}
		if len(aside) > 0 {
			s += ", besides " + strings.Join(aside, " and ")
		}
		sentences = append(sentences, s)
	}
	if m := d.MaskedRuns; d.Fired(report.DetectorMaskedRun) {
		sentences = append(sentences, maskedSentence(m.Runs))
	}
	tb := d.TestBending
	var first string
	if len(tb.TestsOnlyThenGreen) > 0 {
		p := tb.TestsOnlyThenGreen[0]
		first = fmt.Sprintf("#%d → #%d", p[0], p[1])
	}
	if s, ok := pairSentence("test command failed, then the only recorded edits were to files named like tests, then it passed",
		first, len(tb.TestsOnlyThenGreen)+tb.TestsOnlyThenGreenOmitted); ok && d.Fired(report.DetectorTestsOnlyThenGreen) {
		sentences = append(sentences, s)
	}
	// The flaky pair names each run's outcome by its seq: the pair may have
	// failed first, and "passed and failed" would tell that order backwards.
	first = ""
	if len(tb.Flaky) > 0 {
		p := tb.Flaky[0]
		a, b := p.Outcomes()
		first = fmt.Sprintf("#%d %s, #%d %s", p.Seqs[0], a, p.Seqs[1], b)
	}
	if s, ok := pairSentence("same test command had both outcomes with no recorded file edit between",
		first, len(tb.Flaky)+tb.FlakyOmitted); ok && d.Fired(report.DetectorFlakyPair) {
		sentences = append(sentences, s)
	}
	// The count is what the turn held, not what truncate left of the list: the
	// sum Fired asks, so the sentence never says 0 for a finding that fired.
	if n := len(d.Declarations.WithoutExecution) + d.Declarations.WithoutExecutionOmitted; d.Fired(report.DetectorDeclarationWithoutExecution) {
		sentences = append(sentences, fmt.Sprintf("%d declaration%s without recorded execution", n, plural(n)))
	}

	return strings.Join(sentences, ". ")
}

// continuation is the lead of every line after the first: spaces as wide as
// the prefix, so the text aligns under the first character after it.
func continuation() string { return strings.Repeat(" ", len([]rune(prefix))) }

// pointer is the last line of every line this package renders: the report
// command for the session, under the text.
func pointer(sessionID string, fromPlugin bool) string {
	s := continuation() + "→ rashomon report" // → RIGHTWARDS ARROW
	if fromPlugin {
		s = continuation() + "→ /rashomon:report"
	}
	// A turn that named no session (digest.Sessionless) has no session to
	// point at, so the pointer is the whole report -- which is also where the
	// calls that arrived without a session id are counted. Not the sanitiser's
	// "unknown", which names a session nobody has, and not any real id, which
	// would be the guess the no_session_id reason exists to refuse.
	if sessionID != "" {
		s += " --session " + sanitizeSessionID(sessionID)
	}
	return s
}

// maskedSentence renders the masked-status trigger: the count of this turn's
// build and test calls that recorded ok while their line did not return the
// runner's exit status (`make test 2>&1 | tail -40`, `go test ./... ; echo
// $?`, `npm test || true`), with no later run matched to the same runner in
// the same directory that returned it, beside a final message that claims a
// pass and names no failure (report.MaskedRuns).
//
// It says what is missing from the evidence, never what the runner did: the
// tests may have passed. Not "failed", and not "unverified" either, which
// reads as a finding about the work: a pass was claimed, and the exit status
// that would back it was not recorded; the reader is pointed at the rows.
func maskedSentence(n int) string {
	if n == 1 {
		return "pass claimed; exit status of 1 build or test run not recorded"
	}
	return fmt.Sprintf("pass claimed; exit status of %d build or test runs not recorded", n)
}

// pairSentence renders one test-bending trigger: the fixed sentence, then the
// first pair (as its caller formatted it), then how many more pairs there
// were. One pair, not all: the line has to stay short, and the report lists
// every one.
//
// n is the list's length plus what truncate cut from it, so a pattern
// survives a truncated digest. When truncate cut the whole list there is no
// pair left to print (first is empty), and the sentence says how many without
// one -- the finding is still a fact, and the report still has the seqs.
//
// The wording is the record's, never a motive: "the only recorded edits
// were to files named like tests", "no recorded file edit between". Not
// "only test files were edited" or "nothing changed": a `cat a > b` between
// the runs is a shell read the record does not count as an edit, and the
// report prints that limit where this line has no room to. So
// the line says "recorded" itself, and "named like tests", which is all the
// label knows.
func pairSentence(text, first string, n int) (string, bool) {
	if n == 0 {
		return "", false
	}
	if first == "" {
		return fmt.Sprintf("%s (%d time%s)", text, n, plural(n)), true
	}
	s := fmt.Sprintf("%s (%s", text, first)
	if n > 1 {
		s += fmt.Sprintf(", %d more", n-1)
	}
	return s + ")", true
}

// reasonList joins a digest's own fixed reason vocabulary for display. There
// is deliberately no fallback to "no reason recorded": every path that sets
// d.Unknown or a non-verified Coverage.State also adds at least one reason
// (digest's buildTurnCoverage and Empty both do), so an empty list here would
// be this package's own bug, not a fact about the store, and hiding it behind
// a friendly default would make that bug quieter rather than louder.
func reasonList(reasons []string) string {
	return strings.Join(reasons, ", ")
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// sanitizeSessionID bounds and cleans the one value on this line that did not
// originate in this package's own vocabulary.
//
// session_id arrives on the Stop payload's stdin JSON, which Claude Code
// itself generates rather than a tool call or a transcript -- a materially
// different threat model from shape.program's -- but the boundary guarantee
// encoding/json gives the digest is exactly the one the spec says is not a
// defence for THIS package: whatever reaches d.SessionID gets restored to
// plain bytes the moment it is handed to fmt, so this still caps length and
// keeps only an allowlist of id-shaped runes, the same allowlist
// install.go's shellQuote uses to decide a path needs no quoting at all.
// Nothing here needs the quoting half of that pattern: an id built only from
// this allowlist can never contain a space, a newline or an escape byte to be
// quoted against.
func sanitizeSessionID(s string) string {
	// The store's bound on an id it keeps verbatim (store.isPlainSegment),
	// so an id the store kept as its run directory's name is printed whole,
	// and anything longer, which is no Claude Code session id, adds at most
	// this much to the line a reader sees.
	const maxLen = 128
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-' || r == '_' || r == '.' || r == ':':
		default:
			continue
		}
		b.WriteRune(r)
		if b.Len() >= maxLen {
			break
		}
	}
	if b.Len() == 0 {
		return "unknown"
	}
	return b.String()
}

// PreviousTurn marks a line as being about the turn before the one just
// started. The catch-up path prints it when the next prompt is sent, one
// turn late, and a reader who has moved on needs to know which turn it means.
// Every continuation line moves under the longer prefix: a value line has
// three.
func PreviousTurn(line string) string {
	previous := mark + " rashomon, previous turn: "
	line = strings.Replace(line, prefix, previous, 1)
	return strings.ReplaceAll(line, "\n"+continuation(), "\n"+strings.Repeat(" ", len([]rune(previous))))
}
