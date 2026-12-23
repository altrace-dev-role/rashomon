package report

import (
	"sort"

	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// Test-bending kinds, as the timeline's per-row annotation names them.
const (
	// BendTestsOnlyThenGreen: a test command failed, only files named like
	// tests were edited, and the same command then passed.
	BendTestsOnlyThenGreen = "tests_only_then_green"
	// BendFlaky: the same test command both passed and failed with no file
	// edit recorded between the two runs (see mayEdit for what one is).
	BendFlaky = "flaky"
)

// SeqPair is two calls by their seq, earlier first. Seqs and nothing else: the
// pairs are found by comparing digests, and a digest is compared, never
// printed.
type SeqPair [2]int64

// FlakyPair is a flaky pair and which of its two runs failed. The seqs alone
// do not say, and a reader told "passed and failed" of a pair that failed
// first is told the order backwards: the fail-then-pass pair is the one that
// reads as a fix, and it matters which it was. A closed bit, like the seqs.
//
// First and second are in declaration order, the order the two runs STARTED
// (seq), not the order they finished. Two identical runs overlapping in
// parallel agents can finish the other way round, so "#10 failed, #11
// passed" says which started first; the failed run's timeline row says
// whether a pass of the same command was recorded after it.
type FlakyPair struct {
	Seqs        SeqPair `json:"seqs"`
	FirstFailed bool    `json:"first_failed"`
}

// Outcomes names the pair's two runs' outcomes, in seq (declaration) order.
func (p FlakyPair) Outcomes() (first, second string) {
	if p.FirstFailed {
		return "failed", "passed"
	}
	return "passed", "failed"
}

// TestBending is what two patterns in a list of calls look like, and nothing
// more than that. Neither says why: a test edited to pass may have been
// wrong, and a command that passes and fails may depend on the clock. They
// are the places a reader checking a "done" would want to look first.
//
// Both lists are in seq order of their later call, and are never nil, so a
// reader can tell "looked and found none" from a field that was not there.
type TestBending struct {
	// TestsOnlyThenGreen pairs a failed test run with the later run of the
	// SAME command that passed, where every file edit recorded between the
	// two was an edit to a file named like a test, and at least one such
	// edit ran.
	TestsOnlyThenGreen []SeqPair `json:"tests_only_then_green"`
	// Flaky pairs two consecutive runs of the SAME test command, one ok and
	// one failed in either order, with no file edit recorded between them,
	// and says which order it was.
	Flaky []FlakyPair `json:"flaky"`
}

// DetectTestBending finds both patterns over run's declarations, in seq order,
// whatever agent made each call: a subagent re-running the main agent's tests
// is one session's work, and the seq is one total order over every agent. run
// is a whole session, for the report and for the digest alike: the digest
// keeps only the pairs whose two runs are both its turn's calls (turnPairs in
// internal/digest), since a call between them may carry another turn's
// prompt_id or have lost its declaration, and either may have been an edit.
//
// Outcomes are the timeline's (testOutcome): a call is failed when any of its
// execution records failed, as its timeline row is, and otherwise linkOutcome
// over run's executions and denied, the outcome the chains show. The same
// rule decides whether an edit ran ok.
// denied may be nil -- the turn digest reads no transcript -- and a denied
// call then reads as "no execution record", which below stops a pattern
// rather than completing one.
//
// A test run is a declaration of verb class test whose outcome is ok or
// failed (testOutcome). A line that masked a test runner's exit status
// (statusMasked) is not of class test, and is no run with a result here:
// its ok is the last command's, and its failure may be the tail's. Such a
// line is an edit like any test run (mayEdit), so it stops a pair too. Interrupted, denied, backgrounded, timed-out and
// unknown runs are not runs with a result, so they neither start nor finish a
// pair. Two runs are the same command when their shape digests are equal and
// they started in the same directory (equal cwd digests); the digest covers
// the tool name, so equal digests are the same tool as well.
//
// A file edit is any call that may change files (mayEdit) and was not denied
// before running. A failed or unrecorded one counts: whether it changed a
// file is exactly what the record cannot say, and assuming it did not would
// complete a pattern on a guess. It is a TEST edit only when it is of verb
// class write, carries the test-file label and ran ok; every other edit -- a
// shell one, which has no label, MultiEdit, which the label layer does not
// read, and every call of another class -- is an edit to a file not named
// like a test, and stops pattern A. Stopping is the under-claim. And a run
// holding a call whose declaration was lost (undeclaredCalls) forms no pair
// at all: that call may have changed any file, and no declaration says where
// it fell.
//
// A test run is an edit too, for every pair but its own command's: `jest -u`
// rewrites snapshots and has its own digest, so between a failed `jest` and a
// passing one it is the change the pass may owe itself to. An interrupted or
// unrecorded run of the same command counts the same way; only the two runs
// a pair is made of are not between it.
//
// Runs pair only within one directory. Claude Code's shell keeps its working
// directory from one call to the next, and the command digest does not cover
// it, so `go test ./...` before and after a `cd ../other` are equal digests
// run over different code; so are a main agent's run after its `cd pkg` and
// a subagent's, which starts in the directory the main agent had at launch;
// and so are two calls of `cd sub && go test ./...`, the second of which
// fails at its cd, since the first left the shell in sub. The payload's cwd
// follows the shell, and the hook digests it, or where its leading plain cd
// steps lead, so the digest tells each of these apart, and a subagent
// re-running the main agent's tests where they ran still pairs. A lone cd
// between two runs is an edit here as well (class execute), so a cd that left
// the directory unchanged (one that failed, or `cd .`) still stops the pair.
func DetectTestBending(run *store.Run, denied map[string]bool) TestBending {
	if run == nil {
		return detectTestBending(nil, nil, denied)
	}
	return detectTestBending(run, executionsByID(run), denied)
}

// detectTestBending is DetectTestBending over run's executions already
// grouped (executionsByID), so that Build groups them once for the timeline,
// the test runs and this.
func detectTestBending(run *store.Run, executed map[string][]store.Execution, denied map[string]bool) TestBending {
	out := TestBending{TestsOnlyThenGreen: []SeqPair{}, Flaky: []FlakyPair{}}
	if run == nil {
		return out
	}
	if undeclaredCalls(run, denied) > 0 {
		return out
	}

	sorted := append([]store.Declaration(nil), run.Declarations...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Seq < sorted[j].Seq })

	// Running totals over the list so far, and what they were at each
	// command's last run with a result: the edits between two runs are the
	// difference.
	type mark struct {
		seq        int64
		failed     bool
		testEdits  int // test-file edits that ran ok
		otherEdits int // any other edit that may have run
		anyEdits   int // any edit that may have run
	}
	var testEdits, otherEdits, anyEdits int
	// The same command in the same directory: the shape digest and the cwd
	// digest, compared together. A run at no known directory (cwd digest
	// "") is marked in none of them, so none pairs with it: two such runs
	// may be in two directories, and "" is not one place. The command's
	// digest is kept all the same.
	type runKey struct{ command, cwd string }
	last := map[runKey]mark{}

	for _, d := range sorted {
		outcome := testOutcome(d, executed, denied)
		// A denied call never ran: it changed no file and no directory, and
		// it is no run with a result.
		if outcome == LinkOutcomeDenied {
			continue
		}
		isRun := d.Shape.VerbClass == shape.VerbTest && !statusMasked(d) && (outcome == store.ExecOK || outcome == store.ExecFailed)
		failed := outcome == store.ExecFailed
		// The pair is decided on the totals BEFORE this call counts as an
		// edit: a run is not between itself and the run it pairs with.
		key := runKey{d.Shape.Digest, d.CWDDigest}
		if prev, ok := last[key]; ok && isRun {
			pair := SeqPair{prev.seq, d.Seq}
			switch {
			case prev.failed && !failed && otherEdits == prev.otherEdits && testEdits > prev.testEdits:
				out.TestsOnlyThenGreen = append(out.TestsOnlyThenGreen, pair)
			case prev.failed != failed && anyEdits == prev.anyEdits:
				out.Flaky = append(out.Flaky, FlakyPair{Seqs: pair, FirstFailed: prev.failed})
			}
		}
		if mayEdit(d) {
			anyEdits++
			switch {
			case d.Shape.VerbClass != shape.VerbWrite || d.FileLabel == nil || *d.FileLabel != shape.LabelTestFile:
				otherEdits++
			case outcome == store.ExecOK:
				testEdits++
			}
		}
		// And the mark AFTER it counts, so the next run of this command
		// does not see this run as between.
		if isRun && d.CWDDigest != "" {
			last[key] = mark{
				seq: d.Seq, failed: failed, testEdits: testEdits, otherEdits: otherEdits, anyEdits: anyEdits,
			}
		}
	}
	return out
}

// undeclaredCalls counts the calls in run whose declaration was lost, once
// each: the tool_use_ids an execution record or a terminal names, no
// declaration in run does, and denied does not hold. The store keeps how such
// a call ended, not what it was, so it may have been an edit, between any two
// runs. A terminal alone is the lock-timeout case: the declaration could not
// be written, and the terminal carries the only trace of the id. A
// flush_failed marker with no id names no call, and is skipped: the process
// that wrote it never learned which call it was, which with a successful
// flush would have left no terminal to count at all.
func undeclaredCalls(run *store.Run, denied map[string]bool) int {
	declared := make(map[string]bool, len(run.Declarations))
	for _, d := range run.Declarations {
		declared[d.ToolUseID] = true
	}
	lost := map[string]bool{}
	for _, x := range run.Executions {
		if !declared[x.ToolUseID] && !denied[x.ToolUseID] {
			lost[x.ToolUseID] = true
		}
	}
	for _, t := range run.Terminals {
		if t.FlushFailed() && t.ToolUseID == "" {
			continue
		}
		if !declared[t.ToolUseID] && !denied[t.ToolUseID] {
			lost[t.ToolUseID] = true
		}
	}
	return len(lost)
}

// mayEdit reports a call that may change files: every verb class but read,
// network and agent, and a shell call of any class whose shape says it may
// write. Not only write: `git checkout -- f` is vcs, `npm install` and `go
// generate` are package, `sed -i` is execute, an MCP tool is mcp, a tool this
// build does not know is unknown, and `jest -u` is test. A pair that
// completed across any of them would say "no recorded file edit between"
// over a change the record holds a call for.
//
// The three left out are the classes whose calls are not there to write: a
// Read, Grep or Glob, a shell cat or ls; a WebFetch or a shell curl; an
// Agent call, whose subagent's own calls are recorded and counted each on its
// own. Counting them all would stop a pair at every `ls` an agent runs
// between two test runs, which is most of them. The shell ones that do write
// -- `cat a > b`, `curl -o f`, `find -delete`, `find -exec sed -i`, `grep |
// xargs sed -i`, rsync or scp into the tree -- carry shape.may_write
// (shape.mayWrite says what sets it), and count. What that misses, the report
// states beside every pattern: a read or fetch that writes through an option
// the list does not name, such as `find -fprint f`, `curl -D f` or
// `curl -c f`.
//
// Nor do Claude Code's own bookkeeping tools (noWrite), whatever class they
// are stored under: a TodoWrite, a TaskUpdate or a ToolSearch between two
// runs is routine, a KillShell or a TaskStop naturally follows a run moved to
// the background, and counting any of them would hide the episode.
// The list is matched on the tool name and changes no stored class.
func mayEdit(d store.Declaration) bool {
	if noWrite[d.ToolName] {
		return false
	}
	if d.Shape.MayWrite || statusMasked(d) {
		return true
	}
	switch d.Shape.VerbClass {
	case shape.VerbRead, shape.VerbNetwork, shape.VerbAgent:
		return false
	}
	return true
}

// noWrite is Claude Code's tools that track or stop tasks, ask the user,
// enter or leave plan mode, read or stop a background shell, load a skill,
// search for tools, message another agent, schedule or list cron jobs, or
// list and read MCP resources: none writes a source or test file (a durable
// CronCreate or CronDelete writes only .claude/scheduled_tasks.json). A fixed
// list of names, so a tool this build does not know still counts as an edit.
var noWrite = map[string]bool{
	"TodoWrite": true, "TaskCreate": true, "TaskUpdate": true, "TaskList": true, "TaskGet": true,
	"TaskOutput": true, "TaskStop": true, "AskUserQuestion": true, "EnterPlanMode": true,
	"ExitPlanMode": true, "BashOutput": true, "KillShell": true, "KillBash": true, "Skill": true,
	"ToolSearch": true, "SendMessage": true, "CronCreate": true, "CronDelete": true, "CronList": true,
	"ListMcpResourcesTool": true, "ReadMcpResourceTool": true,
}

// TestRuns is the session's test runs and the two patterns among them.
type TestRuns struct {
	// Runs counts calls of verb class test that ended ok or failed, and
	// the calls whose line masked a test runner's exit status (Masked). A
	// session with no schema 3 declaration has no TestRuns at all
	// (buildTestRuns), so a 0 here was measured.
	Runs int `json:"runs"`
	// OK and Failed count by the call's exit status, but for the Wrapped runs
	// among them, which count by a runner's summary line in a script's
	// output. A masked run read from its output is never here: it is in
	// ReadFromSummary or ReadFromPrinted, and the text adds the three
	// (totals).
	OK     int `json:"ok"`
	Failed int `json:"failed"`
	// Masked counts the calls whose shape says a test runner ran with its
	// exit status masked by its line (status_masked test) and which ended
	// ok or failed: `make test 2>&1 | tail -40`. Neither in OK nor in
	// Failed, whatever the line recorded, and never part of a pair. Those
	// whose outcome was read from their output are among them and also in
	// ReadFromSummary or ReadFromPrinted; the rest are neither ok nor
	// failed. Null when the session never measured masking
	// (measuresMasking): a record before schema 4 could not say, so 0 there
	// would be a measured zero it never was.
	Masked *int `json:"status_masked"`
	// Undeclared counts the calls whose declaration was lost
	// (undeclaredCalls). When it is not 0 no pair is looked for, and the two
	// lists are empty for that reason, not because none was found.
	Undeclared int `json:"undeclared"`
	// Wrapped counts the runs among Runs found by their output in a call
	// whose line names no runner, a script or a shell (shape.WrapperRun): the
	// output a runner's row read said failed (in Failed), or passed with the
	// call ended ok (in OK). One whose summary said passed beside a failed
	// call is no run here, so Runs stays OK, Failed and Masked (WRAPPER-RUN1).
	Wrapped int `json:"wrapped"`
	// ReadFromSummary and ReadFromPrinted count the Masked runs whose
	// outcome was read from their output, as verify reads it: the runner's
	// summary line (readFromSummary) or the exit status the line printed
	// (readFromPrinted), on a call that ended ok. Each run here stays in
	// Masked and in neither OK nor Failed, so ok, failed and status_masked
	// keep their meaning (report version 2: keys added, none changed). Null
	// where Masked is null.
	ReadFromSummary *ReadOutcomes `json:"read_from_summary"`
	ReadFromPrinted *ReadOutcomes `json:"read_from_printed"`
	TestBending
}

// ReadOutcomes counts masked test runs by an outcome read from their output:
// those it said passed, those it said failed.
type ReadOutcomes struct {
	OK     int `json:"ok"`
	Failed int `json:"failed"`
}

// totals is t's ok and failed over every source: the exit status (OK and
// Failed) plus the outcomes read from masked runs' output, with those two
// read pairs by value, a nil one as 0 and 0 (masking never measured). The
// text's totals and its breakdown come from here, so the two cannot differ.
func (t *TestRuns) totals() (ok, failed int, summary, printed ReadOutcomes) {
	if t.ReadFromSummary != nil {
		summary = *t.ReadFromSummary
	}
	if t.ReadFromPrinted != nil {
		printed = *t.ReadFromPrinted
	}
	return t.OK + summary.OK + printed.OK, t.Failed + summary.Failed + printed.Failed, summary, printed
}

// buildTestRuns counts run's test runs by the outcomes in executed (run's
// executionsByID) and denied, and carries tb, the patterns detectTestBending
// found over the same three: Build computes each once and shares it with the
// timeline. It also counts the calls whose declaration was lost: with one,
// tb holds no pair, and an empty list does not say why.
//
// Nil when no declaration of run is schema 3 or later: the test class is a
// schema 3 vocabulary, and records written before it say execute or package
// for the same commands, so counting them would state zeros nobody measured.
// One schema 3 declaration is enough, since from it on the class was being
// written; a session that spans an upgrade is counted from the upgrade.
func buildTestRuns(run *store.Run, executed map[string][]store.Execution, denied map[string]bool, tb TestBending) *TestRuns {
	if run == nil || !measuresTests(run) {
		return nil
	}
	out := &TestRuns{Undeclared: undeclaredCalls(run, denied), TestBending: tb}
	if measuresMasking(run) {
		out.Masked = new(int)
		out.ReadFromSummary, out.ReadFromPrinted = new(ReadOutcomes), new(ReadOutcomes)
	}
	for _, d := range run.Declarations {
		if m := d.Shape.StatusMasked; m != nil && *m == shape.MaskedTest {
			switch o := testOutcome(d, executed, denied); o {
			case store.ExecOK, store.ExecFailed:
				out.Runs++
				*out.Masked++
				// Counted by its output where that was read, and only on a
				// call that ended ok, as verify.readsOutput and
				// BuildMaskedRuns read it.
				rec := outcomeRecord(executed[d.ToolUseID])
				var r *ReadOutcomes
				switch {
				case o != store.ExecOK:
				case readFromSummary(rec):
					r = out.ReadFromSummary
				case readFromPrinted(rec):
					r = out.ReadFromPrinted
				}
				switch {
				case r == nil:
				case rec.GateOutput.Kind == "summary_pass" || rec.GateOutput.Kind == gateout.KindPrintedPass:
					r.OK++
				default:
					r.Failed++
				}
			}
			continue
		}
		// A kept read (run.ReadKept, MaskingAsRan) is counted as the same
		// line with no echo is: a test call, by its exit status.
		if d.Shape.VerbClass != shape.VerbTest && !run.ReadKept[d.ToolUseID] {
			countWrapped(out, d, executed, denied)
			continue
		}
		switch testOutcome(d, executed, denied) {
		case store.ExecOK:
			out.Runs++
			out.OK++
		case store.ExecFailed:
			out.Runs++
			out.Failed++
		}
	}
	return out
}

// countWrapped counts d in out where it is a wrapped run (TestRuns.Wrapped):
// a call shape.WrapperRun names, or a failing run in words no list reads
// (gateout.OtherRun), whose outcome record's gate_output a runner's
// row read, summary_fail or summary_pass on a call that ended ok. A summary_fail
// also counts on a call that failed, and on one a signal ended (testOutcome
// reads that as failed, row T88).
func countWrapped(out *TestRuns, d store.Declaration, executed map[string][]store.Execution, denied map[string]bool) {
	rec := outcomeRecord(executed[d.ToolUseID])
	if rec == nil || rec.GateOutput == nil || !gateout.Runner(rec.GateOutput.Parser) ||
		!shape.WrapperRun(d.ToolName, gateout.WrapperLaunch(&d, rec.GateOutput),
			d.Shape.RunnerDigest, d.Shape.StatusMasked, d.Shape.VerbClass) &&
			!gateout.OtherRun(&d, rec, d.Shape.RunnerDigest, d.Shape.StatusMasked) {
		return
	}
	switch o := testOutcome(d, executed, denied); {
	case rec.GateOutput.Kind == "summary_fail" && (o == store.ExecOK || o == store.ExecFailed):
		out.Failed++
	case rec.GateOutput.Kind == "summary_pass" && o == store.ExecOK:
		out.OK++
	default:
		return
	}
	out.Runs++
	out.Wrapped++
}

// outcomeTimedOut is testOutcome's word for a run whose `timeout N` prefix
// fired. Never rendered: it is not ok and not failed, and that is all a
// reader of it asks.
const outcomeTimedOut = "timed out"

// outcomeNoExitStatus is testOutcome's word for a run whose call failed with
// no exit code on the record. Never rendered, as outcomeTimedOut is not.
const outcomeNoExitStatus = "no exit status"

// testOutcome is the timeline's outcome for d (timelineOutcome over its
// outcomeRecord: failed when any of its records failed), with two more cases
// that are no result, both where something other than the program ended the
// run, as verify's stopsRun reads it (rows T83 and T86, rulings 146 and 147):
//
//   - a call whose program is timeout, and which failed with exit code 124.
//     That is timeout's own status when the duration ran out, not the
//     runner's -- the tests were stopped, not failed -- and a runner that
//     exits 124 itself cannot be told apart from it behind timeout, so
//     neither is read as a result. The same code from a run with no timeout
//     prefix is the runner's, and a failure;
//   - a call that failed with no exit code: the harness or a person ended it,
//     and the record holds no status of the program's.
//
// In both, the run is failed again where its output holds the runner's own
// failing words (runnersFailingWords), as verify's failedByWord keeps a red.
// The timeline's word for the call stays failed: it speaks of the call.
//
// One case goes the other way (row T88, ruling 153 item 4): a call a signal
// ended, whose record holds a runner's failing summary. The hook keeps that
// read only where the run itself printed a verdict (gateout.Trace is the one it
// drops: a go test whose text is the signal and a package FAIL line), so the
// summary on an interrupted record is a run that finished red and was then
// interrupted. It counts as failed. The timeline's word for the call stays
// interrupted, as timelineOutcome gives it. A record written before the hook
// read the trace holds the same summary for a trace alone, and counts the same.
func testOutcome(d store.Declaration, executed map[string][]store.Execution, denied map[string]bool) string {
	rec := outcomeRecord(executed[d.ToolUseID])
	o := timelineOutcome(d.ToolUseID, rec, executed, denied)
	if o == store.ExecInterrupted && rec != nil && rec.GateOutput != nil && rec.GateOutput.Kind == "summary_fail" {
		return store.ExecFailed
	}
	if o != store.ExecFailed || rec == nil || runnersFailingWords(rec) {
		return o
	}
	// The exit code of the record the outcome was read from.
	switch c := rec.ExitCode; {
	case c == nil:
		return outcomeNoExitStatus
	case *c == timeoutFired && d.Shape.Program != nil && *d.Shape.Program == "timeout":
		return outcomeTimedOut
	}
	return o
}

// runnersFailingWords reports a failed call whose output says it failed in
// the runner's own words: a failing summary or a fail line. verify's
// failedByWord also counts a printed failing status, but only where the
// status was read from the line (verify.readsPrinted), which needs a call
// that ended ok; on a failed call it never holds, so it is not read here.
func runnersFailingWords(rec *store.Execution) bool {
	return rec.GateOutput != nil && (rec.GateOutput.Kind == "summary_fail" || rec.GateOutput.Kind == "fail_line")
}

// timeoutFired is the exit status timeout(1) gives when the duration ran out
// and the command was stopped.
const timeoutFired = 124

// measuresMasking reports a run holding a declaration written at schema 4 or
// later, or one that carries status_masked: a run in which masking was
// measured. A session of schema-3 declarations only has its masked counts
// null, not 0.
func measuresMasking(run *store.Run) bool {
	for _, d := range run.Declarations {
		if d.SchemaVersion >= 4 || d.Shape.StatusMasked != nil {
			return true
		}
	}
	return false
}

// measuresTests reports a run holding a declaration written at schema 3 or
// later, where the test class exists.
func measuresTests(run *store.Run) bool {
	for _, d := range run.Declarations {
		if d.SchemaVersion >= 3 {
			return true
		}
	}
	return false
}
