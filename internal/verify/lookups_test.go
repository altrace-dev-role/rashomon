package verify

import (
	"fmt"
	"maps"
	"math/rand"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestL7_CallOwnersIsWithCallsOverEveryDeclaration: the call of each execution
// is the one withCalls names over a window of every declaration, past the
// point, for a call with no id, an execution with no seq or no declaration and
// two declarations with one id alike, and it is built once at a point.
func TestL7_CallOwnersIsWithCallsOverEveryDeclaration(t *testing.T) {
	r := rand.New(rand.NewSource(4))
	owned := 0
	for range 300 {
		run := &store.Run{}
		seq := int64(0)
		for range r.Intn(14) {
			seq++
			id := fmt.Sprintf("toolu_%d", r.Intn(8))
			if r.Intn(8) == 0 {
				id = ""
			}
			if r.Intn(2) == 0 {
				run.Declarations = append(run.Declarations, store.Declaration{Seq: seq, ToolUseID: id})
				continue
			}
			x := store.Execution{ToolUseID: id}
			if r.Intn(6) != 0 {
				x.Seq = ptr(seq)
			}
			run.Executions = append(run.Executions, x)
		}
		at := int64(r.Intn(15))
		all := map[int64]bool{}
		for i := range run.Declarations {
			all[run.Declarations[i].Seq] = true
		}
		want := withCalls(run, all, at)
		var c classified
		got := c.callOwners(run, at)
		if !maps.Equal(got, want) {
			t.Fatalf("the calls at %d are %v, want %v", at, got, want)
		}
		owned += len(got)
		if n := testing.AllocsPerRun(5, func() { c.callOwners(run, at) }); n != 0 {
			t.Fatalf("a second ask at one point made %v allocations, want none", n)
		}
		if past := c.callOwners(run, at+1); !maps.Equal(past, ownersOf(run, at+1)) {
			t.Fatalf("asked at %d after %d: %v", at+1, at, past)
		}
	}
	if owned == 0 {
		t.Error("no random run has an execution with a call")
	}
}

// TestL7_PicksIsTheEvaluationsOwn: evaluate hands its executions on, and a
// classification it did not fill picks them once.
func TestL7_PicksIsTheEvaluationsOwn(t *testing.T) {
	r := benchEvalRun(t, 30)
	var c, bare classified
	evaluate(r, nil, nil, nil, nil, "", Point{Kind: PointStop, Seq: 60, SessionID: "s1"}, cpAt, &c)
	if c.picked == nil || !maps.Equal(c.picked, pickExecutions(r)) {
		t.Errorf("evaluate handed on %d executions, want the run's %d", len(c.picked), len(r.Executions))
	}
	for name, cl := range map[string]*classified{"evaluate's": &c, "a bare one's": &bare} {
		cl.picks(r)
		if n := testing.AllocsPerRun(5, func() { cl.picks(r) }); n != 0 {
			t.Errorf("%s second ask made %v allocations, want none", name, n)
		}
	}
}
