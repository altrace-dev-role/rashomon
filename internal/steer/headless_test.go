package steer

import "testing"

// TestHeadless_AnUnattendedNoteIsSentUnderTheOptIn: with the opt-in, a note in
// a session nobody watches reaches the agent, and its line still says that
// nobody was there. Break: leave ED-9's clamp in front of the opt-in, or log
// the session as attended.
func TestHeadless_AnUnattendedNoteIsSentUnderTheOptIn(t *testing.T) {
	ctx := routerContext(t)
	ctx.Attendance, ctx.Headless = AttendanceUnattended, true
	out := Route(ctx, []Finding{regressionNote(t, "go test", 5, "a", LevelNudge)})
	if out.AdditionalContext == "" || out.SystemMessage == "" {
		t.Errorf("Output = %+v, want the note and its mirror", out)
	}
	l := lastLines(t, ctx, 1)[0]
	if l.State != LineStateDelivered || l.SuppressedBy != nil || l.Attendance != AttendanceUnattended {
		t.Errorf("state %q, suppressed_by %v, attendance %q; want a delivered line, unattended", l.State, l.SuppressedBy, l.Attendance)
	}
}

// TestHeadless_AStopContinuesUnderTheOptIn: the continue follows the note. The
// Stop's channel is opened for the test: the compiled table opens it on no
// version, and the opt-in does not change that.
func TestHeadless_AStopContinuesUnderTheOptIn(t *testing.T) {
	stop := func(t *testing.T) (*Context, []Finding) {
		t.Helper()
		ctx := routerContext(t)
		ctx.Event, ctx.ContinueAtStop = EventStop, true
		ctx.Attendance, ctx.Headless = AttendanceUnattended, true
		f := regressionNote(t, "go test", 5, "a", LevelStop)
		f.StopForm = StopFormStopContinue
		return ctx, []Finding{f}
	}
	ctx, found := stop(t)
	if out := Route(ctx, found); out.StopContinue != "" {
		t.Errorf("no floor for Stop: Output = %+v, want no continue", out)
	}
	openStop(t, "2.1.280")
	ctx, found = stop(t)
	if out := Route(ctx, found); out.StopContinue == "" {
		t.Errorf("Output = %+v, want the turn continued", out)
	}
	ctx, found = stop(t)
	ctx.StopHookActive = true
	if out := Route(ctx, found); out.StopContinue != "" {
		t.Errorf("a turn already continued: Output = %+v, want no second continue", out)
	}
}

// TestHeadless_TheOptInLiftsNoOtherClamp: each other reason a note is kept
// from the agent still holds with the opt-in set. Break: read the opt-in
// anywhere but at ED-9's clamp.
func TestHeadless_TheOptInLiftsNoOtherClamp(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*Context)
		want SuppressedBy
	}{
		{"no consent", func(c *Context) { c.Consent = false }, SuppressedByConsentMissing},
		{"steer off", func(c *Context) { c.SteerOff = true }, SuppressedBySteerOff},
		{"a config that does not read", func(c *Context) { c.SteerOff, c.ConfigUnreadable = true, true }, SuppressedByConfigUnreadable},
		{"no verified mirror", func(c *Context) { c.Client.MirrorInBand = false }, SuppressedByUnverifiedChannel},
		{"a version below the floor", func(c *Context) { c.Client.Version = "2.1.279" }, SuppressedByUnverifiedChannel},
		{"a subagent's call", func(c *Context) { c.AgentID, c.Client.Subagent = "a1", true }, SuppressedByUnverifiedChannel},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := routerContext(t)
			ctx.Attendance, ctx.Headless = AttendanceUnattended, true
			tc.edit(ctx)
			if out := Route(ctx, []Finding{regressionNote(t, "go test", 5, "a", LevelNudge)}); out.AdditionalContext != "" {
				t.Errorf("the agent was told %q, want nothing", out.AdditionalContext)
			}
			if l := lastLines(t, ctx, 1)[0]; l.SuppressedBy == nil || *l.SuppressedBy != tc.want {
				t.Errorf("suppressed_by %v, want %q", l.SuppressedBy, tc.want)
			}
		})
	}
}
