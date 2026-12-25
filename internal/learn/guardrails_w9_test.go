package learn

import (
	"slices"
	"testing"
)

// TestW9_AnArmOfTooFewDevelopersIsUnclear: a guardrail is met only where each
// arm has MinDevelopers developers of its own. Twelve developers against one,
// or against one fewer than the floor, give an interval that is there and
// inside every margin, and the row still reads unclear, whichever arm is the
// small one. At the floor the same sessions are met. Break: drop
// armDevelopers from GuardOf, and an arm of one developer reads met.
func TestW9_AnArmOfTooFewDevelopersIsUnclear(t *testing.T) {
	for _, small := range []string{ArmTreated, ArmHoldout} {
		large := ArmHoldout
		if small == ArmHoldout {
			large = ArmTreated
		}
		for _, c := range []struct {
			developers int
			want       string
		}{{1, GuardUnclear}, {MinDevelopers - 1, GuardUnclear}, {MinDevelopers, GuardMet}} {
			rows := slices.Concat(armRows("g", large, 12, same), armRows("g", small, c.developers, same))
			for _, g := range Guards(rows) {
				if !g.Interval.OK || g.Interval.Hi > g.Margin {
					t.Fatalf("premise: %s with %d %s developers has interval %+v, want one inside the margin %v",
						g.Name, c.developers, small, g.Interval, g.Margin)
				}
				if g.Status != c.want {
					t.Errorf("%s with %d %s developers against 12 is %s, want %s", g.Name, c.developers, small, g.Status, c.want)
				}
			}
		}
	}
}
