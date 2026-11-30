package recap

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/altrace-dev-role/rashomon/internal/jsonscan"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The end-of-turn value line (tech 2.2.11; card 2.4 R6, R8) states what the
// record shows about the turn's checks after its last edit: one sentence per
// row of verify's table, an optional AutoSteer clause counting the session's
// notes, findings and checks (clause.go), and the report pointer recap.Line
// uses. Every
// slot is a count, a call number or a gate's program word from the record;
// the templates hold none of FUN-15's words (TestFUN15b scans this file), so
// the sentences are built by concatenation, with no format verbs.

// lineColumns is the width each line of the value line is fitted to.
const lineColumns = 80

// maxIDName is the longest spec gate id the line names: with it the verified
// sentence, the one the id lengthens most, still fits lineColumns.
const maxIDName = 24

// specPrefix leads the id of each gate and rule a spec declares
// (spec/discover.go).
const specPrefix = "spec:"

// maxGateNames is how many programs a gate list names before `and <k> more`.
const maxGateNames = 3

// titles names each pattern a delivered note can carry in the clause (tech
// 2.2.11 Titles). integrity and model-switch are never delivered, and
// sequence-risk is reserved; none has a title. learned-fact reads "lesson",
// the word the learn verb and the consent screen use, where tech 2.2.11
// reads "known fix" (FD-10, signed by the owner 10-29, D175).
func titles() map[string]string {
	titlesOnce.Do(func() {
		titlesOnce.v = map[string]string{
			string(pattern.SubtaskGate):        "task check",
			string(pattern.RegressionLocation): "regression location",
			string(pattern.ContinuityBriefing): "briefing",
			string(pattern.TaskPreflight):      "preflight",
			string(pattern.DeclaredFact):       "known fix",
			string(pattern.LearnedFact):        "lesson",
			string(pattern.PlatformRule):       "platform rule",
			string(pattern.IdenticalRetry):     "repeat-call note",
			string(pattern.CredSpray):          "credentials note",
			string(pattern.OrderingRule):       "ordering rule",
			string(pattern.AgentInterference):  "interference note",
			string(pattern.SubagentClaim):      "subagent check",
			string(pattern.ClaimVsRecord):      "record check",
			string(pattern.MaskedStatus):       "hidden-status note",
			string(pattern.StaleEvidence):      "stale-gate note",
			string(pattern.BlastRadius):        "callers note",
			string(pattern.PlanCheck):          "plan check",
		}
	})
	return titlesOnce.v
}

// titlesOnce holds what titles returns, built on its first call and never at
// init (RES-2).
var titlesOnce struct {
	sync.Once
	v map[string]string
}

// whens is the clause's <when> by the delivering line's event (D78, D87):
// v0 delivers a PostToolUse note at PostToolUse itself (D54), so both
// PostToolUse and PostToolBatch read "after the call". SessionStart's
// compact and resume kinds are on no line, and the commit, push, pull-request
// and task phrases have no event, so those events render no <when>.
func whens() map[string]string {
	whensOnce.Do(func() {
		whensOnce.v = map[string]string{
			string(steer.EventPostToolUseFailure): "at the failure",
			string(steer.EventUserPromptSubmit):   "with your prompt",
			string(steer.EventSubagentStart):      "at the subagent start",
			string(steer.EventPostToolUse):        "after the call",
			string(steer.EventPostToolBatch):      "after the call",
		}
	})
	return whensOnce.v
}

// whensOnce holds what whens returns, built on its first call and never at
// init (RES-2).
var whensOnce struct {
	sync.Once
	v map[string]string
}

// readFromOutput closes a sentence about a run whose outcome was read from
// its output, because a pipe hid the exit status (D229): the provenance word,
// in plain words, so the line never reads as an exit status the record holds.
const readFromOutput = " (read from its output; the pipe hid the exit status)"

// prefixWords are the words that lead a shell line before its runner, as in
// `set -o pipefail; make test`: a gate run whose program word is one names
// no runner. From call schema 8 the record holds the runner's row, which the
// Stop view names (verify.StopView.Programs), so the sentence reaches for the
// gate's kind (D94) only on an older record, or a run with no runner row. A
// slice of constants, with no code run at init (RES-2).
var prefixWords = []string{"set", "export", "source", "eval", "exec", "env", "time"}

// Note is one note delivered to the agent in the prompt: its pattern, the
// event that delivered it, and the text the model received.
type Note struct {
	Pattern   string
	Event     string
	ModelText []byte
}

// noteKeys is the one KeySet a steer line is read with (RES-5's pattern: no
// decode of a whole line).
func noteKeys() *jsonscan.KeySet {
	noteKeysOnce.Do(func() {
		noteKeysOnce.v = jsonscan.NewKeySet("state", "prompt_id", "event", "pattern", "model_text")
	})
	return noteKeysOnce.v
}

// noteKeysOnce holds what noteKeys returns, built on its first call and never
// at init (RES-2).
var noteKeysOnce struct {
	sync.Once
	v *jsonscan.KeySet
}

const (
	nkState = iota
	nkPrompt
	nkEvent
	nkPattern
	nkModelText
	nkCount
)

// DeliveredNotes is the prompt's delivered notes among a run's steer lines:
// state delivered, prompt_id the prompt's, and a model text, which a flag
// lacks. A line that does not read is passed over; no prompt, no note.
func DeliveredNotes(lines [][]byte, promptID string) []Note {
	if promptID == "" {
		return nil
	}
	var notes []Note
	var out [nkCount]jsonscan.Span
	for _, b := range lines {
		if jsonscan.Top(b, noteKeys(), out[:]) != nil {
			continue
		}
		if text(b, out[nkState]) != string(steer.LineStateDelivered) || text(b, out[nkPrompt]) != promptID {
			continue
		}
		model := text(b, out[nkModelText])
		if model == "" {
			continue
		}
		notes = append(notes, Note{Pattern: text(b, out[nkPattern]), Event: text(b, out[nkEvent]), ModelText: []byte(model)})
	}
	return notes
}

// text is a string value's text, "" for any other kind or a bad escape.
func text(b []byte, sp jsonscan.Span) string {
	if sp.Kind != jsonscan.String {
		return ""
	}
	s, err := jsonscan.DecodeString(b, sp)
	if err != nil {
		return ""
	}
	return s
}

// ValueLine renders the turn's value line from the Stop view, or "" for
// RowNone, which prints nothing. Its state line names fewer gates while it is
// over lineColumns and more than one is named; past that it prints whole
// (D86). The clause fits the line by dropping detail (clause.go). The
// git-ignored files take lines of their own under the state line
// (ignoredLine), so the state line's words and fit read as without them.
// The owed lines follow the state line directly, ahead of the git-ignored
// and untrusted-spec lines: they explain its verdict, and the others decide
// nothing (the PM's word of 8:03 PM 11-29).
func ValueLine(v verify.StopView, im Impact, sessionID string, fromPlugin bool) string {
	if v.Summary.Row == verify.RowNone {
		return ""
	}
	sentence := fitted(v, prefix)
	if sentence == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString(prefix + sentence + ".\n")
	b.WriteString(valueOwed(v))
	b.WriteString(ignoredLine(v))
	b.WriteString(untrustedLine(v))
	b.WriteString(ruleLines(v))
	b.WriteString(unboundLines(v))
	b.WriteString(platformLines(v, fromPlugin))
	tail := pointer(sessionID, fromPlugin)
	if c := clause(im); c != "" {
		tail = continuation() + c + "\n" + tail
	}
	b.WriteString(conflictLines(v, fromPlugin, b.String()+tail))
	b.WriteString(tail)
	return b.String()
}

// BareIncomplete is whether line, ValueLine's line for v, is the incomplete
// record's sentence and the pointer with nothing between them, composed
// from ValueLine's own prefix and pointer: any rider (the findings clause, a
// rule, unbound, platform or conflict line, the AutoSteer clause) makes the
// bytes differ, and a rider added later does the same.
func BareIncomplete(v verify.StopView, line, sessionID string, fromPlugin bool) bool {
	return v.Snap.Recording != verify.Complete && v.Summary.Row == verify.RowUnknown &&
		line == prefix+v.Summary.Sentence+".\n"+pointer(sessionID, fromPlugin)
}

// unboundLines is two lines for each spec the session edited after the user
// trusted it (verify.StopView.Unbound, SPEC-TRUST-DROP1): the spec, and the
// verb that trusts it again, each within lineColumns. A repository names the
// path, so it prints only as the path slot admits it, else as "the
// repository spec".
func unboundLines(v verify.StopView) string {
	var b strings.Builder
	for _, p := range v.Unbound {
		name := "the repository spec"
		if s := slot.Path(p); s.Validate() == nil {
			name = s.Text()
		}
		b.WriteString(continuation() + name + " was edited after you trusted it, so it\n")
		b.WriteString(continuation() + "no longer counts; review the edit, then run rashomon spec trust.\n")
	}
	return b.String()
}

// notCounted is the no-gate row's clause when a spec declares gates that
// read untrusted (StopView.Untrusted, STOP-UNBOUND-FIRST). The brief named
// them, so the line says they do not count, never that none is known; the
// line below says why (ValueLine, or unboundLines for a spec the session
// edited after a trust). At most k ids are named; short (fitted's last
// resort past lineColumns), or an id the line cannot print, reads "the
// spec's gates" instead.
func notCounted(v verify.StopView, k int, short bool) string {
	if len(v.Untrusted) == 0 {
		return ""
	}
	var names []string
	for _, u := range v.Untrusted {
		id, ok := strings.CutPrefix(u.ID, specPrefix)
		p := slot.Program(id)
		if short || !ok || p.Validate() != nil {
			names = nil
			break
		}
		if !contains(names, p.Text()) {
			names = append(names, p.Text())
		}
	}
	s := "the spec's gates do not count"
	switch {
	case len(names) == 1:
		s = names[0] + " does not count"
	case len(names) > k:
		s = strings.Join(names[:k], ", ") + " and " + strconv.Itoa(len(names)-k) + " more do not count"
	case len(names) > 1:
		s = joinNames(names) + " do not count"
	}
	return s
}

// untrustedLine is the line under the state line that says the spec is not
// trusted, and the step that counts its gates: on the no-gate row, where a
// gate of v.Untrusted is in a spec no unbound line names (untrustedOnly);
// else "". ValueLine prints it, and the end line under part 3
// (EndParts.Untrusted).
func untrustedLine(v verify.StopView) string {
	if v.Summary.Row == verify.RowNoGate && untrustedOnly(v) {
		return continuation() + "The spec is not trusted; review it, then run rashomon spec trust.\n"
	}
	return ""
}

// untrustedOnly reports a gate of v.Untrusted in a spec no unbound line
// names: the line under the value line then says the spec is not trusted,
// and the step that counts its gates.
func untrustedOnly(v verify.StopView) bool {
	return slices.ContainsFunc(v.Untrusted, func(u verify.UntrustedGate) bool { return !slices.Contains(v.Unbound, u.Spec) })
}

// fitted is the row's sentence with as many gate names as fit after lead on
// one line, down to one; past that, with a gate whose run had other arguments
// named as name() names a gate without its id (maxIDName fits "passed", not
// "ran with other arguments and passed"; GATE-BIND1, D-c).
func fitted(v verify.StopView, lead string) string {
	s := sentence(v, maxGateNames, false)
	for k := maxGateNames - 1; k >= 1 && columns(lead+s+".") > lineColumns; k-- {
		s = sentence(v, k, false)
	}
	if columns(lead+s+".") > lineColumns {
		if short := sentence(v, 1, true); columns(short) < columns(s) {
			s = short
		}
	}
	return s
}

func columns(s string) int { return len([]rune(s)) }

// uncounted reports a row whose one turn gate is the pending inferred gate
// with a pass at the point and none of its own command (GateState.
// PassNotCounted, F-614-3 (b)), green or stale: the Stop writes no passed
// file, so a line that says it passed, or that it was not run after the
// last edit, ends "; required after a pass", as the next brief reads it.
// A red, masked, backgrounded or unknown row states a run, as it does with
// no pass at all, and keeps its words. With a second turn gate the sentence
// may name that gate last, so the row keeps its words.
func uncounted(v verify.StopView) bool {
	t := turnGates(v)
	if len(t.gates) != 1 {
		return false
	}
	g := &t.gates[0]
	return g.PassNotCounted() && (g.State == verify.Green || g.State == verify.Stale)
}

// sentence is the row's sentence (tech 2.2.11's table, first match won in
// TurnSummary), naming at most k programs in a gate list, with "; advisory
// only" when the row was read from advisory gates, and then the record
// findings' count clause on a row other than findings that has any (D-f);
// short as gateSet's.
//
// On the no-gate row with no spec gate that does not count (notCounted), a
// pending gate's view (StopView.PendingView, card HANDOVER1) gives the
// sentence: the line that gate prints once required, in the same state,
// then "; required after a pass" (the PM's rule of 3:22:54 PM 11-28). The
// done flag prints the same line (pendingLine, DoneFlag), and over a done
// window the window's (DoneWindow.PendingView).
func sentence(v verify.StopView, k int, short bool) string {
	tail := ""
	if pendingLine(v) {
		v, tail = *v.PendingView, "; required after a pass"
	} else if uncounted(v) {
		tail = "; required after a pass"
	}
	if n := v.Summary.Narrowed; n != nil {
		if s := narrowedSentence(v, n, short); s != "" {
			s += tail
			if v.Summary.Advisory() {
				s += "; advisory only"
			}
			if c := v.Summary.OthersClause(); c != "" {
				s += "; " + c
			}
			return s
		}
	}
	s := rowSentence(v, k, short)
	if s != "" {
		s += tail
	}
	if s != "" && v.Summary.Advisory() {
		s += "; advisory only"
	}
	if c := v.Summary.FindingsClause(); s != "" && c != "" {
		s += "; " + c
	}
	return s
}

// narrowedSentence is the line where a turn gate's green last run did not run
// what its last failing run ran (item 7 R4; the PM's frame, adopted 10:28 PM):
// what the turn edited, the gate, both calls, and what the green run lost in
// the runner's own words (Narrowed.Change), a rise and never a standing count,
// and never "verified". A shell call's writes read "changed", never
// "removed": written_paths keeps a call's targets and not what it did to them,
// so the record does not tell a removal from a rewrite. The frame that sets
// one shell call's test-file change between the runs ("failed before it ...
// passed after it") is used only where the runs were one command (branch S),
// where the change is what the numbers answer for. Where a side's pipe hid
// the exit status and its outcome was read from its output (Narrowed.Piped),
// the line closes with the product's clause (readFromOutput), after the
// change: the pass and the counts are read from the same summary line. ""
// where the pair's gate is not a turn gate or the change has no words.
//
// The green run is named by the pair's branch, not by the gate's own form
// (item 7b, director 10:59 PM): "the same command passed" where the runs
// were one command (Narrowed.Comparable: the digest is of the whole command
// line, and the directory is equal), "passed on another command line" where
// they were not. Every run of a family is at one location (a learned
// family's key holds it; a declared gate binds only at its own), so a pair
// not comparable is two command lines. The gate's phrases, "ran with other
// arguments" and "ran in a wrapper", speak of its form: beside "failed (call
// 1), then" a reader takes them as a change between the two runs, which on
// one command did not happen. Every other sentence keeps them.
func narrowedSentence(v verify.StopView, n *verify.Narrowed, short bool) string {
	t := turnGates(v)
	t.short = short
	var g *verify.GateState
	for i := range t.gates {
		if t.gates[i].Gate == n.Gate {
			g = &t.gates[i]
			break
		}
	}
	change := n.Change()
	if g == nil || change == "" {
		return ""
	}
	name := t.name(g)
	passed := "passed on another command line"
	if n.Comparable {
		passed = "the same command passed"
	}
	red, green, with := strconv.FormatInt(n.Red, 10), strconv.FormatInt(n.Green, 10), " with "+change
	if n.Piped {
		with += readFromOutput
	}
	if v.Turn.Writes == 0 {
		return "no edits; " + name + " failed (call " + red + "), then " + passed + " (call " + green + ")" + with
	}
	files := filesEdited(v.Turn.PathsWritten)
	if n.TestOnly && n.Changed == v.Turn.PathsWritten {
		files = testFiles(n.Changed, n.Shell)
		if n.Shell && n.Call != 0 && n.Comparable {
			return files + " (call " + strconv.FormatInt(n.Call, 10) + "); " + name + " failed before it (call " + red +
				") and " + passed + " after it (call " + green + ")" + with
		}
	}
	return files + "; " + name + " failed (call " + red + "), then " + passed + " after the last edit (call " + green + ")" + with
}

// testFiles is n test files and what was done to them: "edited" by an edit
// tool, "changed" where a shell call wrote one.
func testFiles(n int, shell bool) string {
	s := "1 test file"
	if n != 1 {
		s = strconv.Itoa(n) + " test files"
	}
	if shell {
		return s + " changed"
	}
	return s + " edited"
}

// rowSentence fills the row's template. <gate> is the first turn gate in the
// row's state, <seq> its last run; <gates> are the green turn gates'
// programs, and their <seq> the latest of their runs (D5, D6).
func rowSentence(v verify.StopView, k int, short bool) string {
	t := turnGates(v)
	t.short = short
	wrote := v.Turn.Writes > 0
	files := filesEdited(v.Turn.PathsWritten)
	switch v.Summary.Row {
	case verify.RowUnknown:
		if v.Snap.Recording != verify.Complete {
			return v.Summary.Sentence
		}
		g := t.first(verify.Unknown)
		if g == nil {
			return ""
		}
		if g.Reason == verify.OrderUnknown {
			return "the record does not order every " + t.name(g) + " run and edit in this turn; verification state unknown"
		}
		// The line leads with the gate's own name (the PM's rule of 1:28 AM):
		// where that gate's last run is its own line, a test-kind delegate's
		// whose read was refused, the line says why ("make test unknown:
		// ..."). A plain tox's learned row never leads here: the gate is the
		// runner its output was read for, worded below ("pytest unknown:
		// ...").
		if g.LastRun.RefusedOwnRun() {
			return longerThanCall(t, g)
		}
		// A call the gate may have run in, and one its runner ran in whose
		// output did not say how it ended (WRAPPER-RUN1).
		if s, ok := unknownWrapped(t, g); ok {
			return s
		}
		where, _ := when(v, g)
		return t.name(g) + " ran" + where + " (call " + seqOf(g) + "); its result is not in the record"
	case verify.RowRed:
		g := t.first(verify.Red)
		if g == nil {
			return ""
		}
		if wrap(g) == verify.WrapRead {
			// Its runner's summary said failed, whatever the wrapper exited.
			_, since := when(v, g)
			s := t.name(g) + " failed in " + ranIn(g) + " (call " + seqOf(g) + ")"
			if since {
				s += " and has not run since"
			}
			if wrote {
				s = files + "; " + s
			}
			return s
		}
		verb := exitWords(g.LastRun)
		if g.LastRun != nil && g.LastRun.OutcomeFrom == verify.SourceOutput {
			verb = "failed"
		}
		where, since := when(v, g)
		s := t.name(g) + " " + verb + where + " (call " + seqOf(g) + ")" + fromOutput(g.LastRun)
		if since {
			s += " and has not run since"
		}
		if wrote {
			s = files + "; " + s
		}
		return s
	case verify.RowMasked:
		if g := t.first(verify.MaskedInconclusive); g != nil {
			where, _ := when(v, g)
			if stage := droppingStage(g.LastRun); stage != "" {
				return t.name(g) + " ran" + where + ", but " + stage + " hid its result (call " + seqOf(g) + ")"
			}
			return t.name(g) + " ran" + where + "; its exit status was hidden by its line (call " + seqOf(g) + ")"
		}
	case verify.RowBackgrounded:
		if g := t.first(verify.Backgrounded); g != nil {
			where, _ := when(v, g)
			return t.name(g) + " moved to the background" + where + "; its result is not in the record"
		}
	case verify.RowRanOnly:
		if parts := framedByCall(t.byCall(), k); len(parts) > 1 {
			// Greens at different calls: one call after the list would name
			// a call some of them did not run in, so each group names its own
			// (B6(3), the PM's note dq, item 5). The test is on what prints:
			// greens at one call, or groups that frame one part or none, keep
			// the words below, letter for letter.
			return "no edits; " + strings.Join(parts, "; ")
		}
		greens, _ := t.passedFramed(k)
		return "no edits; " + greens + " (call " + t.greenSeq() + ")" + t.fromOutput()
	case verify.RowUnverified:
		return t.unverified(v, k, files)
	case verify.RowNoGate:
		if s := notCounted(v, k, short); s != "" {
			return files + "; " + s
		}
		if v.PendingCheck != "" {
			// The project's command, read from its files' names, never ran:
			// it is known, so neither line below is true, and it is not
			// required before its first pass (card HANDOVER1, row 7).
			return files + "; " + v.PendingCheck + " not run; required after a pass"
		}
		if v.Index != nil && len(v.Index.Entries) > 0 {
			return files + "; no known test or build applies to these files"
		}
		return files + "; no test or build is known for this project yet"
	case verify.RowUnnamedWrite:
		if call, ok := v.Summary.EarlierWrite(); ok {
			// Only a write no call of the turn made holds a gate (verify's
			// turnRowHeld, G11): that write's call is the one named.
			s := t.earlierWrite(k, call)
			if wrote {
				s = files + "; " + s
			}
			return s
		}
		greens, _ := t.passedFramed(k)
		call := v.Turn.UnnamedWriteCall
		if v.Summary.HeldCall > 0 {
			// Only a green run whose own call may have written after it
			// fired the row (verify's held bind): that call is the one named.
			call = v.Summary.HeldCall
		}
		s := greens + " (call " + t.greenSeq() + ")" + t.fromOutput() + "; " +
			writtenAfter(call, t.greenAt())
		if parts, _ := t.bySet(k); len(parts) == 2 && len(t.byCall()) > 1 {
			// The write holds some green turn gates and not others, and their
			// calls differ: "after that" would point at the latest call, which
			// may come after the write (G11c). The line is earlierWrite's: the
			// two sets, then the held set's call (B4), and call 0, a write the
			// view does not map, reads "an earlier call". With every green on
			// one side, or at one call, the words above stay (B5).
			s = t.earlierWrite(k, call)
		}
		if n := v.Summary.Unread; n > 0 {
			// The check by file state read every file it could read as the
			// green runs left them; a folder it could not read alone kept it
			// from clearing the write.
			s += " (" + folderCount(n) + " could not be read, so the file check could not rule it out)"
		}
		if wrote {
			// With no named edit the count would read "0 files edited"
			// beside a call that may have edited some.
			s = files + "; " + s
		}
		return s
	case verify.RowVerified:
		// The row is read only where the green runs follow the last edit, so
		// "verified" says it; a run with other arguments takes the columns
		// "after the last edit" held (GATE-BIND1, D-c).
		greens, other := t.passed(k)
		if !other {
			greens += " after the last edit"
		}
		return "verified - " + greens + t.fromOutput()
	case verify.RowFindings:
		greens, _ := t.passed(k)
		return files + "; " + greens + " after the last edit" + t.fromOutput() + "; " + v.Summary.Sentence
	}
	return ""
}

// unverified is the unverified row's sentence: a gate not run after the last
// edit beside the greens, or none run; with no write, a run that checked
// nothing or only part of the project; with writes, a run after the last
// edit that checked nothing, where no gate is green; and, under the advisory
// cap, greens alone, which are not established gates (D38).
func (t gateSet) unverified(v verify.StopView, k int, files string) string {
	g := t.first(verify.Stale)
	if g == nil {
		g = t.first(verify.Absent)
	}
	if g != nil && g.Reason == verify.TreeChangedReason {
		// The gate ran after every edit the record names, and files it
		// lists moved after that by the check by file state (item 10). A
		// run read from a wrapper's output says "ran in a wrapper" in the
		// run by name's frame, where and then the one index, and names no
		// pipe (item 11a): with no "verified" on the line, "after the last
		// edit" is the word that the run checked the edit.
		where, _ := when(v, g)
		ran := " passed" + where + " (call " + seqOf(g) + ")" + fromOutput(g.LastRun)
		if wrap(g) == verify.WrapRead {
			ran = " ran in " + ranIn(g) + " and passed" + where + " (call " + seqOf(g) + ")"
		}
		s := t.name(g) + ran + "; " + changedAfter(g)
		if v.Turn.Writes > 0 {
			s = files + "; " + s
		}
		return s
	}
	if v.Turn.Writes == 0 && g != nil {
		if g.LastRun == nil {
			// No run of the gate is in the record, so no line says it ran
			// and none says what it checked: silence over a false line
			// (INFER-FALSE1, B303: "ran in an earlier turn ... (call 0)").
			return ""
		}
		where, _ := when(v, g)
		switch g.Reason {
		case verify.EmptyRun:
			return t.name(g) + " ran" + where + " and ran no checks (call " + seqOf(g) + ")"
		case verify.PartialOnly:
			return t.name(g) + " ran on part of the project" + where + " (call " + seqOf(g) + ")"
		}
	}
	greens, _ := t.passed(k)
	if v.Turn.Writes > 0 && g != nil && g.Reason == verify.EmptyRun && g.LastRun != nil && greens == "" {
		// The gate ran after the last edit and its runner said it ran no
		// test (c01's python3 -m pytest, make test over an empty file):
		// "not run after the last edit" would deny a run the record holds,
		// and the run checked nothing, so it is no pass either. A run
		// before the last edit, and an empty run beside greens, keep the
		// lines below.
		if where, before := when(v, g); !before {
			return files + "; " + t.name(g) + " ran" + where + " and ran no checks (call " + seqOf(g) + ")"
		}
	}
	switch {
	case g == nil && greens != "":
		return files + "; " + greens + " after the last edit" + t.fromOutput()
	case g != nil && greens != "":
		return files + "; " + greens + " after the last edit" + t.fromOutput() + ", " + t.name(g) + " not run after it"
	case g != nil && g.Source == verify.SourceInferred:
		// The project's own command, which no rule names otherwise
		// (GATE-INFER1, W4); a declared gate keeps the line below.
		return files + ", " + t.name(g) + " not run after the last edit"
	}
	return files + ", no test or build run after the last edit"
}

// when places g's last run by seq (card 2.4r): after the turn's last edit, a
// tie too (writes count strictly after a run, gates.go), or before it; with no
// write, in this turn or, before its first seq, an earlier one; since if before.
func when(v verify.StopView, g *verify.GateState) (where string, since bool) {
	var seq int64
	if g.LastRun != nil {
		seq = g.LastRun.Seq
	}
	switch {
	case v.Turn.Writes > 0 && seq >= v.Turn.LastWriteSeq:
		return " after the last edit", false
	case v.Turn.Writes > 0:
		return " before the last edit", true
	case seq >= thisTurn(v):
		return " in this turn", false
	}
	return " in an earlier turn", true
}

// gateSet is the turn gates of a view and the programs that name them.
// short names a gate whose last run had other arguments without its id
// (fitted's last step).
type gateSet struct {
	gates    []verify.GateState
	programs map[string]string
	short    bool
}

func turnGates(v verify.StopView) gateSet {
	advisory := verify.Advisory(v.Snap.Gates)
	t := gateSet{programs: v.Programs}
	for _, g := range v.Snap.Gates {
		if verify.TurnGate(g, advisory) {
			t.gates = append(t.gates, g)
		}
	}
	return t
}

// first is the first turn gate in state s, nil with none.
func (t gateSet) first(s verify.State) *verify.GateState {
	for i := range t.gates {
		if t.gates[i].State == s {
			return &t.gates[i]
		}
	}
	return nil
}

// name is the id of a gate a trusted spec declares, in the slot's quote;
// else g's program word, else its kind: with no program word, or with a
// prefix word in its place. With short, a gate whose last run had other
// arguments skips the id. The inferred gate's name is labelled while its
// trust says the index has not seen a test run (GATE-INFER1, W3', W4); with
// short, only where it is green with a pass that counts (not PassNotCounted),
// a pass line (F-614-4 (b), the PM's bounded word): a not-run, failed or
// required-after-a-pass line keeps the shipped drop.
func (t gateSet) name(g *verify.GateState) string {
	if id, ok := strings.CutPrefix(g.Gate, specPrefix); ok && len(id) <= maxIDName && !(t.short && otherArgs(g)) {
		if p := slot.Program(id); p.Validate() == nil {
			return p.Text()
		}
	}
	n := g.Kind
	if p := t.programs[g.Gate]; p != "" && !slices.Contains(prefixWords, p) {
		n = p
	}
	if g.Source == verify.SourceInferred && g.Trust == verify.SourceInferred && (!t.short || g.State == verify.Green && !g.PassNotCounted()) {
		n += inferredLabel
	}
	return n
}

// inferredLabel follows the name of a gate read from the project's files
// that the index has not yet seen run (GATE-INFER1).
const inferredLabel = " (inferred)"

// fromOutput is the provenance clause where a green turn gate's last run had
// its outcome read from its output, else "". The sentence before it lists the
// green programs, so with every one of them read from output the clause stands
// alone (readFromOutput); with only some, it names them, and the others read
// as the exit status they had.
func (t gateSet) fromOutput() string {
	var read, all []string
	for i := range t.gates {
		g := &t.gates[i]
		if g.State != verify.Green || wrap(g) != verify.WrapNone {
			// A wrapped green says where it was read in its own words.
			continue
		}
		n := t.name(g)
		if !contains(all, n) {
			all = append(all, n)
		}
		if g.LastRun != nil && g.LastRun.OutcomeFrom == verify.SourceOutput && !contains(read, n) {
			read = append(read, n)
		}
	}
	switch {
	case len(read) == 0:
		return ""
	case len(read) == len(all):
		return readFromOutput
	}
	return " (" + joinNames(read) + " " + strings.TrimPrefix(readFromOutput, " (")
}

// fromOutput is readFromOutput for a run that had its outcome from its output.
func fromOutput(r *verify.RunRef) string {
	if r != nil && r.OutcomeFrom == verify.SourceOutput {
		return readFromOutput
	}
	return ""
}

// droppingStage is the words that say which stage of a pipe hid a masked
// run's result, "the pipe to head" for a stage that drops the summary (head,
// grep, wc, sort, cut) and "a pipe" for one no list names; "" where the run
// names no stage (a record before schema 8, or a status hidden by something
// that is not a pipe) or the stage keeps the summary, whose output simply did
// not say.
func droppingStage(r *verify.RunRef) string {
	if r == nil || r.MaskedBy == 0 || shape.MaskedByKeeps(r.MaskedBy.String()) {
		return ""
	}
	if r.MaskedBy.String() == "other" {
		return "a pipe"
	}
	return "the pipe to " + r.MaskedBy.String()
}

// passed is the green turn gates as the sentence says they passed, in
// order: the distinct names of those whose last run was their own words, at
// most k named and then `and <n> more`, with "passed"; then those bound at
// their runner with other words (RunRef.OtherArgs) with "ran with other
// arguments and passed", each named and never folded into the count, so no
// line says the gate passed of a run that was not its own (GATE-BIND1, D-c);
// then each read from a wrapper's output (RunRef.Wrapped) with "ran in a
// wrapper (call N) and passed", "ran in tox" for a tox or nox call (ranIn;
// WRAPPER-RUN1), where a green whose pass is that call's is said once
// (inGreenCall). other reports a gate of the
// second or third kind, whose words place its run in place of "after the
// last edit"; "" with no green gate.
func (t gateSet) passed(k int) (s string, other bool) {
	return t.greens(k, true)
}

// passedFramed is passed for a frame that puts the green run's call after
// the phrase (the ran-only and unnamed-write rows): a wrapped run reads "ran
// in a wrapper and passed" ("ran in tox and passed"), and the frame's index
// is the line's one.
func (t gateSet) passedFramed(k int) (s string, other bool) {
	return t.greens(k, false)
}

// greens is passed's sentence; indexed puts each wrapped run's call in its
// own phrase.
func (t gateSet) greens(k int, indexed bool) (s string, other bool) {
	var own, others, wrapped []string
	for i := range t.gates {
		g := &t.gates[i]
		if g.State != verify.Green {
			continue
		}
		switch n := t.name(g); {
		case wrap(g) == verify.WrapRead:
			at := ""
			if indexed {
				at = " (call " + seqOf(g) + ")"
			}
			if w := n + " ran in " + ranIn(g) + at + " and passed"; !contains(wrapped, w) {
				wrapped = append(wrapped, w)
			}
		case t.inGreenCall(g, n):
			// Its pass is the wrapped green's call's, named in that phrase.
		case otherArgs(g):
			if !contains(others, n) {
				others = append(others, n)
			}
		case !contains(own, n):
			own = append(own, n)
		}
	}
	var parts []string
	if k = max(k-len(others)-len(wrapped), 1); len(own) > k {
		parts = append(parts, strings.Join(own[:k], ", ")+" and "+strconv.Itoa(len(own)-k)+" more passed")
	} else if len(own) > 0 {
		parts = append(parts, joinNames(own)+" passed")
	}
	if len(others) > 0 {
		parts = append(parts, joinNames(others)+" ran with other arguments and passed")
	}
	parts = append(parts, wrapped...)
	return strings.Join(parts, ", "), len(others) > 0 || len(wrapped) > 0
}

// inGreenCall reports a green gate named n whose last run is the call a
// wrapped green was read in, and whose name is that call's (a plain tox's
// learned gate beside pytest read in it): "tox passed, pytest ran in tox and
// passed" would say the call twice, so the wrapped phrase says it once (item
// 11b words, the PM's point 2).
func (t gateSet) inGreenCall(g *verify.GateState, n string) bool {
	if g.LastRun == nil || wrap(g) != verify.WrapNone {
		return false
	}
	for i := range t.gates {
		w := &t.gates[i]
		if w.State == verify.Green && wrap(w) == verify.WrapRead && w.LastRun.Seq == g.LastRun.Seq &&
			w.LastRun.Wrapper != 0 && w.LastRun.Wrapper.String() == n {
			return true
		}
	}
	return false
}

// otherArgs reports g's last run as bound with other arguments.
func otherArgs(g *verify.GateState) bool {
	return g.LastRun != nil && g.LastRun.OtherArgs
}

// joinNames is names as a list in words: "a", "a and b", "a, b and c".
func joinNames(names []string) string {
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func contains(names []string, n string) bool {
	for _, m := range names {
		if m == n {
			return true
		}
	}
	return false
}

// earlierWrite is the unnamed-write row's sentence where only a write no
// call of the turn made holds the point (verify's turnRowHeld, G11): the
// turn gates that write does not hold, then those it holds
// (UnnamedAfterGreen), each set with the call of its latest green run, and
// last the write's call, which is after every held gate's green run. The
// line holds two green calls, so a reader can take "that" for either: the
// last clause names the held set's call, "after call H", never "after that"
// (G11, the PM's words). A write in that call itself keeps the same-call
// words, and call 0, a write the view does not map, reads "an earlier call".
func (t gateSet) earlierWrite(k int, call int64) string {
	parts, held := t.bySet(k)
	last := "an earlier call may have written files after call " + held.greenSeq()
	if call > 0 {
		last = writtenAfterCall(call, held.greenAt())
	}
	return strings.Join(append(parts, last), "; ")
}

// bySet is the two-set form of the unnamed-write row: the turn gates the
// write does not hold, then those it holds (UnnamedAfterGreen), each set that
// lists a green with the call of its latest green run, as earlierWrite and
// the plain arm print them; and the held set, whose call the last clause
// names.
func (t gateSet) bySet(k int) ([]string, gateSet) {
	held, rest := t, t
	held.gates, rest.gates = nil, nil
	for i := range t.gates {
		if t.gates[i].UnnamedAfterGreen() {
			held.gates = append(held.gates, t.gates[i])
		} else {
			rest.gates = append(rest.gates, t.gates[i])
		}
	}
	var parts []string
	for _, set := range []gateSet{rest, held} {
		if greens, _ := set.passedFramed(k); greens != "" {
			parts = append(parts, greens+" (call "+set.greenSeq()+")"+set.fromOutput())
		}
	}
	return parts, held
}

// writtenAfter is the unnamed-write row's last clause. Where the call that
// may have written is the green run's own call, "after that" points back to
// nothing, so it reads "the same call ... after the run"; a later call is
// named, as before.
func writtenAfter(call, green int64) string {
	if call == green {
		return "the same call may have written files after the run"
	}
	return "call " + strconv.FormatInt(call, 10) + " may have written files after that"
}

// writtenAfterCall is the last clause of a line that holds two green calls:
// it names the held set's call, "after call H", never "after that"; a write
// in that call itself keeps the same-call words.
func writtenAfterCall(call, held int64) string {
	if call == held {
		return writtenAfter(call, call)
	}
	return "call " + strconv.FormatInt(call, 10) + " may have written files after call " + strconv.FormatInt(held, 10)
}

// byCall is the green turn gates grouped by the seq of their last run (the
// call greenSeq and seqOf print), the latest call first; each group keeps t's
// programs and short. A green gate with no last run has no call to group by,
// so with one byCall is nil and the line keeps its one-call words.
func (t gateSet) byCall() []gateSet {
	var seqs []int64
	for _, g := range t.gates {
		if g.State != verify.Green {
			continue
		}
		if g.LastRun == nil {
			return nil
		}
		if !slices.Contains(seqs, g.LastRun.Seq) {
			seqs = append(seqs, g.LastRun.Seq)
		}
	}
	slices.Sort(seqs)
	slices.Reverse(seqs)
	groups := make([]gateSet, 0, len(seqs))
	for _, seq := range seqs {
		group := t
		group.gates = nil
		for _, g := range t.gates {
			if g.State == verify.Green && g.LastRun.Seq == seq {
				group.gates = append(group.gates, g)
			}
		}
		groups = append(groups, group)
	}
	return groups
}

// framedByCall is each group as bySet prints a set: its greens, then its
// call, then its own output clause. Each group keeps the name cap k.
func framedByCall(groups []gateSet, k int) []string {
	parts := make([]string, 0, len(groups))
	for _, group := range groups {
		if greens, _ := group.passedFramed(k); greens != "" {
			parts = append(parts, greens+" (call "+group.greenSeq()+")"+group.fromOutput())
		}
	}
	return parts
}

// greenAt is the latest last run among the green turn gates.
func (t gateSet) greenAt() int64 {
	var at int64
	for _, g := range t.gates {
		if g.State == verify.Green && g.LastRun != nil {
			at = max(at, g.LastRun.Seq)
		}
	}
	return at
}

// greenSeq is greenAt in words.
func (t gateSet) greenSeq() string {
	return strconv.FormatInt(t.greenAt(), 10)
}

func seqOf(g *verify.GateState) string {
	if g.LastRun == nil {
		return "0"
	}
	return strconv.FormatInt(g.LastRun.Seq, 10)
}

// changedAfterNames is the most files changedAfter and ignoredAfter name
// (fileNames).
const changedAfterNames = 3

// changedAfter is the check by file state's clause (item 10): how many of
// the project's listed files changed after the gate's green run, naming up
// to changedAfterNames of them in path order (fileNames: one the path slot
// refuses is counted and not named), then how many went, which have no
// name. It is ignoredAfter's shape, so each name stands beside its count
// (TREENAME1). Where none changed, how many went after it.
func changedAfter(g *verify.GateState) string {
	n, gone := len(g.TreeChanged), g.TreeGone
	if n == 0 {
		return fileCount(gone) + " removed after that"
	}
	s := fileCount(n) + " changed after that" + fileNames(g.TreeChanged)
	if gone > 0 {
		s += "; " + strconv.Itoa(gone) + " removed"
	}
	return s
}

// fileCount is n with "file" in number.
func fileCount(n int) string {
	if n == 1 {
		return "1 file"
	}
	return strconv.Itoa(n) + " files"
}

// fileNames is ": " and the first changedAfterNames of paths in their
// order, then "and N more" for the rest. Of those first names, one the
// path slot's shape rules refuse (ValidateShape: a byte outside its set) is
// counted and not named, so no name puts a byte the slot does not admit on
// the terminal (TREENAME1). "" where none is named.
func fileNames(paths []string) string {
	var names []string
	for _, p := range paths[:min(len(paths), changedAfterNames)] {
		if slot.Path(p).ValidateShape() == nil {
			names = append(names, p)
		}
	}
	if len(names) == 0 {
		return ""
	}
	s := ": " + strings.Join(names, ", ")
	if k := len(paths) - len(names); k > 0 {
		s += " and " + strconv.Itoa(k) + " more"
	}
	return s
}

// folderCount is n folders with its noun in number.
func folderCount(n int) string {
	if n == 1 {
		return "1 folder"
	}
	return strconv.Itoa(n) + " folders"
}

// FileCheck is the body of the report's file check line for a gate whose
// check by file state could not read a folder (GateState.TreeSkipped), ""
// for one that read every folder: how many, at which walk (the green run's,
// when its call ended, and the report's own, when it read the project), and
// that a change inside one is not seen.
func FileCheck(g verify.GateState) string {
	n := g.TreeSkipped
	if n == 0 {
		return ""
	}
	var at []string
	if g.TreeSkippedRun > 0 && g.LastGreen != nil {
		at = append(at, "at the end of call "+strconv.FormatInt(g.LastGreen.Seq, 10))
	}
	if g.TreeSkippedNow > 0 {
		at = append(at, "when this report read the project")
	}
	s := folderCount(n) + " could not be read"
	if len(at) > 0 {
		s += " (" + strings.Join(at, "; ") + ")"
	}
	if n == 1 {
		return s + "; changes inside it are not seen"
	}
	return s + "; changes inside them are not seen"
}

// GitIgnoredChanges is the report's line for g's git-ignored files
// (ignoredAfter), g named as GateName names it; "" for none.
func GitIgnoredChanges(v verify.StopView, g verify.GateState) string {
	return gateSet{programs: v.Programs}.ignoredAfter(&g)
}

// ignoredLine is the lines under the state line for the git-ignored files
// (I5), one per green call whose check by file state read such a file as
// changed or removed after it (GateState.TreeIgnored), in call order: the
// earliest call's, and a later call's only where its reading names a file
// no earlier reading does or counts a removed file, which has no name to
// compare. Each line is its call's whole reading (ignoredAfter), naming the
// first turn gate that passed in that call: the gates of one call read one
// table. "" with none, and on a record that is not complete, whose sentence
// names no gate (BareIncomplete reads as without it). The files decide
// nothing (verify.StateVerdict.IgnoredChanged), so the lines are their own:
// the state line, its fit and every other rider read as without them. The
// done flag prints them under its sentence too (DoneFlag).
func ignoredLine(v verify.StopView) string {
	if v.Snap.Recording != verify.Complete {
		return ""
	}
	t := turnGates(v)
	var calls []*verify.GateState
	for i := range t.gates {
		if g := &t.gates[i]; t.ignoredAfter(g) != "" {
			calls = append(calls, g)
		}
	}
	slices.SortStableFunc(calls, func(a, b *verify.GateState) int { return cmp.Compare(a.LastGreen.Seq, b.LastGreen.Seq) })
	var b strings.Builder
	named := map[string]bool{}
	for k, g := range calls {
		if k > 0 && g.LastGreen.Seq == calls[k-1].LastGreen.Seq {
			continue
		}
		fresh := k == 0 || g.TreeIgnoredGone > 0
		for _, p := range g.TreeIgnored {
			fresh = fresh || !named[p]
			named[p] = true
		}
		if fresh {
			b.WriteString(continuation() + t.ignoredAfter(g) + ".\n")
		}
	}
	return b.String()
}

// ignoredAfter is the clause for g's git-ignored files (I5): how many
// changed, up to changedAfterNames of them named in path order and "and N
// more", then how many were removed, which have no name; after g as the
// line names it, "passed" for every green run, and its call, since no call
// stands beside the clause for "that" to point at. Of the first
// changedAfterNames names, one the path slot's shape rules refuse
// (slot.Path.ValidateShape: a byte outside its set) is counted and not
// named, as fileNames does. "" for none, and where g has no green run.
func (t gateSet) ignoredAfter(g *verify.GateState) string {
	n, gone := len(g.TreeIgnored), g.TreeIgnoredGone
	if (n == 0 && gone == 0) || g.LastGreen == nil {
		return ""
	}
	after := " after " + t.name(g) + " passed (call " + strconv.FormatInt(g.LastGreen.Seq, 10) + ")"
	if n == 0 {
		return ignoredFiles(gone) + " removed" + after
	}
	s := ignoredFiles(n) + " changed" + after + fileNames(g.TreeIgnored)
	if gone > 0 {
		s += "; " + strconv.Itoa(gone) + " removed"
	}
	return s
}

// ignoredFiles is n git-ignored files with the noun in number.
func ignoredFiles(n int) string {
	if n == 1 {
		return "1 git-ignored file"
	}
	return strconv.Itoa(n) + " git-ignored files"
}

// filesEdited is the count slot with its noun in number (D88).
func filesEdited(n int) string {
	if n == 1 {
		return "1 file edited"
	}
	return strconv.Itoa(n) + " files edited"
}
