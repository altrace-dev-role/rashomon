package verify

import (
	"fmt"
	"reflect"
	"testing"
)

// Commit 2b's predicate (rulings 59, 88, 89 and 193; rows T53, T81 and T90):
// which repositories the stored record does not show verified, read from the
// checkpoint alone, as the box and the next session read it. Each case is a
// stored record written by hand, so each want is read off the rulings' words
// and not off the code's own relation.

const (
	nvHome = "/w/home"
	nvSib  = "/w/sib-repo"
	nvBare = "/w/bare-repo"
	nvLib  = "/w/lib"
)

// nvGate is a stored gate row: required or not, its state and reason, its
// last run and last write (0 for none) and its root ("" for the checkpoint's
// own, which the record keeps as no key).
func nvGate(gate string, required bool, state State, reason Reason, run, wrote int64, root string) CheckpointGate {
	g := CheckpointGate{Gate: gate, Required: required, State: state, Reason: reason}
	if run > 0 {
		g.LastRunSeq = seqp(run)
	}
	if wrote > 0 {
		g.LastWriteSeq = seqp(wrote)
		g.WritesSinceGreen = 1
	}
	if root != "" {
		g.ProjectRoot = strp(root)
	}
	return g
}

// nvRecord is a step-1 record of nvHome: its field holds entries (never nil,
// as Cut writes it), omitted and the marker ("" for none).
func nvRecord(gates []CheckpointGate, entries []WrittenRoot, omitted int, marker WrittenUnknown) *Checkpoint {
	cp := &Checkpoint{ProjectRoot: nvHome, Gates: gates, Written: append([]WrittenRoot{}, entries...), WrittenOmitted: omitted}
	if marker != "" {
		cp.WrittenUnknown = &marker
	}
	return cp
}

// nvCut is cp as the cut wrote it when it took gates: gates_omitted is n.
func nvCut(cp *Checkpoint, n int) *Checkpoint {
	cp.GatesOmitted = n
	return cp
}

func TestNotVerified_FormsBySource(t *testing.T) {
	cases := []struct {
		name    string
		cp      *Checkpoint
		want    []RepoNotVerified
		cut     int
		open    bool
		count   int
		atLeast bool
	}{
		{
			name: "a record written before step 1 holds no field and reads nothing new",
			cp: &Checkpoint{ProjectRoot: nvHome, Gates: []CheckpointGate{
				nvGate("pytest", true, Red, FailedExit, 9, 4, "")}},
		},
		{
			name: "a green record names none",
			cp:   nvRecord([]CheckpointGate{nvGate("pytest", true, Green, OK, 9, 4, "")}, nil, 0, ""),
		},
		{
			name:  "a required row edited after its run: the open form, edited at the row's last write",
			cp:    nvRecord([]CheckpointGate{nvGate("pytest", true, Stale, WritesAfterGreen, 3, 7, "")}, nil, 0, ""),
			want:  []RepoNotVerified{{Root: nvHome, Home: true, Form: RepoOpen, WriteSeq: 7, RunSeq: 3}},
			count: 1,
		},
		{
			name:  "a required row that never ran after an edit: the open form, no run",
			cp:    nvRecord([]CheckpointGate{nvGate("pytest", true, Absent, NeverRunAfterWrite, 0, 5, "")}, nil, 0, ""),
			want:  []RepoNotVerified{{Root: nvHome, Home: true, Form: RepoOpen, WriteSeq: 5}},
			count: 1,
		},
		{
			name:  "a failed run with an edit before it: the red form with the write",
			cp:    nvRecord([]CheckpointGate{nvGate("pytest", true, Red, FailedExit, 9, 4, "")}, nil, 0, ""),
			want:  []RepoNotVerified{{Root: nvHome, Home: true, Form: RepoRed, WriteSeq: 4, RunSeq: 9}},
			count: 1,
		},
		{
			name:  "a failed run with no write held: the red form from the run (ruling 89)",
			cp:    nvRecord([]CheckpointGate{nvGate("pytest", true, Red, FailedExit, 9, 0, "")}, nil, 0, ""),
			want:  []RepoNotVerified{{Root: nvHome, Home: true, Form: RepoRed, RunSeq: 9}},
			count: 1,
		},
		{
			name:  "an unknown run after an edit: the unknown form with the write",
			cp:    nvRecord([]CheckpointGate{nvGate("pytest", true, Unknown, OutcomeUnknown, 9, 4, "")}, nil, 0, ""),
			want:  []RepoNotVerified{{Root: nvHome, Home: true, Form: RepoUnknown, WriteSeq: 4, RunSeq: 9}},
			count: 1,
		},
		{
			name:  "a masked run with no write held: the unknown form from the run (ruling 89)",
			cp:    nvRecord([]CheckpointGate{nvGate("pytest", true, MaskedInconclusive, MaskedNoSuccessLine, 9, 0, "")}, nil, 0, ""),
			want:  []RepoNotVerified{{Root: nvHome, Home: true, Form: RepoUnknown, RunSeq: 9}},
			count: 1,
		},
		{
			name:  "a backgrounded run: the unknown form, never passed",
			cp:    nvRecord([]CheckpointGate{nvGate("pytest", true, Backgrounded, BackgroundLaunch, 9, 4, "")}, nil, 0, ""),
			want:  []RepoNotVerified{{Root: nvHome, Home: true, Form: RepoUnknown, WriteSeq: 4, RunSeq: 9}},
			count: 1,
		},
		{
			name: "two rows at one root, lint green after the stale test's write: not the open form",
			cp: nvRecord([]CheckpointGate{
				nvGate("pytest", true, Stale, WritesAfterGreen, 5, 7, ""),
				nvGate("ruff", true, Green, OK, 9, 7, ""),
			}, nil, 0, ""),
			want:  []RepoNotVerified{{Root: nvHome, Home: true, Form: RepoNotEveryPassed, WriteSeq: 7, RunSeq: 9}},
			count: 1,
		},
		{
			name: "a silent green row that ran after the write still makes the open form false",
			cp: nvRecord([]CheckpointGate{
				nvGate("pytest", true, Stale, WritesAfterGreen, 5, 7, ""),
				nvGate("make", false, Green, OK, 9, 7, ""),
			}, nil, 0, ""),
			want:  []RepoNotVerified{{Root: nvHome, Home: true, Form: RepoNotEveryPassed, WriteSeq: 7, RunSeq: 9}},
			count: 1,
		},
		{
			name: "a row that owes nothing is no repository (claims.go owesNothing; rulings 190 and 202)",
			cp:   nvRecord([]CheckpointGate{nvGate("pytest", true, Absent, EmptyRun, 0, 0, "")}, nil, 0, ""),
		},
		{
			name: "a required row with only a write it cannot name and no run: the fallback form",
			cp: func() *Checkpoint {
				g := nvGate("pytest", true, Absent, NeverRunAfterWrite, 0, 0, "")
				g.UnknownTarget = 2
				return nvRecord([]CheckpointGate{g}, nil, 0, "")
			}(),
			want:  []RepoNotVerified{{Root: nvHome, Form: RepoNotEveryPassed, Home: true}},
			count: 1,
		},
		{
			name: "a red row whose reason is red_then_writes is silent and names nothing",
			cp:   nvRecord([]CheckpointGate{nvGate("pytest", false, Red, RedThenWrites, 4, 9, "")}, nil, 0, ""),
		},
		{
			name:  "a failed run nobody owes is evidence and is named",
			cp:    nvRecord([]CheckpointGate{nvGate("mypy", false, Red, FailedExit, 9, 0, "")}, nil, 0, ""),
			want:  []RepoNotVerified{{Root: nvHome, Home: true, Form: RepoRed, RunSeq: 9}},
			count: 1,
		},
		{
			name: "T90: an earlier turn's row in another repository and the turn's own row at home",
			cp: nvRecord([]CheckpointGate{
				nvGate("pytest", true, Stale, WritesAfterGreen, 3, 12, ""),
				nvGate("python -m pytest", true, Stale, WritesAfterGreen, 5, 8, nvSib),
			}, nil, 0, ""),
			want: []RepoNotVerified{
				{Root: nvHome, Home: true, Form: RepoOpen, WriteSeq: 12, RunSeq: 3},
				{Root: nvSib, Form: RepoOpen, WriteSeq: 8, RunSeq: 5},
			},
			count: 2,
		},
		{
			name: "T53: an entry edited, one that may have changed files, and the field open",
			cp: nvRecord([]CheckpointGate{nvGate("pytest", true, Green, OK, 9, 7, "")},
				[]WrittenRoot{{Root: nvBare, LastWriteSeq: 4, Edited: true}, {Root: nvLib, LastWriteSeq: 6}}, 0, ""),
			want: []RepoNotVerified{
				{Root: nvBare, Form: RepoOpen, WriteSeq: 4},
				{Root: nvLib, Form: RepoMayHaveChanged, WriteSeq: 6},
			},
			open:  true,
			count: 2,
		},
		{
			name: "an entry with a stored run after its write is never given the open form (T81)",
			cp: nvRecord([]CheckpointGate{nvGate("pytest", false, Green, OK, 8, 0, nvBare)},
				[]WrittenRoot{{Root: nvBare, LastWriteSeq: 4, Edited: true}}, 0, ""),
			want:  []RepoNotVerified{{Root: nvBare, Form: RepoNotEveryPassed, WriteSeq: 4, RunSeq: 8}},
			open:  true,
			count: 1,
		},
		{
			name: "rows by root in row order, then the entries, each repository once",
			cp: nvRecord([]CheckpointGate{
				nvGate("pytest", true, Stale, WritesAfterGreen, 3, 7, ""),
				nvGate("python -m pytest", true, Red, FailedExit, 9, 0, nvSib),
				nvGate("ruff", true, Red, FailedExit, 8, 6, ""),
			}, []WrittenRoot{{Root: nvBare, LastWriteSeq: 4, Edited: true}, {Root: nvSib, LastWriteSeq: 2, Edited: true}}, 0, ""),
			want: []RepoNotVerified{
				{Root: nvHome, Home: true, Form: RepoRed, WriteSeq: 7, RunSeq: 8},
				{Root: nvSib, Form: RepoRed, RunSeq: 9},
				{Root: nvBare, Form: RepoOpen, WriteSeq: 4},
			},
			open:  true,
			count: 3,
		},
		{
			name:    "a cut list: the cut is counted and the count says at least nothing more",
			cp:      nvRecord(nil, []WrittenRoot{{Root: nvBare, LastWriteSeq: 4, Edited: true}}, 3, ""),
			want:    []RepoNotVerified{{Root: nvBare, Form: RepoOpen, WriteSeq: 4}},
			cut:     3,
			open:    true,
			count:   4,
			atLeast: false,
		},
		{
			name:    "the no_project marker alone: the field is open, at least one",
			cp:      nvRecord(nil, nil, 0, WrittenNoProject),
			open:    true,
			count:   1,
			atLeast: true,
		},
		{
			name:    "the incomplete marker: the field is open, at least one",
			cp:      nvRecord(nil, nil, 0, WrittenIncomplete),
			open:    true,
			count:   1,
			atLeast: true,
		},
		{
			name: "the no_consent marker holds nothing and adds no at least (ruling 88)",
			cp:   nvRecord(nil, nil, 0, WrittenNoConsent),
		},
		// The gates' cut (ruling 232 item 4(c)): the cut takes every green row
		// before any other gate, so the repositories the rows name are a floor
		// only where it left no green row.
		{
			name:    "the gates cut past every green row: the rows kept still name their repository, as at least",
			cp:      nvCut(nvRecord([]CheckpointGate{nvGate("pytest", true, Stale, WritesAfterGreen, 3, 7, "")}, nil, 0, ""), 4),
			want:    []RepoNotVerified{{Root: nvHome, Home: true, Form: RepoOpen, WriteSeq: 7, RunSeq: 3}},
			count:   1,
			atLeast: true,
		},
		{
			name: "the gates cut with a green row kept: no row but a green one was taken, so no at least",
			cp: nvCut(nvRecord([]CheckpointGate{
				nvGate("pytest", true, Stale, WritesAfterGreen, 3, 7, ""),
				nvGate("go vet", true, Green, OK, 10, 0, nvLib),
			}, nil, 0, ""), 4),
			want:  []RepoNotVerified{{Root: nvHome, Home: true, Form: RepoOpen, WriteSeq: 7, RunSeq: 3}},
			count: 1,
		},
		{
			name:    "the gates cut and a repository only the written field names: at least, the entry counted",
			cp:      nvCut(nvRecord(nil, []WrittenRoot{{Root: nvBare, LastWriteSeq: 4, Edited: true}}, 0, ""), 2),
			want:    []RepoNotVerified{{Root: nvBare, Form: RepoOpen, WriteSeq: 4}},
			open:    true,
			count:   1,
			atLeast: true,
		},
		{
			name:    "the gates cut by one row, none kept green: the floor starts at a cut of one",
			cp:      nvCut(nvRecord([]CheckpointGate{nvGate("pytest", true, Stale, WritesAfterGreen, 3, 7, "")}, nil, 0, ""), 1),
			want:    []RepoNotVerified{{Root: nvHome, Home: true, Form: RepoOpen, WriteSeq: 7, RunSeq: 3}},
			count:   1,
			atLeast: true,
		},
		{
			name: "the gates cut on a record written before step 1: it holds no field and reads nothing new",
			cp:   &Checkpoint{ProjectRoot: nvHome, GatesOmitted: 5},
		},
		{
			name: "record scope v4: every root is none, the home one",
			cp: func() *Checkpoint {
				cp := nvRecord([]CheckpointGate{nvGate("pytest", true, Red, FailedExit, 9, 4, "")}, nil, 0, WrittenNoConsent)
				cp.ProjectRoot = ""
				return cp
			}(),
			want:  []RepoNotVerified{{Root: "", Home: true, Form: RepoRed, WriteSeq: 4, RunSeq: 9}},
			count: 1,
		},
		{
			name:  "an entry at the checkpoint's own root is the home repository",
			cp:    nvRecord(nil, []WrittenRoot{{Root: nvHome, LastWriteSeq: 4, Edited: true}}, 0, ""),
			want:  []RepoNotVerified{{Root: nvHome, Home: true, Form: RepoOpen, WriteSeq: 4}},
			open:  true,
			count: 1,
		},
		{
			name: "a row whose key names the home root is the same repository as a row with no key",
			cp: nvRecord([]CheckpointGate{
				nvGate("pytest", true, Stale, WritesAfterGreen, 3, 7, ""),
				nvGate("ruff", true, Red, FailedExit, 5, 0, nvHome),
			}, nil, 0, ""),
			want:  []RepoNotVerified{{Root: nvHome, Home: true, Form: RepoOpen, WriteSeq: 7, RunSeq: 5}},
			count: 1,
		},
		{
			name: "a row at a directory above an entry covers it: its run after the write is read (T81)",
			cp: nvRecord([]CheckpointGate{nvGate("pytest", false, Green, OK, 8, 0, "/w")},
				[]WrittenRoot{{Root: nvSib, LastWriteSeq: 4, Edited: true}}, 0, ""),
			want:  []RepoNotVerified{{Root: nvSib, Form: RepoNotEveryPassed, WriteSeq: 4, RunSeq: 8}},
			open:  true,
			count: 1,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := NotVerifiedOf(c.cp)
			if !reflect.DeepEqual(got.Repos, c.want) && !(len(got.Repos) == 0 && len(c.want) == 0) {
				t.Errorf("repos:\n got  %+v\n want %+v", got.Repos, c.want)
			}
			if got.Cut != c.cut || got.Open != c.open {
				t.Errorf("cut %d open %v, want cut %d open %v", got.Cut, got.Open, c.cut, c.open)
			}
			if n, least := got.Count(); n != c.count || least != c.atLeast {
				t.Errorf("count %d at least %v, want %d %v", n, least, c.count, c.atLeast)
			}
		})
	}
}

// TestNotVerified_FieldOpenMirrorsTheLiveField: Open over the stored field is
// writtenSet.open over the live one, for each marker and shape, so the box
// and the flag read the field one way.
func TestNotVerified_FieldOpenMirrorsTheLiveField(t *testing.T) {
	for _, m := range []WrittenUnknown{"", WrittenNoConsent, WrittenOversize, WrittenNoProject, WrittenIncomplete} {
		for _, roots := range [][]WrittenRoot{nil, {{Root: nvBare, LastWriteSeq: 4, Edited: true}}} {
			for _, omitted := range []int{0, 2} {
				live := writtenSet{roots: roots, omitted: omitted, unknown: m}
				got := NotVerifiedOf(nvRecord(nil, roots, omitted, m)).Open
				if got != live.open() {
					t.Errorf("marker %q roots %d omitted %d: Open %v, live open %v", m, len(roots), omitted, got, live.open())
				}
			}
		}
	}
}

// nvOpenFormFalse lists each repository NotVerifiedOf gives the open form
// ("edited at call N; no check ran there after it") where a stored row whose
// root holds that repository's (or covers every write) ran after the write.
// The relation is openFormFalse's (written_test.go), the director's pin,
// widened from the field's entries to every repository the box names.
func nvOpenFormFalse(cp Checkpoint) []string {
	var bad []string
	for _, r := range NotVerifiedOf(&cp).Repos {
		if r.Form != RepoOpen {
			continue
		}
		for i := range cp.Gates {
			g := &cp.Gates[i]
			root := g.RootIn(cp.ProjectRoot)
			_, in := under(slashed(r.Root), slashed(root))
			if g.LastRunSeq != nil && *g.LastRunSeq > r.WriteSeq && (root == "" || root == r.Root || in) {
				bad = append(bad, fmt.Sprintf("%s: row %s ran at %d after the write at %d", r.Root, g.Gate,
					*g.LastRunSeq, r.WriteSeq))
			}
		}
	}
	return bad
}
