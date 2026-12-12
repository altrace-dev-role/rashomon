package verify

// RepoForm is the closed word for why the stored record does not show a
// repository verified (commit 2b; rulings 59, 88, 89 and 193; rows T53, T81
// and T90). The report words each form; the next session's line counts them.
// The order of a repository's last write (W) and the last stored run of any
// row that covers it (R) decides the form, then the state of that run.
type RepoForm string

const (
	// RepoOpen: a write that named its file, at W, and no stored run there
	// after it: "edited at call W; no check ran there after it". R is read
	// over every row that covers the repository, a silent green one
	// included, so the form is never false (the director's pin, T81).
	RepoOpen RepoForm = "open"
	// RepoRed: a row whose run at R failed, red_then_writes aside.
	RepoRed RepoForm = "red"
	// RepoUnknown: no row at R failed and one is unknown, masked or
	// backgrounded: the record does not say whether the last check passed.
	RepoUnknown RepoForm = "unknown"
	// RepoMayHaveChanged: an entry whose writes named no file, a call that
	// may have written there, with no stored run after it.
	RepoMayHaveChanged RepoForm = "may_change"
	// RepoNotEveryPassed: the fallback, where a check ran there after the
	// last write held and the record still does not show every check there
	// passed after it (a stale row beside a later green one, a write the
	// row cannot name, or an entry a stored run follows).
	RepoNotEveryPassed RepoForm = "not_every"
)

// RepoNotVerified is one repository the stored record does not show
// verified. Root is a project key the record keeps ("" at record scope v4),
// Home whether it is the checkpoint's own root, WriteSeq the W its form was
// read at and RunSeq the R; 0 is none.
type RepoNotVerified struct {
	Root     string
	Home     bool
	Form     RepoForm
	WriteSeq int64
	RunSeq   int64
}

// NotVerified is what the stored record says is not verified at its point:
// the repositories it names, the written field's cut (written_omitted) and
// marker, and whether the field holds the flag false (Open). GatesCut is
// whether the gates' cut (gates_omitted) may have taken a row that named a
// repository (gatesCutPastGreens).
type NotVerified struct {
	Repos    []RepoNotVerified
	Cut      int
	Marker   WrittenUnknown
	Open     bool
	GatesCut bool
}

// Count is how many repositories n says are not verified, and whether the
// number is a floor ("at least", ruling 88): the named ones plus the cut,
// never under 1 where the field is open, and a floor where a marker other
// than no_consent says the field may lack a root, or where the gates' cut may
// have taken a row that named a repository (ruling 232 item 4(c)). The box
// and the next session's line both read this one result, so they state the
// same floor.
func (n NotVerified) Count() (int, bool) {
	c := len(n.Repos) + n.Cut
	if n.Open && c < 1 {
		c = 1
	}
	return c, n.Marker != "" && n.Marker != WrittenNoConsent || n.GatesCut
}

// gatesCutPastGreens reports a checkpoint whose gates were cut (GatesOmitted)
// and kept no green row. The cut takes every green row before any other gate
// (cutOrder), so a kept green row shows that no row of another state was
// taken and the repositories the rows name are all there; with none kept, a
// row that is not green, and a repository only it named, may be gone. The
// same predicate as the gates' own floor in receipt (NotGreenAtLeast).
func gatesCutPastGreens(cp *Checkpoint) bool {
	if cp.GatesOmitted <= 0 {
		return false
	}
	for i := range cp.Gates {
		if cp.Gates[i].State == Green {
			return false
		}
	}
	return true
}

// NotVerifiedOf reads cp alone, as the report's box and the next session's
// line read it, and only its ProjectRoot, Gates, GatesOmitted, Written,
// WrittenOmitted and WrittenUnknown, so a reader that decodes those keys
// builds a partial Checkpoint and gets the same answer (receipt/previous.go).
//
// The subjects (ruling 89: "the row's last write, or an entry") are, first,
// each root of a counting row (role, over the stored rows) that is not
// green, in row order, a row that owes nothing aside (owesNothing's stored
// twin: it holds the flag nowhere since ruling 190); then each entry of the
// written field whose root no row named. A record written before step 1
// (Written nil) gives the zero value: it says nothing new.
func NotVerifiedOf(cp *Checkpoint) NotVerified {
	if cp == nil || cp.Written == nil {
		return NotVerified{}
	}
	var marker WrittenUnknown
	if cp.WrittenUnknown != nil {
		marker = *cp.WrittenUnknown
	}
	field := writtenSet{roots: cp.Written, omitted: cp.WrittenOmitted, unknown: marker}
	n := NotVerified{Cut: cp.WrittenOmitted, Marker: marker, Open: field.open(), GatesCut: gatesCutPastGreens(cp)}
	var owed []string
	for i := range cp.Gates {
		if cp.Gates[i].Required {
			owed = append(owed, cp.Gates[i].RootIn(cp.ProjectRoot))
		}
	}
	named := map[string]bool{}
	for i := range cp.Gates {
		g := &cp.Gates[i]
		root := g.RootIn(cp.ProjectRoot)
		if g.State == Green || storedOwesNothing(g) || !role(g, owedAt(owed, root)).counts() {
			continue
		}
		k := len(n.Repos)
		if named[root] {
			k = repoIndex(n.Repos, root)
		} else {
			named[root] = true
			n.Repos = append(n.Repos, RepoNotVerified{Root: root, Home: root == cp.ProjectRoot})
		}
		if g.LastWriteSeq != nil && *g.LastWriteSeq > n.Repos[k].WriteSeq {
			n.Repos[k].WriteSeq = *g.LastWriteSeq
		}
	}
	for k := range n.Repos {
		r := &n.Repos[k]
		r.RunSeq = lastRunAt(cp, r.Root)
		r.Form = rowsForm(cp, r.Root, r.WriteSeq, r.RunSeq)
	}
	for _, e := range cp.Written {
		if named[e.Root] {
			continue
		}
		named[e.Root] = true
		r := RepoNotVerified{Root: e.Root, Home: e.Root == cp.ProjectRoot, WriteSeq: e.LastWriteSeq,
			RunSeq: lastRunAt(cp, e.Root)}
		switch {
		case r.RunSeq > e.LastWriteSeq:
			// The field never holds a write a stored run follows; a record
			// that does gets the fallback, never the open form (T81).
			r.Form = RepoNotEveryPassed
		case e.Edited:
			r.Form = RepoOpen
		default:
			r.Form = RepoMayHaveChanged
		}
		n.Repos = append(n.Repos, r)
	}
	return n
}

// rowsForm is the form of a repository named by its rows: wrote is W, the
// last write of its counting rows that are not green, and ran is R
// (lastRunAt).
func rowsForm(cp *Checkpoint, root string, wrote, ran int64) RepoForm {
	if wrote > 0 && wrote > ran {
		return RepoOpen
	}
	if ran == 0 {
		return RepoNotEveryPassed
	}
	unknown := false
	for i := range cp.Gates {
		g := &cp.Gates[i]
		if g.LastRunSeq == nil || *g.LastRunSeq != ran || !coversRoot(g.RootIn(cp.ProjectRoot), root) {
			continue
		}
		if g.State == Red && g.Reason != RedThenWrites {
			return RepoRed
		}
		switch g.State {
		case Unknown, MaskedInconclusive, Backgrounded:
			unknown = true
		}
	}
	if unknown {
		return RepoUnknown
	}
	return RepoNotEveryPassed
}

// lastRunAt is the last stored run of any row of cp that covers root, 0 for
// none.
func lastRunAt(cp *Checkpoint, root string) int64 {
	var last int64
	for i := range cp.Gates {
		g := &cp.Gates[i]
		if g.LastRunSeq != nil && *g.LastRunSeq > last && coversRoot(g.RootIn(cp.ProjectRoot), root) {
			last = *g.LastRunSeq
		}
	}
	return last
}

// coversRoot reports whether a row whose root is gateRoot checks the
// repository at root: gateRoot is "" (it covers every write), root itself,
// or a directory root lies under, the relation openFormFalse reads.
func coversRoot(gateRoot, root string) bool {
	if gateRoot == "" || gateRoot == root {
		return true
	}
	_, in := under(slashed(root), slashed(gateRoot))
	return in
}

// storedOwesNothing is owesNothing (claims.go) over a stored row: absent,
// never run, no write it covers and none it cannot see.
func storedOwesNothing(g *CheckpointGate) bool {
	return g.State == Absent && g.LastRunSeq == nil && g.WritesSinceGreen == 0 && g.UnknownTarget == 0
}

func repoIndex(repos []RepoNotVerified, root string) int {
	for k := range repos {
		if repos[k].Root == root {
			return k
		}
	}
	return -1
}
