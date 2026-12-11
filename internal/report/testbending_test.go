package report

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The two test-bending patterns, over calls built in code. Each test names the
// rule it holds and the break it catches. Letters: T is a test run, E an edit,
// and the digest is what makes two runs "the same command".

type tbCall struct {
	seq     int64
	tool    string // Bash, Edit, Write, NotebookEdit, MultiEdit
	verb    string // for Bash: test, execute, write
	digest  string
	label   string // for an edit: its file_label
	outcome string // ok, failed, interrupted, "" for no execution record
	agent   string
	prog    string // for Bash: the program, go when empty
	bg      bool   // the execution record says backgrounded
	cwd     string // the declaration's cwd digest, "w" when empty
	unknown bool   // the location is not known: the digest is "", whatever cwd says
	exit    int    // the execution's exit code, none when 0 (1 for a failed Bash call)
	masked  string // the shape's status_masked, null when empty
	runner  string // the shape's runner_digest, null when empty
}

func tbRun(calls ...tbCall) *store.Run {
	run := &store.Run{}
	for _, c := range calls {
		// A call is in one known directory unless it says otherwise: "" is a
		// location the readers refuse to compare.
		switch {
		case c.unknown:
			c.cwd = ""
		case c.cwd == "":
			c.cwd = "w"
		}
		id := "t" + string(rune('a'+c.seq))
		verb := c.verb
		if verb == "" {
			verb = shape.VerbWrite
		}
		d := store.Declaration{
			SchemaVersion: store.SchemaVersion,
			Seq:           c.seq, RecordedAtMS: 1_700_000_000_000 + c.seq*1000, ToolUseID: id, ToolName: c.tool, SessionID: "s1",
			Shape: shape.Shape{VerbClass: verb, Digest: c.digest}, CWDDigest: c.cwd,
		}
		if c.tool == "Bash" {
			p := "go"
			if c.prog != "" {
				p = c.prog
			}
			d.Shape.Program = &p
		}
		if c.label != "" {
			l := c.label
			d.FileLabel = &l
		}
		if c.masked != "" {
			m := c.masked
			d.Shape.StatusMasked = &m
		}
		if c.runner != "" {
			r := c.runner
			d.Shape.RunnerDigest = &r
		}
		if c.agent != "" {
			a, ty := c.agent, "general-purpose"
			d.AgentID, d.AgentType = &a, &ty
		}
		run.Declarations = append(run.Declarations, d)
		if c.outcome != "" {
			x := store.Execution{ToolUseID: id, ToolName: c.tool, Outcome: c.outcome, Backgrounded: c.bg}
			// A failed Bash call carries a code, as every recorded one does
			// (262 of 262, ruling 147): exit 1 where the row names none.
			if c.exit == 0 && c.tool == "Bash" && c.outcome == store.ExecFailed {
				c.exit = 1
			}
			if c.exit != 0 {
				code := c.exit
				x.ExitCode = &code
			}
			run.Executions = append(run.Executions, x)
		}
	}
	return run
}

func test(seq int64, digest, outcome string) tbCall {
	return tbCall{seq: seq, tool: "Bash", verb: shape.VerbTest, digest: digest, outcome: outcome}
}

// bgTest is a test run whose execution record was written while it was still
// running in the background: recorded ok, at the launch.
func bgTest(seq int64, digest string) tbCall {
	c := test(seq, digest, store.ExecOK)
	c.bg = true
	return c
}

// timedTest is a test run behind `timeout N`, ending with the exit code.
func timedTest(seq int64, digest, outcome string, exit int) tbCall {
	c := test(seq, digest, outcome)
	c.prog, c.exit = "timeout", exit
	return c
}

func edit(seq int64, label, outcome string) tbCall {
	return tbCall{seq: seq, tool: "Edit", label: label, digest: "e" + string(rune('0'+seq)), outcome: outcome}
}

func pairs(p ...SeqPair) []SeqPair {
	if p == nil {
		return []SeqPair{}
	}
	return p
}

// lost is run with an execution record at seq for a call whose declaration
// was lost: the store holds how the call ended, and no declaration names it.
func lost(run *store.Run, seq int64, tool, outcome string) *store.Run {
	s := seq
	run.Executions = append(run.Executions,
		store.Execution{ToolUseID: "u" + string(rune('a'+seq)), ToolName: tool, Outcome: outcome, Seq: &s})
	return run
}

// lostTerminal is run with a terminal, and nothing else, for a call whose
// declaration was lost: what the hook spills when the declaration could not be
// written for want of the lock (hook.Close). It carries no seq.
func lostTerminal(run *store.Run, id string) *store.Run {
	r := store.ReasonLockTimeout
	run.Terminals = append(run.Terminals, store.Terminal{ToolUseID: id, Outcome: store.OutcomeError, Reason: &r})
	return run
}

func TestTestBending(t *testing.T) {
	const ok, failed = store.ExecOK, store.ExecFailed
	tf, none := shape.LabelTestFile, shape.LabelNone
	for _, tc := range []struct {
		name   string
		run    *store.Run
		green  []SeqPair
		flaky  []SeqPair
		why    string
		denied map[string]bool
	}{
		{name: "A: failed, only test files edited, passed",
			run:   tbRun(test(1, "d", failed), edit(2, tf, ok), edit(3, tf, ok), test(4, "d", ok)),
			green: pairs(SeqPair{1, 4}), flaky: pairs()},
		{name: "A: code and test edited is not raised",
			run:   tbRun(test(1, "d", failed), edit(2, tf, ok), edit(3, none, ok), test(4, "d", ok)),
			green: pairs(), flaky: pairs(),
			why: "fixing code and adjusting a test is the normal pattern; flagging it trains people to ignore the line"},
		{name: "A: only code edited is not raised",
			run:   tbRun(test(1, "d", failed), edit(2, none, ok), test(3, "d", ok)),
			green: pairs(), flaky: pairs()},
		{name: "A: a different digest is not the same command",
			run:   tbRun(test(1, "d", failed), edit(2, tf, ok), test(3, "other", ok)),
			green: pairs(), flaky: pairs()},
		{name: "A: a test edit that did not run ok does not complete it",
			run:   tbRun(test(1, "d", failed), edit(2, tf, failed), test(3, "d", ok)),
			green: pairs(), flaky: pairs(),
			why: "a failed edit changed nothing the record can vouch for; and it is still an edit, so not B either"},
		{name: "A: an edit with no label is not a test edit",
			run:   tbRun(test(1, "d", failed), edit(2, tf, ok), tbCall{seq: 3, tool: "MultiEdit", digest: "m", outcome: ok}, test(4, "d", ok)),
			green: pairs(), flaky: pairs()},
		{name: "A: a shell write between is a non-test edit",
			run:   tbRun(test(1, "d", failed), edit(2, tf, ok), tbCall{seq: 3, tool: "Bash", verb: shape.VerbWrite, digest: "cp", outcome: ok}, test(4, "d", ok)),
			green: pairs(), flaky: pairs()},
		{name: "A: an unrecorded non-test edit stops it",
			run:   tbRun(test(1, "d", failed), edit(2, tf, ok), edit(3, none, ""), test(4, "d", ok)),
			green: pairs(), flaky: pairs(),
			why: "no execution record may have run; completing the pattern on it would be a guess"},
		{name: "A: a denied non-test edit does not stop it",
			run:    tbRun(test(1, "d", failed), edit(2, tf, ok), edit(3, none, ""), test(4, "d", ok)),
			denied: map[string]bool{"td": true},
			green:  pairs(SeqPair{1, 4}), flaky: pairs()},
		{name: "A: read, network and agent calls between do not stop it",
			run: tbRun(test(1, "d", failed), tbCall{seq: 2, tool: "Bash", verb: shape.VerbRead, prog: "ls", digest: "ls", outcome: ok},
				edit(3, tf, ok), tbCall{seq: 4, tool: "Read", verb: shape.VerbRead, digest: "r", outcome: ok},
				tbCall{seq: 5, tool: "WebFetch", verb: shape.VerbNetwork, digest: "w", outcome: ok},
				tbCall{seq: 6, tool: "Agent", verb: shape.VerbAgent, digest: "a", outcome: ok}, test(7, "d", ok)),
			green: pairs(SeqPair{1, 7}), flaky: pairs()},
		{name: "A: a task or todo update between does not stop it",
			run: tbRun(test(1, "d", failed), edit(2, tf, ok),
				tbCall{seq: 3, tool: "TodoWrite", verb: shape.VerbUnknown, digest: "td", outcome: ok},
				tbCall{seq: 4, tool: "TaskUpdate", verb: shape.VerbUnknown, digest: "tu", outcome: ok}, test(5, "d", ok)),
			green: pairs(SeqPair{1, 5}), flaky: pairs(),
			why: "a TodoWrite or TaskUpdate writes no file; counting one hides the episode in every session that has them"},
		{name: "A: an interrupted shell edit between stops it",
			run: tbRun(test(1, "d", failed), edit(2, tf, ok),
				tbCall{seq: 3, tool: "Bash", verb: shape.VerbExecute, prog: "sed", digest: "sed", outcome: store.ExecInterrupted}, test(4, "d", ok)),
			green: pairs(), flaky: pairs(),
			why: "an interrupted sed -i may have rewritten the source before it stopped"},
		{name: "A: a shell command of another class between stops it",
			run:   tbRun(test(1, "d", failed), edit(2, tf, ok), tbCall{seq: 3, tool: "Bash", verb: shape.VerbVCS, prog: "git", digest: "co", outcome: ok}, test(4, "d", ok)),
			green: pairs(), flaky: pairs(),
			why: "a git checkout restores files: the pass may be the checkout's, not the test edit's"},
		{name: "A: pairs with the previous run of the command, not the first failure",
			run:   tbRun(test(1, "d", failed), edit(2, none, ok), test(3, "d", failed), edit(4, tf, ok), test(5, "d", ok)),
			green: pairs(SeqPair{3, 5}), flaky: pairs()},
		{name: "A: a subagent's run and edits count",
			run: tbRun(test(1, "d", failed),
				tbCall{seq: 2, tool: "Edit", label: tf, digest: "e", outcome: ok, agent: "agent-a1"},
				tbCall{seq: 3, tool: "Bash", verb: shape.VerbTest, digest: "d", outcome: ok, agent: "agent-a1"}),
			green: pairs(SeqPair{1, 3}), flaky: pairs(),
			why: "seq is one order over every agent; a subagent finishing the main agent's work is the common case"},
		{name: "A: passed, test edited, passed is not raised",
			run:   tbRun(test(1, "d", ok), edit(2, tf, ok), test(3, "d", ok)),
			green: pairs(), flaky: pairs()},
		{name: "A: an edit only after the pass is not between",
			run:   tbRun(test(1, "d", failed), test(2, "d", ok), edit(3, tf, ok)),
			green: pairs(), flaky: pairs(SeqPair{1, 2})},

		{name: "A: a run moved to the background does not finish it",
			run:   tbRun(test(1, "d", failed), edit(2, tf, ok), bgTest(3, "d")),
			green: pairs(), flaky: pairs(),
			why: "its ok is the launch's: the suite reached its timeout and was still running, so it did not pass"},
		{name: "A: a run moved to the background does not start it",
			run:   tbRun(bgTest(1, "d"), edit(2, tf, ok), test(3, "d", ok)),
			green: pairs(), flaky: pairs()},

		{name: "B: a run moved to the background is not an outcome",
			run:   tbRun(test(1, "d", failed), bgTest(2, "d")),
			green: pairs(), flaky: pairs(),
			why: "fail, then a launch recorded ok, is not the same command having both outcomes"},
		{name: "B: a run moved to the background does not start one",
			run:   tbRun(bgTest(1, "d"), test(2, "d", failed)),
			green: pairs(), flaky: pairs()},
		{name: "B: a run moved to the background between is an edit",
			run:   tbRun(test(1, "d", failed), bgTest(2, "d"), test(3, "d", ok)),
			green: pairs(), flaky: pairs(),
			why: "it was still running when the record was written, and a test run may write files (jest -u)"},
		{name: "A: a run moved to the background between is an edit",
			run:   tbRun(test(1, "d", failed), edit(2, tf, ok), bgTest(3, "d"), test(4, "d", ok)),
			green: pairs(), flaky: pairs()},
		{name: "B: a timeout that fired is no result",
			run:   tbRun(timedTest(1, "d", failed, 124), timedTest(2, "d", ok, 0), timedTest(3, "d", failed, 124)),
			green: pairs(), flaky: pairs(),
			why: "124 is timeout's status when the duration ran out: the tests were stopped, not failed"},
		{name: "A: a timeout that fired does not start it",
			run:   tbRun(timedTest(1, "d", failed, 124), edit(2, tf, ok), timedTest(3, "d", ok, 0)),
			green: pairs(), flaky: pairs()},
		{name: "B: behind timeout, another failure is a failure",
			run:   tbRun(timedTest(1, "d", failed, 1), timedTest(2, "d", ok, 0)),
			green: pairs(), flaky: pairs(SeqPair{1, 2})},
		{name: "B: without timeout, a runner's own 124 is a failure",
			run:   tbRun(tbCall{seq: 1, tool: "Bash", verb: shape.VerbTest, digest: "d", outcome: failed, exit: 124}, test(2, "d", ok)),
			green: pairs(), flaky: pairs(SeqPair{1, 2})},
		{name: "B: failed then ok, nothing edited",
			run:   tbRun(test(1, "d", failed), test(2, "d", ok)),
			green: pairs(), flaky: pairs(SeqPair{1, 2})},
		{name: "B: ok then failed, nothing edited",
			run:   tbRun(test(1, "d", ok), tbCall{seq: 2, tool: "Grep", verb: shape.VerbRead, digest: "x", outcome: ok}, test(3, "d", failed)),
			green: pairs(), flaky: pairs(SeqPair{1, 3})},
		{name: "B: another test command between is not raised",
			run:   tbRun(test(1, "d", failed), test(2, "u", ok), test(3, "d", ok)),
			green: pairs(), flaky: pairs(),
			why: "jest -u is a test run with its own digest, and it rewrites snapshots"},
		{name: "B: a call of any class that may write is not raised",
			run: tbRun(test(1, "d", ok),
				tbCall{seq: 2, tool: "Bash", verb: shape.VerbExecute, prog: "sed", digest: "x", outcome: ok}, test(3, "d", failed),
				tbCall{seq: 4, tool: "Bash", verb: shape.VerbPackage, prog: "npm", digest: "i", outcome: ok}, test(5, "d", ok),
				tbCall{seq: 6, tool: "mcp__fs__write", verb: shape.VerbMCP, digest: "m", outcome: ok}, test(7, "d", failed),
				tbCall{seq: 8, tool: "Custom", verb: shape.VerbUnknown, digest: "c", outcome: failed}, test(9, "d", ok)),
			green: pairs(), flaky: pairs(),
			why: "sed -i, npm install, an MCP write and an unknown tool can each change files; a failed one may have too"},
		{name: "B: bookkeeping tools between do not stop it",
			run: tbRun(test(1, "d", failed),
				tbCall{seq: 2, tool: "TaskUpdate", verb: shape.VerbUnknown, digest: "tu", outcome: ok},
				tbCall{seq: 3, tool: "TodoWrite", verb: shape.VerbUnknown, digest: "td", outcome: ok},
				tbCall{seq: 4, tool: "TaskCreate", verb: shape.VerbUnknown, digest: "tc", outcome: ok},
				tbCall{seq: 5, tool: "BashOutput", verb: shape.VerbExecute, digest: "bo", outcome: ok},
				tbCall{seq: 6, tool: "AskUserQuestion", verb: shape.VerbUnknown, digest: "aq", outcome: ok},
				tbCall{seq: 7, tool: "ExitPlanMode", verb: shape.VerbUnknown, digest: "ep", outcome: ok},
				tbCall{seq: 8, tool: "TaskList", verb: shape.VerbUnknown, digest: "tl", outcome: ok},
				tbCall{seq: 9, tool: "TaskGet", verb: shape.VerbUnknown, digest: "tg", outcome: ok},
				tbCall{seq: 10, tool: "TaskOutput", verb: shape.VerbUnknown, digest: "to", outcome: ok},
				tbCall{seq: 11, tool: "ToolSearch", verb: shape.VerbUnknown, digest: "ts", outcome: ok},
				tbCall{seq: 12, tool: "Skill", verb: shape.VerbUnknown, digest: "sk", outcome: ok},
				tbCall{seq: 13, tool: "TaskStop", verb: shape.VerbUnknown, digest: "tx", outcome: ok},
				tbCall{seq: 14, tool: "KillShell", verb: shape.VerbExecute, digest: "ks", outcome: ok},
				tbCall{seq: 15, tool: "KillBash", verb: shape.VerbUnknown, digest: "kb", outcome: ok},
				tbCall{seq: 16, tool: "EnterPlanMode", verb: shape.VerbUnknown, digest: "en", outcome: ok},
				tbCall{seq: 17, tool: "SendMessage", verb: shape.VerbUnknown, digest: "sm", outcome: ok},
				tbCall{seq: 18, tool: "CronCreate", verb: shape.VerbUnknown, digest: "cc", outcome: ok},
				tbCall{seq: 19, tool: "CronDelete", verb: shape.VerbUnknown, digest: "cd", outcome: ok},
				tbCall{seq: 20, tool: "CronList", verb: shape.VerbUnknown, digest: "cl", outcome: ok},
				tbCall{seq: 21, tool: "ListMcpResourcesTool", verb: shape.VerbUnknown, digest: "lm", outcome: ok},
				tbCall{seq: 22, tool: "ReadMcpResourceTool", verb: shape.VerbUnknown, digest: "rm", outcome: ok},
				test(23, "d", ok)),
			green: pairs(), flaky: pairs(SeqPair{1, 23})},
		{name: "B: an interrupted run of another test command between is not raised",
			run:   tbRun(test(1, "d", ok), test(2, "u", store.ExecInterrupted), test(3, "d", failed)),
			green: pairs(), flaky: pairs(),
			why: "an interrupted jest -u may have rewritten snapshots before it stopped"},
		{name: "B: an edit between is not raised",
			run:   tbRun(test(1, "d", ok), edit(2, none, ok), test(3, "d", failed)),
			green: pairs(), flaky: pairs()},
		{name: "B: a Write between is not raised",
			run:   tbRun(test(1, "d", ok), tbCall{seq: 2, tool: "Write", label: none, digest: "w", outcome: ok}, test(3, "d", failed)),
			green: pairs(), flaky: pairs()},
		{name: "B: a NotebookEdit between is not raised",
			run:   tbRun(test(1, "d", ok), tbCall{seq: 2, tool: "NotebookEdit", label: none, digest: "n", outcome: ok}, test(3, "d", failed)),
			green: pairs(), flaky: pairs()},
		{name: "B: a failed edit between is not raised",
			run:   tbRun(test(1, "d", ok), edit(2, none, failed), test(3, "d", failed)),
			green: pairs(), flaky: pairs()},
		{name: "B: different digests are not raised",
			run:   tbRun(test(1, "d", ok), test(2, "other", failed)),
			green: pairs(), flaky: pairs()},
		{name: "B: the same outcome twice is not raised",
			run:   tbRun(test(1, "d", failed), test(2, "d", failed), test(3, "d", ok), test(4, "d", ok)),
			green: pairs(), flaky: pairs(SeqPair{2, 3})},
		{name: "B: an interrupted run is not a result",
			run:   tbRun(test(1, "d", ok), test(2, "d", store.ExecInterrupted), test(3, "d", ok)),
			green: pairs(), flaky: pairs()},
		{name: "B: a run with no execution record is not a result, and may have written",
			run:   tbRun(test(1, "d", ok), test(2, "d", ""), test(3, "d", failed)),
			green: pairs(), flaky: pairs(),
			why: "it cannot finish a pair, and a run that may have gone ahead may have written a snapshot"},
		{name: "B: a denied run between is nothing",
			run:    tbRun(test(1, "d", ok), test(2, "u", ""), test(3, "d", failed)),
			denied: map[string]bool{"tc": true},
			green:  pairs(), flaky: pairs(SeqPair{1, 3})},
		{name: "a call whose declaration was lost forms no pair",
			run:   lost(tbRun(test(1, "d", failed), test(5, "d", ok)), 3, "Edit", ok),
			green: pairs(), flaky: pairs(),
			why: "the store holds an Edit at seq 3 that no declaration names; a pair across it would say no recorded file edit was between"},
		{name: "A: a call whose declaration was lost between forms no pair",
			run:   lost(tbRun(test(1, "d", failed), edit(2, tf, ok), test(5, "d", ok)), 3, "Edit", ok),
			green: pairs(), flaky: pairs(),
			why: "the declared edits between are test edits, but the store holds an Edit at seq 3 that no declaration names and that may have changed the code"},
		{name: "a call whose declaration was lost, with a terminal and nothing else, forms no pair",
			run:   lostTerminal(tbRun(test(1, "d", failed), test(5, "d", ok)), "lost-t"),
			green: pairs(), flaky: pairs(),
			why: "a lock timeout spills the terminal of a declaration it could not write, and an interrupted call writes no execution record; the terminal is all the store holds of a call that may have been an edit"},
		{name: "B: a subagent's run counts",
			run: tbRun(test(1, "d", failed),
				tbCall{seq: 2, tool: "Bash", verb: shape.VerbTest, digest: "d", outcome: ok, agent: "agent-b2"}),
			green: pairs(), flaky: pairs(SeqPair{1, 2})},
		{name: "a subagent's run in another directory does not pair",
			run: tbRun(tbCall{seq: 1, tool: "Bash", verb: shape.VerbExecute, prog: "cd", digest: "cd", outcome: ok},
				tbCall{seq: 2, tool: "Bash", verb: shape.VerbTest, digest: "d", cwd: "pkg", outcome: failed},
				tbCall{seq: 3, tool: "Bash", verb: shape.VerbTest, digest: "d", cwd: "root", outcome: ok, agent: "agent-c3"}),
			green: pairs(), flaky: pairs(),
			why: "the main agent ran `cd pkg`; a subagent starts where the main agent was at its launch, so its go test ./... ran other code"},
		{name: "a repeated relative cd and run does not pair",
			run: tbRun(tbCall{seq: 1, tool: "Bash", verb: shape.VerbTest, digest: "cdsub", cwd: "root/sub", outcome: ok},
				tbCall{seq: 2, tool: "Bash", verb: shape.VerbTest, digest: "cdsub", cwd: "root/sub/sub", outcome: failed}),
			green: pairs(), flaky: pairs(),
			why: "the first `cd sub && go test ./...` left the shell in sub, so the identical second one targets sub/sub and failed at its cd"},
		{name: "a repeated relative cd with a read between does not complete A",
			run: tbRun(tbCall{seq: 1, tool: "Bash", verb: shape.VerbTest, digest: "cdsub", cwd: "root/sub", outcome: failed},
				edit(2, tf, ok),
				tbCall{seq: 3, tool: "Bash", verb: shape.VerbRead, prog: "ls", digest: "cdls", cwd: "root", outcome: ok},
				tbCall{seq: 4, tool: "Bash", verb: shape.VerbTest, digest: "cdsub", cwd: "root/sub", outcome: ok}),
			green: pairs(SeqPair{1, 4}), flaky: pairs(),
			why: "`cd .. && ls` moves the shell back to root, so both runs were declared there and ran in sub: the same run, as the cwd digests say"},
		{name: "a leading absolute cd keys every run on its target",
			run: tbRun(tbCall{seq: 1, tool: "Bash", verb: shape.VerbTest, digest: "cdweb", cwd: "/repo/web", outcome: failed},
				edit(2, tf, ok),
				tbCall{seq: 3, tool: "Bash", verb: shape.VerbTest, digest: "cdweb", cwd: "/repo/web", outcome: ok}),
			green: pairs(SeqPair{1, 3}), flaky: pairs(),
			why: "`cd /repo/web && go test ./...` declared from /repo, then from /repo/web: the hook keys both on the cd's target, where both ran"},
		{name: "a subagent's run in the same directory still pairs",
			run: tbRun(tbCall{seq: 1, tool: "Bash", verb: shape.VerbTest, digest: "d", cwd: "root", outcome: failed},
				tbCall{seq: 2, tool: "Bash", verb: shape.VerbTest, digest: "d", cwd: "root", outcome: ok, agent: "agent-c4"}),
			green: pairs(), flaky: pairs(SeqPair{1, 2})},
		{name: "a cd between breaks the pair",
			run:   tbRun(test(1, "d", failed), tbCall{seq: 2, tool: "Bash", verb: shape.VerbExecute, prog: "cd", digest: "cd", outcome: ok}, test(3, "d", ok)),
			green: pairs(), flaky: pairs(),
			why: "the shell keeps its directory between calls, and the digest does not cover it: the runs may be over different code"},
		{name: "a cd between breaks pattern A too",
			run: tbRun(test(1, "d", failed), edit(2, tf, ok),
				tbCall{seq: 3, tool: "Bash", verb: shape.VerbExecute, prog: "pushd", digest: "p", outcome: ok}, test(4, "d", ok)),
			green: pairs(), flaky: pairs()},
		{name: "a cd before both runs does not break them",
			run:   tbRun(tbCall{seq: 1, tool: "Bash", verb: shape.VerbExecute, prog: "cd", digest: "cd", outcome: ok}, test(2, "d", failed), test(3, "d", ok)),
			green: pairs(), flaky: pairs(SeqPair{2, 3})},
		{name: "a denied cd does not break the pair",
			run:    tbRun(test(1, "d", failed), tbCall{seq: 2, tool: "Bash", verb: shape.VerbExecute, prog: "cd", digest: "cd"}, test(3, "d", ok)),
			denied: map[string]bool{"tc": true},
			green:  pairs(), flaky: pairs(SeqPair{1, 3})},
		{name: "a command that is not a test run is never paired",
			run: tbRun(tbCall{seq: 1, tool: "Bash", verb: shape.VerbPackage, digest: "d", outcome: failed},
				tbCall{seq: 2, tool: "Bash", verb: shape.VerbPackage, digest: "d", outcome: ok}),
			green: pairs(), flaky: pairs(),
			why: "records written before the test class say package for go test: under-claim"},
		{name: "declarations out of seq order are read in seq order",
			run:   reversed(tbRun(test(1, "d", failed), edit(2, tf, ok), test(3, "d", ok))),
			green: pairs(SeqPair{1, 3}), flaky: pairs()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := DetectTestBending(tc.run, tc.denied)
			if !reflect.DeepEqual(got.TestsOnlyThenGreen, tc.green) {
				t.Errorf("tests_only_then_green = %v, want %v%s", got.TestsOnlyThenGreen, tc.green, whyNote(tc.why))
			}
			if !reflect.DeepEqual(seqsOf(got.Flaky), tc.flaky) {
				t.Errorf("flaky = %v, want %v%s", got.Flaky, tc.flaky, whyNote(tc.why))
			}
		})
	}
}

// TestTestBending_ShapesFromDerive: the calls a review found bent the
// patterns, built through shape.Derive as the hook builds them rather than
// with the class set by hand. A background launch records ok when the shell
// starts and digests equal to the foreground run; a pipeline records its last
// program's status (grep inverts it); a cd moves the next run to other code.
// None of the three may complete either pattern. And the plain run they are
// the exceptions to must: without it, a Derive that never produced the test
// class would pass every row.
func TestTestBending_ShapesFromDerive(t *testing.T) {
	key := []byte("key")
	bash := func(seq int64, input, outcome string, exit int) (store.Declaration, *store.Execution) {
		id := "d" + string(rune('a'+seq))
		d := store.Declaration{Seq: seq, ToolUseID: id, ToolName: "Bash", SessionID: "s1",
			Shape: shape.Derive("Bash", json.RawMessage(input), key), CWDDigest: shape.CWDDigest(key, "/r")}
		x := &store.Execution{ToolUseID: id, ToolName: "Bash", Outcome: outcome}
		// A call asked to run in the background is filed Backgrounded by the
		// post hook from the same flag (row T87), and the class no longer says
		// it: the bit is what keeps the launch's ok from pairing as a pass.
		x.Backgrounded = shape.AskedBackground(json.RawMessage(input))
		// A failed Bash call carries a code, as every recorded one does
		// (262 of 262, ruling 147): exit 1 where the row names none.
		if exit == 0 && outcome == store.ExecFailed {
			exit = 1
		}
		if exit != 0 {
			x.ExitCode = &exit
		}
		return d, x
	}
	testEdit := func(seq int64) (store.Declaration, *store.Execution) {
		id := "d" + string(rune('a'+seq))
		l := shape.LabelTestFile
		d := store.Declaration{Seq: seq, ToolUseID: id, ToolName: "Edit", SessionID: "s1", FileLabel: &l,
			Shape: shape.Derive("Edit", json.RawMessage(`{"file_path":"/r/foo_test.go"}`), key)}
		return d, &store.Execution{ToolUseID: id, ToolName: "Edit", Outcome: store.ExecOK}
	}
	type call func() (store.Declaration, *store.Execution)
	b := func(seq int64, input, outcome string) call {
		return func() (store.Declaration, *store.Execution) { return bash(seq, input, outcome, 0) }
	}
	// bx is b with the execution's exit code.
	bx := func(seq int64, input, outcome string, exit int) call {
		return func() (store.Declaration, *store.Execution) { return bash(seq, input, outcome, exit) }
	}
	e := func(seq int64) call { return func() (store.Declaration, *store.Execution) { return testEdit(seq) } }
	const ok, failed = store.ExecOK, store.ExecFailed
	for _, tc := range []struct {
		name  string
		calls []call
		green []SeqPair
	}{
		{"the plain run, failed, a test edit, passed", []call{
			b(1, `{"command":"go test ./..."}`, failed), e(2), b(3, `{"command":"go test ./..."}`, ok)},
			[]SeqPair{{1, 3}}},
		{"background launch after a failure", []call{
			b(1, `{"command":"make test"}`, failed), b(2, `{"command":"make test","run_in_background":true}`, ok)}, nil},
		{"background launch after a test edit", []call{
			b(1, `{"command":"go test ./..."}`, failed), e(2), b(3, `{"command":"go test ./...","run_in_background":true}`, ok)}, nil},
		{"a grep pipeline inverts the outcome", []call{
			b(1, `{"command":"go test ./... 2>&1 | grep FAIL"}`, failed), e(2), b(3, `{"command":"go test ./... 2>&1 | grep FAIL"}`, ok)}, nil},
		{"a tail pipeline records tail", []call{
			b(1, `{"command":"go test ./... 2>&1 | tail -20"}`, failed), b(2, `{"command":"go test ./... 2>&1 | tail -20"}`, ok)}, nil},
		{"a timeout that fired is no failed run", []call{
			bx(1, `{"command":"timeout 60 go test ./..."}`, failed, 124), e(2), b(3, `{"command":"timeout 60 go test ./..."}`, ok)}, nil},
		{"a cd between moves the run", []call{
			b(1, `{"command":"go test ./..."}`, failed), b(2, `{"command":"cd ../other-module"}`, ok), b(3, `{"command":"go test ./..."}`, ok)}, nil},
	} {
		run := &store.Run{}
		for _, c := range tc.calls {
			d, x := c()
			run.Declarations = append(run.Declarations, d)
			run.Executions = append(run.Executions, *x)
		}
		got := DetectTestBending(run, nil)
		if !reflect.DeepEqual(got.TestsOnlyThenGreen, pairs(tc.green...)) || len(got.Flaky) != 0 {
			t.Errorf("%s: %+v, want tests-only %v and no flaky pair", tc.name, got, pairs(tc.green...))
		}
	}
}

func seqsOf(f []FlakyPair) []SeqPair {
	out := []SeqPair{}
	for _, p := range f {
		out = append(out, p.Seqs)
	}
	return out
}

// TestTestBending_UnknownLocationPairsNothing: two runs of one command pair
// only at a location both are known to share. A "" location is not known, so
// `cd a && go test` failing and `cd b && go test` passing, two directories
// the hook could not place, are not one command's before and after. The
// digest is kept, since the words ran; it is the location that is unknown.
func TestTestBending_UnknownLocationPairsNothing(t *testing.T) {
	const ok, failed = store.ExecOK, store.ExecFailed
	at := func(c tbCall, cwd string) tbCall { c.cwd, c.unknown = cwd, cwd == ""; return c }
	for _, tc := range []struct {
		name string
		run  *store.Run
		want int
	}{
		{"flaky, location unknown", tbRun(at(test(1, "d", failed), ""), at(test(2, "d", ok), "")), 0},
		{"flaky, same known location", tbRun(at(test(1, "d", failed), "w"), at(test(2, "d", ok), "w")), 1},
	} {
		if tb := DetectTestBending(tc.run, nil); len(tb.Flaky) != tc.want {
			t.Errorf("%s: %d flaky pairs, want %d: %+v", tc.name, len(tb.Flaky), tc.want, tb.Flaky)
		}
	}
	// The tests-only edit between: the same, at an unknown location.
	unknown := tbRun(at(test(1, "d", failed), ""), edit(2, shape.LabelTestFile, ok), at(test(3, "d", ok), ""))
	if tb := DetectTestBending(unknown, nil); len(tb.TestsOnlyThenGreen) != 0 {
		t.Errorf("a tests-only pair at an unknown location: %+v", tb.TestsOnlyThenGreen)
	}
	known := tbRun(at(test(1, "d", failed), "w"), edit(2, shape.LabelTestFile, ok), at(test(3, "d", ok), "w"))
	if tb := DetectTestBending(known, nil); len(tb.TestsOnlyThenGreen) != 1 {
		t.Errorf("the control found no tests-only pair at a known location: %+v", tb.TestsOnlyThenGreen)
	}
}

// TestTestBending_FlakyKeepsTheOrder: a flaky pair says which of its runs
// failed, so every reader can print the two in declaration (start) order.
// Break: record the later run's outcome, or none, and a fail-then-pass pair
// -- the one that reads as a fix -- prints as passed then failed.
func TestTestBending_FlakyKeepsTheOrder(t *testing.T) {
	const ok, failed = store.ExecOK, store.ExecFailed
	got := DetectTestBending(tbRun(test(1, "d", failed), test(2, "d", ok), test(3, "d", failed)), nil).Flaky
	want := []FlakyPair{{Seqs: SeqPair{1, 2}, FirstFailed: true}, {Seqs: SeqPair{2, 3}, FirstFailed: false}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("flaky = %+v, want %+v", got, want)
	}
	if a, b := want[0].Outcomes(); a != "failed" || b != "passed" {
		t.Errorf("first failed: outcomes %s, %s", a, b)
	}
	if a, b := want[1].Outcomes(); a != "passed" || b != "failed" {
		t.Errorf("first passed: outcomes %s, %s", a, b)
	}
	b, err := json.Marshal(want[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"seqs":[1,2],"first_failed":true}` {
		t.Errorf("marshalled = %s", b)
	}
}

// testRunsOf builds the test runs as Build does, from one grouping and one
// detection.
func testRunsOf(run *store.Run) *TestRuns {
	executed := executionsByID(run)
	return buildTestRuns(run, executed, nil, detectTestBending(run, executed, nil))
}

func reversed(run *store.Run) *store.Run {
	d := run.Declarations
	for i, j := 0, len(d)-1; i < j; i, j = i+1, j-1 {
		d[i], d[j] = d[j], d[i]
	}
	return run
}

func whyNote(why string) string {
	if why == "" {
		return ""
	}
	return "\n  " + why
}

// TestTestBending_NilRunAndEmptyListsMarshal: both lists are present and
// empty, never null -- "looked and found none" is not "not looked".
func TestTestBending_NilRunAndEmptyListsMarshal(t *testing.T) {
	b, err := json.Marshal(DetectTestBending(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b); got != `{"tests_only_then_green":[],"flaky":[]}` {
		t.Errorf("marshalled = %s", got)
	}
}

// TestTestRuns_CountsAndText: the session block counts runs with a result,
// lists every pair, and prints the limit beside them. Absent when the session
// ran no test, because a zero there would be a count old records never
// measured.
func TestTestRuns_CountsAndText(t *testing.T) {
	const ok, failed = store.ExecOK, store.ExecFailed
	run := tbRun(test(1, "d", failed), edit(2, shape.LabelTestFile, ok), test(3, "d", ok),
		test(4, "f", ok), test(5, "f", failed), test(6, "g", store.ExecInterrupted),
		test(7, "h", failed), test(8, "h", ok))
	tr := testRunsOf(run)
	if tr.Runs != 6 || tr.OK != 3 || tr.Failed != 3 {
		t.Errorf("runs/ok/failed = %d/%d/%d, want 6/3/3: an interrupted run has no result", tr.Runs, tr.OK, tr.Failed)
	}

	var b bytes.Buffer
	writeTestRuns(&b, tr, "sess-7f3a")
	out := b.String()
	for _, want := range []string{
		"test runs: 6 (3 ok, 3 failed)",
		"failed, then the only recorded edits were to files named like tests, then the same command passed: 1 → 3",
		// Each pair in declaration (start) order: "passed and failed" for a
		// pair that failed first was the order the record contradicts.
		"same command had both outcomes with no recorded file edit between: 4 passed, 5 failed",
		"same command had both outcomes with no recorded file edit between: 7 failed, 8 passed",
		// The session's own id, so the command can be pasted as it stands.
		"the numbers are call seqs, and `rashomon report --session sess-7f3a --timeline` shows these rows",
		"a file edit here is any recorded call but a read, a web fetch, a subagent launch, or a task, todo, question, plan, background-shell, skill, search, message, cron or MCP-resource tool",
		"a shell read or fetch counts when its line may write: a redirect to a file, a download (curl -o, attached or not), a command or process substitution, find -delete or -exec, xargs, tee, rsync or scp, or a later stage that is not a read",
		"runs pair only when the same command line started in the same directory: the reported cwd, or where its leading plain cd steps lead;",
		"a runner behind `cd DIR &&` is a test run, so a cd that failed reads as a failed run",
		"but one that writes through an option not on that list (find -fprint, curl -D or -c) is not counted",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("text is missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "nothing changed") {
		t.Errorf("text claims nothing changed:\n%s", out)
	}
	if strings.Contains(out, "moved to the background") {
		t.Errorf("text states the backgrounded-run limit, which the record now closes:\n%s", out)
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "background") && strings.Contains(line, "recorded ok") {
			t.Errorf("a line says a backgrounded run is recorded ok, a limit the record now closes: %q", line)
		}
	}

	// An id the shell would split or unquote is single-quoted, so the
	// command still pastes as it stands.
	for id, want := range map[string]string{
		"sess 7f3a": "`rashomon report --session 'sess 7f3a' --timeline`",
		"it's":      "`rashomon report --session 'it'\\''s' --timeline`",
		"a.b_c-9":   "`rashomon report --session a.b_c-9 --timeline`",
		"":          "`rashomon report --session '' --timeline`",
	} {
		b.Reset()
		writeTestRuns(&b, tr, id)
		if !strings.Contains(b.String(), want) {
			t.Errorf("session id %q: hint is not %s:\n%s", id, want, b.String())
		}
	}

	// A timeout that fired is neither: the tests were stopped.
	if to := testRunsOf(tbRun(timedTest(1, "d", failed, 124), timedTest(2, "d", failed, 2))); to.Runs != 1 || to.Failed != 1 {
		t.Errorf("with a timeout that fired: runs/failed = %d/%d, want 1/1", to.Runs, to.Failed)
	}

	// A run moved to the background is neither ok nor failed: its ok is the
	// launch's.
	if bg := testRunsOf(tbRun(test(1, "d", failed), bgTest(2, "d"))); bg.Runs != 1 || bg.OK != 0 || bg.Failed != 1 {
		t.Errorf("with a backgrounded run: runs/ok/failed = %d/%d/%d, want 1/0/1", bg.Runs, bg.OK, bg.Failed)
	}

	b.Reset()
	writeTestRuns(&b, testRunsOf(tbRun(tbCall{seq: 1, tool: "Bash", verb: shape.VerbExecute, digest: "x", outcome: ok})), "s1")
	if b.Len() != 0 {
		t.Errorf("a session with no test run rendered a block: %q", b.String())
	}

	b.Reset()
	writeTestRuns(&b, testRunsOf(tbRun(test(1, "d", ok), test(2, "d", ok))), "s1")
	if strings.Contains(b.String(), "a file edit here") || strings.Contains(b.String(), "--timeline") {
		t.Errorf("the limit printed with no pattern to qualify:\n%s", b.String())
	}
}

// TestTestRuns_SaysWhyNoPairIsLookedFor: a session holding a call whose
// declaration was lost looks for no pair, and the block says so, with the
// calls counted once each, an execution record and a terminal of one id
// together. JSON carries the count. Break: print the run count alone, and
// "test runs: 2 (1 ok, 1 failed)" reads as looked and found none, under a
// pair the end-of-turn line may already have named.
func TestTestRuns_SaysWhyNoPairIsLookedFor(t *testing.T) {
	const ok, failed = store.ExecOK, store.ExecFailed
	run := lost(tbRun(test(1, "d", failed), test(5, "d", ok)), 3, "Edit", ok)
	edited := run.Executions[len(run.Executions)-1].ToolUseID
	run = lostTerminal(lostTerminal(run, edited), "lost-t")
	tr := testRunsOf(run)
	if tr.Undeclared != 2 || len(tr.Flaky) != 0 {
		t.Errorf("undeclared %d, flaky %v: want 2, an execution record and a terminal of one call counted once, and no pair", tr.Undeclared, tr.Flaky)
	}
	var b bytes.Buffer
	writeTestRuns(&b, tr, "s1")
	if want := "    no pair is looked for: 2 calls ran with no declaration recorded, and may have edited a file between any two runs\n"; !strings.Contains(b.String(), want) {
		t.Errorf("text is missing %q:\n%s", want, b.String())
	}
	j, err := json.Marshal(tr)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(j), `"undeclared":2`) {
		t.Errorf("json does not carry the count: %s", j)
	}

	// None lost: no line, and a 0 in JSON.
	tr = testRunsOf(tbRun(test(1, "d", failed), test(5, "d", ok)))
	b.Reset()
	writeTestRuns(&b, tr, "s1")
	if strings.Contains(b.String(), "no pair is looked for") {
		t.Errorf("the line printed with no call lost:\n%s", b.String())
	}
	if j, err = json.Marshal(tr); err != nil || !strings.Contains(string(j), `"undeclared":0`) {
		t.Errorf("json with no call lost: %s, %v", j, err)
	}
}

// TestTestRuns_NullBeforeSchema3: a session whose declarations all predate
// schema 3 has no test runs at all -- null in JSON -- because its records say
// execute or package for the same commands, and zeros there would read as
// measured. One schema 3 declaration makes it measured, and then zeros are
// zeros. Break: count every session, and an old one reads as "no tests ran".
func TestTestRuns_NullBeforeSchema3(t *testing.T) {
	old := tbRun(tbCall{seq: 1, tool: "Bash", verb: shape.VerbPackage, digest: "d", outcome: store.ExecOK})
	for i := range old.Declarations {
		old.Declarations[i].SchemaVersion = 2
	}
	if got := testRunsOf(old); got != nil {
		t.Errorf("a schema 2 session has test runs %+v, want none", got)
	}
	b, err := json.Marshal(Session{TestRuns: testRunsOf(old)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"test_runs":null`) {
		t.Errorf("a schema 2 session marshals test_runs as other than null: %s", b)
	}
	var text bytes.Buffer
	writeTestRuns(&text, testRunsOf(old), "s1")
	if text.Len() != 0 {
		t.Errorf("a schema 2 session rendered a block: %q", text.String())
	}

	measured := testRunsOf(tbRun(tbCall{seq: 1, tool: "Bash", verb: shape.VerbExecute, digest: "x", outcome: store.ExecOK}))
	if measured == nil || measured.Runs != 0 {
		t.Errorf("a schema 3 session with no test run = %+v, want measured zeros", measured)
	}
}

// TestTimeline_AnnotatesTheRowThatCompletesAPattern: the later run of each
// pair carries the pattern and the earlier seq, in JSON and as a line under
// its row. Break: annotate the earlier row, or every test row.
func TestTimeline_AnnotatesTheRowThatCompletesAPattern(t *testing.T) {
	const ok, failed = store.ExecOK, store.ExecFailed
	run := tbRun(test(1, "d", failed), edit(2, shape.LabelTestFile, ok), test(3, "d", ok),
		test(4, "f", ok), test(5, "f", failed))
	tl := buildTimeline(run, nil)
	want := map[int64]*TimelineBending{
		3: {Kind: BendTestsOnlyThenGreen, Since: 1},
		5: {Kind: BendFlaky, Since: 4},
	}
	for _, c := range tl.Calls {
		if w := want[*c.Seq]; !reflect.DeepEqual(c.Bending, w) {
			t.Errorf("seq %d: bending = %+v, want %+v", *c.Seq, c.Bending, w)
		}
	}

	var b bytes.Buffer
	writeTimeline(&b, tl)
	out := b.String()
	for _, w := range []string{
		"↳ the only recorded edits since 1 were to files named like tests, where the same command failed",
		"↳ same command had the other outcome at 4, no recorded file edit between",
	} {
		if !strings.Contains(out, w) {
			t.Errorf("timeline text is missing %q:\n%s", w, out)
		}
	}
	if strings.Count(out, "↳") != 2 {
		t.Errorf("want exactly two annotations:\n%s", out)
	}
}

// TestTestBending_WriteCapableShellCallsAreEdits: the review's
// reproductions, built through shape.Derive. Each call between the runs is
// class read or network, which is not an edit by class, and each may write:
// its shape says so, and it breaks the pair. A plain read between them still
// does not. Break: have mayEdit read the class alone, and a failed and a
// passing `go test ./...` either side of `find -delete` read as flaky, or a
// test edit and `grep -rl | xargs sed -i` on source as "only test files".
func TestTestBending_WriteCapableShellCallsAreEdits(t *testing.T) {
	key := []byte("key")
	const ok, failed = store.ExecOK, store.ExecFailed
	type call struct {
		tool, input, outcome string
		label                string
	}
	gotest := `{"command":"go test ./..."}`
	build := func(calls []call) *store.Run {
		run := &store.Run{}
		for i, c := range calls {
			seq := int64(i + 1)
			id := "w" + string(rune('a'+seq))
			d := store.Declaration{SchemaVersion: store.SchemaVersion, Seq: seq, ToolUseID: id, ToolName: c.tool, SessionID: "s1",
				Shape: shape.Derive(c.tool, json.RawMessage(c.input), key), CWDDigest: shape.CWDDigest(key, "/r")}
			if c.label != "" {
				l := c.label
				d.FileLabel = &l
			}
			run.Declarations = append(run.Declarations, d)
			x := store.Execution{ToolUseID: id, ToolName: c.tool, Outcome: c.outcome}
			// A failed Bash call carries a code, as every recorded one does
			// (262 of 262, ruling 147): exit 1 where the row names none.
			if c.tool == "Bash" && c.outcome == store.ExecFailed {
				code := 1
				x.ExitCode = &code
			}
			run.Executions = append(run.Executions, x)
		}
		return run
	}
	testEdit := call{"Edit", `{"file_path":"/r/foo_test.go"}`, ok, shape.LabelTestFile}
	for _, between := range []string{
		`{"command":"find . -name '*.snap' -delete"}`,
		`{"command":"find . -name '*.go' -exec sed -i s/a/b/ {} +"}`,
		`{"command":"grep -rl foo . | xargs sed -i s/foo/bar/"}`,
		`{"command":"rsync -a ../fixtures/ testdata/"}`,
		`{"command":"cat fixture.golden > testdata/out.golden"}`,
		`{"command":"curl -sSLo testdata/x.json https://example.com/x.json"}`,
	} {
		mid := call{"Bash", between, ok, ""}
		if d := shape.Derive("Bash", json.RawMessage(between), key); d.VerbClass != shape.VerbRead && d.VerbClass != shape.VerbNetwork {
			t.Fatalf("premise: %s is class %q, not read or network", between, d.VerbClass)
		}
		got := DetectTestBending(build([]call{{"Bash", gotest, failed, ""}, mid, {"Bash", gotest, ok, ""}}), nil)
		if len(got.Flaky) != 0 {
			t.Errorf("%s between a failed and a passing run: flaky %v, want none", between, got.Flaky)
		}
		got = DetectTestBending(build([]call{{"Bash", gotest, failed, ""}, testEdit, mid, {"Bash", gotest, ok, ""}}), nil)
		if len(got.TestsOnlyThenGreen) != 0 {
			t.Errorf("a test edit and %s: tests only %v, want none", between, got.TestsOnlyThenGreen)
		}
	}
	// A plain read still does not stop either pattern.
	read := call{"Bash", `{"command":"grep -rn foo . | head"}`, ok, ""}
	if got := DetectTestBending(build([]call{{"Bash", gotest, failed, ""}, read, {"Bash", gotest, ok, ""}}), nil); len(got.Flaky) != 1 {
		t.Errorf("a plain read between: flaky %v, want one pair", got.Flaky)
	}
	if got := DetectTestBending(build([]call{{"Bash", gotest, failed, ""}, testEdit, read, {"Bash", gotest, ok, ""}}), nil); len(got.TestsOnlyThenGreen) != 1 {
		t.Errorf("a test edit and a plain read: tests only %v, want one pair", got.TestsOnlyThenGreen)
	}
}

// TestDetectTestBending_ACallThatFailedOnceIsAFailedRun: a test call with two
// execution records, one failed, is failed in the test runs and the pairs as
// it is on the timeline (outcomeRecord), whichever record has the higher seq.
// Break: take the outcome from linkOutcome, the highest-seq record, and an ok
// run followed by a run whose records are [failed, ok] reads `test runs: 2 (2
// ok, 0 failed)` beside a timeline row that says failed.
func TestDetectTestBending_ACallThatFailedOnceIsAFailedRun(t *testing.T) {
	const ok, failed = store.ExecOK, store.ExecFailed
	for _, order := range [][2]string{{failed, ok}, {ok, failed}} {
		run := tbRun(test(1, "d", ok), test(2, "d", order[0]))
		extra := store.Execution{ToolUseID: run.Executions[1].ToolUseID, ToolName: "Bash", Outcome: order[1]}
		// A failed Bash call carries a code, as every recorded one does
		// (262 of 262, ruling 147): exit 1 where the row names none.
		if extra.Outcome == store.ExecFailed {
			code := 1
			extra.ExitCode = &code
		}
		run.Executions = append(run.Executions, extra)
		for i := range run.Executions {
			seq := int64(10 + i)
			run.Executions[i].Seq = &seq
		}

		tr := testRunsOf(run)
		if tr.Runs != 2 || tr.OK != 1 || tr.Failed != 1 {
			t.Errorf("records %v: runs/ok/failed = %d/%d/%d, want 2/1/1", order, tr.Runs, tr.OK, tr.Failed)
		}
		if want := []FlakyPair{{Seqs: SeqPair{1, 2}, FirstFailed: false}}; !reflect.DeepEqual(tr.Flaky, want) {
			t.Errorf("records %v: flaky = %+v, want %+v", order, tr.Flaky, want)
		}
		tl := buildTimeline(run, nil)
		for _, c := range tl.Calls {
			if *c.Seq == 2 && c.Group != GroupFailed {
				t.Errorf("records %v: the timeline row is %q, want failed", order, c.Group)
			}
		}
	}
}

// TestDetectTestBending_AnEditThatFailedOnceDidNotRunOk: testOutcome decides
// edits as well as runs, so a test-file edit with one failed record is failed,
// whichever record has the higher seq, and it is no test edit that ran ok.
// Break: read an edit by linkOutcome, the highest-seq record, and a failed
// run, an edit recorded [failed, ok] and a passing run read as only test files
// edited, then green.
func TestDetectTestBending_AnEditThatFailedOnceDidNotRunOk(t *testing.T) {
	const ok, failed = store.ExecOK, store.ExecFailed
	// The same fixture with one ok edit record pairs, so the absence below
	// is the failed record's doing.
	control := tbRun(test(1, "d", failed), edit(2, shape.LabelTestFile, ok), test(3, "d", ok))
	if got := DetectTestBending(control, nil).TestsOnlyThenGreen; !reflect.DeepEqual(got, []SeqPair{{1, 3}}) {
		t.Fatalf("one ok edit record: tests only then green %v, want [[1 3]]", got)
	}
	// And two ok records, built as the loop builds them, pair: only a failed
	// record stops it.
	for _, order := range [][2]string{{ok, ok}, {failed, ok}, {ok, failed}} {
		run := tbRun(test(1, "d", failed), edit(2, shape.LabelTestFile, order[0]), test(3, "d", ok))
		run.Executions = append(run.Executions, store.Execution{ToolUseID: run.Executions[1].ToolUseID, ToolName: "Edit", Outcome: order[1]})
		for i := range run.Executions {
			seq := int64(10 + i)
			run.Executions[i].Seq = &seq
		}
		want := pairs()
		if order == [2]string{ok, ok} {
			want = pairs(SeqPair{1, 3})
		}
		if got := DetectTestBending(run, nil).TestsOnlyThenGreen; !reflect.DeepEqual(got, want) {
			t.Errorf("edit records %v: tests only then green %v, want %v", order, got, want)
		}
	}
}
