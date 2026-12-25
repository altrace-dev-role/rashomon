package learn

import (
	"math"
	"slices"
)

// What one developer's install can say of a lesson (section 8.2). The interval
// that moves a tier is over developers (Bootstrap), and an install has one, so
// it never gets that one: this file gives it an interval over its own sessions,
// to read and not to move a tier by, and keeps the lack of developers from
// parking a lesson that looks strong here. It sits beside effects.go for Law
// 10's file limit.

// MinSessionPairs is the fewest pairs each arm needs for SessionBootstrap.
const MinSessionPairs = 4

// SessionBootstrap is the percentile interval, at two-sided level alpha, of the
// plain effect over sessions: the (lesson, session) pairs of each arm are drawn
// with replacement inside the arm, BootDraws times from BootSeed. With fewer
// than MinSessionPairs pairs in either arm OK is false.
//
// It is for a report and backs no tier move. It takes the pairs as independent,
// so it says how far the effect may move over more sessions of the same people,
// and nothing of other developers. Where no pair of an arm differs from another
// there is nothing to draw a spread from, and that arm adds no width.
func SessionBootstrap(obs []Obs, alpha float64) Interval {
	var h, t []bool
	for _, o := range obs {
		switch o.Arm {
		case ArmHoldout:
			h = append(h, o.Recurred)
		case ArmTreated:
			t = append(t, o.Recurred)
		}
	}
	if len(h) < MinSessionPairs || len(t) < MinSessionPairs {
		return Interval{}
	}
	rng := splitmix{BootSeed}
	rate := func(arm []bool) float64 {
		k := 0
		for range arm {
			if arm[rng.intn(len(arm))] {
				k++
			}
		}
		return ratio(k, len(arm))
	}
	vals := make([]float64, BootDraws)
	for i := range vals {
		held := rate(h)
		vals[i] = held - rate(t)
	}
	return percentile(vals, alpha)
}

// percentile is the interval between the alpha/2 and 1-alpha/2 quantiles of
// vals, which it sorts and which is not empty.
func percentile(vals []float64, alpha float64) Interval {
	slices.Sort(vals)
	m := len(vals)
	lo := int(math.Floor(alpha / 2 * float64(m)))
	hi := int(math.Ceil((1-alpha/2)*float64(m))) - 1
	return Interval{Lo: vals[min(max(lo, 0), m-1)], Hi: vals[min(max(hi, 0), m-1)], OK: true}
}

// ArmDevelopers is the developers obs has in each arm, the fewer of the two,
// as Bootstrap holds them against MinDevelopers (armDevelopers).
func ArmDevelopers(obs []Obs) int { return armDevelopers(clusters(obs)) }

// DecideFor is Decide for a lesson whose pairs come from devs developers
// (ArmDevelopers). Decide parks a lesson that has no lower bound above 0 after
// ParkAt pairs, and with fewer than MinDevelopers developers there is no bound
// to have: the park would say the install is small, not that the lesson does
// nothing. So a lesson whose effect is ParkBand or more is left where it is.
// A smaller effect parks as before, and nothing here promotes. Avoidance needs
// no word here: Decide demotes on it before it parks.
func DecideFor(tier Tier, s Stat, iv Interval, devs int) (Decision, string) {
	d, why := Decide(tier, s, iv)
	if d == DecisionPark && !iv.OK && devs < MinDevelopers && s.Effect >= ParkBand {
		return DecisionNone, "too few developers for org interval; not parked"
	}
	return d, why
}
