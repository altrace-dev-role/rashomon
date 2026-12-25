package hook

import (
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/treestate"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// treeWalkBudget is the most a PreToolUse or a post spends walking the
// project's files for the check by file state (item 10), inside each hook's
// 5 s timeout; past it the call keeps no table, which is the record's
// reading alone.
const treeWalkBudget = time.Second

// asideReserve is how long before a walk's deadline the decision of the
// files git ignores (gitIgnored) is cut: past its own deadline it sets
// nothing aside, and the walk, which reads its deadline the last time right
// after the decision, still has the reserve to reach that read. It covers
// the longest step the decision does not cut, one index read of at most
// gitindex.MaxSize bytes (tens of milliseconds on a local disk, an estimate),
// with room for a collection pause. Provisional: the value is set from the
// measured walk near 20000 files.
const asideReserve = 200 * time.Millisecond

// TreeFilter is the check by file state's filter (treestate.Filter): every
// file whose class makes a written file stale a gate, by the relation a
// named write is judged by (verify.Relevant of verify.ClassOf), so the
// record and the state count one set of files; the folders that class reads
// as generated pruned, since no file under one is listed; and the folders a
// language reader marks as no part of the project (lang.Unwalked), a
// virtual environment among them.
func TreeFilter() treestate.Filter {
	return treestate.Filter{
		Listed:  func(rel string) bool { return verify.Relevant(verify.ClassOf(rel)) },
		Pruned:  func(rel string) bool { return verify.ClassOf(rel+"/") == verify.ClassGenerated },
		Markers: wiredRegistry().UnwalkedMarkers(),
	}
}

// TreeWalk is one walk of the project cwd lies in (baseline.Key, the root
// the Stop walks), and that root; false where the walk is no table, and
// where the root is too wide to be a project (walkable). The listed files
// git ignores (gitIgnored, asked once per walk) are set aside: kept in the
// table's own section, they decide no gate. Every walk of the hook is this
// one, so the before-call digest, the run table and the Stop's compare take
// one answer. The decision is cut asideReserve before the walk's deadline,
// so a slow one costs the walk its aside rows and never its table.
func TreeWalk(key []byte, cwd string, now func() time.Time, budget time.Duration) (treestate.Walked, string, bool) {
	root := baseline.Key(cwd)
	if root == "" || !walkable(root) {
		return treestate.Walked{}, "", false
	}
	deadline := now().Add(budget)
	f := TreeFilter()
	f.Aside = func(rels []string) []bool { return gitIgnored(root, rels, deadline.Add(-asideReserve), now) }
	w, ok := treestate.Walk(root, key, f, deadline, now)
	return w, root, ok
}

// walkable reports whether root may be walked: not a file system root, not
// the user's home folder and not a folder above it, the rule purge refuses
// a root by (baseline.WideRoot), with the home's links resolved as the
// root's are and its spelling as given read too. baseline.Key falls back
// to the folder the call ran in when no .git stands above it, so a session
// started in the home folder would otherwise walk Desktop, Documents and
// Library and keep their sizes and times as project files. With no home to
// compare (os.UserHomeDir failing, or not absolute) no root is walkable:
// the reading is the record's alone, as before the check by file state.
func walkable(root string) bool {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return false
	}
	home = filepath.Clean(home)
	for _, spelled := range []string{home, baseline.Resolve(home)} {
		if baseline.WideRoot(root, spelled) != "" {
			return false
		}
	}
	return true
}

// takeRunTable is the post's half of the check by file state: for a gate
// run that ended in the foreground, a walk of the project's listed files as
// the call left them, kept as a table under the call's name, and the
// table's digest on rec, which the Stop's comparison is bound to; then the
// family's older tables removed, since only a family's last run can be its
// green last run. Where the call's PreToolUse kept a digest of the files
// before it ran, the two are compared (rule 9), and the before-call file is
// removed at the post. Any failure keeps no table and no digest.
//
// Below record scope v5 (v5 false) it walks nothing, keeps no table and sets
// none of the three keys on rec (TREEGATE1): the table is a fingerprint of
// the project's files, gated as content_sha256 is. A before-call file an
// earlier scope's PreToolUse left is still removed, and so are the family's
// older tables, on the predicate a post at v5 removes them by: an earlier
// scope's table goes at its family's next run, as the inventory says.
//
// named is whether the line as it ran names a runner, as its PreToolUse
// read it; wrapper is whether it is a wrapper's (shape.WrapperRun). A
// wrapper's PreToolUse keeps a before-call table for every line the shape
// reads as a launch, so its call_state is read beside an after_run (item
// 11a2, verify's afterRunOf) and by the check by file state's vouch
// (verify's vouchOf); a wrapper whose output no runner's row read keeps no
// table, and its before-call file is removed here with nothing compared.
//
// A wrapper's call names no runner, so its table is kept where a runner's row
// read its output (item 11a: rec.GateOutput, which the post keeps for a
// wrapper only then), and its family is that row's parser in the cwd:
// wrapperFamily and the parser, which no runner digest, a hex string, can
// equal. A direct run and a wrapper's never remove each other's tables, and
// two gates' wrappers in one directory keep one each; one shared word would
// let the second gate's wrapper remove the first gate's table, whose green
// run would then read as its record alone.
func (p *Post) takeRunTable(rec *store.Execution, pl *PostPayload, named, wrapper, v5 bool) {
	if !(named || wrapper) || pl.ToolUseID == "" || pl.CWD == "" {
		return
	}
	key := p.st.Key()
	pre := treestate.FileName(key, treestate.RolePre, pl.ToolUseID)
	defer p.st.RemoveTreeState(p.sessionID, pre)
	var family string
	switch {
	case rec.RunnerDigest != nil:
		family = *rec.RunnerDigest
	case wrapper && gateout.RunnerRead(rec.GateOutput):
		family = wrapperFamily + rec.GateOutput.Parser
	}
	if family == "" || rec.Backgrounded || rec.Outcome != store.ExecOK {
		return
	}
	fk := treestate.FamilyKey(key, family, pl.CWD)
	if !v5 {
		p.removeFamilyTables(fk, "", pre)
		return
	}
	w, root, ok := TreeWalk(key, pl.CWD, p.now, treeWalkBudget)
	if !ok {
		return
	}
	h := treestate.Header{Family: fk, Root: treestate.RootKey(key, root)}
	name := treestate.FileName(key, treestate.RoleRun, pl.ToolUseID)
	if p.st.WriteTreeState(p.sessionID, name, w.Encode(h)) != nil {
		return
	}
	d, n := w.Digest(), len(w.Skipped)
	rec.TreeState, rec.TreeSkipped = &d, &n
	rec.CallState = callState(p.st, p.sessionID, pre, h, w)
	p.removeFamilyTables(h.Family, name, pre)
}

// removeFamilyTables removes the session's tables of family but keep and pre
// (takeRunTable): only a family's last run can be its green last run. Two
// posts of one family at once can each remove the other's table. That costs
// the check by file state and nothing else: a run with no table is judged by
// its record alone (TreeStates).
func (p *Post) removeFamilyTables(family treestate.Key, keep, pre string) {
	for _, n := range p.st.TreeStateNames(p.sessionID) {
		if n == keep || n == pre {
			continue
		}
		if b, err := p.st.ReadTreeState(p.sessionID, n, treestate.MaxEncoded); err == nil {
			if oh, _, ok := treestate.Decode(b); ok && oh.Family == family {
				p.st.RemoveTreeState(p.sessionID, n)
			}
		}
	}
}

// wrapperFamily leads the family of a wrapper's run table, before the parser
// of the runner's row that read its output (takeRunTable).
const wrapperFamily = "wrapper:"

// callState is rule 9's word for one call: CallStateSame where the digest
// kept before it ran is the deciding rows' digest (StateDigest) of the walk
// taken when it ended and neither walk skipped a folder, so nothing the call
// did moved a listed file git does not ignore, CallStateMoved where the
// digests differ (a file that crossed between the two sections, and a folder
// skipped at one walk and read at the other, among the ways); nil where no
// before-call digest of this root is readable, and where the digests are
// equal but a folder was skipped: what the call did inside it is not seen,
// so the shape alone reads the call's parts, as with no digest.
func callState(st *store.Store, sessionID, pre string, h treestate.Header, after treestate.Walked) *string {
	b, err := st.ReadTreeState(sessionID, pre, treestate.MaxEncoded)
	if err != nil {
		return nil
	}
	root, before, skipped, ok := treestate.DecodePre(b)
	if !ok || root != h.Root {
		return nil
	}
	word := store.CallStateMoved
	if before == after.StateDigest() {
		if skipped > 0 || len(after.Skipped) > 0 {
			return nil
		}
		word = store.CallStateSame
	}
	return &word
}

// takePreTable is PreToolUse's half of rule 9: before a call runs whose line
// names a runner, or launches as a wrapper's does (shape.WrapperRun), a walk
// of the project's listed files, of which only the rows' digest is kept,
// under the call's before-call name, for its post to compare. The Stop
// removes one whose post never came (RemovePreTables).
func takePreTable(st *store.Store, sessionID, toolUseID, cwd string, now func() time.Time) {
	if toolUseID == "" || cwd == "" {
		return
	}
	key := st.Key()
	w, root, ok := TreeWalk(key, cwd, now, treeWalkBudget)
	if !ok {
		return
	}
	_ = st.WriteTreeState(sessionID, treestate.FileName(key, treestate.RolePre, toolUseID), treestate.EncodePre(treestate.RootKey(key, root), w))
}

// RemovePreTables removes the session's before-call digests at the turn's
// end: each is its call's post's to remove, so one left is a call refused
// or interrupted before its post came. The one exception is a background
// subagent's call still running at the Stop: its digest goes too, and its
// post then keeps no word for the call (callState nil), so the shape alone
// reads the call's parts, as with no digest.
func RemovePreTables(st *store.Store, sessionID string) {
	for _, n := range st.TreeStateNames(sessionID) {
		if b, err := st.ReadTreeState(sessionID, n, treestate.MaxEncoded); err == nil {
			if _, _, _, ok := treestate.DecodePre(b); ok {
				st.RemoveTreeState(sessionID, n)
			}
		}
	}
}

// stopWalkBudget is the most the Stop spends on its walk, inside its 10 s
// timeout; past it every gate reads as its record alone.
const stopWalkBudget = 2 * time.Second

// TreeStates is the claim point's side of the check by file state (item
// 10): one walk of the project cwd lies in, compared with the table of each
// gate run in run whose record holds a table's digest, by the run's tool
// use id (verify.Point.State). A table gone, of another root, or whose rows
// are not its record's digest (Digest, both sections) has no entry, and a
// walk that is no table gives nil: each reads as the record alone. Only the
// deciding rows decide (treestate.Changed). The rows set aside, the files git
// ignores, are compared too (treestate.AsideChanged), by the same walk, and
// only named (StateVerdict.IgnoredChanged): they decide nothing. Where the
// run's walk and this one skipped other folders, only a file read at both
// decides: a row one walk holds and the other does not may lie in a folder
// the other did not read, while a row one walk set aside and the other
// holds deciding was read at both, and decides (treestate.Changed). An
// entry with a skipped folder and nothing changed decides as no entry, and
// its count reaches the words (verify gates.go). It walks only where a
// table of the session's is on disk.
//
// Each entry carries the call_state of the record whose digest its table
// matched (StateVerdict.CallSame), and the second value is the session's tree
// keys whose files the same walk lists with a sub-second time (listedOf,
// verify.Point.Listed), nil where the first is.
func TreeStates(st *store.Store, sessionID string, run *store.Run, cwd string, now func() time.Time) (map[string]verify.StateVerdict, map[verify.TreeKey]bool) {
	if run == nil || sessionID == "" {
		return nil, nil
	}
	names := map[string]bool{}
	for _, n := range st.TreeStateNames(sessionID) {
		names[n] = true
	}
	if len(names) == 0 {
		return nil, nil
	}
	key := st.Key()
	type want struct {
		id, name, digest string
		same             bool
	}
	var ws []want
	for i := range run.Executions {
		x := &run.Executions[i]
		if x.TreeState == nil || x.ToolUseID == "" {
			continue
		}
		if n := treestate.FileName(key, treestate.RoleRun, x.ToolUseID); names[n] {
			same := x.CallState != nil && *x.CallState == store.CallStateSame
			ws = append(ws, want{x.ToolUseID, n, *x.TreeState, same})
		}
	}
	if len(ws) == 0 {
		return nil, nil
	}
	w, root, ok := TreeWalk(key, cwd, now, stopWalkBudget)
	if !ok {
		return nil, nil
	}
	rk := treestate.RootKey(key, root)
	var declByID map[string]*store.Declaration
	var asideSet map[string]bool
	out := make(map[string]verify.StateVerdict, len(ws))
	for _, e := range ws {
		b, err := st.ReadTreeState(sessionID, e.name, treestate.MaxEncoded)
		if err != nil {
			continue
		}
		h, then, ok := treestate.Decode(b)
		if !ok || h.Root != rk || then.Digest() != e.digest {
			continue
		}
		other := !slices.Equal(then.Skipped, w.Skipped)
		changed, gone := treestate.Changed(then, w, other)
		ignored, ignoredGone := treestate.AsideChanged(then, w, other)
		if len(w.AsideRels) > 0 {
			if declByID == nil {
				declByID = make(map[string]*store.Declaration, len(run.Declarations))
				for i := range run.Declarations {
					d := &run.Declarations[i]
					if d.ToolUseID != "" && d.Shape.AfterRun != nil && d.Shape.AfterRun.Paths > 0 {
						declByID[d.ToolUseID] = d
					}
				}
			}
			if d := declByID[e.id]; d != nil {
				if asideSet == nil {
					asideSet = make(map[string]bool, len(w.AsideRels))
					for _, rel := range w.AsideRels {
						asideSet[rel] = true
					}
				}
				tail := d.WrittenPaths
				if n := d.Shape.AfterRun.Paths; n < len(tail) {
					tail = tail[len(tail)-n:]
				}
				cwd := ""
				if d.CWD != nil {
					cwd = *d.CWD
				}
				ignored = mergeAsideWritten(ignored, tail, root, cwd, asideSet)
			}
		}
		out[e.id] = verify.StateVerdict{
			Changed:        changed,
			Gone:           gone,
			IgnoredChanged: ignored,
			IgnoredGone:    ignoredGone,
			Skipped:        treestate.Unread(then.Skipped, w.Skipped),
			SkippedRun:     len(then.Skipped),
			SkippedNow:     len(w.Skipped),
			CallSame:       e.same,
		}
	}
	return out, listedOf(verify.TreeTargets(run), root, w)
}

// mergeAsideWritten adds git-ignored files written after the runner inside
// the same call (T10 case 3) to IgnoredChanged so the Stop line names them
// without turning the pass stale.
func mergeAsideWritten(ignored, written []string, root, cwd string, asideSet map[string]bool) []string {
	added := false
	for _, wp := range written {
		rel := wp
		if !filepath.IsAbs(rel) && cwd != "" {
			rel = filepath.Join(cwd, rel)
		}
		if filepath.IsAbs(rel) {
			if resolved, err := filepath.EvalSymlinks(filepath.Dir(rel)); err == nil {
				rel = filepath.Join(resolved, filepath.Base(rel))
			}
			r, err := filepath.Rel(root, rel)
			if err != nil || !filepath.IsLocal(r) {
				continue
			}
			rel = r
		}
		rel = filepath.ToSlash(filepath.Clean(rel))
		if asideSet[rel] && !slices.Contains(ignored, rel) {
			ignored = append(ignored, rel)
			added = true
		}
	}
	if added {
		slices.Sort(ignored)
	}
	return ignored
}

// listedOf is the Key of each of targets, the session's tree
// (verify.TreeTargets), whose file w, the walk of root, lists with a
// modification time that has a sub-second part; nil for none. A target's
// file is placed under root by its folder with links resolved, as root's are
// (baseline.Resolve), so a file named under a linked folder is found; a file
// that is itself a link is not, as the walk lists none. A time with no
// sub-second part is left out, as a coarse clock may keep it across a
// rewrite in the same tick.
func listedOf(targets []verify.TreeTarget, root string, w treestate.Walked) map[verify.TreeKey]bool {
	if len(targets) == 0 || len(w.Rels) == 0 {
		return nil
	}
	index := make(map[string]int, len(w.Rels))
	for i, rel := range w.Rels {
		index[rel] = i
	}
	dirs := map[string]string{}
	var out map[verify.TreeKey]bool
	for _, tg := range targets {
		dir := filepath.Dir(tg.File)
		resolved, seen := dirs[dir]
		if !seen {
			resolved = baseline.Resolve(dir)
			dirs[dir] = resolved
		}
		rel, err := filepath.Rel(root, filepath.Join(resolved, filepath.Base(tg.File)))
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		i, ok := index[filepath.ToSlash(rel)]
		if !ok || w.Table[i].Mod%int64(time.Second) == 0 {
			continue
		}
		if out == nil {
			out = make(map[verify.TreeKey]bool, len(targets))
		}
		out[tg.Key] = true
	}
	return out
}
