package main

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/hook"
)

// TestContinuity_APartReadIsSaidToThePerson (W10 M7): where a line that could
// not be read cuts the chain, a compact start tells the person, and not the
// agent, that instructions before it may be missing: after the briefing's
// mirror where there is one, and as why nothing was restored where there is
// none. A transcript read whole has no such line, and neither does a session
// the holdout draws, which is shown that it is held out and no more. Break: brief what is left as if it were all, send the line
// to the agent, or show it where no briefing would print.
func TestContinuity_APartReadIsSaidToThePerson(t *testing.T) {
	const lead = "rashomon: the plugin's consent line"
	whole := cmpAsst("a1", "u1")
	torn := whole[:len(whole)-9]
	for _, c := range []struct {
		name, middle, last string
		context, notice    bool
	}{
		{"torn", torn, cmpSecond, true, true},
		{"whole", whole, cmpSecond, true, false},
		{"tornplain", torn, "thanks", false, true},
	} {
		e, session, tr := cmp1Session(t, "part-"+c.name)
		cmpWrite(t, tr, cmpUser("u1", "", cmpFirst), c.middle, cmpUser("u2", "a1", c.last), cmpAsst("a2", "u2"))
		out := e.unreadStart(session, tr, lead)
		ctx, said := out.HookSpecificOutput.AdditionalContext, out.SystemMessage
		if strings.Contains(ctx, cmpSecond) != c.context || strings.Contains(ctx, "could not read") {
			t.Errorf("%s: the agent was sent %q", c.name, ctx)
		}
		want := "\n" + partNotice
		if !c.context {
			want = "\n" + unreadLead + "it could not read part of this session's transcript and found none in the rest."
		}
		if !strings.HasPrefix(said, lead+"\n") || strings.HasSuffix(said, want) != c.notice || strings.Contains(said, "could not read") != c.notice {
			t.Errorf("%s: the person was shown %q; want it to end with the notice: %v", c.name, said, c.notice)
		}
	}

	e := newLessonEnv(t)
	t.Setenv("AI_AGENT", "claude-code_2-1-316_harness")
	t.Setenv(hook.EnvHoldout, "on")
	held := heldOutSession(t, e.root, "sess-w10-held-")
	e.start(held)
	for _, last := range []string{cmpSecond, "thanks"} {
		tr := t.TempDir() + "/s.jsonl"
		cmpWrite(t, tr, cmpUser("u1", "", cmpFirst), torn, cmpUser("u2", "a1", last), cmpAsst("a2", "u2"))
		if out := e.unreadStart(held, tr, ""); strings.Contains(out.SystemMessage, "could not read") || out.HookSpecificOutput.AdditionalContext != "" {
			t.Errorf("held out, %q last: printed %+v", last, out)
		}
	}
}
