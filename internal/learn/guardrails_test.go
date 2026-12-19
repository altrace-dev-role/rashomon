package learn

import (
	"fmt"
	"slices"
	"testing"
)

// arm is one arm's sessions over d developers of one repository, ten per
// developer. The mutate func sets session j of developer i, so a planted
// regression has a known answer.
func armRows(group, arm string, d int, set func(i, j int, s *Session)) []Session {
	var out []Session
	for i := range d {
		for j := range 10 {
			s := Session{Group: group, Arm: arm, Developer: fmt.Sprintf("dev%d", i), Repo: "r",
				Completed: true, Turns: 4, Calls: 40, WallMS: 40000, Tokens: 100000}
			set(i, j, &s)
			out = append(out, s)
		}
	}
	return out
}

func same(i, j int, s *Session) {}

func status(gs []Guard, name string) string {
	for _, g := range gs {
		if g.Name == name {
			return g.Status
		}
	}
	return "absent"
}

// A planted completion drop of 20 points (two in ten per developer) breaks
// the -5 point margin; the same sessions with no drop meet every guardrail.
func TestNonInferiority_PlantedCompletionDropIsBreachedAndNullIsMet(t *testing.T) {
	hold := armRows("g", ArmHoldout, 12, same)
	drop := armRows("g", ArmTreated, 12, func(i, j int, s *Session) { s.Completed = j >= 2 })
	gs := Guards(append(slices.Clone(hold), drop...))
	if g := gs[0]; g.Status != GuardBreached || g.Harm < 0.199 || g.Harm > 0.201 {
		t.Errorf("planted drop: %+v, want breached with harm 0.20", g)
	}
	null := Guards(append(slices.Clone(hold), armRows("g", ArmTreated, 12, same)...))
	for _, g := range null {
		if g.Status != GuardMet || g.Harm != 0 {
			t.Errorf("planted null: %s is %s with harm %v, want met and 0", g.Name, g.Status, g.Harm)
		}
	}
}

// The ratio rows read the treated mean over the holdout mean: 12% more time
// per turn breaks +10%, 8% more does not, though its bound is not inside.
func TestNonInferiority_RatioMarginsOnTimeTokensAndCalls(t *testing.T) {
	hold := armRows("g", ArmHoldout, 12, same)
	slow := armRows("g", ArmTreated, 12, func(i, j int, s *Session) {
		s.WallMS, s.Tokens, s.Calls = 44800, 108000, 44
	})
	gs := Guards(append(slices.Clone(hold), slow...))
	if got := status(gs, "wall time per turn"); got != GuardBreached {
		t.Errorf("+12%% time: %s, want breached", got)
	}
	if got := status(gs, "tokens per session"); got != GuardMet {
		t.Errorf("+8%% tokens with no spread: %s, want met", got)
	}
	if got := status(gs, "tool calls per turn"); got != GuardBreached {
		t.Errorf("+10%% calls is the margin itself: %s, want met, not breached", got)
	}
}
