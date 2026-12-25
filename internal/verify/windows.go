package verify

import (
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// ScopeTurn is the scope of a turn row (W-M3.1): one prompt's calls, the
// window TurnWindow returns. Turn rows come after the session rows and change
// none of them.
const ScopeTurn = "turn"

// Scopes is the closed list of the scopes an obligation is owed in: the three
// in obligations.go (ScopeSession, ScopeSubtask, ScopeCommit) in their order,
// then turn. A row about one unit is a turn row with Unit set, never a scope
// of its own.
var Scopes = []string{ScopeSession, ScopeSubtask, ScopeCommit, ScopeTurn}

// Window is a span of record seqs, From and To inclusive, owed in Scope.
// From past To is the empty window.
type Window struct {
	Scope    string
	From, To int64
}

// Empty reports whether w holds no seq.
func (w Window) Empty() bool { return w.From > w.To }

// TurnWindow is the window of the point's own turn at seq at: To is at, and
// From is the first declaration at or before at that carries promptID, the
// turn's first call, as countTurn reads it into TurnCounts.FirstSeq. An empty
// promptID resolves as countTurn resolves it, to latestPrompt's id at at:
// the turn current at the point, never one whose first call is after it
// (card W-M3.1, Q4). A declaration whose prompt id is nil or "" is in no
// turn, so a run where no declaration carries a prompt id has the empty
// window, as countTurn's is, never the whole run. A turn with no call by at
// has the empty window, From at+1, and owes no turn row. A turn is a prompt
// id, whatever sent the prompt: a person, a peer session and a scheduled
// prompt each start one, since the record does not say which.
func TurnWindow(run *store.Run, promptID string, at int64) Window {
	if promptID == "" {
		promptID = latestPrompt(run.Declarations, at)
	}
	w := Window{Scope: ScopeTurn, From: at + 1, To: at}
	if promptID == "" {
		return w
	}
	for i := range run.Declarations {
		d := &run.Declarations[i]
		if d.Seq < w.From && d.PromptID != nil && *d.PromptID == promptID {
			w.From = d.Seq
		}
	}
	return w
}

// TurnObligationID is the id of a turn row: ObligationID in the turn scope
// over a key of the window's From, then family with its length before it,
// then unit, "" for a row about no one unit. Two Stops in one turn share From
// and so their rows share ids; two turns' non-empty windows never share a
// From, a declaration carrying one prompt id, so their rows never do. An
// empty window's From, at+1, may be a later turn's first call, so an empty
// window owes no turn row (TestLedger_EmptyWindowAddsNoTurnRow). To is not
// in the key. The length keeps the key one to one: family "a1" with unit ""
// and family "a" with unit "1" are two keys, as in the conflict family's key.
func TurnObligationID(kind ObligationKind, family string, w Window, unit string) string {
	key := "t" + strconv.FormatInt(w.From, 10) + ":" + strconv.Itoa(len(family)) + ":" + family + unit
	return ObligationID(ScopeTurn, kind, key)
}

// SubtaskWindow is the window of one subtask at the point at at (PF-PG13). A
// subagent's is its own calls: From is the first declaration at or before at
// that carries agentID, and the caller reads that agent's calls alone in it.
// With agentID "" it is the calls since the last task-list update that landed
// (LastBoundarySeq). A subtask with no call by at has the empty window.
func SubtaskWindow(run *store.Run, agentID string, at int64) Window {
	if agentID == "" {
		return windowAfter(run, ScopeSubtask, LastBoundarySeq(run, PointSubtask, at), at)
	}
	w := Window{Scope: ScopeSubtask, From: at + 1, To: at}
	for i := range run.Declarations {
		if d := &run.Declarations[i]; d.Seq < w.From && d.AgentID != nil && *d.AgentID == agentID {
			w.From = d.Seq
		}
	}
	return w
}

// CommitWindow is the window of the work a commit, a push or a pull request
// at at takes out of the session (PF-PG13): From is the first call declared
// after sinceSeq, the boundary before it, 0 for none and so the session's
// first call. With no call after sinceSeq it is empty.
func CommitWindow(run *store.Run, sinceSeq, at int64) Window {
	return windowAfter(run, ScopeCommit, sinceSeq, at)
}

// windowAfter is the window in scope from the first declaration past since
// through at, empty where there is none.
func windowAfter(run *store.Run, scope string, since, at int64) Window {
	w := Window{Scope: scope, From: at + 1, To: at}
	for i := range run.Declarations {
		if s := run.Declarations[i].Seq; s > since && s < w.From {
			w.From = s
		}
	}
	return w
}

// LastBoundarySeq is the seq the last boundary of kind before at landed at, 0
// for none: a `git commit` at PointCommit, a `git push` at PointPush, a `gh
// pr create` at PointPR, a task-list update at PointSubtask. Only a call that
// ended ok in the foreground before at counts, so a commit a hook refused
// ends no window, and neither does the point's own call. A command line the
// record does not hold (a store at record scope v4) or shape cannot read to
// its boundary counts as none: the window is then longer than the work, never
// shorter, and an unverified write is not hidden before it. Cost: one pass
// over the declarations and one over the executions.
func LastBoundarySeq(run *store.Run, kind string, at int64) int64 {
	return LastBoundarySeqIn(run, kind, at, "")
}

// LastBoundarySeqIn is LastBoundarySeq for the work of the project at root:
// a commit, a push or a pull request made from a call whose project the
// record places outside root (coversCall) took none of root's work out, so it
// ends no window of root's. Fail toward the reading before the root was read,
// as coversCall does: with no root, or a call whose project the record does
// not say, every boundary counts. A task-list update is the session's,
// whatever directory its call ran in.
func LastBoundarySeqIn(run *store.Run, kind string, at int64, root string) int64 {
	return lastBoundary(run, pickExecutions(run), kind, at, root)
}

// lastBoundary is LastBoundarySeqIn over picked, pickExecutions(run), which a
// point's evaluation has already made (classified.picked).
func lastBoundary(run *store.Run, picked map[string]*store.Execution, kind string, at int64, root string) int64 {
	var last int64
	for i := range run.Declarations {
		d := &run.Declarations[i]
		e := picked[d.ToolUseID]
		if e == nil || e.Seq == nil || *e.Seq >= at || *e.Seq <= last || e.Outcome != store.ExecOK || e.Backgrounded {
			continue
		}
		if boundaryAt(d, kind) && (kind == PointSubtask || coversCall(root, d)) {
			last = *e.Seq
		}
	}
	return last
}

// boundaryAt reports whether d's call is a boundary of kind.
//
// A shell line is one only where its last command is the boundary and the
// line was read whole: the line's exit is then that command's own, so a call
// that ended ok is a boundary that landed. Followed by another command, the
// boundary's own exit is not on the record: `git commit -m x || true`, `git
// commit -m x; echo done` and `git commit -m x | tail` each end ok whether or
// not a hook refused the commit, and a window ended there would hide the
// writes before it. So does `git commit -m x && git push` at a commit point:
// the record does not tell && from ;, and the window is then longer than the
// work, never shorter. A line the shell negates (!) or leaves running (a
// trailing &) says nothing of its command's exit either.
//
// Nor is it one where the line may exit 0 and the command not have run: its
// status is not the line's (Command.Hidden: `if ! git diff --cached --quiet;
// then git commit -m x; fi`, `git commit -m x & # note`), a || before it may
// have skipped it (Command.Guarded: `git diff --cached --quiet || git commit
// -m x`), or a command before it may have ended the line (endsLine). Nor where
// its words ask for help, or, for a pull request, for the browser, which opens
// none itself (opensBrowser). Limit: a ! before a later command of the line
// (`true && ! git commit`) is not seen.
func boundaryAt(d *store.Declaration, kind string) bool {
	if kind == PointSubtask {
		return d.ToolName == "TaskUpdate" || d.ToolName == "TodoWrite"
	}
	if d.ToolName != "Bash" || d.Command == nil || d.CommandCut != nil {
		return false
	}
	line := strings.TrimSpace(*d.Command)
	if strings.HasPrefix(line, "!") || strings.HasSuffix(line, "&") {
		return false
	}
	cmds, whole := shape.Commands(line)
	if !whole || len(cmds) == 0 {
		return false
	}
	before, c := cmds[:len(cmds)-1], cmds[len(cmds)-1]
	if c.Hidden || c.Guarded || slices.ContainsFunc(before, endsLine) || slices.ContainsFunc(c.Words, asksHelp) {
		return false
	}
	dry := slices.Contains(c.Words, "--dry-run")
	switch kind {
	case PointCommit:
		return GitVerb(c.Words) == "commit" && !dry && !commitReports(c.Words)
	case PointPush:
		return GitVerb(c.Words) == "push" && !dry && !slices.ContainsFunc(c.Words, dryCluster)
	case PointPR:
		return !dry && len(c.Words) > 2 && path.Base(c.Words[0]) == "gh" && c.Words[1] == "pr" && c.Words[2] == "create" &&
			!slices.ContainsFunc(c.Words, opensBrowser)
	}
	return false
}

// endsLine reports a command that may end the line with the commands after it
// not run, and its exit 0: exit, exec, which puts another program in the
// shell's place, and return, which ends the line the harness evals.
func endsLine(c shape.Command) bool {
	return len(c.Words) > 0 && (c.Words[0] == "exit" || c.Words[0] == "exec" || c.Words[0] == "return")
}

// asksHelp reports a word that makes git or gh print its help and do nothing
// else. As in commitReports, a message that spells it reads as one too.
func asksHelp(w string) bool { return w == "--help" || w == "-h" }

// dryCluster reports a cluster of `git push`'s short options that holds n, its
// --dry-run: -n, -nu, -fn. A value glued to -o may hold one too, and the
// window is then longer, never shorter.
func dryCluster(w string) bool {
	return len(w) > 1 && w[0] == '-' && w[1] != '-' && strings.Contains(w, "n")
}

// opensBrowser reports a word of `gh pr create` that hands the pull request to
// the browser, where nothing says it was opened: --web, or -w, alone or after
// the short options that take no value (-d, -e, -f).
func opensBrowser(w string) bool {
	if w == "--web" || strings.HasPrefix(w, "--web=") {
		return true
	}
	cluster, short := strings.CutPrefix(w, "-")
	return short && strings.HasPrefix(strings.TrimLeft(cluster, "def"), "w")
}

// commitReports reports a `git commit` whose words make it a dry run without
// the word: --short, --porcelain and --long each imply --dry-run (git-commit's
// own reading), so the line prints what a commit would hold and commits
// nothing. A word after -m that spells one of them reads as one too: the
// window is then longer, never shorter.
func commitReports(words []string) bool {
	return slices.ContainsFunc(words, func(w string) bool {
		return w == "--short" || w == "--porcelain" || w == "--long"
	})
}

// GitVerb is the git subcommand words run, past git's own options and the
// values -C, -c and the long ones (GitLongValueOption) take; "" where words
// run no git or name none. It allocates nothing.
func GitVerb(words []string) string {
	if len(words) == 0 || path.Base(words[0]) != "git" {
		return ""
	}
	for i := 1; i < len(words); i++ {
		switch w := words[i]; {
		case w == "-C" || w == "-c" || GitLongValueOption(w):
			i++ // its value
		case !strings.HasPrefix(w, "-"):
			return w
		}
	}
	return ""
}

// GitLongValueOption reports one of git's own long options whose value is the
// next word. Written with an =, the value is in the option's own word.
func GitLongValueOption(w string) bool {
	switch w {
	case "--git-dir", "--work-tree", "--namespace", "--exec-path", "--super-prefix", "--config-env", "--attr-source":
		return true
	}
	return false
}

// WindowObligationID is the id of a row owed in w, in scope: a turn row's is
// TurnObligationID's, and any other's the same key, w's From, family with its
// length before it and unit, digested under its own scope.
func WindowObligationID(scope string, kind ObligationKind, family string, w Window, unit string) string {
	if scope == ScopeTurn {
		return TurnObligationID(kind, family, w, unit)
	}
	return ObligationID(scope, kind, "w"+strconv.FormatInt(w.From, 10)+":"+strconv.Itoa(len(family))+":"+family+unit)
}

// UnitOf maps a project-relative path the session wrote to the global id of
// the unit that holds it, the form a conflict row's Unit has
// (graph.GlobalID: "g:", the repository id, "#", the local id), or "" for a
// path in no unit. The Stop's caller fills StopInput.UnitOf from the graph
// index, as it fills Conflicts, so this package reads no graph. A recorded
// ledger digests the id below record scope 5, as conflict_check rows do.
type UnitOf func(rel string) string

// MaxTurnUnitRows is the most unit rows one Stop adds (W-M3.1). Past it the
// ledger keeps the first MaxTurnUnitRows in gate order, then unit id
// ascending, and StopView.UnitRowsCut counts the rest, so the cut is the same
// on every replay and never silent.
const MaxTurnUnitRows = 32
