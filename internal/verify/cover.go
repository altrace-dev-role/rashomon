package verify

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// noProject is the project of a write whose call the hook proved in none
// (card STALE-COVER1): PROJECT-RESOLVE1 keys no project for a call whose own
// directory, or whose file's, is under no .git and outside the cwd, and the
// record then holds a null project beside a cwd, nothing withheld. "" is no
// project key, so no gate's root is it.
var noProject string

// projectOf is the project a write of d is read in: d's key; noProject where
// the hook proved the call in none; nil where the record does not say (the
// key or the cwd withheld, or no cwd), which every gate covers. A record
// before PROJECT-RESOLVE1 keyed every call with a cwd, so it never reads
// noProject.
func projectOf(d *store.Declaration) *string {
	switch {
	case d.Project != nil:
		return d.Project
	case d.ProjectWithheld == nil && d.CWD != nil:
		return &noProject
	}
	return nil
}

// covers reports whether a gate whose project key is root covers w, a write
// that names its path (card STALE-COVER1): the file is inside root, read as
// relativise reads paths, from the record's strings alone, so a record reads
// the same on any machine. A path relativise left relative is in its call's
// project, which a shell line keys by where it ran, not by the path it names:
// covered where that project is root or inside root, or holds root and the
// path runs into it (a session in the directory above its worktrees). An
// absolute path, outside its call's project and cwd, is covered when it is
// under root; a relative one that climbs out ("../") is not placed, and not
// covered. Fail closed: a gate with no root, or a write whose project the
// record does not say, is covered, as every write was before the card.
func covers(root string, w *write) bool {
	project := w.project()
	if root == "" || project == nil {
		return true
	}
	p, root := *w.Path, slashed(root)
	if filepath.IsAbs(p) {
		_, in := under(p, root)
		return in
	}
	proj := slashed(*project)
	if proj == "" || p == ".." || strings.HasPrefix(p, "../") {
		return false
	}
	if _, in := under(proj, root); in || proj == root {
		return true
	}
	rel, in := under(root, proj)
	return in && (p == rel || strings.HasPrefix(p, rel+"/"))
}

// coveredByAny reports whether a gate of roots covers w; nil roots cover
// every write (gateRoots: some gate's root is not known).
func coveredByAny(roots []string, w *write) bool {
	if roots == nil {
		return true
	}
	for _, r := range roots {
		if covers(r, w) {
			return true
		}
	}
	return false
}

// coversCall reports whether a gate whose project key is root covers a write
// of d that names no path (c.unnamed, card STOP-PROJECT1 C2), placed by d's
// project (projectOf) as covers places a relative path: covered where that
// project is root, inside root, or holds root, since a call that names no
// path may have written anywhere in its project. Fail closed as covers does:
// a gate with no root, no call, or a call whose project the record does not
// say, is covered; a call the hook proved in no project (noProject) is not.
func coversCall(root string, d *store.Declaration) bool {
	if root == "" || d == nil {
		return true
	}
	project := projectOf(d)
	if project == nil {
		return true
	}
	proj, root := slashed(*project), slashed(root)
	if proj == "" {
		return false
	}
	if _, in := under(proj, root); in || proj == root {
		return true
	}
	_, in := under(root, proj)
	return in
}

// coversCallAny reports whether a gate of roots covers a write of d that
// names no path; nil roots cover every call, as coveredByAny reads them.
func coversCallAny(roots []string, d *store.Declaration) bool {
	if roots == nil {
		return true
	}
	for _, r := range roots {
		if coversCall(r, d) {
			return true
		}
	}
	return false
}

// gateRoots is the roots the turn's writes are counted under: each gate's
// and the snapshot's own, each once; nil, every write counted, when any of
// them is not known or the recording is incomplete (D80: an incomplete turn
// that wrote reads unknown, never none).
func gateRoots(snap *Snapshot) []string {
	if snap.Recording != Complete || snap.ProjectRoot == "" {
		return nil
	}
	roots := []string{snap.ProjectRoot}
	for i := range snap.Gates {
		r := snap.Gates[i].root
		if r == "" {
			return nil
		}
		if !slices.Contains(roots, r) {
			roots = append(roots, r)
		}
	}
	return roots
}

// turnProjects is the projects the calls of the turn ran in (card F2), over
// the window countTurn reads: each declaration's that acts (projectOf: a file
// tool's file's repository, a shell line's where it ran), distinct, in record
// order. A turn none of whose calls acts in a project is in the projects its
// calls only looked in, as before card F2c: a turn that only read in one
// worktree is that worktree's, not every one's. nil reads every gate as the
// turn's: a call whose project the record does not say (one that acts, or in
// a turn that only looked), more than maxProjectKeys, or no call in any
// project (a turn only under /tmp or home reads the session's gates, as
// before the card, D40).
func turnProjects(run *store.Run, promptID string, at int64) []string {
	if promptID == "" {
		promptID = latestPrompt(run.Declarations, at)
	}
	ps, ok := projectsOf(run, promptID, at, true)
	if ok && ps == nil {
		ps, _ = projectsOf(run, promptID, at, false)
	}
	return ps
}

// projectsOf is turnProjects' walk over the turn's calls at or before at,
// only those that act where acting: their projects, distinct, in record
// order. ok is false, and ps nil, where one's project the record does not say
// or there are more than maxProjectKeys.
func projectsOf(run *store.Run, promptID string, at int64, acting bool) (ps []string, ok bool) {
	for i := range run.Declarations {
		d := &run.Declarations[i]
		if d.PromptID == nil || *d.PromptID == "" || *d.PromptID != promptID || d.Seq > at || acting && !acts(d) {
			continue
		}
		switch p := projectOf(d); {
		case p == nil:
			return nil, false
		case *p == noProject || slices.Contains(ps, *p):
		case len(ps) == maxProjectKeys:
			return nil, false
		default:
			ps = append(ps, *p)
		}
	}
	return ps, true
}

// acts reports a call that may act on the files of the project it ran in
// (card F2c): one that writes or executes. A call whose class is read and
// whose line may write nothing only looked (a Read, Glob or Grep; a shell
// line every stage of which reads or prints, shape's mayWrite), and acts on
// no project. Fail closed: a record before may_write (schema 3, record.go)
// cannot say its line writes nothing, and acts.
func acts(d *store.Declaration) bool {
	return d.SchemaVersion < 3 || d.Shape.VerbClass != shape.VerbRead || d.Shape.MayWrite
}

// turnActed reports whether the main agent acted in the turn of promptID
// at or before at: a call of the turn (the window projectsOf reads) with no
// AgentID, which writesOrRuns, and which the hook did not prove in no project
// (projectOf: one whose project the record does not say counts, fail
// closed). The Stop reads a done claim only on such a turn: one that only
// relayed, delegated, searched or looked, or whose work a subagent did, did
// none the claim could be about. An empty prompt id names no turn and reads
// as acted, as before. Cost: O(D) over the declarations, no allocation.
func turnActed(run *store.Run, promptID string, at int64) bool {
	if promptID == "" {
		return true
	}
	for i := range run.Declarations {
		d := &run.Declarations[i]
		if d.PromptID == nil || *d.PromptID != promptID || d.Seq > at || d.AgentID != nil || !writesOrRuns(d) {
			continue
		}
		if p := projectOf(d); p == nil || *p != noProject {
			return true
		}
	}
	return false
}

// writesOrRuns is turnActed's class rule, an allowlist so that a class added
// later counts as no action until it is named here: a line that may write; a
// record before may_write (schema 3), which cannot say; or a class that
// writes, runs a program (an unrecognised one is execute), runs tests, or is
// version control or a package tool, classes that hold writing programs and
// cannot say this line wrote nothing (git commit, go generate). Not counted:
// read, network, agent, mcp and unknown (a relay, a search, a delegation, a
// tool the table does not know).
func writesOrRuns(d *store.Declaration) bool {
	if d.SchemaVersion < 3 || d.Shape.MayWrite {
		return true
	}
	switch d.Shape.VerbClass {
	case shape.VerbWrite, shape.VerbExecute, shape.VerbTest, shape.VerbVCS, shape.VerbPackage:
		return true
	}
	return false
}

// touches reports whether a call in one of projects may act on the files of
// a gate whose root is root (card F2): the call's project is root, inside it,
// or holds it (a session in the directory above its worktrees). Fail closed:
// nil projects, or a gate with no root, touches every gate.
func touches(projects []string, root string) bool {
	if projects == nil || root == "" {
		return true
	}
	root = slashed(root)
	for _, p := range projects {
		p = slashed(p)
		if _, in := under(p, root); in || p == root {
			return true
		}
		if _, in := under(root, p); in {
			return true
		}
	}
	return false
}

// markTurn marks each gate no call of the turn ran in the project of
// (touches): the row, the done verdict and the turn's record-green point pass
// over it, so one masked call in one worktree is not read into every later
// turn in another (card F2; eng-4's call 3060, 14 lines over seven hours).
// The gate keeps its state for the report and the next turn in its project.
// A gate a call of the turn ran in is off the turn too where it owes nothing
// and the turn wrote (quietOff's predicate, row T89): every write of the
// turn it could owe a check for is in another repository, whose rows the
// line reads there. O(G x P), P bounded by maxProjectKeys.
func markTurn(gates []GateState, projects []string, wrote bool) {
	for i := range gates {
		g := &gates[i]
		g.offTurn = !touches(projects, g.root) || wrote && projects != nil && owesNothing(g)
	}
}

// turnWrote reports whether a call of the turn of promptID at or before at
// (the window turnProjects reads) wrote or may have written a file, wherever
// it ran: an edit tool or a shell writer (class write), or a line that may
// write (shape's mayWrite). A record before may_write (schema 3) cannot say
// and reads as no write here: wrote only lets quietOff and markTurn leave out
// a row that owes nothing, so the unsure answer leaves none out (fail
// closed). O(D), no allocation.
func turnWrote(run *store.Run, promptID string, at int64) bool {
	if promptID == "" {
		promptID = latestPrompt(run.Declarations, at)
	}
	for i := range run.Declarations {
		d := &run.Declarations[i]
		if d.PromptID == nil || *d.PromptID == "" || *d.PromptID != promptID || d.Seq > at || d.SchemaVersion < 3 {
			continue
		}
		if d.Shape.VerbClass == shape.VerbWrite || d.Shape.MayWrite {
			return true
		}
	}
	return false
}

// onTurnRoots is the done window's roots (doneWindow): those of the gates a
// call of the turn ran in the project of (markTurn, card F2), so an edit only
// a gate off the turn covers opens no window, and a masked call in another
// worktree is not read into the turn's done line through one (the manager's
// ruling of 11-03 09:3x; eng-4 9420). A turn with no gate of its own reads
// the projects of its calls instead (projects, turnProjects, as markTurn
// reads them), so a write in one, named or not, opens the window as a
// covered write does: a done claim's expected evidence is owed by the spec's
// task, not by a gate (the PM's follow-up to card STOP-PROJECT1 C2, 11-28).
// Never both: on a turn with a gate of its own, a write no such gate covers
// leaves that gate green (gateStates), so a window it opened would read the
// gate's earlier pass as "verified ... after the last edit" (the PM's word
// of 5:29 PM 11-28); such a write stays out of the gated turn's line, as
// shipped (STALE-COVER1). all is gateRoots': nil, every write, stays nil,
// as does a turn with no gate of its own whose projects are not known
// (projects nil), fail closed. O(G x R).
func onTurnRoots(snap *Snapshot, all, projects []string) []string {
	if all == nil {
		return nil
	}
	roots := []string{}
	for i := range snap.Gates {
		if g := &snap.Gates[i]; !g.offTurn && !slices.Contains(roots, g.root) {
			roots = append(roots, g.root)
		}
	}
	if len(roots) > 0 {
		return roots
	}
	return projects
}

// maxProjectKeys bounds projectKeys: a run whose gate runs name more
// projects reads the rest's as not known, whose gates cover every write. 127,
// every id below gateRun.ProjectID's high bit, which says whether the run's
// digest keeps every word as the line was written (wordsWrittenBit), so an id
// never sets that bit.
const maxProjectKeys = int(wordsWrittenBit) - 1

// projectKeys is the distinct projects of a run's gate runs, in record
// order: a gate run's ProjectID is its project's place plus one, 0 for none
// known. A learned family's root is its last run's (stateOf). Linear: a
// run's gate runs name a handful of projects, and the bound keeps the walk
// O(R x maxProjectKeys) on one that names many.
type projectKeys []string

// id is p's place plus one, added where it is new and there is room; 0 for
// nil or past the bound.
func (k *projectKeys) id(p *string) uint8 {
	if p == nil {
		return 0
	}
	for i, s := range *k {
		if s == *p {
			return uint8(i + 1)
		}
	}
	if len(*k) >= maxProjectKeys {
		return 0
	}
	*k = append(*k, *p)
	return uint8(len(*k))
}

// key is the project id names, "" for 0 or an id k does not hold.
func (k projectKeys) key(id uint8) string {
	if id == 0 || int(id) > len(k) {
		return ""
	}
	return k[id-1]
}
