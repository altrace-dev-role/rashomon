package report

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The first screen and the autosteer block (card REPORT1a). The report was
// the tables; a reader came for the story and had to find it in them. So a
// session opens with a few lines that say what the record shows of the last
// Stop, the calls, the notes the agent was given and the gates, each one the
// number or the sentence a table below gives, and then the tables. Every
// number here is a count of records with their seqs beside it, and a count
// the report did not take reads unknown or not read, never 0.

// maxStoryGates is how many gates the story names before `and <k> more`.
const maxStoryGates = 4

// maxListedSeqs is how many seqs a line lists before `and <k> more`; --json
// lists them all.
const maxListedSeqs = 6

// maxListedSubagents is how many subagents the text names before `and <k>
// more`; --json lists them all (report.md :231).
const maxListedSubagents = 6

// writeStory is the session's first screen: what it says of the last Stop,
// the record of calls, the AutoSteer counts, the gates, and the one finding
// of the account when the report sets the final message against a failure.
func writeStory(b *bytes.Buffer, sess Session) {
	if sess.SessionID == store.UnattributedSession {
		return
	}
	fmt.Fprintln(b, "  story")
	a := sess.Autosteer
	// The answer first (report.md :225 to :230): the last Stop's strict
	// claims not green (a gate state other than green, or no gate known;
	// not the done flag's decision, which no record keeps, so not what the
	// Stop flagged), the notes by pattern, when checks were off, and how far
	// to trust the record. Then the story as it was.
	fmt.Fprintf(b, "    strict claims not green%s\n", notGreenText(a))
	fmt.Fprintf(b, "    notes delivered by pattern: %s; acted on: not measured; ignored: not measured\n", notesByPattern(a))
	fmt.Fprintf(b, "    checks off: %s; steering off: not read\n", checksOff(sess))
	fmt.Fprintf(b, "    trust: %s\n", trustText(sess))
	switch {
	case a == nil:
		fmt.Fprintf(b, "    last Stop: not read; `rashomon report --session %s` reads it\n", pasteArg(sess.SessionID))
	case a.Stop == nil:
		fmt.Fprintln(b, "    last Stop: none recorded for this session")
	case a.Stop.From == StopFromUnrebuilt || a.Stop.From == StopFromOlder:
		// Not the Stop's line: say why, then the line read now on its own
		// row, as beside a rebuilt line (card RC-8).
		why := "this build cannot rebuild the line it printed"
		if a.Stop.From == StopFromOlder {
			why = "the record keeps no readings for that Stop"
		}
		fmt.Fprintf(b, "    last Stop: call %d; %s\n", a.Stop.Seq, why)
		now := a.Stop.ReadNow
		if now == "" {
			now = "no state line"
		}
		fmt.Fprintf(b, "    read now, not at the Stop: %s\n", now)
	case a.Stop.Sentence == "":
		fmt.Fprintf(b, "    last Stop: call %d; it printed no state line\n", a.Stop.Seq)
	default:
		at := ""
		if a.Stop.From == StopFromStopNewer {
			at = "; rebuilt by a newer rashomon"
		}
		fmt.Fprintf(b, "    last Stop: %s (call %d%s)\n", a.Stop.Sentence, a.Stop.Seq, at)
		if a.Stop.ReadNow != "" {
			fmt.Fprintf(b, "    read now, not at the Stop: %s\n", a.Stop.ReadNow)
		}
	}
	fmt.Fprintf(b, "    record: %d executions; %s\n", sess.Executions.Recorded, callOutcomes(sess))
	if a != nil && a.Stop != nil {
		if a.Clause == "" {
			fmt.Fprintln(b, "    autosteer: no notes, findings or checks to count")
		} else {
			fmt.Fprintf(b, "    autosteer: %s\n", a.Clause)
		}
		fmt.Fprintf(b, "    gates: %s\n", storyGates(a.Gates))
		var said []string
		for _, g := range a.Gates {
			if g.FileCheck != "" && !slices.Contains(said, g.FileCheck) {
				said = append(said, g.FileCheck)
				fmt.Fprintf(b, "    file check: %s\n", g.FileCheck)
			}
		}
		// The git-ignored files after the folders: they decide nothing.
		for _, g := range a.Gates {
			if g.GitIgnoredChanges != "" && !slices.Contains(said, g.GitIgnoredChanges) {
				said = append(said, g.GitIgnoredChanges)
				fmt.Fprintf(b, "    file check: %s\n", g.GitIgnoredChanges)
			}
		}
	}
	if sf := sess.SilentFailures; sf.Fires {
		fmt.Fprintf(b, "    account: the final message uses none of the %d failure words, and %d call%s failed\n",
			len(sf.AbsentWords), sf.Counted(), plural(sf.Counted()))
	}
	fmt.Fprintln(b, "    details below: the account, then the tables; the numbers are call seqs")
}

// callOutcomes is the failed-call count and the test runs of the session in
// one clause: the two numbers the tables below spell out.
func callOutcomes(sess Session) string {
	s := strconv.Itoa(sess.SilentFailures.Failed) + " failed call" + plural(sess.SilentFailures.Failed)
	if t := sess.TestRuns; t != nil && t.Runs > 0 {
		ok, failed, _, _ := t.totals()
		s += fmt.Sprintf("; %d test run%s (%d ok, %d failed)", t.Runs, plural(t.Runs), ok, failed)
	}
	return s
}

// storyGates names each gate with its state and the seq that state rests on:
// the last green run for a green gate, the last run otherwise.
func storyGates(gates []AutosteerGate) string {
	if len(gates) == 0 {
		return "none known for this project"
	}
	var parts []string
	for i, g := range gates {
		if i == maxStoryGates {
			parts = append(parts, fmt.Sprintf("and %d more", len(gates)-maxStoryGates))
			break
		}
		s := g.Name + " " + strings.ReplaceAll(g.State, "_", " ")
		if at := gateSeq(g); at != nil {
			s += " at #" + strconv.FormatInt(*at, 10)
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, "; ")
}

func gateSeq(g AutosteerGate) *int64 {
	if g.State == "green" && g.LastGreenSeq != nil {
		return g.LastGreenSeq
	}
	return g.LastRunSeq
}

// writeAutosteer is the autosteer block, after the test runs: nothing when
// the report did not read it or the session has no Stop, and otherwise
// delivered, findings, checks, lessons and unknown, each with the seqs the
// counts rest on.
func writeAutosteer(b *bytes.Buffer, a *Autosteer) {
	if a == nil {
		return
	}
	if a.Stop == nil {
		// The story says so ("last Stop: none recorded"); a block of zeros
		// here would read as counts taken.
		return
	}
	fmt.Fprintln(b, "  autosteer")
	fmt.Fprintf(b, "    delivered: %s\n", deliveredText(a.Delivered))
	writeFindings(b, a.Findings)
	if a.Mistakes != nil {
		fmt.Fprintf(b, "    mistakes against intent: %s\n", mistakesText(a.Mistakes))
	}
	fmt.Fprintf(b, "    checks: %s\n", checksText(a.Checks))
	fmt.Fprintf(b, "    lessons: %s\n", lessonsText(a))
	fmt.Fprintf(b, "    unknown: %s\n", unknownText(a.Unknown))
}

// deliveredText is `3 notes (2 task checks, 1 known fix) at #3, #9 with
// prompts p1, p2`: the count, the titles by count in first-seen order, and
// the seqs and prompts the notes carry.
func deliveredText(notes []AutosteerNote) string {
	if len(notes) == 0 {
		return "none"
	}
	var titles []string
	by := map[string]int{}
	var seqs []int64
	var prompts []string
	for _, n := range notes {
		if by[n.Title] == 0 {
			titles = append(titles, n.Title)
		}
		by[n.Title]++
		if n.Seq > 0 {
			seqs = append(seqs, n.Seq)
		}
		if n.PromptID != "" && !slices.Contains(prompts, n.PromptID) {
			prompts = append(prompts, n.PromptID)
		}
	}
	kinds := make([]string, len(titles))
	for i, t := range titles {
		kinds[i] = strconv.Itoa(by[t]) + " " + pluralTitle(t, by[t])
	}
	s := fmt.Sprintf("%d note%s (%s)", len(notes), plural(len(notes)), strings.Join(kinds, ", "))
	if len(seqs) > 0 {
		s += " at " + seqList(seqs)
	}
	if len(prompts) > 0 {
		s += " with prompt" + plural(len(prompts)) + " " + strings.Join(prompts, ", ")
	}
	return s
}

// pluralTitle is a title in number: the titles are noun phrases, and `es`
// follows the ones that end in a sibilant (a known fix, a task match).
func pluralTitle(title string, n int) string {
	switch {
	case n == 1:
		return title
	case strings.HasSuffix(title, "x"), strings.HasSuffix(title, "s"), strings.HasSuffix(title, "ch"):
		return title + "es"
	}
	return title + "s"
}

// notGreenText is the strict-claims line after its first four words: `: not
// read`, `: no Stop recorded`, or `, last Stop only: ` and the strict claims
// whose verdict is not green (a gate state other than green, or no gate
// known), maxStoryGates of them and then `and <k> more`, or none. The
// checkpoint keeps the last Stop's verdicts only, so the line says so. A
// claim is its class and verdict, never its words, with the seqs its gates
// rest on and the Stop's window mark (AutosteerClaim.EarlierWindow).
func notGreenText(a *Autosteer) string {
	switch {
	case a == nil:
		return ": not read"
	case a.Stop == nil:
		return ": no Stop recorded"
	}
	var parts []string
	for i, c := range a.NotGreen {
		if i == maxStoryGates {
			parts = append(parts, fmt.Sprintf("and %d more", len(a.NotGreen)-maxStoryGates))
			break
		}
		parts = append(parts, claimText(c))
	}
	s := strings.Join(parts, "; ")
	if len(parts) == 0 {
		s = "none"
	}
	if a.ClaimsOmitted > 0 {
		s += fmt.Sprintf("; %d more not kept", a.ClaimsOmitted)
	}
	return ", last Stop only: " + s
}

// claimText is `tests_pass stale (evidence #3, #5; no gate for 1; done flag
// read the Stop's turn)`. The window mark names the turns the done flag read
// at the Stop, the turns since the last edit where EarlierWindow is set; no
// verdict depends on it.
func claimText(c AutosteerClaim) string {
	evidence := "no evidence seq"
	if len(c.Evidence) > 0 {
		evidence = "evidence " + seqList(c.Evidence)
	}
	if c.NoGate > 0 {
		evidence += fmt.Sprintf("; no gate for %d", c.NoGate)
	}
	window := "done flag read the Stop's turn"
	if c.EarlierWindow {
		window = "done flag read the turns since the last edit"
	}
	return fmt.Sprintf("%s %s (%s; %s)", c.Class, strings.ReplaceAll(c.Verdict, "_", " "), evidence, window)
}

// notesByPattern is the notes the last Stop's replay counts as delivered, by
// title in first-seen order: `2 task checks, 1 known fix`. Whether the agent
// acted on a note or ignored it is not measured: no record labels either.
func notesByPattern(a *Autosteer) string {
	switch {
	case a == nil:
		return "not read"
	case a.Stop == nil:
		return "no Stop recorded"
	case len(a.Delivered) == 0:
		return "none"
	}
	var titles []string
	by := map[string]int{}
	for _, n := range a.Delivered {
		if by[n.Title] == 0 {
			titles = append(titles, n.Title)
		}
		by[n.Title]++
	}
	kinds := make([]string, len(titles))
	for i, t := range titles {
		kinds[i] = strconv.Itoa(by[t]) + " " + pluralTitle(t, by[t])
	}
	return strings.Join(kinds, ", ")
}

// checksOff is when the record holds no checks: before its first record when
// the start was not recorded, each gap, and after its last record when the
// end was not recorded. Steering off is not read: no record says when the
// notes were turned off.
func checksOff(sess Session) string {
	var parts []string
	if !sess.Coverage.StartRecorded {
		parts = append(parts, "before the first record (its start was not recorded)")
	}
	for _, g := range sess.Gaps {
		if g.Reason == store.GapPaused {
			parts = append(parts, fmt.Sprintf("paused %s to %s", stamp(g.FromUnixMS), stamp(g.ToUnixMS)))
		} else {
			parts = append(parts, fmt.Sprintf("%s, records removed %s to %s", g.Reason, stamp(g.FromUnixMS), stamp(g.ToUnixMS)))
		}
	}
	if !sess.Coverage.EndRecorded {
		parts = append(parts, "after the last record (its end was not recorded)")
	}
	if len(parts) == 0 {
		return "none in the record"
	}
	return strings.Join(parts, "; ")
}

// trustText is how far to trust the record, in four clauses the details
// below hold: the coverage state, the gaps, the records skipped as
// unreadable, and where the claims were read.
func trustText(sess Session) string {
	claims := "claims not read"
	if a := sess.Autosteer; a != nil && a.Stop != nil {
		claims = "claims read at the last Stop only"
	}
	return fmt.Sprintf("coverage %s; %s; %s; %s", orUnknown(sess.Coverage.State),
		countOf(len(sess.Gaps), "gap"), countOf(sess.SkippedRecords, "skipped record"), claims)
}

// countOf is `no gaps`, `1 gap` or `3 gaps`.
func countOf(n int, noun string) string {
	switch n {
	case 0:
		return "no " + noun + "s"
	case 1:
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// seqList is `#3, #9` and `and 2 more` past maxListedSeqs.
func seqList(seqs []int64) string {
	var parts []string
	for i, s := range seqs {
		if i == maxListedSeqs {
			parts = append(parts, fmt.Sprintf("and %d more", len(seqs)-maxListedSeqs))
			break
		}
		parts = append(parts, "#"+strconv.FormatInt(s, 10))
	}
	return strings.Join(parts, ", ")
}

// writeFindings is the findings line: with one finding the count and the
// finding on a line, and with more the count and a line each.
func writeFindings(b *bytes.Buffer, fs []AutosteerFinding) {
	switch len(fs) {
	case 0:
		fmt.Fprintln(b, "    findings: none")
	case 1:
		fmt.Fprintf(b, "    findings: 1 %s\n", findingText(fs[0]))
	default:
		fmt.Fprintf(b, "    findings: %d\n", len(fs))
		for _, f := range fs {
			fmt.Fprintf(b, "      %s\n", findingText(f))
		}
	}
}

// findingText is one finding: its title and seq, the gate it names, and
// whether a green run of that gate came after it. An open finding whose gate
// was green after it says why that run did not settle it, by its cause
// (recap's CauseHeld and CauseStale; report does not import recap), naming
// the run's call, never "that" (the PM's note dq, item 1); any other open
// finding keeps the words for no green run after it.
func findingText(f AutosteerFinding) string {
	s := f.Title + " at #" + strconv.FormatInt(f.Seq, 10)
	if f.Gate != "" {
		s += " (" + f.Gate + ")"
	}
	switch f.State {
	case "resolved":
		return s + ", resolved by #" + strconv.FormatInt(f.ResolvedBy, 10) + " green"
	case "open":
		if f.GreenSeq > 0 {
			green := strconv.FormatInt(f.GreenSeq, 10)
			switch f.Cause {
			case "held":
				return s + ", not resolved: green at #" + green + ", but a call may have written files after #" + green
			case "stale":
				return s + ", not resolved: green at #" + green + ", but files changed after #" + green
			}
		}
		return s + ", not resolved: no green run of it after"
	}
	return s + ", no gate named, so no run settles it"
}

// mistakesText is the owner's count line with the record seq each finding
// cites (two findings may cite one record): `1 caught at the act (at #7), 0
// reached the person, 0 missed; found later unknown (no trace is
// recorded)`, then `; 1 not settled (at #9)` and `; 1 fixed with no line (at
// #8)` when any. Missed prints at 0, since it is the miss count, and found
// later is never dropped, so an absent term never reads as zero.
func mistakesText(m *AutosteerMistakes) string {
	s := fmt.Sprintf("%d caught at the act%s, %d reached the person%s, %d missed%s; ", len(m.Caught), mistakeSeqs(m.Caught),
		len(m.Reached), mistakeSeqs(m.Reached), len(m.Missed), mistakeSeqs(m.Missed))
	if m.Later == nil {
		s += "found later unknown (no trace is recorded)"
	} else {
		s += fmt.Sprintf("%d found later%s", len(m.Later), mistakeSeqs(m.Later))
	}
	if len(m.Unsettled) > 0 {
		s += fmt.Sprintf("; %d not settled%s", len(m.Unsettled), mistakeSeqs(m.Unsettled))
	}
	if len(m.FixedUnprompted) > 0 {
		s += fmt.Sprintf("; %d fixed with no line%s", len(m.FixedUnprompted), mistakeSeqs(m.FixedUnprompted))
	}
	return s
}

// mistakeSeqs is ` (at #1, #99)`, or "" for none.
func mistakeSeqs(ms []AutosteerMistake) string {
	if len(ms) == 0 {
		return ""
	}
	parts := make([]string, len(ms))
	for i, m := range ms {
		parts[i] = "#" + strconv.FormatInt(m.Seq, 10)
	}
	return " (at " + strings.Join(parts, ", ") + ")"
}

// checksText is each expected evidence row with its state and the seq or the
// reason behind it: met at the gate's green run, unmet in the record's words,
// unknown and open as they are.
func checksText(cs []AutosteerCheck) string {
	if len(cs) == 0 {
		return "none expected"
	}
	parts := make([]string, len(cs))
	for i, c := range cs {
		s := c.Kind + " " + c.State
		switch {
		case c.State == "met" && c.Seq > 0:
			s += " at #" + strconv.FormatInt(c.Seq, 10)
		case c.State == "unmet" && c.Reason != "":
			s += " (" + c.Reason + ")"
		case c.State == "unknown":
			s += " (no readable state)"
		}
		parts[i] = s
	}
	return strings.Join(parts, "; ")
}

// lessonsText is the ledger's counts by tier and the lessons delivered this
// session, or not read when the report opened no ledger. The ledger is opened
// read-only, so one that does not check is named, not quarantined.
//
// A lesson comes in at proposed by two ways, and each runs only when a person
// runs it: `rashomon learn import`, a person's file (Ledger.Import), and
// `rashomon learn mine`, which proposes what this project's past sessions
// make a candidate of. So a proposed count of 0 does not say either looked,
// and the line says none is proposed and names the two in place of a zero; a
// count above 0 names them as where those lessons came from. Until the miner
// (4172f0ac) the line said that no lesson miner exists, and went on saying it.
func lessonsText(a *Autosteer) string {
	if a.Lessons == nil {
		return "not read here"
	}
	if a.Lessons.Unchecked {
		return fmt.Sprintf("the ledger did not check, so all %d read proposed (this project)", a.Lessons.Proposed)
	}
	s := fmt.Sprintf("%d approved, %d demoted (this project); none proposed by learn import or learn mine", a.Lessons.Approved, a.Lessons.Demoted)
	if a.Lessons.Proposed > 0 {
		s = fmt.Sprintf("%d approved, %d proposed by learn import or learn mine, %d demoted (this project)", a.Lessons.Approved, a.Lessons.Proposed, a.Lessons.Demoted)
	}
	// The overview's reader (lessonsSent): distinct learned lessons, or the
	// notes that carried one where a note names none, so the two forms agree.
	fired, notes, unnamed, _ := lessonsSent(a)
	if unnamed {
		fired = notes
	}
	if fired == 0 {
		return s + "; none fired this session"
	}
	return s + fmt.Sprintf("; %d fired this session", fired)
}

// unknownText is what the record cannot settle: masked runs with their calls
// and expected checks with no readable state.
func unknownText(us []AutosteerUnknown) string {
	if len(us) == 0 {
		return "none"
	}
	var masked []int64
	checks := 0
	for _, u := range us {
		if u.Kind == "masked run" {
			masked = append(masked, u.Seq)
		} else {
			checks++
		}
	}
	var parts []string
	if len(masked) > 0 {
		parts = append(parts, fmt.Sprintf("%d masked run%s (%s: exit status not read)", len(masked), plural(len(masked)), seqList(masked)))
	}
	if checks > 0 {
		parts = append(parts, fmt.Sprintf("%d expected check%s with no readable state", checks, plural(checks)))
	}
	return strings.Join(parts, "; ")
}
