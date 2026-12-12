package verify

import (
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// Row T45 (ruling 17, ruling 238 item 7): on a store that has learned nothing
// (no index, or one that requires no family yet) D38's prior reads every
// learned gate as required. Ruling 17 says "owed is declared, inferred or
// established and nothing else; other evidence counts when it failed with no
// write after it, or where nothing owed stands in its repository". So the
// prior stands where nothing owed stands at a row's root, as before, and is
// taken back where a declared or an inferred gate is owed there
// (retractPrior). Flag, line, claims and the ledger all read Required, so one
// value serves them, and a replay reads the Required the checkpoint pinned.

// t45Stop is the Stop view over r at seq 10, its calls in prompt p1, under
// dgKey with sp and inf as the case sets them. It names no project key, so
// idx is read as given and never observed: an aged index stays aged.
func t45Stop(r *store.Run, idx *ProjectIndex, sp *spec.Compiled, inf *InferredGate) StopView {
	return EvaluateStop(inPrompt(r, "p1"), idx, sp, dgPoint(10), time.Time{}, StopInput{PromptID: "p1", Key: dgKey, Inferred: inf})
}

// t45Vet is the learned go-vet row of snap.
func t45Vet(t *testing.T, snap Snapshot) GateState {
	t.Helper()
	for _, g := range snap.Gates {
		if g.Source == sourceLearned && strings.Contains(g.Family, "go-vet") {
			return g
		}
	}
	t.Fatalf("no learned go-vet row in %+v", snap.Gates)
	return GateState{}
}

// t45Histories are the two new stores: no index, and an index whose one
// family aged out of the window, which requires nothing at the point. Each
// call makes a new index, so no case reads another's.
func t45Histories() []struct {
	name string
	idx  func() *ProjectIndex
} {
	return []struct {
		name string
		idx  func() *ProjectIndex
	}{
		{"no index", func() *ProjectIndex { return nil }},
		{"an index that requires no family", func() *ProjectIndex {
			aged := time.Time{}.UnixMilli() - RequiredWindowMS - 1
			return &ProjectIndex{ProjectKey: "k", Entries: []IndexEntry{
				{Family: "r:go-test@d:repo", Kind: "test", Sessions: RequiredSessions, LastSession: "s0", FirstSeen: aged, LastSeen: aged},
			}}
		}},
	}
}

// TestT45_WhereSomethingIsOwedANewStoreReadsALearnedRowAsEvidence: the
// project's inferred test command, or a trusted declared one, is owed, and a
// learned go-vet ran beside it. The vet is evidence, not owed: it is not
// required, so a pass of it is no obligation, a pass an edit made stale holds
// nothing (role, ruling 17) and a failed run still holds the flag false. At
// the base the prior reads the vet as required in every case.
// Break: drop the step after withDeclared, or read owed over the rows that
// hold the prior.
func TestT45_WhereSomethingIsOwedANewStoreReadsALearnedRowAsEvidence(t *testing.T) {
	cases := []struct {
		name  string
		build func(t *testing.T) (*store.Run, *spec.Compiled, *InferredGate)
		state State
		flag  bool
	}{
		{"the inferred command passed and the vet passed: the vet is not required", func(t *testing.T) (*store.Run, *spec.Compiled, *InferredGate) {
			r := runOf(t, edit(1, "pkg/a.go"), gateCall(2, "go-test", store.ExecOK), gateCall(3, "go-vet", store.ExecOK))
			named(t, r, 2, "go test -count=1 ./pkg/...")
			ranIn(r, "/repo", "")
			return r, nil, goTestAll
		}, Green, true},
		{"the vet passed, an edit followed and the inferred command passed: the stale vet holds nothing", func(t *testing.T) (*store.Run, *spec.Compiled, *InferredGate) {
			r := runOf(t, gateCall(1, "go-vet", store.ExecOK), edit(2, "pkg/a.go"), gateCall(3, "go-test", store.ExecOK))
			named(t, r, 3, "go test -count=1 ./pkg/...")
			ranIn(r, "/repo", "")
			return r, nil, goTestAll
		}, Stale, true},
		{"the inferred command passed and the vet failed: a failed run still holds the flag", func(t *testing.T) (*store.Run, *spec.Compiled, *InferredGate) {
			r := runOf(t, edit(1, "pkg/a.go"), gateCall(2, "go-test", store.ExecOK), gateCall(3, "go-vet", store.ExecFailed))
			named(t, r, 2, "go test -count=1 ./pkg/...")
			ranIn(r, "/repo", "")
			return r, nil, goTestAll
		}, Red, false},
		{"a trusted declared gate is owed and passed, the vet passed: the vet is not required", func(t *testing.T) (*store.Run, *spec.Compiled, *InferredGate) {
			r := runOf(t, edit(1, "pkg/a.go"), gateCall(2, "go-test", store.ExecOK), gateCall(3, "go-vet", store.ExecOK))
			recorded(t, r, 2, "go test ./...")
			ranIn(r, "/repo", "")
			return r, dgSpec(spec.Trusted, dgGate("unit", "go", "test", "./...")), nil
		}, Green, true},
	}
	for _, h := range t45Histories() {
		for _, c := range cases {
			t.Run(h.name+": "+c.name, func(t *testing.T) {
				r, sp, inf := c.build(t)
				v := t45Stop(r, h.idx(), sp, inf)
				owedRows := 0
				for _, g := range v.Snap.Gates {
					if g.Required {
						owedRows++
					}
				}
				vet := t45Vet(t, v.Snap)
				if vet.Required || vet.State != c.state {
					t.Errorf("vet row %+v, want not required and %s (rows %+v)", vet, c.state, v.Snap.Gates)
				}
				if owedRows != 1 {
					t.Errorf("%d required rows, want the one owed gate alone (rows %+v)", owedRows, v.Snap.Gates)
				}
				if v.Snap.RecordGreen != c.flag {
					t.Errorf("RecordGreen %t, want %t (rows %+v)", v.Snap.RecordGreen, c.flag, v.Snap.Gates)
				}
			})
		}
	}
}

// TestT45_Control_WhereNothingIsOwedANewStoreKeepsTheFailClosedPrior: the
// controls of the card, green at the base by design. With nothing owed at the
// root every learned row stays required as D38 reads it, so a lone pass, a
// fail beside a pass and a stale pass beside a pass keep their flag and their
// line (ruling 238 item 7; the director's ruling of 11:47 AM 12-10: a pass an
// edit made stale is the product's core catch, a new store keeps it). The
// pending inferred command is no owed row until it joins (card HANDOVER1), so
// a lone lint pass beside it reads as it does with no inferred command at
// all. Break: take the prior back where nothing is owed.
func TestT45_Control_WhereNothingIsOwedANewStoreKeepsTheFailClosedPrior(t *testing.T) {
	pending := &InferredGate{Argv: []string{"go", "test", "./..."}, Pending: true}
	cases := []struct {
		name  string
		build func(t *testing.T) *store.Run
		inf   *InferredGate
		rows  int
		flag  bool
	}{
		{"a lone pass is required and stores true", func(t *testing.T) *store.Run {
			return runOf(t, edit(1, "pkg/a.go"), gateCall(2, "go-test", store.ExecOK))
		}, nil, 1, true},
		{"a fail beside a pass stores false and both stay required", func(t *testing.T) *store.Run {
			return runOf(t, edit(1, "pkg/a.go"), gateCall(2, "go-test", store.ExecOK), gateCall(3, "go-vet", store.ExecFailed))
		}, nil, 2, false},
		{"a stale pass beside a pass stores false and both stay required", func(t *testing.T) *store.Run {
			return runOf(t, edit(1, "pkg/a.go"), gateCall(2, "go-vet", store.ExecOK), edit(3, "pkg/a.go"), gateCall(4, "go-test", store.ExecOK))
		}, nil, 2, false},
		{"a pending inferred command nobody ran leaves a lone lint pass as it was", func(t *testing.T) *store.Run {
			return runOf(t, edit(1, "pkg/a.go"), gateCall(2, "go-vet", store.ExecOK))
		}, pending, 1, true},
	}
	for _, h := range t45Histories() {
		for _, c := range cases {
			t.Run(h.name+": "+c.name, func(t *testing.T) {
				v := t45Stop(inRepo(t, c.build), h.idx(), nil, c.inf)
				if len(v.Snap.Gates) != c.rows {
					t.Fatalf("%d rows, want %d: %+v", len(v.Snap.Gates), c.rows, v.Snap.Gates)
				}
				for _, g := range v.Snap.Gates {
					if !g.Required {
						t.Errorf("row %+v is not required, want the prior", g)
					}
				}
				if v.Snap.RecordGreen != c.flag {
					t.Errorf("RecordGreen %t, want %t (rows %+v)", v.Snap.RecordGreen, c.flag, v.Snap.Gates)
				}
				if c.inf == nil {
					return
				}
				// The same record with no inferred command reads the same turn.
				twin := t45Stop(inRepo(t, c.build), h.idx(), nil, nil)
				if twin.Summary.Row != v.Summary.Row || twin.Snap.RecordGreen != v.Snap.RecordGreen {
					t.Errorf("row %s, flag %t, want the twin's %s, %t", v.Summary.Row, v.Snap.RecordGreen, twin.Summary.Row, twin.Snap.RecordGreen)
				}
			})
		}
	}
}

// TestT45_Control_ARowBelowTheOwedRootIsAnotherProjectsAndStaysRequired: the
// Stop is at /repo, the inferred test command is owed there and passed, and a
// learned go-vet passed in /repo/pkg, a directory below the owed root. The vet
// is another project's row (otherRoot), required whatever the index holds
// (ruling 190 item 2), and the owed row stands at its root (owedAt reads a
// directory the root lies under), so only otherRoot keeps it required. It is
// nested on purpose: a sibling beside /repo cannot tell the break apart, since
// nothing owed stands there. Green at the base. Break: drop otherRoot from the
// rows that hold the prior.
func TestT45_Control_ARowBelowTheOwedRootIsAnotherProjectsAndStaysRequired(t *testing.T) {
	const below = "/repo/pkg"
	for _, h := range t45Histories() {
		t.Run(h.name, func(t *testing.T) {
			r := runOf(t, edit(1, "pkg/a.go"), gateCall(2, "go-vet", store.ExecOK), gateCall(3, "go-test", store.ExecOK))
			named(t, r, 3, "go test -count=1 ./pkg/...")
			ranIn(r, "/repo", "")
			placeIn(r, 1, below)
			v := t45Stop(r, h.idx(), nil, goTestAll)
			vet := t45Vet(t, v.Snap)
			owed, ok := gateNamed(v.Snap.Gates, InferredGateID)
			if !ok || !owed.Required || vet.root != below || v.Snap.ProjectRoot != "/repo" {
				t.Fatalf("premise: the Stop at %q, the inferred row %+v (found %t), the vet at %q (rows %+v)",
					v.Snap.ProjectRoot, owed, ok, vet.root, v.Snap.Gates)
			}
			if !vet.Required {
				t.Errorf("vet row %+v is not required, want another project's row kept (rows %+v)", vet, v.Snap.Gates)
			}
		})
	}
}

// TestT45_Control_ARequiredRowOfAnotherRepositoryTakesNothingBackAtHome: the
// Stop is at /repo, a learned go-test passed there with nothing declared or
// inferred, and a learned go-vet passed in /lib, a sibling. The vet is another
// project's row, required (ruling 190), but it is not owed at /repo: owedAt
// reads a root that is "", the row's own, or one the row lies under, and /lib
// is none. So the go-test keeps the prior it had, and a repository's
// obligation takes nothing back from another's (ruling 17: "where nothing owed
// stands in its repository"). Green at the base. Break: read an owed row as
// standing at every root.
func TestT45_Control_ARequiredRowOfAnotherRepositoryTakesNothingBackAtHome(t *testing.T) {
	for _, h := range t45Histories() {
		t.Run(h.name, func(t *testing.T) {
			r := runOf(t, edit(1, "pkg/a.go"), gateCall(2, "go-vet", store.ExecOK), gateCall(3, "go-test", store.ExecOK))
			ranIn(r, "/repo", "")
			placeIn(r, 1, "/lib")
			v := t45Stop(r, h.idx(), nil, nil)
			if len(v.Snap.Gates) != 2 || v.Snap.ProjectRoot != "/repo" {
				t.Fatalf("premise: %d rows, the Stop at %q, want 2 at /repo: %+v", len(v.Snap.Gates), v.Snap.ProjectRoot, v.Snap.Gates)
			}
			for _, g := range v.Snap.Gates {
				if !g.Required {
					t.Errorf("row %+v is not required, want the prior kept (rows %+v)", g, v.Snap.Gates)
				}
			}
		})
	}
}

// TestT45_Control_AnEstablishedStoreKeepsItsRequiredLearnedRowBesideAnOwedGate:
// the index requires the project's go-vet (D38: the project has learned), and
// a trusted declared gate is owed beside it, both passed. The vet is required
// because the index says so, not because of the prior, so nothing is taken
// back: the step runs only where nothing is established. Green at the base.
// Break: run the step on a store that has learned.
func TestT45_Control_AnEstablishedStoreKeepsItsRequiredLearnedRowBesideAnOwedGate(t *testing.T) {
	nowMS := time.Time{}.UnixMilli()
	idx := &ProjectIndex{ProjectKey: "k", Entries: []IndexEntry{
		{Family: "r:go-vet@" + shape.CWDDigest(dgKey, "/repo"), Kind: "test", Sessions: RequiredSessions, LastSession: "s0", FirstSeen: nowMS, LastSeen: nowMS},
	}}
	r := runOf(t, edit(1, "pkg/a.go"), gateCall(2, "go-test", store.ExecOK), gateCall(3, "go-vet", store.ExecOK))
	recorded(t, r, 2, "go test ./...")
	ranIn(r, "/repo", "")
	v := t45Stop(r, idx, dgSpec(spec.Trusted, dgGate("unit", "go", "test", "./...")), nil)
	vet := t45Vet(t, v.Snap)
	owed, ok := gateNamed(v.Snap.Gates, "spec:unit")
	if !indexLearned(idx, nowMS) || !ok || !owed.Required {
		t.Fatalf("premise: learned %t, the declared row %+v (found %t, rows %+v)", indexLearned(idx, nowMS), owed, ok, v.Snap.Gates)
	}
	if !vet.Required {
		t.Errorf("vet row %+v is not required, want the index's word kept (rows %+v)", vet, v.Snap.Gates)
	}
}

// inRepo is a new run of build, its calls run in the project /repo.
func inRepo(t *testing.T, build func(t *testing.T) *store.Run) *store.Run {
	t.Helper()
	r := build(t)
	ranIn(r, "/repo", "")
	return r
}

// placeIn moves the i-th call of r into dir: its project, and the location it
// started in, as ranIn sets them for the project's own.
func placeIn(r *store.Run, i int, dir string) {
	r.Declarations[i].Project = &dir
	r.Declarations[i].CWDDigest = shape.CWDDigest(dgKey, dir)
}
