package verify

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The tree a gate run is bound to (card P5A; PF-PG6, INV-14; D140). A named
// write's post records the sha256 of the file it names as the call left it
// (store.ExecutionV5.ContentSHA256). A green run's tree is, per relevant path
// the session named in a write declared before the run, the sha its last such
// write recorded; the claim point's is the same files' content now, which the
// Stop hook reads (TreeTargets, then Point.Tree), since verify reads no file.
// The evidence is bound where the two agree on every path of the run's tree,
// compared path by path: nothing stores a digest of the pairs, so one would
// add a hash and say less. A path where they differ is bound too where the
// check by file state speaks for it (vouch): the run's own table reads the
// same at the point, its call moved no listed file, and the point's walk
// lists the path with a sub-second time, so the files now are the files as
// the run's own call left them, and the path changed before the run, not
// after it. Content only: HEAD is no part of it, so the session's own commit
// after a green run is not an edit (D140 F2, a PF-PG6 deviation). The paths
// are the relevant ones writtenSince counts (F3).

// MaxTreeFiles is the most relevant paths a session's tree binds (D140): over
// it TreeTargets names none, the Stop reads no file, and the tree is unknown.
const MaxTreeFiles = 64

// TreeKey is the key both trees use for one file (card SHARED-KEY1): Path,
// project-relative (relativise), and Project, the project the write is read
// in (projectOf), so two projects' files of one relative name are two keys,
// where one path string made them one and the later write's sha stood for
// both. Project is "" for an absolute Path, which names one file from any
// project, so one file named so from two projects stays one key; and "" where
// the record says no project (the key or the cwd withheld, no cwd, or none
// proved): such writes share one value and collide as before the card, a
// named limit. Not encoded: no tree is stored (Point.Tree).
type TreeKey struct {
	Project string
	Path    string
}

// compare orders keys by project, then path.
func (k TreeKey) compare(o TreeKey) int {
	return cmp.Or(strings.Compare(k.Project, o.Project), strings.Compare(k.Path, o.Path))
}

// key is the write's TreeKey: its path, and the project it is read in, ""
// where the path is absolute or the record says none (TreeKey). The one
// builder of a key: the Stop's side (TreeTargets) and the run's (bind) read
// the same writes from appendWrites, so both sides key a file alike. w must
// name its path.
func (w *write) key() TreeKey {
	k := TreeKey{Path: *w.Path}
	if filepath.IsAbs(k.Path) {
		return k
	}
	if p := w.project(); p != nil {
		k.Project = *p
	}
	return k
}

// TreeTarget is one file the claim point's tree reads: Key, the key both
// trees use (TreeKey); File, the path the Stop hook opens: as the last write
// named it, joined to that declaration's cwd when relative.
type TreeTarget struct {
	Key  TreeKey
	File string
}

// TreeTargets is every relevant key run's hashed writes name (classify's
// writes, D135), once, in key order; empty with none, and nil over
// MaxTreeFiles, which counts keys, so one relative name written in two
// projects counts twice. A relative path whose declaration has no cwd has no
// file to open and no target, so a run's tree that holds it reads unknown. A
// Bash write's paths are not read: its post records no sha, so a tree that
// holds one is unknown whatever the file says.
func TreeTargets(run *store.Run) []TreeTarget {
	if run == nil {
		return []TreeTarget{}
	}
	type named struct {
		seq  int64
		file string
		ok   bool
	}
	last := map[TreeKey]named{}
	var w []write
	for i := range run.Declarations {
		d := &run.Declarations[i]
		if !hashed(d) {
			continue
		}
		if w, _ = appendWrites(w[:0], nil, d, nil); !Relevant(w[0].Class) {
			continue
		}
		key := w[0].key()
		if cur, seen := last[key]; !seen || d.Seq > cur.seq {
			file, ok := *d.FilePath, true
			if !filepath.IsAbs(file) {
				if ok = d.CWD != nil; ok {
					file = filepath.Join(*d.CWD, file)
				}
			}
			last[key] = named{d.Seq, file, ok}
		}
	}
	if len(last) > MaxTreeFiles {
		return nil
	}
	out := make([]TreeTarget, 0, len(last))
	for k, n := range last {
		if n.ok {
			out = append(out, TreeTarget{Key: k, File: n.file})
		}
	}
	slices.SortFunc(out, func(a, b TreeTarget) int { return a.Key.compare(b.Key) })
	return out
}

// StateVerdict is how the project's listed files stand at the claim point
// against the table a gate run's post took when the run ended (item 10):
// Changed, the files new since or with another size or time,
// project-relative in path order; Gone, the count of the table's files that
// are gone, which have no name. Both empty is the same state.
//
// Skipped counts the folders the check could not read, at the run's walk or
// at the claim point's, each once; SkippedRun and SkippedNow are each walk's
// own count. Where the two walks skipped other folders, Changed names only
// the files read at both and Gone is 0: a file one walk listed and the other
// did not decides nothing. Same does not read Skipped, so a count refuses
// nothing by itself; a count over 0 clears nothing (stateClears).
//
// CallSame is the call_state of the record that holds the table's digest, the
// run's post's execution: true where it is same (rule 9), the digest the
// call's PreToolUse kept being the table's, so the call moved no listed file;
// false where the record has no call_state, or another word. The vouch reads
// it (vouchOf), and nothing else does.
//
// IgnoredChanged and IgnoredGone are Changed and Gone over the git-ignored
// files, the rows both walks set aside (treestate.AsideChanged): a file
// that crossed between the sections is counted by Changed and Gone alone.
// They decide nothing: Same, the state rows and the vouch never read them;
// the turn line, the done flag and the report name them
// (GateState.TreeIgnored).
type StateVerdict struct {
	Changed                         []string
	Gone                            int
	IgnoredChanged                  []string
	IgnoredGone                     int
	Skipped, SkippedRun, SkippedNow int
	CallSame                        bool
}

// Same reports a reading with no file changed and none gone. It reads the
// deciding rows alone: IgnoredChanged and IgnoredGone are not read.
func (s StateVerdict) Same() bool { return len(s.Changed) == 0 && s.Gone == 0 }

// stateAt is the point's verdict for the run with tool use id id, false
// for a point that read none or has none for it; pt may be nil.
func (pt *Point) stateAt(id string) (StateVerdict, bool) {
	if pt == nil || pt.State == nil || id == "" {
		return StateVerdict{}, false
	}
	v, ok := pt.State[id]
	return v, ok
}

// countsOf is the summary counts of the record the point picked for the run
// with tool use id id (Point.picked), nil for a point that picked none, an
// empty id or a record that kept none; pt may be nil.
func (pt *Point) countsOf(id string) *store.GateCounts {
	if pt == nil || id == "" || pt.picked[id] == nil {
		return nil
	}
	return pt.picked[id].GateCounts
}

// treeAt is the point's Tree, nil for a nil point.
func (pt *Point) treeAt() map[TreeKey]*string {
	if pt == nil {
		return nil
	}
	return pt.Tree
}

// treeBind is how a green run's tree stands against the claim point's.
type treeBind uint8

const (
	boundUnknown treeBind = iota // no tree at the point, or a sha either side cannot give
	boundMet                     // every path of the run's tree reads as it did
	boundOwn                     // a path moved, and the session wrote unnamed since the run
	boundForeign                 // a path moved, and nothing in the session's record wrote since
	// boundHeld: no path moved but one the check by file state would speak
	// for (vouch) where the run's call moved listed files or kept no digest
	// before it ran: its body may have written them after its runner read
	// them, which no word of its line shows. Every reader reads it as
	// unknown, but the platform judge, which reads it as a move; and the gate
	// carries the unnamed-write caution (GateState.heldBind).
	boundHeld
)

// vouch is what the check by file state gives bind for one green run's
// paths that moved against its tree: same, the point's verdict for the run
// reads Same with no folder skipped at either walk, and the run has an
// execution seq; call, the run's call moved no listed file
// (StateVerdict.CallSame); inCall, an unnamed write landed while that call
// was in flight (unnamedInCall); listed, the keys whose files the point's
// walk lists with a sub-second time (Point.Listed). The zero vouch speaks for
// no path.
type vouch struct {
	same, call, inCall bool
	listed             map[TreeKey]bool
}

// vouchOf is r's vouch at pt from v, the point's verdict for r (stateAt),
// with unnamed and at as bind takes them; the zero vouch where pt, v or r is
// nil. One reading of the table: v is the verdict the caller already holds.
func vouchOf(pt *Point, v *StateVerdict, r *gateRun, unnamed []int64, at int64) vouch {
	if pt == nil || v == nil || r == nil {
		return vouch{}
	}
	return vouch{
		same:   v.Same() && v.SkippedRun == 0 && v.SkippedNow == 0 && r.ExecSeq != nil,
		call:   v.CallSame,
		inCall: unnamedInCall(unnamed, r, at),
		listed: pt.Listed,
	}
}

// bind is the green run declared at ref against tree, the claim point's
// (Point.Tree), with writes in seq order and the unnamed writes' seqs. A
// path moved where the point reads a sha that differs, or nil: the file is
// gone, not regular or over 1 MiB, none of which a run was bound to. One
// moved path decides; else a path the run's tree has no sha for, or the
// point has no entry for (unreadable, or no file to open), is unknown. A
// move beside an unnamed write in (ref, at] is the session's own, else
// foreign; writes the session named are writtenSince's, above this. The
// run's tree is the files it covers, root's (covers, STALE-COVER1).
//
// vc speaks for a path whose sha differs, never for one the point reads nil:
// where vc is same and lists the path, the run's table holds the file as the
// run's call left it and the point reads that table, so the change came
// before the run. Where the call moved no listed file and no unnamed write
// landed in it, the path reads as it did; with such a write, unknown, and
// the unnamed-write caution holds as before; where the call moved listed
// files or kept no digest, held. A move decides over held, and held over
// unknown. Both trees are by key (TreeKey): a write in one project of a
// relative name another project also wrote is its own entry, compared with
// the point's sha for its own file.
func bind(writes []write, unnamed []int64, root string, ref, at int64, tree map[TreeKey]*string, vc vouch) treeBind {
	if tree == nil {
		return boundUnknown
	}
	run := map[TreeKey]*string{}
	for _, w := range writes {
		if w.Seq >= ref {
			break
		}
		if w.Path != nil && Relevant(w.Class) && covers(root, &w) {
			run[w.key()] = w.SHA
		}
	}
	moved, held, known := false, false, true
	for k, sha := range run {
		now, ok := tree[k]
		switch {
		case sha == nil || !ok:
			known = false
		case now != nil && *now == *sha:
			// reads as it did
		case now == nil || !vc.same || !vc.listed[k]:
			moved = true
		case !vc.call:
			held = true
		case vc.inCall:
			known = false
		}
	}
	switch {
	case moved && slices.ContainsFunc(unnamed, func(s int64) bool { return s > ref && s <= at }):
		return boundOwn
	case moved:
		return boundForeign
	case held:
		return boundHeld
	case !known:
		return boundUnknown
	}
	return boundMet
}
