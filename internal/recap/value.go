package recap

import (
	"slices"
	"strconv"
	"strings"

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
	b.WriteString(untrustedLine(v) + declareLines(v))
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
//
// At each count of names, a repository the line names that is not the
// snapshot's takes the longest text of its ladder (pathForms) with which the
// whole line fits, else its shortest, and the line prints whole (send-41 item
// 7's fit, accepted in ruling 183 item 5): names drop only where even the
// shortest path leaves the line over.
func fitted(v verify.StopView, lead string) string {
	s := laddered(v, lead, maxGateNames, false)
	for k := maxGateNames - 1; k >= 1 && columns(lead+s+".") > lineColumns; k-- {
		s = laddered(v, lead, k, false)
	}
	if columns(lead+s+".") > lineColumns {
		if short := laddered(v, lead, 1, true); columns(short) < columns(s) {
			s = short
		}
	}
	return s
}

// laddered is the sentence naming k programs at the first rung of the path
// ladder whose line fits after lead, else at the last rung, where the next
// rung prints the same: a line that names no other repository renders once
// where it fits, twice where it does not.
func laddered(v verify.StopView, lead string, k int, short bool) string {
	s := sentenceAt(v, k, short, 0)
	for step := 1; columns(lead+s+".") > lineColumns; step++ {
		next := sentenceAt(v, k, short, step)
		if next == s {
			break
		}
		s = next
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
	return sentenceAt(v, k, short, 0)
}

// sentenceAt is sentence with another repository named at the path ladder's
// rung step (gateSet.place).
func sentenceAt(v verify.StopView, k int, short bool, step int) string {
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
			return s + alsoUncheckedAt(v, short, step)
		}
	}
	s := rowSentence(v, k, short, step)
	if s != "" {
		s += tail
	}
	if s != "" && v.Summary.Advisory() {
		s += "; advisory only"
	}
	if c := v.Summary.FindingsClause(); s != "" && c != "" {
		s += "; " + c
	}
	if s != "" {
		s += alsoUncheckedAt(v, short, step)
	}
	return s
}

// alsoUncheckedAt is, where verify gives the row a repository the turn also
// wrote in with no check counting there (Summary.AlsoUnchecked), that
// repository in S1's words at the path ladder's rung step, last on the line,
// after every clause about the row's own checks, so none of them reads as
// said of it: a row that leads with a check of its own never leaves an edit
// elsewhere unspoken (the owner's items (dd) and (s); row T91, rulings 199
// item 4 and 201 item 2). A line that prints nothing stays silent.
func alsoUncheckedAt(v verify.StopView, short bool, step int) string {
	t := turnGates(v)
	t.short = short
	t.step = step
	return t.alsoUncheckedClause(v)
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
	// A pass in another repository names it (9(g), ruling 197 item 7): "in
	// <place>" where the frame places the run, elsewhere's phrase where the
	// line would say "after the last edit".
	in, after := "", " after the last edit"
	if p := t.place(g.Root()); p != "" {
		in = " in " + p
		after, _ = elsewhere(v, g, n.Green, p)
	}
	if v.Turn.Writes == 0 {
		// No edit its gate counts, so no "after the last edit"; an edit
		// where no gate counts is still an edit, so "no edits" reads only
		// where the turn edited no file in any repository (FilesEdited, row
		// T91's family, ruling 201 item 2).
		lead := "no edits"
		if edited := v.Turn.FilesEdited(); edited > 0 {
			lead = filesEdited(edited)
		}
		return lead + "; " + name + " failed (call " + red + "), then " + passed + in + " (call " + green + ")" + with
	}
	files := filesEdited(v.Turn.FilesEdited())
	if n.TestOnly && n.Changed == v.Turn.FilesEdited() {
		files = testFiles(n.Changed, n.Shell)
		if n.Shell && n.Call != 0 && n.Comparable {
			return files + " (call " + strconv.FormatInt(n.Call, 10) + "); " + name + " failed before it (call " + red +
				") and " + passed + in + " after it (call " + green + ")" + with
		}
	}
	return files + "; " + name + " failed (call " + red + "), then " + passed + after + " (call " + green + ")" + with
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
// programs, and their <seq> the latest of their runs (D5, D6). The count of
// files edited is every file the turn edited, in any repository
// (FilesEdited, ruling 201 item 2).
func rowSentence(v verify.StopView, k int, short bool, step int) string {
	t := turnGates(v)
	t.short = short
	t.step = step
	files := filesEdited(v.Turn.FilesEdited())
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
		// A run failed by its exit whose exit the record questions (rulings
		// 84 and 85): both facts, never that the tests failed.
		if s, ok := unknownQuestioned(t, g); ok {
			return s
		}
		where, _ := t.when(v, g)
		return t.name(g) + " ran" + where + " (call " + seqOf(g) + "); its result is not in the record"
	case verify.RowRed:
		return t.red(v, files, k)
	case verify.RowMasked:
		if g := t.first(verify.MaskedInconclusive); g != nil {
			where, _ := t.when(v, g)
			if stage := droppingStage(g.LastRun); stage != "" {
				return t.name(g) + " ran" + where + ", but " + stage + " hid its result (call " + seqOf(g) + ")"
			}
			return t.name(g) + " ran" + where + "; its exit status was hidden by its line (call " + seqOf(g) + ")"
		}
	case verify.RowBackgrounded:
		if g := t.first(verify.Backgrounded); g != nil {
			where, _ := t.when(v, g)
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
		return "no edits; " + t.framedWhere(k) + " (call " + t.greenSeq() + ")" + t.fromOutput()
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
		// Indexed is the Stop's own reading, on a replay of it that reads no
		// index (card RC-8).
		if v.Indexed || v.Index != nil && len(v.Index.Entries) > 0 {
			return files + "; no known test or build applies to these files"
		}
		return files + "; no test or build is known for this project yet"
	case verify.RowUnnamedWrite:
		return t.unnamedWrite(v, k, files)
	case verify.RowVerified:
		// The row is read only where the green runs follow the last edit, so
		// "verified" says it; a run with other arguments takes the columns
		// "after the last edit" held (GATE-BIND1, D-c). Every green in
		// another repository names it, after the start repository's (T13's
		// words; 9(g), ruling 197 item 7).
		return "verified - " + t.passedWhere(v, k, " after the last edit", false) + t.fromOutput()
	case verify.RowFindings:
		return files + "; " + t.passedWhere(v, k, " after the last edit", true) + t.fromOutput() + "; " + v.Summary.Sentence
	}
	return ""
}

// red is the red row's sentence: the red turn gate of the best kind
// (leadRed), where its last run was and whether it has run since, then the
// other failed checks, at most k named (alsoFailed), then the checks this
// turn's edit left not run (notRunBeside, row T33) and the passes
// (passedBeside, row T33), both of the repositories no failed check stands in;
// the count of files edited leads where the turn edited a file, in any
// repository (row T91).
func (t gateSet) red(v verify.StopView, files string, k int) string {
	wrote := v.Turn.FilesEdited() > 0
	g := t.leadRed()
	if g == nil {
		return ""
	}
	also := t.alsoFailed(v, g, k)
	if wrap(g) == verify.WrapRead {
		// Its runner's summary said failed, whatever the wrapper exited.
		_, since := t.when(v, g)
		in := ""
		if p := t.place(g.Root()); p != "" {
			in = " in " + p
		}
		s := t.name(g) + " failed in " + ranIn(g) + in + " (call " + seqOf(g) + ")"
		if since {
			s += " and has not run since"
		}
		if wrote {
			s = files + "; " + s
		}
		return s + also + t.notRunBeside(v) + t.passedBeside(v, k)
	}
	verb := exitWords(g.LastRun)
	if g.LastRun != nil && g.LastRun.OutcomeFrom == verify.SourceOutput {
		verb = "failed"
	}
	where, since := t.when(v, g)
	s := t.name(g) + " " + verb + where + " (call " + seqOf(g) + ")" + fromOutput(g.LastRun)
	if since {
		s += " and has not run since"
	}
	if wrote {
		s = files + "; " + s
	}
	return s + also + t.notRunBeside(v) + t.passedBeside(v, k)
}

// alsoUncheckedClause is "; " and noneKnown's words for the repository the
// turn also wrote in where no check counts (verify's Summary.AlsoUnchecked),
// "" where there is none: after a row's own words, a failed check's among
// them, the line still names a repository the turn edited with nothing known
// there, which it would otherwise not speak of.
func (t gateSet) alsoUncheckedClause(v verify.StopView) string {
	root, ok := v.Summary.AlsoUnchecked()
	if !ok {
		return ""
	}
	return "; " + t.noneKnown(root)
}

// noneKnown is S1's words for root, a repository the turn wrote in where no
// check counts: "no test or build is known for <where> yet", the repository
// named where it is not the snapshot's (place), "this project" where it is,
// as the no-gate row says (ruling 185 item 4).
func (t gateSet) noneKnown(root string) string {
	where := "this project"
	if p := t.place(root); p != "" {
		where = p
	}
	return "no test or build is known for " + where + " yet"
}

// unverified is the unverified row's sentence: an earlier turn's edit in a
// repository the turn did not touch, not run since, leading the turn's greens
// (S5, earlierEdit); a gate not run after the last edit beside the greens, or
// none run; with no write, a run that checked
// nothing or only part of the project; with writes, a run after the last
// edit that checked nothing, where no gate is green; and, under the advisory
// cap, greens alone, which are not established gates (D38).
func (t gateSet) unverified(v verify.StopView, k int, files string) string {
	if root, ok := v.Summary.Unchecked(); ok {
		// The turn wrote in a repository where no check counts (a written
		// entry of the turn, verify's TurnSummary): S1's words (noneKnown).
		// Its count is every file the turn edited (FilesEdited): the write
		// the row is about is one no gate covers, which PathsWritten leaves
		// out, so "0 files edited" would be the false line.
		return filesEdited(v.Turn.FilesEdited()) + "; " + t.noneKnown(root)
	}
	g := t.notRun(v)
	if s := t.earlierEdit(v, g, k, files); s != "" {
		return s
	}
	if g != nil && g.Reason == verify.TreeChangedReason {
		// The gate ran after every edit the record names, and files it
		// lists moved after that by the check by file state (item 10). A
		// run read from a wrapper's output says "ran in a wrapper" in the
		// run by name's frame, where and then the one index, and names no
		// pipe (item 11a): with no "verified" on the line, "after the last
		// edit" is the word that the run checked the edit.
		where, _ := t.when(v, g)
		ran := " passed" + where + " (call " + seqOf(g) + ")" + fromOutput(g.LastRun)
		if wrap(g) == verify.WrapRead {
			ran = " ran in " + ranIn(g) + " and passed" + where + " (call " + seqOf(g) + ")"
		}
		s := t.name(g) + ran + "; " + changedAfter(g)
		if v.Turn.FilesEdited() > 0 {
			s = files + "; " + s
		}
		return s
	}
	if v.Turn.Writes == 0 && g != nil {
		// No edit the gate counts (gate order, which Writes decides); the
		// files lead still counts an edit where no gate counts (FilesEdited,
		// ruling 201 item 2).
		lead := ""
		if v.Turn.FilesEdited() > 0 {
			lead = files + "; "
		}
		if g.LastRun == nil {
			// No run of the gate is in the record, so no line says it ran
			// and none says what it checked: silence over a false line
			// (INFER-FALSE1, B303: "ran in an earlier turn ... (call 0)").
			// The files lead is no "ran" line: it counts the edits and says
			// nothing of the gate. Where the turn also wrote in a repository
			// with no check known (AlsoUnchecked), S1's clause completes the
			// line, so that edit is spoken of; with none, silence stays.
			if _, ok := v.Summary.AlsoUnchecked(); ok {
				return strings.TrimSuffix(lead, "; ")
			}
			return ""
		}
		where, _ := t.when(v, g)
		switch g.Reason {
		case verify.EmptyRun:
			return lead + t.name(g) + " ran" + where + " and ran no checks (call " + seqOf(g) + ")"
		case verify.PartialOnly:
			return lead + t.name(g) + " ran on part of the project" + where + " (call " + seqOf(g) + ")"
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
		if where, before := t.when(v, g); !before {
			return files + "; " + t.name(g) + " ran" + where + " and ran no checks (call " + seqOf(g) + ")"
		}
	}
	switch {
	case g == nil && greens != "":
		return files + "; " + t.passedWhere(v, k, " after the last edit", true) + t.fromOutput()
	case g != nil && greens != "" && t.greenElsewhere():
		// A green in another repository is named (9(g)), so "not run after
		// it" would read as that repository's edit: the gate not run leads,
		// in its own repository's words, as the owner's item (s) orders the
		// one not run first.
		return files + "; " + t.notRunAfter(g) + "; " + t.passedWhere(v, k, " after the last edit", true) + t.fromOutput()
	case g != nil && greens != "":
		return files + "; " + greens + " after the last edit" + t.fromOutput() + ", " + t.name(g) + " not run after it"
	case g != nil && g.Source == verify.SourceInferred:
		// The project's own command, which no rule names otherwise
		// (GATE-INFER1, W4); a declared gate keeps the line below.
		return files + ", " + t.name(g) + " not run after the last edit"
	}
	return files + ", no test or build run after the last edit"
}

// notRun is the gate the unverified row leads with: the first stale gate,
// else the first absent one; a gate S5 speaks of (sinceEarlier) goes after
// every other, so an earlier turn's row never leaves a not-run row of the
// turn's own off the line. With no such gate the choice is the one before S5.
func (t gateSet) notRun(v verify.StopView) *verify.GateState {
	var earlier *verify.GateState
	for _, s := range []verify.State{verify.Stale, verify.Absent} {
		for i := range t.gates {
			switch g := &t.gates[i]; {
			case g.State != s:
			case !sinceEarlier(v, g):
				return g
			case earlier == nil:
				earlier = g
			}
		}
	}
	return earlier
}

// sinceEarlier reports whether g is the row S5 speaks of (case D of ruling
// 185 item 3): off the turn (OffTurn, card F2) and not run since a named edit
// at its root (NotRunSinceEdit, the predicate LineRows reads it by), that edit
// before the turn's first seq, so "since an edit in an earlier turn" is the
// record's. A row the turn touched keeps its own words.
func sinceEarlier(v verify.StopView, g *verify.GateState) bool {
	return g.OffTurn() && g.NotRunSinceEdit() && g.LastWrite.Seq < thisTurn(v)
}

// earlierEdit is S5's line (send-41 line 36, ruling 183 item 5, ruling 189
// item 9) where g is a row it speaks of, else "": "<gate> has not run[ in
// <place>] since an edit in an earlier turn (call <edit>)" leads, the start
// repository in the usual words and another by name (item (s)), the call the
// last edit the gate has not run since (LastWrite); then the turn's greens,
// each call's group with its own place (when) and call, as S3 and S4 put
// them; the count of files edited leads where the turn wrote.
func (t gateSet) earlierEdit(v verify.StopView, g *verify.GateState, k int, files string) string {
	if g == nil || !sinceEarlier(v, g) {
		return ""
	}
	in := ""
	if p := t.place(g.Root()); p != "" {
		in = " in " + p
	}
	parts := []string{t.name(g) + " has not run" + in + " since an edit in an earlier turn (call " + strconv.FormatInt(g.LastWrite.Seq, 10) + ")"}
	for _, group := range t.byCall() {
		if greens, _ := group.passedFramed(k); greens != "" {
			where, _ := group.when(v, &group.gates[0])
			parts = append(parts, greens+where+" (call "+group.greenSeq()+")"+group.fromOutput())
		}
	}
	s := strings.Join(parts, "; ")
	if v.Turn.FilesEdited() > 0 {
		s = files + "; " + s
	}
	return s
}

// unnamedWrite is the sentence of the row a write the record cannot name
// holds: the greens and the call that may have written after them, or,
// where a write no call of the turn made holds a gate, that write's call
// (G11); the count of files edited leads where the turn wrote.
func (t gateSet) unnamedWrite(v verify.StopView, k int, files string) string {
	wrote := v.Turn.FilesEdited() > 0
	if call, ok := v.Summary.EarlierWrite(); ok {
		// Only a write no call of the turn made holds a gate (verify's
		// turnRowHeld, G11): that write's call is the one named.
		s := t.earlierWrite(k, call)
		if wrote {
			s = files + "; " + s
		}
		return s
	}
	greens := t.framedWhere(k)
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
}

// when places g's last run by seq (card 2.4r; ruling 193 item 5, ruling 194
// item 3). It reads the gate's own writes, the field the owed block reads, and
// never the turn's last write in another repository: before the last edit only
// where a write the gate counts (LastWrite, counted strictly after its green or
// last run, gates.go) comes after the run; else, with a write in the turn, a
// run of this turn reads after the last edit and an earlier turn's in an
// earlier turn; with no write, in this turn or in an earlier one. since if the
// run came before that write or the turn. A home red then an edit only in a
// sibling reads after the last edit at home, and the sibling's clause tells
// its edit (TestWHEN_AnEditOnlyElsewhereIsNotTheRunsLastEdit). A gate of a
// repository other than the snapshot's is placed by elsewhere.
func (t gateSet) when(v verify.StopView, g *verify.GateState) (where string, since bool) {
	var seq int64
	if g.LastRun != nil {
		seq = g.LastRun.Seq
	}
	if p := t.place(g.Root()); p != "" {
		return elsewhere(v, g, seq, p)
	}
	switch {
	case v.Turn.Writes > 0 && g.LastWrite != nil && seq < g.LastWrite.Seq:
		return " before the last edit", true
	case seq < thisTurn(v):
		return " in an earlier turn", true
	case v.Turn.Writes > 0:
		return " after the last edit", false
	}
	return " in this turn", false
}

// elsewhere is when for a gate whose repository is not the snapshot's, p its
// text (ruling 183 (c), ruling 131 (a)): the phrase names it and reads that
// repository's last edit, never the turn's, in send-41 item 7's words (ruling
// 183 item 5): a run before a write the gate counts after it (LastWrite, fail
// closed) is "before the last edit in p" (S2); else one before the turn's
// first seq is "in p in an earlier turn" (S3); else a run after the last edit
// the record places there (EditSeq, whichever turn made it) is "in p after
// the last edit there" (S4-c), and with none "in p in this turn". LastWrite
// alone cannot say S4-c: it counts only writes after the gate's green or last
// run, so an edit and then a red there left it nil. since where the run came
// before that edit or the turn.
func elsewhere(v verify.StopView, g *verify.GateState, seq int64, p string) (string, bool) {
	edit := g.EditSeq()
	switch {
	case g.LastWrite != nil && seq < g.LastWrite.Seq:
		return " before the last edit in " + p, true
	case seq < thisTurn(v):
		return " in " + p + " in an earlier turn", true
	case edit > 0 && edit <= seq:
		return " in " + p + " after the last edit there", false
	}
	return " in " + p + " in this turn", false
}

// filesEdited is the count slot with its noun in number (D88).
func filesEdited(n int) string {
	if n == 1 {
		return "1 file edited"
	}
	return strconv.Itoa(n) + " files edited"
}
