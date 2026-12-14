package verify

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// Step 1's pins (the written field and the flag repaired in what it reads):
// the director's (7:33 PM 12-02 item 2), the manager's (7:07 PM 12-02, every
// root a stored call key) and the partition over writes (the director's 7:10
// PM 12-02 item 3), run on every fixture of this file by s1Pins.

// s1Placed is runOf with call i placed in project proj[i]; "" leaves the
// call's project unset.
func s1Placed(t *testing.T, proj []string, calls ...call) *store.Run {
	t.Helper()
	if len(proj) != len(calls) {
		t.Fatalf("s1Placed: %d projects for %d calls", len(proj), len(calls))
	}
	r := runOf(t, calls...)
	for i := range proj {
		if proj[i] != "" {
			p := proj[i]
			r.Declarations[i].Project = &p
		}
	}
	return r
}

// inLoc is gateCall in a location of its own, so each repository's runs are a
// family of their own (familyKey is the location and the runner).
func inLoc(c call, loc string) call {
	c.loc = loc
	return c
}

// s1Stop is the Stop at r's last seq through EvaluateStop, the live Stop's
// and the replay's one path, with pins (nil for none). It also returns the
// same steps taken one by one (evaluate, pinRequired, settle), for the
// classified writes the partition pin reads, and fails where the two
// snapshots' field or flag differ: one value for every reader (R8).
func s1Stop(t *testing.T, r *store.Run, pins map[string]bool) (Snapshot, *classified) {
	t.Helper()
	pt := dgPoint(lastSeqOf(r))
	v := EvaluateStop(r, nil, nil, pt, time.Time{}, StopInput{Key: dgKey, Required: pins})
	var c classified
	snap := evaluate(r, nil, nil, dgKey, nil, "", pt, time.Time{}, &c)
	pinRequired(&snap, pins)
	if projects, wrote := turnProjects(r, "", pt.Seq), turnWrote(r, "", pt.Seq); resettle(&snap, pins != nil, projects, wrote) {
		settle(&snap, r, &c, projects, wrote)
	}
	if fmt.Sprint(snap.written) != fmt.Sprint(v.Snap.written) || snap.RecordGreen != v.Snap.RecordGreen {
		t.Fatalf("EvaluateStop's field %+v flag %v, the steps' %+v flag %v", v.Snap.written, v.Snap.RecordGreen,
			snap.written, snap.RecordGreen)
	}
	return v.Snap, &c
}

// gateAtRoot is the name of snap's gate whose root is root.
func gateAtRoot(t *testing.T, snap Snapshot, root string) string {
	t.Helper()
	for i := range snap.Gates {
		if snap.Gates[i].root == root {
			return snap.Gates[i].Gate
		}
	}
	t.Fatalf("no gate at root %q: %+v", root, snap.Gates)
	return ""
}

// openFormFalse lists each entry of cp's field that a stored gate row's run
// follows: a row whose root holds the entry's root (or covers every write)
// and whose last run is after the entry's last uncovered write. The open
// form, "edited at call N; no check ran there after it", is false of such an
// entry (the director's pin, 7:33 PM 12-02 item 2). It reads the stored
// record alone, as the box and the next session do.
func openFormFalse(cp Checkpoint) []string {
	var bad []string
	for _, e := range cp.Written {
		for i := range cp.Gates {
			g := &cp.Gates[i]
			root := g.RootIn(cp.ProjectRoot)
			_, in := under(slashed(e.Root), slashed(root))
			if g.LastRunSeq != nil && *g.LastRunSeq > e.LastWriteSeq && (root == "" || root == e.Root || in) {
				bad = append(bad, fmt.Sprintf("%s: row %s ran at %d after the write at %d", e.Root, g.Gate,
					*g.LastRunSeq, e.LastWriteSeq))
			}
		}
	}
	return bad
}

// s1Pins runs the pins over r's Stop snapshot and its checkpoint: the
// director's, its widening to every repository the box names (commit 2b),
// the manager's and the partition.
func s1Pins(t *testing.T, r *store.Run, snap Snapshot, c *classified) Checkpoint {
	t.Helper()
	cp := Cut(snap, time.Time{})
	if bad := openFormFalse(cp); len(bad) > 0 {
		t.Errorf("director's pin: the open form would be false: %v", bad)
	}
	if bad := nvOpenFormFalse(cp); len(bad) > 0 {
		t.Errorf("the box's pin: the open form would be false: %v", bad)
	}
	// The manager's pin: every root is a project key a call row at or before
	// the point keeps (ruling 40: nothing is found by a new read of the disk).
	for _, e := range cp.Written {
		if !slices.ContainsFunc(r.Declarations, func(d store.Declaration) bool {
			return d.Seq <= snap.Point.Seq && d.Project != nil && *d.Project == e.Root
		}) {
			t.Errorf("manager's pin: root %q is no call row's project key at or before %d", e.Root, snap.Point.Seq)
		}
	}
	// The partition over writes: each counted write is covered by a counting
	// row or lies in an entry where entryRoot puts it (its call's project, or for
	// an absolute path the deepest session key it lies under), and no write
	// covered by a counting row is an entry's last. A write placed under no
	// key is in no entry (ruling 40). It reads entryRoot, covers and gateRole, so
	// it checks the field against them; the director's and the manager's pins
	// and each test's own want are the independent reads.
	var roots []string
	owed := owedRoots(snap.Gates)
	for i := range snap.Gates {
		if gateRole(&snap.Gates[i], owed).counts() {
			roots = append(roots, snap.Gates[i].root)
		}
	}
	last := map[string]int64{}
	for _, e := range cp.Written {
		last[e.Root] = e.LastWriteSeq
	}
	cut := cp.WrittenOmitted > 0
	keys := sessionKeys(r, snap.Point.Seq)
	for i := range c.writes {
		w := &c.writes[i]
		if w.Path == nil || !Relevant(w.Class) || w.Seq > snap.Point.Seq {
			continue
		}
		p := w.project()
		if p == nil || *p == noProject {
			continue
		}
		root, ok := entryRoot(*w.Path, *p, keys)
		covered := coveredByRows(roots, w)
		switch {
		case !ok:
		case covered && last[root] == w.Seq:
			t.Errorf("partition: write %d is covered by a counting row and is the last write of the entry at %q", w.Seq, root)
		case !covered && !cut && (last[root] == 0 || last[root] < w.Seq):
			t.Errorf("partition: write %d at %q is covered by no counting row and lies in no entry (%+v)", w.Seq, root, cp.Written)
		}
	}
	return cp
}

// Run 15's scenario (qa's print, my 7:28 PM 12-02 item 6), the director's
// pin's known positive: turn 2 edits the sibling and its own check runs
// there after the edit and fails, a row that is not required. The row
// counts as evidence (the director's 7:33 PM 12-02 item 1), covers the
// write, and holds the flag false; the field holds no entry, so the open
// form never prints for that write. The control is the false entry the pin
// exists to catch, the one a role that left the row silent would make.
func TestS1_Run15_AFailedRowNotRequiredCountsAndTheOpenFormNeverPrints(t *testing.T) {
	r := s1Placed(t, []string{"/home", "/home", "/sib", "/sib"},
		edit(1, "a.go"), inLoc(gateCall(2, "go-test", store.ExecOK), "d:home"),
		edit(3, "b.go"), inLoc(gateCall(4, "go-test", store.ExecFailed), "d:sib"))
	snap0, _ := s1Stop(t, r, nil)
	pins := map[string]bool{gateAtRoot(t, snap0, "/home"): true, gateAtRoot(t, snap0, "/sib"): false}
	snap, c := s1Stop(t, r, pins)
	var sib *GateState
	for i := range snap.Gates {
		if snap.Gates[i].root == "/sib" {
			sib = &snap.Gates[i]
		}
	}
	if sib == nil || sib.Required || sib.State != Red || sib.Reason == RedThenWrites {
		t.Fatalf("the sibling row %+v; want one, not required, red with a failed reason: the fixture is not run 15's", sib)
	}
	// Not fatal: under a role that reads this row as silent, the pins below
	// must fail on their own, since the flag is false either way.
	if got := gateRole(sib, owedRoots(snap.Gates)); got != RoleEvidence {
		t.Errorf("the sibling row's role is %d, want evidence (%d)", got, RoleEvidence)
	}
	if g, _ := recordGreen(snap.Gates, recordFindings(&snap)); !g {
		t.Fatalf("today's rule reads the flag false already; the fixture does not hold run 15's green")
	}
	if snap.RecordGreen {
		t.Errorf("flag green over a failed row that counts")
	}
	cp := s1Pins(t, r, snap, c)
	if len(cp.Written) != 0 || cp.WrittenOmitted != 0 || cp.WrittenUnknown != nil || cp.RecordGreen {
		t.Errorf("stored field %+v omitted %d unknown %v flag %v; want no entry, no marker, not green",
			cp.Written, cp.WrittenOmitted, cp.WrittenUnknown, cp.RecordGreen)
	}
	control := cp
	control.Written = []WrittenRoot{{Root: "/sib", LastWriteSeq: r.Declarations[2].Seq, Edited: true}}
	if bad := openFormFalse(control); len(bad) != 1 {
		t.Errorf("control: the pin passes the false entry of a silent row (%v): it proves nothing", bad)
	}
}

// Case A (my 7:03 PM 12-02, rows): a check that is not required passes in
// lib, then lib is edited and nothing runs there. The row went stale and
// says nothing, the write lies in an entry, lib reads open and the flag is
// false. The open form is true: the row's run is before the write.
func TestS1_CaseA_AStaleRowNotRequiredLeavesAnOpenEntry(t *testing.T) {
	r := s1Placed(t, []string{"/home", "/home", "/lib", "/lib"},
		edit(1, "a.go"), inLoc(gateCall(2, "go-test", store.ExecOK), "d:home"),
		inLoc(gateCall(3, "go-test", store.ExecOK), "d:lib"), edit(4, "b.go"))
	snap0, _ := s1Stop(t, r, nil)
	snap, c := s1Stop(t, r, map[string]bool{gateAtRoot(t, snap0, "/home"): true, gateAtRoot(t, snap0, "/lib"): false})
	cp := s1Pins(t, r, snap, c)
	want := []WrittenRoot{{Root: "/lib", LastWriteSeq: r.Declarations[3].Seq, Edited: true}}
	if !slices.Equal(cp.Written, want) || cp.WrittenUnknown != nil || cp.RecordGreen {
		t.Errorf("stored field %+v unknown %v flag %v; want %+v, no marker, not green", cp.Written, cp.WrittenUnknown,
			cp.RecordGreen, want)
	}
}

// Case B: turn 1 edits lib and lib's check passes after it; turn 2 edits
// home and home's check passes. "Counting" is read without the turn clause
// (the director's 7:10 PM 12-02 item 1), so lib's green row covers its write
// and no reader says lib is open: no entry, and the flag is green.
func TestS1_CaseB_AnEarlierTurnsGreenRowCoversItsWrite(t *testing.T) {
	r := inTurns(s1Placed(t, []string{"/lib", "/lib", "/home", "/home"},
		edit(1, "b.go"), inLoc(gateCall(2, "go-test", store.ExecOK), "d:lib"),
		edit(3, "a.go"), inLoc(gateCall(4, "go-test", store.ExecOK), "d:home")), "p1", "p1", "p2", "p2")
	snap, c := s1Stop(t, r, nil)
	cp := s1Pins(t, r, snap, c)
	if len(cp.Written) != 0 || cp.WrittenUnknown != nil || !cp.RecordGreen {
		t.Errorf("stored field %+v unknown %v flag %v; want no entry, no marker, green", cp.Written, cp.WrittenUnknown,
			cp.RecordGreen)
	}
}

// A write the hook proved in no project (a scratch file outside every
// repository: a null project beside a cwd) makes no entry and no marker and
// leaves the flag as it is (my 7:28 PM 12-02 item 4).
func TestS1_AWriteProvedInNoProjectMakesNoEntryAndNoMarker(t *testing.T) {
	r := s1Placed(t, []string{"", "/a", "/a"},
		call{seq: 1, tool: "Write", class: shape.VerbWrite, outcome: store.ExecOK, paths: []string{"/tmp/scratch.go"}},
		edit(2, "a.go"), inLoc(gateCall(3, "go-test", store.ExecOK), "d:a"))
	r.Declarations[0].CWD = ptr("/tmp")
	snap, c := s1Stop(t, r, nil)
	if p := projectOf(&r.Declarations[0]); p == nil || *p != noProject {
		t.Fatalf("the fixture's scratch write is not proved in no project: %v", p)
	}
	cp := s1Pins(t, r, snap, c)
	if len(cp.Written) != 0 || cp.WrittenUnknown != nil || !cp.RecordGreen {
		t.Errorf("stored field %+v unknown %v flag %v; want no entry, no marker, green", cp.Written, cp.WrittenUnknown,
			cp.RecordGreen)
	}
}

// Row T50's shape: a shell line keyed to home, after home's check passed,
// writes a file by an absolute path under no key of the session. Ruling 40:
// such a write changes no line and no flag, so no entry, no marker, green.
// The control is ruling 40's other case (T46 case 1): the same write under
// a key a call of the session was keyed to is placed there and named, and
// the entry is the sibling's, never the shell line's own key.
func TestS1_AnAbsoluteWriteUnderNoKeyOfTheSessionMakesNoEntry(t *testing.T) {
	for _, c := range []struct {
		name, path string
		sibling    bool
	}{
		{"under-no-key", "/scratch-area/notes.txt", false},
		{"under-a-sibling-key", "/lib/notes.txt", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := s1Placed(t, []string{"/lib", "/home", "/home", "/home"},
				call{seq: 1, tool: "Read", class: shape.VerbRead, outcome: store.ExecOK},
				edit(2, "a.go"), inLoc(gateCall(3, "go-test", store.ExecOK), "d:home"), bashWrite(4, c.path))
			snap, cl := s1Stop(t, r, nil)
			at := slices.IndexFunc(cl.writes, func(w write) bool {
				p := w.project()
				return w.Path != nil && *w.Path == c.path && p != nil && *p == "/home"
			})
			if at < 0 {
				t.Fatalf("the fixture's shell write is not %q kept absolute and keyed to home: %+v", c.path, cl.writes)
			}
			cp := s1Pins(t, r, snap, cl)
			var want []WrittenRoot
			if c.sibling {
				want = []WrittenRoot{{Root: "/lib", LastWriteSeq: cl.writes[at].Seq, Edited: true}}
			}
			if !slices.Equal(cp.Written, want) || cp.WrittenUnknown != nil || cp.RecordGreen != !c.sibling {
				t.Errorf("stored field %+v unknown %v flag %v; want %+v, no marker, green %v", cp.Written,
					cp.WrittenUnknown, cp.RecordGreen, want, !c.sibling)
			}
		})
	}
}

// gateOfKind is the name of snap's one gate of kind kind.
func gateOfKind(t *testing.T, snap Snapshot, kind string) string {
	t.Helper()
	var names []string
	for i := range snap.Gates {
		if snap.Gates[i].Kind == kind {
			names = append(names, snap.Gates[i].Gate)
		}
	}
	if len(names) != 1 {
		t.Fatalf("gates of kind %s: %v, want one: %+v", kind, names, snap.Gates)
	}
	return names[0]
}

// A masked run of a check nobody owes is its repository's state only where
// nothing owed stands there (the director's rule 3, 3:46 PM 12-02; ruling
// 17's end state; row T45 with the history established, verified by ruling
// 37). Beside a required go test that passed at home after the edit, a lint
// whose status the line hid says nothing: no entry, and the flag is green,
// as before step 1. The same lint in lib, where no row is required, counts
// and holds the flag false (ruling 89's "lib" form, a counting row unknown).
func TestS1_AMaskedRowNobodyOwesCountsOnlyWhereNothingOwedStands(t *testing.T) {
	for _, c := range []struct {
		name, lintRoot string
		role           Role
		green          bool
	}{
		{"beside-an-owed-row", "/home", RoleSilent, true},
		// home's required row covers a write in a project under it (covers),
		// so something owed stands there too (owedAt).
		{"under-an-owed-root", "/home/sub", RoleSilent, true},
		{"where-nothing-is-owed", "/lib", RoleEvidence, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			lint := call{seq: 3, tool: "Bash", prog: "tool", class: shape.VerbExecute, runner: "lint-a",
				kind: shape.RunnerLint, masked: shape.MaskedBuild, outcome: store.ExecOK,
				loc: "d:" + strings.TrimPrefix(c.lintRoot, "/")}
			r := s1Placed(t, []string{"/home", "/home", c.lintRoot},
				edit(1, "a.go"), inLoc(gateCall(2, "go-test", store.ExecOK), "d:home"), lint)
			snap0, _ := s1Stop(t, r, nil)
			testGate, lintGate := gateOfKind(t, snap0, "test"), gateOfKind(t, snap0, shape.RunnerLint)
			snap, cl := s1Stop(t, r, map[string]bool{testGate: true, lintGate: false})
			var lg *GateState
			for i := range snap.Gates {
				if snap.Gates[i].Gate == lintGate {
					lg = &snap.Gates[i]
				}
			}
			if lg == nil || lg.Required || lg.State != MaskedInconclusive || lg.root != c.lintRoot {
				t.Fatalf("the lint row %+v; want one at %s, not required, masked: the fixture is not T45's", lg, c.lintRoot)
			}
			if g, _ := recordGreen(snap.Gates, recordFindings(&snap)); !g {
				t.Fatalf("the rule before step 1 reads the flag false; the fixture does not hold T45's green")
			}
			if got := gateRole(lg, owedRoots(snap.Gates)); got != c.role {
				t.Errorf("the lint row's role is %d, want %d", got, c.role)
			}
			cp := s1Pins(t, r, snap, cl)
			if len(cp.Written) != 0 || cp.WrittenOmitted != 0 || cp.WrittenUnknown != nil || cp.RecordGreen != c.green {
				t.Errorf("stored field %+v omitted %d unknown %v flag %v; want no entry, no marker, green %v",
					cp.Written, cp.WrittenOmitted, cp.WrittenUnknown, cp.RecordGreen, c.green)
			}
		})
	}
}

// The markers, one per cause (my 7:03 PM 12-02 item 8, ruling 120's v4
// condition): no_consent where v4 withholds the key, covered or not, and
// the flag then follows today's rule; no_project where the record does not
// say a write's project and no row counts, which holds the flag; incomplete
// where the recording was, which holds it too.
func TestS1_TheMarkerNamesWhyARootMayBeMissing(t *testing.T) {
	word := func(cp Checkpoint) string {
		if cp.WrittenUnknown == nil {
			return ""
		}
		return string(*cp.WrittenUnknown)
	}
	t.Run("no_consent", func(t *testing.T) {
		r := runOf(t, edit(1, "a.go"), gateCall(2, "go-test", store.ExecOK))
		for i := range r.Declarations {
			r.Declarations[i].ProjectWithheld = ptr("no_consent")
		}
		snap, c := s1Stop(t, r, nil)
		cp := s1Pins(t, r, snap, c)
		if word(cp) != "no_consent" || len(cp.Written) != 0 || !cp.RecordGreen {
			t.Errorf("marker %q field %+v flag %v; want no_consent, no entry, green by today's rule", word(cp), cp.Written,
				cp.RecordGreen)
		}
	})
	t.Run("no_project", func(t *testing.T) {
		r := runOf(t, edit(1, "a.go"))
		snap, c := s1Stop(t, r, nil)
		cp := s1Pins(t, r, snap, c)
		if word(cp) != "no_project" || len(cp.Written) != 0 || cp.RecordGreen {
			t.Errorf("marker %q field %+v flag %v; want no_project, no entry, not green", word(cp), cp.Written, cp.RecordGreen)
		}
	})
	t.Run("incomplete", func(t *testing.T) {
		r := s1Placed(t, []string{"/a", "/a"}, edit(1, "a.go"), inLoc(gateCall(2, "go-test", store.ExecOK), "d:a"))
		r.Skipped = 1
		snap, _ := s1Stop(t, r, nil)
		cp := Cut(snap, time.Time{})
		if word(cp) != "incomplete" || len(cp.Written) != 0 || cp.RecordGreen {
			t.Errorf("marker %q field %+v flag %v; want incomplete, no entry, not green", word(cp), cp.Written, cp.RecordGreen)
		}
	})
}

// The bound (my 7:03 PM 12-02 item 3): 17 roots, each with a write no row
// covers, whose escaped roots fill the byte budget at 16. The 16 with the
// earliest first write are kept, in order of last write, one is counted
// omitted, the flag is false, and the record fits its budget, or comes back
// whole with Truncated set.
func TestS1_SixteenEntriesAtTheByteBudget(t *testing.T) {
	const n = writtenMaxEntries + 1
	name := func(i int) string {
		s := fmt.Sprintf("/r%02d/", i)
		return s + strings.Repeat("x", writtenMaxRootBytes/writtenMaxEntries-2-len(s))
	}
	var proj []string
	var calls []call
	for i := range n {
		proj = append(proj, name(i))
		calls = append(calls, edit(int64(i+1), "a.go"))
	}
	r := s1Placed(t, proj, calls...)
	snap, c := s1Stop(t, r, nil)
	cp := s1Pins(t, r, snap, c)
	bytes := 0
	for _, e := range cp.Written {
		bytes += escapedLen(e.Root)
	}
	if len(cp.Written) != writtenMaxEntries || cp.WrittenOmitted != 1 || bytes != writtenMaxRootBytes || cp.RecordGreen {
		t.Fatalf("%d entries of %d bytes, %d omitted, flag %v; want %d of %d, 1 omitted, not green", len(cp.Written), bytes,
			cp.WrittenOmitted, cp.RecordGreen, writtenMaxEntries, writtenMaxRootBytes)
	}
	for i, e := range cp.Written {
		if e.Root != name(i) || e.LastWriteSeq != r.Declarations[i].Seq {
			t.Fatalf("entry %d is %q at %d; want the earliest kept in order of last write", i, e.Root, e.LastWriteSeq)
		}
	}
	if written(t, cp) > CheckpointMaxBytes && !cp.Truncated {
		t.Errorf("the record is %d bytes, over the budget, and not flagged", written(t, cp))
	}
}

// TestFilesEdited_AWriteUnderNoKeyIsNoFileEdited is row T50 under ruling 40
// on the line's count: a named write that lies under no project key of the
// session, a shell line's redirect into /tmp among them, makes no written
// entry (entryRoot), so it is no file the line counts (FilesEdited) on any
// row that counts by it: the red row and its kin since T91 (rulings 199 item
// 4 and 201 item 2) and S1's row (ruling 185 item 4). The line counts every
// file the turn edited in every repository (the owner's item (mm)); a file
// in none is not one. Before the fix acceptance FF1's "make integration >
// /tmp/integ.log ..." read "1 file edited; make failed in this turn (call
// 1)" on the 2a-ii scratch tree (s5-w6b), where 2a printed no count. Each
// case asserts its row first. The control, an edit in a second repository
// a call was placed in, counts on both trees.
// Break: count every uncovered named write in countIn's outside again.
func TestFilesEdited_AWriteUnderNoKeyIsNoFileEdited(t *testing.T) {
	at := func(c call, root string) call { return inLoc(c, "d:"+strings.TrimPrefix(root, "/")) }
	cases := []struct {
		name   string
		proj   []string
		calls  []call
		row    Row
		edited int
	}{
		{"a redirect into /tmp beside a red at home", []string{"/home", "/home"},
			[]call{bashWrite(1, "/tmp/integ.log"), at(gateCall(2, "go-test", store.ExecFailed), "/home")}, RowRed, 0},
		{"S1: an edit in lib and a write into /tmp, home passing", []string{"/lib", "/home", "/home"},
			[]call{edit(1, "b.go"), bashWrite(2, "/tmp/integ.log"), at(gateCall(3, "go-test", store.ExecOK), "/home")}, RowUnverified, 1},
		{"control: an edit in lib beside a red at home", []string{"/lib", "/home"},
			[]call{edit(1, "b.go"), at(gateCall(2, "go-test", store.ExecFailed), "/home")}, RowRed, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ids := make([]string, len(c.calls))
			for i := range ids {
				ids[i] = "p1"
			}
			r := inTurns(s1Placed(t, c.proj, c.calls...), ids...)
			v := EvaluateStop(r, nil, nil, dgPoint(lastSeqOf(r)), time.Time{}, StopInput{Key: dgKey, Root: "/home", PromptID: "p1"})
			t.Logf("MEASURE FE %q row %s files edited %d (PathsWritten %d)", c.name, v.Summary.Row, v.Turn.FilesEdited(), v.Turn.PathsWritten)
			if v.Summary.Row != c.row {
				t.Fatalf("premise: row %s, want %s", v.Summary.Row, c.row)
			}
			if got := v.Turn.FilesEdited(); got != c.edited {
				t.Errorf("FilesEdited %d, want %d (PathsWritten %d)", got, c.edited, v.Turn.PathsWritten)
			}
		})
	}
}
