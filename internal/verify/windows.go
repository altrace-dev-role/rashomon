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
// ends no window of root's, and neither does one whose line moves past where
// the record's project was read (movesOn). Fail toward the reading before the
// root was read, as coversCall does: with no root every boundary counts, and
// so does one of a call whose project the record does not say. A task-list
// update is the session's, whatever directory its call ran in.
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
		if boundaryAt(d, kind, root) && (kind == PointSubtask || coversCall(root, d)) {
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
// none itself (opensBrowser). Nor, read for the project at root, where the
// line may land it in another repository (movesOn). Limit: a ! before a later
// command of the line (`true && ! git commit`) is not seen.
func boundaryAt(d *store.Declaration, kind, root string) bool {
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
	if slices.ContainsFunc(c.Words, dryRun) || !lands(c.Words, kind) {
		return false
	}
	return root == "" || !movesOn(line, cmds)
}

// lands reports words that are the command kind names, in a form that lands
// it.
func lands(words []string, kind string) bool {
	switch kind {
	case PointCommit:
		return GitVerb(words) == "commit" && !slices.ContainsFunc(words, commitReports)
	case PointPush:
		return GitVerb(words) == "push" && !slices.ContainsFunc(words, dryCluster)
	case PointPR:
		return len(words) > 2 && path.Base(words[0]) == "gh" && words[1] == "pr" && words[2] == "create" &&
			!slices.ContainsFunc(words, opensBrowser)
	}
	return false
}

// movesOn reports a line whose last command may run in a repository other
// than the one the record's project names. The hook reads that project from
// the line's leading `cd DIR &&` steps and a `git -C DIR` right past them
// (shape.LeadingSteps), and else from the call's cwd. So a cd, pushd or popd
// word past those steps moves on, and so does a git that names its own
// directory (namesDir), but for a -C the hook read on the line's one command
// past them. A word that only spells a move (`echo cd`) reads as one: the
// window is then longer, never shorter.
func movesOn(line string, cmds []shape.Command) bool {
	cds, gitC := shape.LeadingSteps(line)
	rest := cmds[min(cds, len(cmds)):]
	if gitC && len(rest) == 1 {
		return false
	}
	return slices.ContainsFunc(rest, func(c shape.Command) bool {
		return slices.ContainsFunc(c.Words, changesDir) || namesDir(c.Words)
	})
}

func changesDir(w string) bool { return w == "cd" || w == "pushd" || w == "popd" }

// namesDir reports a git command that names the directory or the repository it
// runs in: -C, --git-dir or --work-tree before its verb.
func namesDir(words []string) bool {
	verb := gitVerbAt(words)
	return verb > 0 && slices.ContainsFunc(words[:verb], func(w string) bool {
		return w == "-C" || w == "--git-dir" || w == "--work-tree" ||
			strings.HasPrefix(w, "--git-dir=") || strings.HasPrefix(w, "--work-tree=")
	})
}

// endsLine reports a command that may end the line with the commands after it
// not run, and its exit 0: exit, exec, which puts another program in the
// shell's place, and return, which ends the line the harness evals, each under
// `builtin` or `command` too. So may eval and trap, whose words are lines this
// does not read: `eval 'exit 0'`, `trap 'exit 0' EXIT`.
func endsLine(c shape.Command) bool {
	words := c.Words
	for len(words) > 0 && (words[0] == "builtin" || words[0] == "command") {
		words = words[1:]
		for len(words) > 0 && strings.HasPrefix(words[0], "-") {
			words = words[1:]
		}
	}
	if len(words) == 0 {
		return false
	}
	switch words[0] {
	case "exit", "exec", "return", "eval", "trap":
		return true
	}
	return false
}

// abbreviates reports w, less any =value, as git reads a long option cut
// short: long, or a start of it no shorter than least, the shortest that names
// no other option of the command.
func abbreviates(w, long, least string) bool {
	name, _, _ := strings.Cut(w, "=")
	return len(name) >= len(least) && strings.HasPrefix(long, name)
}

// dryRun reports --dry-run, as git abbreviates it and with a value, as gh
// takes one. --dry-run=false reads as one too: the window is then longer,
// never shorter.
func dryRun(w string) bool { return abbreviates(w, "--dry-run", "--dr") }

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

// commitReports reports a word that makes a `git commit` a dry run without
// saying so: --short, --porcelain, --long and --null, or -z, alone or after the
// short options that take no value, each imply --dry-run (git-commit's own
// reading), so the line prints what a commit would hold and commits nothing. A
// word after -m that spells one of them reads as one too: the window is then
// longer, never shorter.
func commitReports(w string) bool {
	if abbreviates(w, "--short", "--sh") || abbreviates(w, "--porcelain", "--por") ||
		abbreviates(w, "--long", "--l") || abbreviates(w, "--null", "--nu") {
		return true
	}
	if len(w) < 2 || w[0] != '-' || w[1] == '-' {
		return false
	}
	at := strings.IndexAny(w, "zmFcCtSu") // z, or the first option with a value
	return at > 0 && w[at] == 'z'
}

// GitVerb is the git subcommand words run, past git's own options and the
// values -C, -c and the long ones (gitLongValueOption) take; "" where words
// run no git or name none. It allocates nothing.
func GitVerb(words []string) string {
	if at := gitVerbAt(words); at > 0 {
		return words[at]
	}
	return ""
}

// gitVerbAt is the index in words of GitVerb's word, 0 for none. A bare
// --exec-path prints git's own directory and runs no verb after it.
func gitVerbAt(words []string) int {
	if len(words) == 0 || path.Base(words[0]) != "git" {
		return 0
	}
	for i := 1; i < len(words); i++ {
		switch w := words[i]; {
		case w == "--exec-path":
			return 0
		case w == "-C" || w == "-c" || gitLongValueOption(w):
			i++ // its value
		case !strings.HasPrefix(w, "-"):
			return i
		}
	}
	return 0
}

// gitLongValueOption reports one of git's own long options whose value is the
// next word. Written with an =, the value is in the option's own word, the
// only place --exec-path takes one.
func gitLongValueOption(w string) bool {
	switch w {
	case "--git-dir", "--work-tree", "--namespace", "--super-prefix", "--config-env", "--attr-source":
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
