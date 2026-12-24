package verify

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/treestate"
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

// boundWords is each treeBind's word as a checkpoint's tree pin keeps it
// (TreePin, card RC-8): a closed list, so a pin holds a word of the binary's
// own and never a sha or a path.
var boundWords = [...]string{boundUnknown: "unknown", boundMet: "met", boundOwn: "own", boundForeign: "foreign", boundHeld: "held"}

// word is the bind's word in boundWords.
func (b treeBind) word() string { return boundWords[b] }

// bindOfWord is the bind whose word is s, false for a word the list does not
// hold, a newer build's or a damaged record's: its pin reads as none.
func bindOfWord(s string) (treeBind, bool) {
	for i, w := range boundWords {
		if w == s {
			return treeBind(i), true
		}
	}
	return boundUnknown, false
}

// TreePin is what a Stop read of the files for one gate whose last run is
// green, the one reading stateOf takes from the disk (card RC-8, rulings 4
// and 25): State, the check by file state's verdict for that run as counts
// and its bit, nil where the Stop read none; Bound, the run's tree against
// the Stop's as its word (boundWords). The checkpoint keeps it on the gate
// (CheckpointGate.Tree), so a replay of that Stop reads the files as the Stop
// read them and not as they are now (Point.Pins). It keeps no file name and
// no sha: the names a tree read sees include files the person changed
// outside the session (the PM's answer 4 of 4:01 PM 12-04).
type TreePin struct {
	State *StatePin `json:"state,omitempty"`
	Bound string    `json:"bound"`
}

// StatePin is a StateVerdict as a TreePin keeps it: the lengths of its two
// lists of names, its counts, and CallSame.
type StatePin struct {
	Changed        int  `json:"changed,omitempty"`
	Gone           int  `json:"gone,omitempty"`
	IgnoredChanged int  `json:"ignored_changed,omitempty"`
	IgnoredGone    int  `json:"ignored_gone,omitempty"`
	Skipped        int  `json:"skipped,omitempty"`
	SkippedRun     int  `json:"skipped_run,omitempty"`
	SkippedNow     int  `json:"skipped_now,omitempty"`
	CallSame       bool `json:"call_same,omitempty"`
}

// pinOf is the pin of a gate's verdict v, nil for none, and bind b.
func pinOf(v *StateVerdict, b treeBind) *TreePin {
	p := &TreePin{Bound: b.word()}
	if v != nil {
		p.State = &StatePin{Changed: len(v.Changed), Gone: v.Gone, IgnoredChanged: len(v.IgnoredChanged),
			IgnoredGone: v.IgnoredGone, Skipped: v.Skipped, SkippedRun: v.SkippedRun, SkippedNow: v.SkippedNow, CallSame: v.CallSame}
	}
	return p
}

// valid is whether each count is one a walk can give: a file count at most
// treestate.MaxFiles, a walk's skipped folders at most treestate.MaxSkipped
// and both walks' at most twice that. A count out of range, from a damaged
// record, reads as no pin: verdict allocates by it.
func (s *StatePin) valid() bool {
	files := func(n int) bool { return n >= 0 && n <= treestate.MaxFiles }
	folders := func(n, most int) bool { return n >= 0 && n <= most }
	return files(s.Changed) && files(s.Gone) && files(s.IgnoredChanged) && files(s.IgnoredGone) &&
		folders(s.SkippedRun, treestate.MaxSkipped) && folders(s.SkippedNow, treestate.MaxSkipped) &&
		folders(s.Skipped, 2*treestate.MaxSkipped)
}

// verdict is the StateVerdict the pin keeps, its lists as many empty names
// as it counts: every reader of a verdict reads its lists' lengths, and the
// one that prints names prints counts where the gate is kept
// (GateState.TreeKept).
func (s *StatePin) verdict() StateVerdict {
	return StateVerdict{Changed: make([]string, s.Changed), Gone: s.Gone, IgnoredChanged: make([]string, s.IgnoredChanged),
		IgnoredGone: s.IgnoredGone, Skipped: s.Skipped, SkippedRun: s.SkippedRun, SkippedNow: s.SkippedNow, CallSame: s.CallSame}
}

// clone is a copy of p that shares nothing with it, nil for nil.
func (p *TreePin) clone() *TreePin {
	if p == nil {
		return nil
	}
	c := *p
	c.State = copyOf(p.State)
	return &c
}

// PinKey is where a replay finds a gate's pin: the seq of the green last run
// it was read for, and the root of the files the gate covers (covers). Both
// are in the checkpoint (CheckpointGate.LastGreenSeq, RootIn), and stateOf
// holds both, so a pin needs no gate id, which a learned gate's family words
// make.
type PinKey struct {
	Seq  int64
	Root string
}

// PinsOf is cp's tree pins by key, for Point.Pins; nil where cp is nil or was
// written before the pins (no Stop field). Two gates at one key whose pins
// differ leave the key out, and a gate the cut omitted keeps no pin, so a
// replay that needs either reads that gate unpinned (GateState.unpinned) and
// rebuilds nothing on it.
func PinsOf(cp *Checkpoint) map[PinKey]TreePin {
	if cp == nil || cp.Stop == nil {
		return nil
	}
	pins, clash := map[PinKey]TreePin{}, map[PinKey]bool{}
	for i := range cp.Gates {
		g := &cp.Gates[i]
		if g.Tree == nil || g.LastGreenSeq == nil {
			continue
		}
		k := PinKey{Seq: *g.LastGreenSeq, Root: g.RootIn(cp.ProjectRoot)}
		if had, ok := pins[k]; ok && !samePin(&had, g.Tree) {
			clash[k] = true
		}
		pins[k] = *g.Tree.clone()
	}
	for k := range clash {
		delete(pins, k)
	}
	return pins
}

// Unpinned is whether a gate of s read no pin on a replay from a Stop's pins
// (GateState.unpinned): the cut omitted it, two pins at its key differ, or
// its pin holds a word or a count no build writes. Such a replay read no file
// for that gate, so it rebuilds no line.
func (s *Snapshot) Unpinned() bool {
	for i := range s.Gates {
		if s.Gates[i].unpinned {
			return true
		}
	}
	return false
}

// samePin is whether two pins keep the same reading.
func samePin(a, b *TreePin) bool {
	return a.Bound == b.Bound && (a.State == nil) == (b.State == nil) && (a.State == nil || *a.State == *b.State)
}

// pinned is whether pt replays a Stop from its checkpoint's pins (Pins
// non-nil): stateOf reads each green last run's verdict and bind from its pin,
// and Tree, State and Listed are not read.
func (pt *Point) pinned() bool { return pt != nil && pt.Pins != nil }

// pinTo sets f's verdict and bind for its green last run from the pin pt
// keeps for it at root, and vc from them, as stateOf builds the vouch from a
// reading; false, f and vc left as they were, where pt keeps none for it or
// one whose word or counts no build writes.
func (pt *Point) pinTo(f *fam, root string, unnamed []int64, at int64, vc *vouch) bool {
	pin, ok := pt.Pins[PinKey{Seq: f.green.Seq, Root: root}]
	if !ok {
		return false
	}
	b, ok := bindOfWord(pin.Bound)
	if !ok || pin.State != nil && !pin.State.valid() {
		return false
	}
	f.state, f.bound = nil, b
	if pin.State != nil {
		v := pin.State.verdict()
		f.state = &v
	}
	*vc = vouchOf(pt, f.state, f.green, unnamed, at)
	return true
}

// vouch is what the check by file state gives bind for one green run's
// paths that moved against its tree: same, the point's verdict for the run
// reads Same with no folder skipped at either walk, and the run has an
// execution seq; call, the run's call moved no listed file
// (StateVerdict.CallSame); inCall, an unnamed write landed while that call
// was in flight (unnamedInCall); after, an unnamed write landed past the
// run's execution and at or before the point (unnamedAfter); listed, the keys
// whose files the point's walk lists with a sub-second time (Point.Listed).
// The zero vouch speaks for no path.
type vouch struct {
	same, call, inCall, after bool
	listed                    map[TreeKey]bool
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
		after:  unnamedAfter(unnamed, r, at),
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
// run's tree is the files it covers, root's (covers, STALE-COVER1). A write
// declared with no execution (unrunSHA) changed no file: it leaves the sha an
// earlier write of its path recorded, where it once replaced that sha with
// none and a moved path read unknown.
//
// vc speaks for a path whose sha differs, never for one the point reads nil:
// where vc is same and lists the path, the run's table holds the file as the
// run's call left it and the point reads that table, so the change came
// before the run. Not where an unnamed write landed after the run (vc.after):
// that call may have put the content the point reads there, and a table of
// sizes and times does not prove it did not, so the path moved, and by the
// session's own write. Where the call moved no listed file and no unnamed write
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
		if w.SHA == &unrunSHA {
			// Declared and never run: the file is as the last write that ran
			// left it, so that write's sha stays the run's.
			if _, ok := run[w.key()]; ok {
				continue
			}
			w.SHA = nil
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
		case now == nil || !vc.same || vc.after || !vc.listed[k]:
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
