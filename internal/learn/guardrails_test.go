package learn

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

// TestNonInferiority_AZeroHoldoutMeanIsMeasured: a ratio row whose holdout
// mean is zero has no quotient, and both arms were measured all the same.
// Treated sessions that spend anything rose from nothing, past every margin:
// the row is breached with a harm of +Inf and no bound inside the margin.
// Where the treated mean is zero too nothing rose, and the row is met. Only an
// arm with no session is "not measured". Break: answer not-ok for a holdout
// mean of zero (harmOf), and the rise reads "not measured" and flags nothing.
func TestNonInferiority_AZeroHoldoutMeanIsMeasured(t *testing.T) {
	idle := func(i, j int, s *Session) { s.Calls, s.WallMS, s.Tokens = 0, 0, 0 }
	ratios := []string{"wall time per turn", "tokens per session", "tool calls per turn"}
	of := func(gs []Guard, name string) Guard {
		return gs[slices.IndexFunc(gs, func(g Guard) bool { return g.Name == name })]
	}
	hold := armRows("g", ArmHoldout, 12, idle)
	rose := append(slices.Clone(hold), armRows("g", ArmTreated, 12, same)...)
	gs := Guards(rose)
	for _, name := range ratios {
		g := of(gs, name)
		if g.Status != GuardBreached || !math.IsInf(g.Harm, 1) || g.Holdout != 0 || g.Treated <= 0 || g.HoldoutN != 120 || g.TreatedN != 120 {
			t.Errorf("a rise from nothing: %s is %+v, want breached with harm +Inf", name, g)
		}
		if g.Interval.OK && g.Interval.Hi <= g.Margin {
			t.Errorf("a rise from nothing: %s has a bound inside its margin: %+v", name, g.Interval)
		}
	}
	if got := status(gs, "task completion"); got != GuardMet {
		t.Errorf("completion beside it: %s, want met", got)
	}
	// One treated session in ten spends anything: still a rise from nothing.
	few := append(slices.Clone(hold), armRows("g", ArmTreated, 12, func(i, j int, s *Session) {
		if j > 0 {
			idle(i, j, s)
		}
	})...)
	if g := of(Guards(few), "tool calls per turn"); g.Status != GuardBreached || !math.IsInf(g.Harm, 1) {
		t.Errorf("one session in ten rose from nothing: %+v, want breached", g)
	}
	// The pattern is flagged where its effect is positive, as for any breach.
	good := armRows("g", ArmTreated, 12, func(i, j int, s *Session) { s.Good = true })
	if p := PatternOf("g", append(slices.Clone(hold), good...)); !p.Flag || !slices.Equal(p.Broken, ratios) {
		t.Errorf("a pattern that works and rose from nothing: flag %t, broken %q, want %q", p.Flag, p.Broken, ratios)
	}
	for _, name := range ratios {
		g := of(Guards(append(slices.Clone(hold), armRows("g", ArmTreated, 12, idle)...)), name)
		if g.Status != GuardMet || g.Harm != 0 {
			t.Errorf("nothing in either arm: %s is %s with harm %v, want met and 0", name, g.Status, g.Harm)
		}
	}
	// Controls: an arm with no session is not measured, and nor is a row no
	// session recorded (a transcript whose usage was not read).
	if g := of(Guards(hold), "tool calls per turn"); g.Status != GuardNone || g.TreatedN != 0 {
		t.Errorf("no treated session: %+v, want not measured", g)
	}
	unread := armRows("g", ArmTreated, 12, func(i, j int, s *Session) { s.Tokens = -1 })
	if g := of(Guards(append(slices.Clone(hold), unread...)), "tokens per session"); g.Status != GuardNone {
		t.Errorf("no treated session's tokens were read: %+v, want not measured", g)
	}
}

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
	if got := status(gs, "tool calls per turn"); got != GuardMet {
		t.Errorf("+10%% calls is the margin itself: %s, want met, not breached", got)
	}
}

// 44 calls a turn over 40 computes to a harm a float's last place past 0.10,
// which guardTolerance reads as the margin; the tolerance is no second
// margin, so the least rise the rows can hold past +10% is breached still.
// Break: compare the harm to the margin with no tolerance, and the row at
// the margin is breached; widen the tolerance to a part in a thousand, and
// the row past it is met.
func TestNonInferiority_AHarmAtTheMarginIsNotPastItAndOnePastItIs(t *testing.T) {
	calls := func(n int) Guard {
		hold := armRows("g", ArmHoldout, 12, func(i, j int, s *Session) { s.Calls = 40000 })
		rose := armRows("g", ArmTreated, 12, func(i, j int, s *Session) { s.Calls = n })
		gs := Guards(append(hold, rose...))
		return gs[slices.IndexFunc(gs, func(g Guard) bool { return g.Name == "tool calls per turn" })]
	}
	at := calls(44000)
	if at.Status != GuardMet || math.Abs(at.Harm-0.10) > guardTolerance {
		t.Errorf("a harm that is the margin: %+v, want met", at)
	}
	if at.Harm <= at.Margin {
		t.Logf("the harm computed to %v, not past the margin's own float: the tolerance was not what held it", at.Harm)
	}
	if past := calls(44001); past.Status != GuardBreached {
		t.Errorf("a harm of %v, past the margin by more than the tolerance: %s, want breached", past.Harm, past.Status)
	}
}
