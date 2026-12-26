package hook

import (
	"testing"

	"github.com/altrace-ai/rashomon/internal/harness"
	"github.com/altrace-ai/rashomon/internal/steer"
)

// TestStopContinue_StopContextAsksForTheContinue: the Stop's Route context is
// for the prompt whose turn ends, asks for the continue, and carries the
// payload's stop_hook_active, which the router clamps the second one on.
// Break: drop either field, and a Stop never continues or never stops.
func TestStopContinue_StopContextAsksForTheContinue(t *testing.T) {
	st := mustOpen(t)
	env := promptEnv(harness.ClaudeCode, harness.SurfaceCLI, false)
	for _, active := range []bool{false, true} {
		ctx := StopContextAt(st, nil, StopCall{SessionID: "s", PromptID: "p", CWD: "/repo", Project: "/key", PermissionMode: "default", HookActive: active}, env)
		if ctx.Event != steer.EventStop || ctx.SessionID != "s" || ctx.PromptID == nil || *ctx.PromptID != "p" || ctx.Project != "/key" {
			t.Errorf("context = event %q, session %q, prompt %v, project %q; want Stop, s, p, /key", ctx.Event, ctx.SessionID, ctx.PromptID, ctx.Project)
		}
		if !ctx.ContinueAtStop || ctx.StopHookActive != active {
			t.Errorf("continue at stop %v, hook active %v; want true, %v", ctx.ContinueAtStop, ctx.StopHookActive, active)
		}
	}
}

// TestStopContinue_AStopAttendsAsAPostDoes: the person's line is the mirror of
// what the agent is told, so a Stop with no reader for it is unattended: under
// CI and from an SDK program. A person's session under dontAsk has its reader.
func TestStopContinue_AStopAttendsAsAPostDoes(t *testing.T) {
	st := mustOpen(t)
	for _, c := range []struct {
		name    string
		surface harness.Surface
		ci      bool
		mode    string
		want    steer.Attendance
	}{
		{"a person's session", harness.SurfaceCLI, false, "default", steer.AttendanceAttended},
		{"CI", harness.SurfaceCLI, true, "default", steer.AttendanceUnattended},
		{"dontAsk", harness.SurfaceCLI, false, "dontAsk", steer.AttendanceAttended},
		{"dontAsk under CI", harness.SurfaceCLI, true, "dontAsk", steer.AttendanceUnattended},
		{"an SDK program", harness.SurfaceSDK, false, "default", steer.AttendanceUnattended},
		{"dontAsk in an SDK program", harness.SurfaceSDK, false, "dontAsk", steer.AttendanceUnattended},
	} {
		env := promptEnv(harness.ClaudeCode, c.surface, c.ci)
		if got := StopContextAt(st, nil, StopCall{SessionID: "s", PromptID: "p", CWD: "/repo", PermissionMode: c.mode}, env).Attendance; got != c.want {
			t.Errorf("%s: attendance %q, want %q", c.name, got, c.want)
		}
	}
}
