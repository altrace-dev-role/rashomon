package verify

import (
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

var makeTest = &InferredGate{Argv: []string{"make", "test"}}

// TestVS4a_AnInferredTargetNobodyRanYieldsToTheRunnerThatPassed (card D7): the
// Makefile names make test, and the session ran go test, pytest or node --test
// green after its last edit: the turn is verified by that run, and the target
// is shown and not owed. So too where make was not found. Every control keeps
// the target owed: a target that ran and failed, a runner that failed or
// passed before the last edit, another delegate, and a target an earlier
// session ran. Break: yield to a stale run, or over a target's own failure.
func TestVS4a_AnInferredTargetNobodyRanYieldsToTheRunnerThatPassed(t *testing.T) {
	const makeSeq = 2
	made := func(exit int) *call {
		c := gateCall(makeSeq, "make-test", store.ExecFailed)
		c.exit = exit
		return &c
	}
	for _, c := range []struct {
		name, line string
		outcome    string
		target     *call
		editAfter  bool
		learned    bool
		yields     bool
	}{
		{"go test", "go test ./...", store.ExecOK, nil, false, false, true},
		{"pytest", "pytest -q", store.ExecOK, nil, false, false, true},
		{"node --test", "node --test", store.ExecOK, nil, false, false, true},
		{"make was not found", "go test ./...", store.ExecOK, made(127), false, false, true},
		{"control: the target failed", "go test ./...", store.ExecOK, made(2), false, false, false},
		{"control: the runner failed", "go test ./...", store.ExecFailed, nil, false, false, false},
		{"control: an edit after the pass", "go test ./...", store.ExecOK, nil, true, false, false},
		{"control: another delegate", "npm test", store.ExecOK, nil, false, false, false},
		{"control: an earlier session ran the target", "go test ./...", store.ExecOK, nil, false, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			calls := []call{edit(1, "pkg/a.go")}
			if c.target != nil {
				calls = append(calls, *c.target)
			}
			calls = append(calls, gateCall(3, "native", c.outcome))
			if c.editAfter {
				calls = append(calls, edit(4, "pkg/b.go"))
			}
			r := runOf(t, calls...)
			if c.target != nil {
				named(t, r, makeSeq, "make test")
			}
			named(t, r, 3, c.line)
			ranIn(r, "/repo", "")
			var idx *ProjectIndex
			if c.learned {
				g, _, ok := inferredGate(makeTest, dgKey, "/repo")
				if !ok {
					t.Fatal("premise: make test is a gate")
				}
				idx = &ProjectIndex{ProjectKey: "/repo"}
				for words := range g.words {
					now := time.Time{}.UnixMilli()
					idx.Entries = append(idx.Entries, IndexEntry{Family: words + "@" + g.location, Kind: kindTest, Sessions: 1, FirstSeen: now, LastSeen: now})
				}
			}
			v := giStop(r, idx, makeTest)
			g, ok := gateNamed(v.Snap.Gates, InferredGateID)
			if !ok || g.Required == c.yields {
				t.Fatalf("rows %+v, want %s owed %t", v.Snap.Gates, InferredGateID, !c.yields)
			}
			if got := v.Summary.Row == RowVerified; got != c.yields {
				t.Errorf("row %s, want verified %t", v.Summary.Row, c.yields)
			}
		})
	}
}
