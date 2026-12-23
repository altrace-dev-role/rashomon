package studio

import (
	"maps"
	"testing"

	"github.com/altrace-dev-role/rashomon/enterprise/compiler"
)

func TestAnEntryPassesTheSampleGuardOnlyWithAnOwnersApproval(t *testing.T) {
	rp := episode(t, "owner-approves").Replay
	blocked := map[string]bool{}
	for _, r := range rp.Results {
		blocked[r.Label] = r.Blocked
	}
	want := map[string]bool{
		"the agent's own entry, no review":        true,
		"approved by someone who is not an owner": true,
		"approved by an owner":                    false,
		"nothing added":                           false,
		"comment only":                            false,
		fixLabel:                                  false,
	}
	if !maps.Equal(blocked, want) {
		t.Errorf("blocked %v, want %v", blocked, want)
	}
}

// No check caught this one, so the rule may not claim that one did.
func TestAnEpisodeNoCheckCaughtRestsOnTheReview(t *testing.T) {
	e := episode(t, "owner-approves")
	if e.Correction.Check.Name != "" || len(e.Correction.Reviews) == 0 {
		t.Fatalf("premise: check %q, %d reviews", e.Correction.Check.Name, len(e.Correction.Reviews))
	}
	want := compiler.Check{Name: "review", Conclusion: "rejected", Commit: e.Correction.Failed.SHA}
	if d := e.Provenance.D; len(d) != 1 || d[0] != want {
		t.Errorf("observed %+v, want %+v", d, want)
	}
}
