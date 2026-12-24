package verify

import (
	"cmp"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The words a learned gate carries for v0: where it came from, how far it is
// trusted, and a run's scope, which nothing in the record states yet.
const (
	sourceLearned = "learned"
	trustBuiltin  = "builtin"
	scopeUnknown  = "unknown"
)

// The GateOutput kinds the table reads (record_v5.go, GateOutput.Kind).
const (
	outSummaryPass = "summary_pass"
	outSummaryFail = "summary_fail"
	outFailLine    = "fail_line"
	outNoSummary   = "no_summary"
	outEmptyRun    = "empty_run"
	outUnread      = "unread"
	outPrintedPass = gateout.KindPrintedPass
	outPrintedFail = gateout.KindPrintedFail
)

// gateStates is the state of every gate family present at the point at
// (2.2.4): one GateState per family with a run at or before at, sorted by
// Gate then Family, from what classify returned. It is pure: no clock, no
// store, no spec, and its output does not depend on the order of its inputs.
//
// A family is a runner at a location (gateRun.family); a run with no family
// credits none and is counted elsewhere (TurnCounts). A run is at the point
// when its outcome is: its execution's Seq at or before at, so a run in
// flight at the point is not yet a run there. A spilled execution has no Seq
// (#104): the run stands from its declaration, since its execution follows
// it, and as the last run it is Unknown, OrderUnknown, at every point, never
// a pass, since when its outcome landed is not known (D33).
//
// Per family, the last run (by declaration Seq) decides the state by the
// table below, first match wins. The reference run is the last green run, or
// the last run where none is green; a run is green when no row before Stale
// matches it, so a backgrounded, masked, failed, unread or spilled run is
// never one.
// Writes count strictly after the reference run's declaration, not its
// execution: a write declared while the run was in flight may be one the run
// never saw, and counting it stales the gate rather than crediting it (D31).
// A write counts when it names a relevant path (Relevant); every write counts
// against every family, since a write has no location. An unnamed write
// counts in UnknownTarget alone and changes no state (D30): the turn's row is
// where it fails closed (TurnCounts.UnnamedWriteSeq).
//
// The Gate's kind is the family's (kindOf), read over the whole record, so a
// gate keeps one name at every point; Family is the full key. AgentCount's
// AgentType is nil for v0: classify's write carries no agent type, though the
// declaration has one.
//
// pt is the claim point, nil for one that read no file: with its Tree, a
// green last run whose tree moved since, by the session's unnamed write or by
// no write of its own, is Stale (bind, tree.go), but where the check by file
// state speaks for the move (vouch, from State and Listed); with its State,
// a green last run whose listed files moved since is Stale too, and one whose
// files all stand as it left them reads no unnamed write after it (item 10).
//
// keys is classify's: a family's root, the project whose files it covers, is
// its last run's at the point (card STALE-COVER1); a write outside it counts
// against the family nowhere (covers).
//
// Cost: one pass to bucket the runs, a sort per family, and one pass over the
// writes and the unnamed per family, then with a tree one more over the
// writes before the green run: O(R log R + F(W + U)).
func gateStates(runs []gateRun, writes []write, unnamed []int64, keys projectKeys, at int64, pt *Point) []GateState {
	byFamily := make(map[familyKey][]gateRun)
	for _, r := range runs {
		if k, ok := r.family(); ok {
			byFamily[k] = append(byFamily[k], r)
		}
	}
	out := make([]GateState, 0, len(byFamily))
	for k, fr := range byFamily {
		slices.SortFunc(fr, func(a, b gateRun) int { return cmp.Compare(a.Seq, b.Seq) })
		kind := kindOf(fr)
		fr = slices.DeleteFunc(fr, func(r gateRun) bool { s, _ := landed(r); return s > at })
		if len(fr) == 0 {
			continue
		}
		out = append(out, stateOf(k, kind, fr, writes, unnamed, keys.key(fr[len(fr)-1].project()), at, pt))
	}
	slices.SortFunc(out, func(a, b GateState) int {
		return cmp.Or(cmp.Compare(a.Gate, b.Gate), cmp.Compare(a.Family, b.Family))
	})
	return out
}

// landed is the Seq at which a run's outcome entered the record, and whether
// it is known: its execution's, or, where the execution was spilled, its
// declaration's, the earliest it can have been.
func landed(r gateRun) (seq int64, known bool) {
	if r.ExecSeq != nil {
		return *r.ExecSeq, true
	}
	return r.Seq, false
}

// kindOf is a family's kind, which names its gate: the last runner kind any
// of its runs records, in Seq order over the whole record, else the last
// run's inferred one. A runner whose recorded kind changed between versions
// takes the latest; the earlier one is not a second gate.
func kindOf(fr []gateRun) string {
	for i := len(fr) - 1; i >= 0; i-- {
		if fr[i].KindRecorded {
			return fr[i].Kind
		}
	}
	return fr[len(fr)-1].Kind
}

// fam is one family at the point, as the table reads it.
type fam struct {
	last    *gateRun
	green   *gateRun // the last green run; nil where none is
	ref     *gateRun // green, else last
	counted []write  // relevant named writes after ref and at or before at
	bound   treeBind // the last run's tree against the point's, where it is green
	// state is the check by file state's reading of the green last run's
	// listed files at the point, nil where it has none (item 10).
	state *StateVerdict
}

// gateRow is one line of the table: when it matches, the state and its reason.
type gateRow struct {
	when   func(f *fam) bool
	state  State
	reason func(f *fam) Reason
}

// gateTable is the decision table of 2.2.4 as data, first match wins. The last
// row matches every family; the Unknown after the loop is the fail-closed
// answer for a table missing it, never reached. A masked last run with a
// covered write after it is stale before it is masked (card F2c), as a red
// run with writes after it is red_then_writes (redReason). The trace of an
// interruption (lastInterruptTrace) sits above the questioned and the red
// rows: its output was kept unread because every failing line in it could
// have been the stop's, so the run is not known, and the reason says why
// (T88). Above the questioned row, so the word does not turn on whether the
// interrupted call also carries an exit code: that row would read the same
// run not known, with the reason outcome_unknown.
var gateTable = []gateRow{
	{lastBackgrounded, Backgrounded, func(*fam) Reason { return BackgroundLaunch }},
	{maskedThenWritten, Stale, func(*fam) Reason { return MaskedThenWrites }},
	{lastMasked, MaskedInconclusive, maskedReason},
	{lastEmptyRun, Absent, func(*fam) Reason { return EmptyRun }},
	{lastInterruptTrace, Unknown, func(*fam) Reason { return InterruptTrace }},
	{lastQuestioned, Unknown, func(*fam) Reason { return OutcomeUnknown }},
	{lastFailed, Red, redReason},
	{lastOutcomeNotKnown, Unknown, func(*fam) Reason { return OutcomeUnknown }},
	{lastOrderNotKnown, Unknown, func(*fam) Reason { return OrderUnknown }},
	{writtenSince, Stale, func(*fam) Reason { return WritesAfterGreen }},
	{stateMoved, Stale, func(*fam) Reason { return TreeChangedReason }},
	{treeMovedOwn, Stale, func(*fam) Reason { return WritesAfterGreen }},
	{treeMovedForeign, Stale, func(*fam) Reason { return StaleForeign }},
	{func(*fam) bool { return true }, Green, func(*fam) Reason { return OK }},
}

func lastBackgrounded(f *fam) bool    { return f.last.Backgrounded }
func lastMasked(f *fam) bool          { return masked(f.last) }
func lastEmptyRun(f *fam) bool        { return emptyRun(f.last) }
func lastQuestioned(f *fam) bool      { return resultOf(f.last).questioned() }
func lastInterruptTrace(f *fam) bool  { return gateout.Trace(f.last.Output) }
func lastFailed(f *fam) bool          { return failed(f.last) }
func lastOutcomeNotKnown(f *fam) bool { return outcomeNotKnown(f.last) }
func lastOrderNotKnown(f *fam) bool   { return orderNotKnown(f.last) }
func writtenSince(f *fam) bool        { return len(f.counted) > 0 }
func stateMoved(f *fam) bool          { return f.state != nil && !f.state.Same() }
func treeMovedOwn(f *fam) bool        { return f.bound == boundOwn }
func treeMovedForeign(f *fam) bool    { return f.bound == boundForeign }

// maskedThenWritten: the last run is masked and a write the gate covers came
// after it (card F2c), as redReason reads a red run's. The run said nothing of
// the files as they now are, so the gate is stale, not masked; its last run
// stays its last run, and exit_unmasked still reads it (exitUnmasked). A write
// before the masked run leaves it masked: the classic catch, an edit and then
// a run whose pipe hid its status.
func maskedThenWritten(f *fam) bool {
	if !masked(f.last) {
		return false
	}
	for _, w := range f.counted {
		if w.Seq > f.last.Seq {
			return true
		}
	}
	return false
}

// maskedFromRulesVersion is the rules version from which masked_by is read as
// the stage that hid a status (MASKED-OUTCOME1, D229): a record written before
// it holds no such word, and a masked run on it stays masked.
const maskedFromRulesVersion = shape.OutputOutcomeRulesVersion

// OutcomeFromOutput is the outcome_from word of a run whose outcome was read
// from its output's summary, not from its exit status: a line whose pipe hid
// the exit status and kept the runner's summary. A run decided by its exit
// status carries no word.
const OutcomeFromOutput = steer.OutcomeFromOutputSummary

// masked: the line hid a runner's status, so its outcome is not the gate's --
// unless the stage that hid it kept the runner's summary and the output said
// how the run ended (readsOutput), or the line printed the runner's status
// (readsPrinted), which is then the outcome. A wrapped run's outcome is its
// output's whatever its line hid (wrapped). A test-kind line whose read was
// refused as longer than the call (testLonger) is not masked either: its
// output is no run's, so its outcome is not known (outcomeNotKnown) whatever
// hid or printed its status, as where the status was shown.
func masked(r *gateRun) bool {
	return statusHidden(r) && !r.FromOutput && !r.FromPrinted && !r.Wrapped && !testLonger(r)
}

// testLonger reports a test-kind delegate's line (`make test`, `tox`) whose
// output a runner's row read and refused as longer than the call took
// (gateout.Longer): the line is itself the test run, and what it printed is
// an earlier run's log. buildLonger's test-kind twin. The hook keeps the
// refusal over a printed pass on such a line with its status masked, and on
// a build-kind delegate's line (`make check`) with status none, so there
// buildLonger reads the build's exit (hook keepsRead).
func testLonger(r *gateRun) bool {
	return r.Kind == kindTest && !r.Wrapped && gateout.Longer(r.Output)
}

// readsPrinted reports a masked run whose outcome is the exit status its line
// printed for it (STATUS-PROBE, shape.PrintedStatus): gate_output printed_pass
// or printed_fail, on a record whose rules know the words (version 12 or
// later), a call that ended ok and was not backgrounded. The status is the
// runner's own, so neither the stage that hid it nor a delegate program
// matters, as they do for a summary (readsOutput); the outcome is read from the
// exit status, and no clause says it came from the output.
func readsPrinted(r *gateRun, rulesVersion int) bool {
	return statusHidden(r) && rulesVersion >= shape.PrintedStatusRulesVersion && r.Outcome == store.ExecOK &&
		!r.Backgrounded && r.Output != nil && (r.Output.Kind == outPrintedPass || r.Output.Kind == outPrintedFail)
}

// statusHidden: the line's status_masked says a runner's status is not the
// line's, whether or not its output says how the run ended.
func statusHidden(r *gateRun) bool {
	return r.Masked != nil && (*r.Masked == shape.MaskedTest || *r.Masked == shape.MaskedBuild)
}

// readsOutput reports a masked run whose outcome is its output's summary
// (D229): the line hid the runner's exit status behind a stage that keeps the
// summary (masked_by tail, tee or cat, shape.MaskedByKeeps), on a record whose
// rules know the word (version 11 or later), the call ended ok and was not
// backgrounded, and gate_output is one of the words that decides --
// summary_pass (not for a delegate program, make or npm, whose output holds
// every step's lines: gateout.Delegated), summary_fail, empty_run (neither it
// nor summary_pass through a tail of a per-unit runner from version 25:
// tailedPerUnit), or fail_line where the runner's table
// has no summary form of its own (gateout.FailLineDecides). A fail_line beside
// a table that has a summary is a substring a pipe kept, not the runner's
// verdict, so it does not decide: the run stays masked. Every other word
// (no_summary, unread, unattributable) leaves the run masked.
func readsOutput(r *gateRun, rulesVersion int) bool {
	if !statusHidden(r) || rulesVersion < maskedFromRulesVersion || r.Outcome != store.ExecOK || r.Backgrounded ||
		r.Output == nil || !shape.MaskedByKeeps(shape.MaskedByOf(r.MaskedByBits.stage())) {
		return false
	}
	switch r.Output.Kind {
	case outSummaryPass:
		// A delegate's output holds every step's lines, so a pass line in it
		// is one step's and not the run's: a delegated run is read only where
		// it is red, and stays masked where it looks green (may understate,
		// never overstate). A per-unit runner's pass through a tail is one
		// unit's in the same way, but where its row reads a pass by a word on
		// the whole run (gateout.WholeRun: Maven's BUILD SUCCESS).
		return !gateout.Delegated(r.Program) && (gateout.WholeRun(r.Program) || !tailedPerUnit(r, rulesVersion))
	case outSummaryFail:
		return true
	case outEmptyRun:
		return !tailedPerUnit(r, rulesVersion)
	case outFailLine:
		return gateout.FailLineDecides(r.Program)
	}
	return false
}

// tailedPerUnit reports a run of a per-unit runner (gateout.PerUnit) whose
// status a `tail` hid, on a record whose rules know the word (version 25 or
// later): the window holds the last units' lines, so a pass or a no-test line
// in it is one unit's and not the run's, and the run stays masked. A `tee` or a
// bare `cat` passes the whole output on, so both are still read there, and a
// summary_fail is read through a tail as before.
func tailedPerUnit(r *gateRun, rulesVersion int) bool {
	return rulesVersion >= shape.PerUnitTailRulesVersion && gateout.PerUnit(r.Program) &&
		shape.MaskedByOf(r.MaskedByBits.stage()) == "tail"
}

// emptyRun: the run's output says no test ran (2.2.4 step 5, "visible ok ->
// absent on empty_run"), whatever its exit but a failure's of its own: pytest's
// 5 arrives failed with the output's empty_run, so the row sits above
// lastFailed (D46). From version 25 a failed exit that is not the runner's own
// for a run that ran no test (exitDeniesEmpty: pytest's 4 after a usage error,
// a make's 2 over a run that printed "no tests ran") is a failure beside that
// output, so the run is no empty run and falls to the failure rows. A wrapped
// run keeps its output's reading: its exit is the wrapper's, and the gate read
// the output for the run. It verified nothing, so it is no green and writes
// after it are not writes after a green. A nil Output is not an empty run; the
// kind is the classifier's to get right (2.2p).
func emptyRun(r *gateRun) bool {
	return r.Output != nil && r.Output.Kind == outEmptyRun && (r.Wrapped || !r.MaskedByBits.emptyDenied())
}

// failed: the run failed by its exit or said so in its output. An interrupt
// with a code fails here and resultOf reads it not known (ResultStopped); one
// without a code says nothing and falls through. A
// wrapped run failed only where its runner's summary said so: the exit is the
// wrapper's, and a fail line is a substring the wrapper kept, as a pipe's is.
func failed(r *gateRun) bool {
	if r.Wrapped {
		return r.Output.Kind == outSummaryFail
	}
	return failedByExit(r) || r.Output != nil && (r.Output.Kind == outSummaryFail || r.Output.Kind == outFailLine)
}

func failedByExit(r *gateRun) bool {
	return r.Outcome == store.ExecFailed ||
		r.FromPrinted && r.Output.Kind == outPrintedFail ||
		r.Outcome == store.ExecInterrupted && r.ExitCode != nil && *r.ExitCode != 0
}

// RunResult is what a run's record says of its failure, read once for the
// gate row above lastFailed, the platform judge and the three callers that
// ask whether a run failed (rulings 84, 85, 94 and 98). failed is unchanged:
// every value but ResultNone is a run failed reads as failed.
type RunResult uint8

const (
	// ResultNone: the record states no failure.
	ResultNone RunResult = iota
	// ResultFailed: failed by the runner's word, or by an exit nothing on
	// the record questions.
	ResultFailed
	// ResultPassWord: failed by its exit under the runner's own pass word,
	// summary_pass or printed_pass (ruling 71's test). The exit may be
	// another command's on the line (go test ./... && git diff
	// --exit-code), so the run's outcome is not known (ruling 84).
	ResultPassWord
	// ResultNoRun: failed by its exit on a test-kind line that is not a
	// delegate's (gateout.Delegated: its output holds every step's lines),
	// whose output was read and names no run (no_summary): a command ahead
	// of the runner may have stopped the line before the runner started
	// (golangci-lint run && go test ./..., ruling 85). Every run that is not
	// test-kind is no_summary (gateout.Classify), so the kind test keeps a
	// failing build red. A test runner that stopped before its summary at
	// exit 1 or 2 reads so too, bare or behind a cd, since a failed cd before
	// it exits 1 or 2 as well; any other exit but 126 and 127 is the
	// runner's own (exitIsRunners; rulings 124 to 126). From call schema 12
	// a run of any other kind reads so too where its declaration does not
	// show where its runner would start (startHides; rulings 129, 130 and
	// 133), unless the runner's own words say it failed: cd MISSING && go
	// build ./... stops at the cd, and the build never starts.
	ResultNoRun
	// ResultStopped: failed by its exit, or interrupted with a code, where
	// something other than the program ended the run (stopsRun: the harness
	// or a person, timeout's own 124, a background end at 137 or 143), and
	// the runner's own words do not say it failed: not known, never failed
	// (rows T83 and T86, rulings 137 and 140).
	ResultStopped
)

// resultOf is r's RunResult. A failed run's pass word or no_summary can only
// come from its exit: a wrapped run fails only on summary_fail, and a
// printed status only on printed_fail. A run whose exit is its runner's
// own (exitIsRunners) is never questioned: no other command on the line can
// own it, so a pytest -q that printed its pass line and exited 1 stays red,
// and so does cd tests && pytest whose conftest broke at exit 4 (ruling 104,
// the bare-runner card; rulings 123 to 126). A run whose declaration does
// not show where its runner would start (startHidden) is questioned before
// both, unless the runner said in its own words that it failed (rulings
// 129, 130 and 133). A run something other than its program ended (stopped)
// is questioned before all three, on the same terms (rows T83 and T86).
func resultOf(r *gateRun) RunResult {
	switch {
	case !failed(r):
		return ResultNone
	case r.MaskedByBits.stopped() && !failedByWord(r):
		return ResultStopped
	case r.MaskedByBits.startHidden() && !failedByWord(r):
		return ResultNoRun
	case r.Output == nil, r.MaskedByBits.runnersExit():
		return ResultFailed
	case (r.Output.Kind == outSummaryPass && ((r.Kind != shape.RunnerLint && r.Kind != shape.RunnerBuild) || gateout.Delegated(r.Program) || !gateout.Runner(r.Output.Parser))) || r.Output.Kind == outPrintedPass:
		return ResultPassWord
	case r.Output.Kind == outNoSummary && r.Kind == kindTest && !gateout.Delegated(r.Program):
		return ResultNoRun
	}
	return ResultFailed
}

// failedByWord: r's output says it failed in the runner's own words, a
// failing summary, a fail line or, where its status was read from the
// output, a printed failing status. Only a word the runner printed: the
// runner started, so no step before it stopped the line.
func failedByWord(r *gateRun) bool {
	return r.Output != nil && (r.Output.Kind == outSummaryFail || r.Output.Kind == outFailLine ||
		r.FromPrinted && r.Output.Kind == outPrintedFail)
}

// questioned: the run failed by its exit and the record questions whose exit
// it was, so its gate reads Unknown, never Red (lastQuestioned, above
// lastFailed and below lastEmptyRun).
func (v RunResult) questioned() bool {
	return v == ResultPassWord || v == ResultNoRun || v == ResultStopped
}

// outcomeNotKnown: a run no row above matched that did not end ok, or whose
// output was not read, or a wrapped run whose output did not say how it
// ended. Either way nobody saw it pass. A build-kind delegate's line whose
// re-read was refused as longer than the call (buildLonger) keeps its exit
// status: the refused summary is a test log's, and says nothing of the build.
func outcomeNotKnown(r *gateRun) bool {
	return r.Outcome != store.ExecOK || r.Output != nil && r.Output.Kind == outUnread && !buildLonger(r) || r.Wrapped && !r.FromOutput
}

// buildLonger reports a build-kind run whose output a runner's row read and
// refused as longer than the call took (gateout.Longer): a delegate's build
// target (`make check`) that printed an earlier run's test log. Its own
// outcome is its exit status, as where no runner's row read the output; the
// runner's gate reads the refusal (refusedBy). A test-kind line (`make test`)
// is itself the test run, and a refused read leaves its outcome not known.
func buildLonger(r *gateRun) bool {
	return r.Kind == kindBuild && !r.Wrapped && gateout.Longer(r.Output)
}

// orderNotKnown: the run's execution was spilled, so when its outcome
// landed is not known. Below the rows of a known bad outcome, so it never
// hides a red.
func orderNotKnown(r *gateRun) bool {
	_, known := landed(*r)
	return !known
}

// green: no row before the writes-after-green Stale row matches the run. The
// masked-then-written row above it matches only a masked run (card F2c).
func green(r *gateRun) bool {
	return !r.Backgrounded && !masked(r) && !emptyRun(r) && !failed(r) && !outcomeNotKnown(r) && !orderNotKnown(r)
}

// maskedReason is what the output said beside a hidden status.
func maskedReason(f *fam) Reason {
	if f.last.Output == nil {
		return MaskedNoSuccessLine
	}
	switch f.last.Output.Kind {
	case outSummaryPass:
		return MaskedWithSuccessLine
	case outNoSummary, outEmptyRun:
		return MaskedNoSuccessLine
	}
	return MaskedUnattributable
}

// redReason: writes after the red run first, then which source said fail.
func redReason(f *fam) Reason {
	for _, w := range f.counted {
		if w.Seq > f.last.Seq {
			return RedThenWrites
		}
	}
	// A run something other than its program ended (stopped) is red only where
	// the runner's own words say it failed (resultOf), so its exit never says
	// it: timeout's 124 over a FAIL line the runner printed is failed_output,
	// as an interrupt with no code already is (row T86 case 5, ruling 142).
	if f.last.Wrapped || !failedByExit(f.last) || f.last.MaskedByBits.stopped() {
		return FailedOutput
	}
	return FailedExit
}

// stateOf is one family's GateState; fr is its runs at the point, in Seq
// order, at least one, kind is the family's, and root the project whose
// files it covers, "" for every file (covers).
func stateOf(k familyKey, kind string, fr []gateRun, writes []write, unnamed []int64, root string, at int64, pt *Point) GateState {
	f := fam{last: &fr[len(fr)-1]}
	for i := len(fr) - 1; i >= 0; i-- {
		if green(&fr[i]) {
			f.green = &fr[i]
			break
		}
	}
	f.ref = cmp.Or(f.green, f.last)
	var edit int64 // GateState.editSeq: before the run too, project known
	for _, w := range writes {
		if w.Path == nil || !Relevant(w.Class) || w.Seq > at || !covers(root, &w) {
			continue
		}
		if w.Seq > f.ref.Seq {
			f.counted = append(f.counted, w)
		}
		if w.project() != nil {
			edit = max(edit, w.Seq)
		}
	}
	var vc vouch
	unpinned := false
	if f.green == f.last {
		// The verdict first: the vouch is built from the one the state rows
		// read (stateMoved, stateClears), never from a second reading.
		if v, ok := pt.stateAt(f.green.ToolUseID); ok {
			f.state = &v
		}
		vc = vouchOf(pt, f.state, f.green, unnamed, at)
		f.bound = bind(writes, unnamed, root, f.green.Seq, at, pt.treeAt(), vc)
		// A replay from a Stop's pins reads the Stop's reading in place of
		// the one above, which read no file there (card RC-8).
		unpinned = pt.pinned() && !pt.pinTo(&f, root, unnamed, at, &vc)
	}
	g := GateState{
		Gate:             learnedGateID(kind, k),
		Kind:             kind,
		Family:           k.runner + "@" + k.location,
		Source:           sourceLearned,
		Trust:            trustBuiltin,
		Required:         true,
		State:            Unknown,
		Reason:           OutcomeUnknown,
		LastRun:          runRef(f.last),
		WritesSinceGreen: len(f.counted),
		bound:            f.bound,
		vouch:            vc,
		root:             root,
		editSeq:          edit,
	}
	if f.green == f.last {
		pairOf(&g, fr, f.green, pt)
	}
	for _, r := range gateTable {
		if r.when(&f) {
			g.State, g.Reason = r.state, r.reason(&f)
			break
		}
	}
	if f.green != nil {
		g.LastGreen = runRef(f.green)
	}
	if f.state != nil {
		// A walk that skipped a folder clears nothing: partial evidence may
		// refuse a pass and never grant one. Where it alone kept a clear
		// back, skipHeld says so, for the turn line's clause.
		clears := f.state.Same() && !unnamedInCall(unnamed, f.green, at)
		g.stateClears = clears && f.state.Skipped == 0
		g.skipHeld = clears && f.state.Skipped > 0
		g.TreeSkipped, g.TreeSkippedRun, g.TreeSkippedNow = f.state.Skipped, f.state.SkippedRun, f.state.SkippedNow
		if g.Reason == TreeChangedReason {
			g.TreeChanged, g.TreeGone = f.state.Changed, f.state.Gone
		}
		// Named whatever the state, after the state is set: nothing above
		// reads them (I5).
		g.TreeIgnored, g.TreeIgnoredGone = f.state.IgnoredChanged, f.state.IgnoredGone
	}
	if f.green == f.last {
		g.read, g.kept, g.unpinned = f.state, true, unpinned
		g.TreeKept = pt.pinned() && !unpinned
	}
	g.LastWrite = lastWrite(f.counted)
	g.WritersSinceGreen, g.WritersOmitted = writers(f.counted)
	for _, s := range unnamed {
		if s > f.ref.Seq && s <= at {
			g.UnknownTarget++
			g.unknownLast = max(g.unknownLast, s)
		}
	}
	return g
}

// unnamedInCall: an unnamed write whose call landed while the green run r was
// in flight, after r's declaration and at or before its execution -- a call
// run beside it, or r's own part after the runner (rule 9). The post took r's
// table after the whole call, so that table may already hold the write's
// effect and an equal reading at the point cannot vouch for it. A run with no
// execution seq reads as in flight.
func unnamedInCall(unnamed []int64, r *gateRun, at int64) bool {
	if r == nil || r.ExecSeq == nil {
		return true
	}
	for _, s := range unnamed {
		if s > r.Seq && s <= *r.ExecSeq && s <= at {
			return true
		}
	}
	return false
}

// unnamedAfter: an unnamed write whose call landed after the green run r's
// execution and at or before at. The check by file state compares sizes and
// times, never content, so beside such a write it does not vouch for a path
// whose sha differs from the run's (bind): the write may be what moved it. A
// run with no execution seq has none to be after, and vouches for nothing
// (vouchOf).
func unnamedAfter(unnamed []int64, r *gateRun, at int64) bool {
	if r == nil || r.ExecSeq == nil {
		return false
	}
	for _, s := range unnamed {
		if s > *r.ExecSeq && s <= at {
			return true
		}
	}
	return false
}

func prefix12(s string) string { return s[:min(len(s), 12)] }

// learnedGateID is a learned gate's id: its source, its kind, and the first
// twelve bytes of its runner and of its location. kindOfGateID reads it back.
func learnedGateID(kind string, k familyKey) string {
	return sourceLearned + ":" + kind + ":" + prefix12(k.runner) + "@" + prefix12(k.location)
}

// kindOfGateID is the kind word learnedGateID put in a gate's id, "" for an id
// it did not build. The steer note names a gate by its kind when the fact
// carries no valid program (card 2.3 R7), and GateFact's fields are 2.2.9's.
func kindOfGateID(id string) string {
	rest, ok := strings.CutPrefix(id, sourceLearned+":")
	if !ok {
		return ""
	}
	kind, _, ok := strings.Cut(rest, ":")
	if !ok {
		return ""
	}
	return kind
}

// sameAgent: both the main agent (nil), or the same subagent.
func sameAgent(a, b *string) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

func runRef(r *gateRun) *RunRef {
	ref := &RunRef{Seq: r.Seq, ToolUseID: r.ToolUseID, AgentID: r.AgentID, Outcome: r.Outcome,
		ExitCode: r.ExitCode, Masked: r.Masked, GateOutput: r.Output, Scope: scopeUnknown,
		MaskedBy: StageWord(r.MaskedByBits.stage()), RunnerName: RunnerWord(r.RunnerID)}
	if r.FromOutput {
		ref.OutcomeFrom = SourceOutput
	}
	if r.Wrapped {
		ref.Wrapped, ref.Wrapper = WrapRead, wrapperWord(r)
	}
	if v := resultOf(r); v.questioned() {
		ref.Questioned = v
	}
	return ref
}

// lastWrite is the counted write with the highest Seq, the greatest path
// among one call's paths; nil with none.
func lastWrite(counted []write) *WriteRef {
	var last *write
	for i := range counted {
		w := &counted[i]
		if last == nil || w.Seq > last.Seq || w.Seq == last.Seq && *w.Path > *last.Path {
			last = w
		}
	}
	if last == nil {
		return nil
	}
	return &WriteRef{Seq: last.Seq, AgentID: last.agent(), Path: last.Path, Tool: last.Tool}
}

// writers counts the counted writes per agent, in the order of each agent's
// first counted write, and keeps the first MaxWriters; omitted is the rest.
// The list is empty, never nil, so it encodes as [].
func writers(counted []write) (list []AgentCount, omitted int) {
	type agent struct {
		id    *string
		first int64
		n     int
	}
	var as []agent
	for _, w := range counted {
		i := slices.IndexFunc(as, func(a agent) bool { return sameAgent(a.id, w.agent()) })
		if i < 0 {
			as = append(as, agent{id: w.agent(), first: w.Seq})
			i = len(as) - 1
		}
		as[i].n++
		as[i].first = min(as[i].first, w.Seq)
	}
	slices.SortFunc(as, func(a, b agent) int { return cmp.Compare(a.first, b.first) })
	list = make([]AgentCount, 0, min(len(as), MaxWriters))
	for i, a := range as {
		if i == MaxWriters {
			return list, len(as) - MaxWriters
		}
		list = append(list, AgentCount{AgentID: a.id, Writes: a.n})
	}
	return list, 0
}
