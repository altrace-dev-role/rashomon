package verify

import (
	"cmp"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// WrittenRoot is one entry of the checkpoint's written field (step 1; the
// names are rulings 106 and 120): a repository root that holds a counted
// write no counting gate row covers (role), with the seq of its last such
// write, and whether any such write there named its file (edited), by a file
// tool or a shell line's named target (appendWrites' named), rather than only
// an unnamed write of a call that ran there. Root is a project key
// a call row of the record already keeps (ruling 40): nothing is found by a
// new read of the disk.
type WrittenRoot struct {
	Root         string `json:"root"`
	LastWriteSeq int64  `json:"last_write_seq"`
	Edited       bool   `json:"edited"`
}

// WrittenUnknown is the one closed word for why the written field may lack a
// root the turn wrote in (design of 7:03 PM 12-02, item 8). The empty word is
// none: the field names every such root, up to its bound (written_omitted).
type WrittenUnknown string

const (
	// WrittenNoConsent: record scope v4, which withholds every project key,
	// so the field holds no root (ruling 120's condition: at v4 the new keys
	// hold no root and no bit the record does not already keep).
	WrittenNoConsent WrittenUnknown = "no_consent"
	// WrittenOversize: the record's caps cut a key the field would name.
	WrittenOversize WrittenUnknown = "oversize"
	// WrittenNoProject: a counted write whose repository the record does
	// not say (projectOf is nil: the key or the cwd withheld, or no cwd),
	// which no counting gate covers.
	WrittenNoProject WrittenUnknown = "no_project"
	// WrittenIncomplete: the recording was incomplete at the point, so
	// evaluate classified nothing (evaluate.go, the early return).
	WrittenIncomplete WrittenUnknown = "incomplete"
)

// Bounds of the field, placeholders until measured (design 7:03 PM 12-02,
// item 3): at most writtenMaxEntries entries, and writtenMaxRootBytes of
// escaped root bytes across them. Past either, the entries with the earliest
// first uncovered write are kept, so a root a person has seen named is not
// replaced at the next Stop, and the rest are counted in written_omitted.
const (
	writtenMaxEntries   = 16
	writtenMaxRootBytes = 2 << 10
)

// writtenSet is the field as evaluate derives it, on the snapshot beside the
// gates and never printed by verify --json; the checkpoint copies it.
type writtenSet struct {
	roots   []WrittenRoot
	omitted int
	unknown WrittenUnknown
}

// open reports whether w holds the flag false (A5 as revised 7:03 PM 12-02):
// any entry, any cut, or any marker but no_consent. At no_consent the flag
// follows the rule of the record before step 1.
func (w *writtenSet) open() bool {
	return len(w.roots) > 0 || w.omitted > 0 || w.unsure()
}

// onTurn is the root of the first entry of w whose last uncovered write is at
// or after first, the turn's first seq (TurnCounts.FirstSeq): a repository
// the turn wrote in where no counting row covers that write; "" for none.
// The entry keeps its last such write, so an earlier turn's entry the turn
// wrote in again reads as the turn's. A first seq of 0 reads every entry as
// the turn's, fail closed. TurnSummary reads it (ruling 185 item 2).
func (w *writtenSet) onTurn(first int64) string {
	for _, e := range w.roots {
		if e.LastWriteSeq >= first {
			return e.Root
		}
	}
	return ""
}

// unsure reports a field that cannot say every root it should name: a cut
// (written_omitted) or a marker that holds the flag, every one but
// no_consent. The turn's line then never reads green, since the root it
// cannot name may be one the turn wrote in (fail closed).
func (w *writtenSet) unsure() bool {
	return w.omitted > 0 || w.unknown != "" && w.unknown != WrittenNoConsent
}

// gateRole is role read off a live row: the four fields role reads, and
// whether a required row of owed (owedRoots of the same set) stands at its
// root, so the Stop and the stored row's reader derive one answer (role.go).
func gateRole(g *GateState, owed []string) Role {
	c := CheckpointGate{Required: g.Required, State: g.State, Reason: g.Reason}
	var run, last int64
	if g.LastRun != nil {
		run = g.LastRun.Seq
		c.LastRunSeq = &run
	}
	if g.LastWrite != nil {
		last = g.LastWrite.Seq
		c.LastWriteSeq = &last
	}
	return role(&c, owedAt(owed, g.root))
}

// writtenOf is the field at the point, session-wide: each counted write at
// or before at (a named write of a relevant class, and each call that may
// have written unnamed) that no counting row covers (role, covers,
// coversCall) makes or extends its root's entry. One pass over the writes,
// one over the declarations where an unnamed write is not covered (A9).
//
// A write whose call the hook proved in no project (noProject) makes no
// entry and no marker, as turnActed reads it (7:28 PM 12-02, item 4). A
// named write's entry is where covers reads its path (entryRoot): its call's
// project, or for an absolute path the deepest key of the session it lies
// under, and none where it lies under no key (ruling 40). A write whose
// project the record does not say is covered by any counting row (covers
// fails closed), so it is uncovered only where no row counts; it then sets
// the marker by its withheld word. A counted write withheld for want of
// consent sets no_consent whether or not a row covers it (withheldConsent).
// Of several markers the field keeps the one that holds the flag: oversize,
// then no_project, then no_consent.
func writtenOf(run *store.Run, gates []GateState, writes []write, unnamed []int64, at int64) writtenSet {
	var roots []string
	owed := owedRoots(gates)
	for i := range gates {
		if gateRole(&gates[i], owed).counts() {
			roots = append(roots, gates[i].root)
		}
	}
	acc := map[string]*writtenAcc{}
	var w writtenSet
	pl := placer{run: run, at: at}
	// add records an uncovered write of d at seq: path is the path a named
	// write names, nil for a call that may have written unnamed, whose entry
	// is its call's project (coversCall).
	add := func(d *store.Declaration, seq int64, path *string) {
		var p *string // a write built without its call: project not known
		if d != nil {
			p = projectOf(d)
		}
		switch {
		case p == nil:
			w.unknown = worseMarker(w.unknown, markerOf(d))
			return
		case *p == noProject:
			return
		}
		root := *p
		if path != nil {
			var ok bool
			if root, ok = pl.root(*path, root, d); !ok {
				return
			}
		}
		a := acc[root]
		if a == nil {
			a = &writtenAcc{first: seq}
			acc[root] = a
		}
		a.last, a.edited = max(a.last, seq), a.edited || path != nil
	}
	for i := range writes {
		x := &writes[i]
		if x.Path == nil || !Relevant(x.Class) || x.Seq > at {
			continue
		}
		w.unknown = worseMarker(w.unknown, withheldConsent(x.decl))
		if !coveredByRows(roots, x) {
			add(x.decl, x.Seq, x.Path)
		}
	}
	if len(unnamed) > 0 {
		all := map[int64]bool{}
		for i := range run.Declarations {
			all[run.Declarations[i].Seq] = true
		}
		owner := withCalls(run, all, at)
		latest := map[int64]int64{}
		for _, s := range unnamed {
			if s <= at {
				k := callOf(s, owner)
				latest[k] = max(latest[k], s)
			}
		}
		for i := range run.Declarations {
			d := &run.Declarations[i]
			if latest[d.Seq] == 0 {
				continue
			}
			w.unknown = worseMarker(w.unknown, withheldConsent(d))
			if !coversCallRows(roots, d) {
				add(d, latest[d.Seq], nil)
			}
		}
	}
	w.roots, w.omitted = boundWritten(acc)
	return w
}

// entryRoot is the root of the entry an uncovered named write makes, read as
// covers reads its path (cover.go): a path relativise left relative is in
// its call's project; an absolute one, which relativise leaves only outside
// that project and the call's cwd, is in the deepest of keys it lies under;
// a relative one that climbs out ("../") is not placed here: placer.root reads
// it against its call's kept working directory first (climbed), and what it
// cannot place stays unplaced. ok is false where
// the write lies under no key of the session: it makes no entry and no
// marker, and changes no line and no flag (ruling 40), since the record's
// strings cannot tell a scratch write (row T50) from a write into a
// repository no call was keyed to (row T46 case 2, known-open).
func entryRoot(path, project string, keys []string) (root string, ok bool) {
	if !filepath.IsAbs(path) {
		if path == ".." || strings.HasPrefix(path, "../") {
			return "", false
		}
		return project, true
	}
	for _, k := range keys {
		if _, in := under(path, slashed(k)); in && len(k) > len(root) {
			root = k
		}
	}
	return root, root != ""
}

// climbs reports whether path is relative and climbs out of the folder its
// call ran in ("../").
func climbs(path string) bool {
	return !filepath.IsAbs(path) && (path == ".." || strings.HasPrefix(path, "../"))
}

// climbed is the absolute spelling of path, a relative write that climbs out
// of its call's folder, read from the record's strings alone (row T46 case 1,
// design B3): joined to the call's kept working directory and cleaned. ok is
// false where path does not climb, where d keeps no working directory, and
// where that directory lies neither at nor under a key of the session. The
// kept directory is the payload's spelling and a key is the physical form, so
// a directory spelled through a symlink (on macOS /tmp and /var) matches no
// key and the path stays unplaced: the repository named is the one on disk,
// or none. Limit: a symlinked folder below a key, inside the directory, is
// not seen, since the record holds strings only.
func climbed(path string, d *store.Declaration, keys []string) (string, bool) {
	if d == nil || d.CWD == nil || !climbs(path) {
		return "", false
	}
	// A trailing slash on cwd needs no trim: under reads it as at or under,
	// and Clean folds the doubled slash of the join. A key's is trimmed, so
	// the equality below reads a key spelled "/a/" as "/a".
	cwd := slashed(*d.CWD)
	for _, k := range keys {
		k = strings.TrimRight(slashed(k), "/")
		if _, in := under(cwd, k); in || cwd == k {
			return filepath.ToSlash(filepath.Clean(cwd + "/" + path)), true
		}
	}
	return "", false
}

// placer reads where an uncovered named write lies (entryRoot) for the two
// readers that must agree on it: writtenOf's entries and countIn's files
// edited outside the gates' roots, so a write the field does not name is no
// file the line counts. It reads the session's keys once, at the first path
// that needs them: an absolute one, or one that climbs out (climbed); any
// other relative path needs none.
type placer struct {
	run      *store.Run
	at       int64
	keys     []string
	keysRead bool
}

// root is entryRoot of path, written by the call d in project, over the
// session's keys at the point. A path that climbs out is read against d's
// kept working directory first (climbed), so it is placed in the deepest key
// its target lies under (row T46 case 1); where that cannot be told it is
// unplaced, as entryRoot reads it (case 2 stays known-open, ruling 22).
func (pl *placer) root(path, project string, d *store.Declaration) (string, bool) {
	if !pl.keysRead && (filepath.IsAbs(path) || climbs(path)) {
		pl.keys, pl.keysRead = sessionKeys(pl.run, pl.at), true
	}
	if abs, ok := climbed(path, d, pl.keys); ok {
		path = abs
	}
	return entryRoot(path, project, pl.keys)
}

// placed reports whether w, a named write no counting gate covers, lies in
// a repository of the session, as writtenOf's add places it: its call's
// project is known and is one, and root places its path. A write whose
// project the record does not say, one the hook proved in no project and one
// under no key of the session are not placed: they make no entry and count
// no file edited, so a redirect into /tmp changes no line (ruling 40; row
// T50). Where the project is not known, add sets the field's marker, which
// holds the flag; the count leaves the file out.
func (pl *placer) placed(w *write) bool {
	if w.decl == nil {
		return false
	}
	p := projectOf(w.decl)
	if p == nil || *p == noProject {
		return false
	}
	_, ok := pl.root(*w.Path, *p, w.decl)
	return ok
}

// sessionKeys is each project key a call at or before at keeps, distinct
// and sorted: the roots the field may name (ruling 40; the manager's pin).
func sessionKeys(run *store.Run, at int64) []string {
	var keys []string
	for i := range run.Declarations {
		if d := &run.Declarations[i]; d.Seq <= at {
			if p := projectOf(d); p != nil && *p != noProject {
				keys = append(keys, *p)
			}
		}
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

// withheldConsent is no_consent where d's project is withheld for want of
// consent (record scope v4), covered or not, else none: at v4 every project
// key is withheld and covers fails closed, so a covered write would leave
// the field empty with no word, which reads as every root named. The weakest
// marker, so it never holds the flag (open) and yields to the others.
func withheldConsent(d *store.Declaration) WrittenUnknown {
	if d != nil && d.ProjectWithheld != nil && WrittenUnknown(*d.ProjectWithheld) == WrittenNoConsent {
		return WrittenNoConsent
	}
	return ""
}

// writtenAcc is one root's uncovered writes during writtenOf: the seq of
// the first and the last, and whether a file was named among them.
type writtenAcc struct {
	first, last int64
	edited      bool
}

// coveredByRows reports whether a counting row of roots covers w. Unlike
// coveredByAny, no roots cover nothing: a session with no counting row
// leaves every counted write uncovered.
func coveredByRows(roots []string, w *write) bool {
	for _, r := range roots {
		if covers(r, w) {
			return true
		}
	}
	return false
}

// coversCallRows is coveredByRows for a call that may have written unnamed.
func coversCallRows(roots []string, d *store.Declaration) bool {
	for _, r := range roots {
		if coversCall(r, d) {
			return true
		}
	}
	return false
}

// markerOf is the marker of an uncovered write whose project the record
// does not say: its withheld word where it is no_consent or oversize (the
// store's words, scope.go and limits.go), else no_project (no cwd).
func markerOf(d *store.Declaration) WrittenUnknown {
	if d != nil && d.ProjectWithheld != nil {
		switch m := WrittenUnknown(*d.ProjectWithheld); m {
		case WrittenNoConsent, WrittenOversize:
			return m
		}
	}
	return WrittenNoProject
}

// worseMarker is the one of a and b the field keeps: the word that holds
// the flag wins, so a mixed record fails closed.
func worseMarker(a, b WrittenUnknown) WrittenUnknown {
	rank := func(m WrittenUnknown) int {
		switch m {
		case WrittenOversize:
			return 3
		case WrittenNoProject:
			return 2
		case WrittenNoConsent:
			return 1
		}
		return 0
	}
	if rank(b) > rank(a) {
		return b
	}
	return a
}

// boundWritten keeps at most writtenMaxEntries entries and
// writtenMaxRootBytes of escaped root bytes, the earliest first uncovered
// write first, and returns them in order of last write with the count cut.
// An entry whose root alone passes the byte budget is cut and counted.
func boundWritten(acc map[string]*writtenAcc) ([]WrittenRoot, int) {
	if len(acc) == 0 {
		return nil, 0
	}
	keys := make([]string, 0, len(acc))
	for k := range acc {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int {
		return cmp.Or(cmp.Compare(acc[a].first, acc[b].first), strings.Compare(a, b))
	})
	kept := make([]WrittenRoot, 0, min(len(keys), writtenMaxEntries))
	bytes := 0
	for _, k := range keys {
		n := escapedLen(k)
		if len(kept) == writtenMaxEntries || bytes+n > writtenMaxRootBytes {
			continue
		}
		bytes += n
		a := acc[k]
		kept = append(kept, WrittenRoot{Root: k, LastWriteSeq: a.last, Edited: a.edited})
	}
	slices.SortFunc(kept, func(a, b WrittenRoot) int {
		return cmp.Or(cmp.Compare(a.LastWriteSeq, b.LastWriteSeq), strings.Compare(a.Root, b.Root))
	})
	return kept, len(keys) - len(kept)
}

// escapedLen is the bytes s takes as a JSON string, quotes included, as the
// checkpoint's encoder writes it.
func escapedLen(s string) int {
	b, err := json.Marshal(s)
	if err != nil {
		return len(s) + 2
	}
	return len(b)
}
