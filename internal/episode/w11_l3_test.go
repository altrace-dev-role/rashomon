package episode

import (
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// TestW11_AnInterruptFollowsTheMainCallNotASubagents (W11-A2-L3): a subagent's
// call between the main agent's call and the person's interrupt must not take
// the blame for the correction. Break: set lastMain on sidechain calls too.
func TestW11_AnInterruptFollowsTheMainCallNotASubagents(t *testing.T) {
	t0 := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	steps := []trace.Step{
		{Kind: trace.Call, At: t0, Cwd: "/w", Session: "s1",
			Call: &trace.CallStep{ID: "m1", Class: trace.ActExec, Command: "go test ./..."}},
		{Kind: trace.Result, At: t0.Add(time.Second), Cwd: "/w", Session: "s1",
			Result: &trace.ResultStep{CallID: "m1"}},
		{Kind: trace.Call, At: t0.Add(2 * time.Second), Cwd: "/w", Session: "s1", Sidechain: true,
			Call: &trace.CallStep{ID: "sub1", Class: trace.ActExec, Command: "npm test"}},
		{Kind: trace.Result, At: t0.Add(3 * time.Second), Cwd: "/w", Session: "s1", Sidechain: true,
			Result: &trace.ResultStep{CallID: "sub1"}},
		{Kind: trace.Said, At: t0.Add(4 * time.Second), Cwd: "/w", Session: "s1",
			Origin: trace.OriginPerson, Signal: trace.SignalInterrupt},
	}
	eps := Detect(steps, Options{Root: "/w"})
	if len(eps) != 1 || eps[0].Key.Act.Program != "go" {
		t.Fatalf("got %+v; want 1 interrupt on main call 'go', not subagent 'npm'", eps)
	}
}
