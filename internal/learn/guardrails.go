package learn

import "math"

// The guardrails of LEARNING.md section 11: per session, treatment against
// holdout, a lesson or note pattern must not make the session worse than the
// margin of each row. They are pure functions of per-session rows; nothing
// here reads or writes a file.

// GuardAlpha is the two-sided level of a guardrail's interval, so its upper
// bound is the one-sided 97.5% bound a non-inferiority claim rests on.
const GuardAlpha = 0.05

// guardTolerance is how far past its margin a harm or its upper bound may
// read and still be at it. A harm is a quotient or a difference of means, so
// one that is the margin itself rarely computes to the margin's own float:
// 44 calls a turn over 40 is +10% and computes to 0.10000000000000009, which
// read as past a margin of 0.10. No harm the table measures is this small.
const guardTolerance = 1e-9

// Guardrail statuses.
const (
	// GuardMet: the harm's upper bound is inside the margin, and each arm
	// has MinDevelopers developers.
	GuardMet = "met"
	// GuardBreached: the harm's point estimate is beyond the margin.
	GuardBreached = "breached"
	// GuardUnclear: not beyond the margin as estimated, but the interval
	// does not show it inside (or there is none).
	GuardUnclear = "unclear"
	// GuardNone: an arm has no session that recorded the measure.
	GuardNone = "not measured"
)

// Session is one session of one group (a lesson, or a note pattern) in one
// arm. Good says the pair went the way the group aims: the note's named
// target was touched in the next five acts, or the lesson did not recur.
// Turns is the session's prompts; WallMS the time from prompt to Stop summed
// over them, Calls its tool calls, Corrections its correction episodes.
// Tokens is negative when the transcript's usage was not read.
type Session struct {
	Group, Arm      string
	Developer, Repo string
	Completed, Good bool
	Interrupted     bool
	Turns, Calls    int
	WallMS, Tokens  int64
	Corrections     int
}

// GuardSpec is one row of the guardrail table: its name, its margin on the
// harm, and how a session gives its value.
type GuardSpec struct {
	Name string
	// Margin is the largest harm allowed. Harm is the holdout rate minus
	// the treated one for a rate, the relative increase for a ratio (+Inf
	// for an increase from a holdout mean of zero), and the treated mean
	// minus the holdout one otherwise.
	Margin float64
	// Rate: the value is 0 or 1, harm is a drop. Ratio: harm is the
	// treated mean over the holdout mean, minus one.
	Rate, Ratio bool
}

// GuardSpecs is the table of section 11, in its order.
func GuardSpecs() []GuardSpec {
	return []GuardSpec{
		{Name: "task completion", Margin: 0.05, Rate: true},
		{Name: "wall time per turn", Margin: 0.10, Ratio: true},
		{Name: "tokens per session", Margin: 0.10, Ratio: true},
		{Name: "tool calls per turn", Margin: 0.10, Ratio: true},
		{Name: "human corrections", Margin: 0},
	}
}

// value is the session's number for the spec's row, ok false when the
// session did not record it.
func (sp GuardSpec) value(s Session) (float64, bool) {
	switch sp.Name {
	case "task completion":
		if s.Completed {
			return 1, true
		}
		return 0, true
	case "wall time per turn":
		return perTurn(float64(s.WallMS), s.Turns)
	case "good":
		return goodOf(s), true
	case "tokens per session":
		return float64(s.Tokens), s.Tokens >= 0
	case "tool calls per turn":
		return perTurn(float64(s.Calls), s.Turns)
	case "human corrections":
		return float64(s.Corrections), true
	}
	return 0, false
}

func perTurn(x float64, turns int) (float64, bool) {
	if turns <= 0 {
		return 0, false
	}
	return x / float64(turns), true
}

// Guard is one guardrail read for one group.
type Guard struct {
	Name             string
	Margin           float64
	Holdout, Treated float64 // the arms' means
	HoldoutN         int
	TreatedN         int
	Harm             float64
	Interval         Interval // of the harm
	Status           string
}

// side is one arm's sessions in a cluster: how many and their sum.
type side struct {
	n int
	s float64
}

// gcluster is one developer's sessions in one repository.
type gcluster struct {
	repo, dev string
	h, t      side
}

func guardClusters(rows []Session, sp GuardSpec) []gcluster {
	var out []gcluster
	idx := map[[2]string]int{}
	for _, r := range rows {
		v, ok := sp.value(r)
		if !ok || (r.Arm != ArmHoldout && r.Arm != ArmTreated) {
			continue
		}
		k := [2]string{r.Repo, r.Developer}
		i, seen := idx[k]
		if !seen {
			i = len(out)
			idx[k] = i
			out = append(out, gcluster{repo: r.Repo, dev: r.Developer})
		}
		a := &out[i].h
		if r.Arm == ArmTreated {
			a = &out[i].t
		}
		a.n++
		a.s += v
	}
	return out
}

// harmOf is the spec's harm over clusters pooled; ok is false when an arm
// has no session. A ratio whose holdout mean is zero has no quotient, and
// both arms were still measured: the harm is 0 where the treated mean is
// zero too, and +Inf where it is not, a rise from nothing that is past every
// margin. So that row reads breached, and never "not measured" (GuardNone),
// which would hide the one regression a ratio cannot put a number on.
func (sp GuardSpec) harmOf(cs []gcluster) (harm, h, t float64, ok bool) {
	var hs, ts side
	for _, c := range cs {
		hs.n, hs.s, ts.n, ts.s = hs.n+c.h.n, hs.s+c.h.s, ts.n+c.t.n, ts.s+c.t.s
	}
	if hs.n == 0 || ts.n == 0 {
		return 0, 0, 0, false
	}
	h, t = hs.s/float64(hs.n), ts.s/float64(ts.n)
	switch {
	case sp.Rate:
		return h - t, h, t, true
	case sp.Ratio:
		switch {
		case h == 0 && t > 0:
			return math.Inf(1), h, t, true
		case h == 0:
			return 0, h, t, true
		}
		return t/h - 1, h, t, true
	}
	return t - h, h, t, true
}

// armDevelopers is the developers with a session in each arm, the fewer of
// the two counts: what the floor of a met guardrail is held against.
func armDevelopers(cs []gcluster) int {
	h, t := map[string]bool{}, map[string]bool{}
	for _, c := range cs {
		if c.h.n > 0 {
			h[c.dev] = true
		}
		if c.t.n > 0 {
			t[c.dev] = true
		}
	}
	return min(len(h), len(t))
}

// GuardOf reads one guardrail of one group's sessions. The interval is the
// cluster bootstrap of the harm (resample, the same as the effects'), so it
// is absent under MinDevelopers developers.
//
// resample counts the developers of both arms together, so its interval is
// there when one arm is a single developer and the other seven: every draw
// then holds that one developer's sessions or none of the arm, and the bound
// says nothing of the spread between developers. A row is met only where
// each arm has MinDevelopers developers of its own (armDevelopers); under
// that it is unclear, whatever the bound. Breached is read from the point
// estimate and needs no floor. Harm and bound are compared to the margin
// with guardTolerance, so a harm that is the margin is not past it.
func GuardOf(rows []Session, sp GuardSpec) Guard {
	cs := guardClusters(rows, sp)
	g := Guard{Name: sp.Name, Margin: sp.Margin, Status: GuardNone}
	for _, c := range cs {
		g.HoldoutN, g.TreatedN = g.HoldoutN+c.h.n, g.TreatedN+c.t.n
	}
	harm, h, t, ok := sp.harmOf(cs)
	if !ok {
		return g
	}
	g.Harm, g.Holdout, g.Treated = harm, h, t
	g.Interval = resample(cs, func(c gcluster) (string, string) { return c.repo, c.dev },
		func(d []gcluster) (float64, bool) { x, _, _, k := sp.harmOf(d); return x, k }, GuardAlpha)
	switch {
	case g.Harm > sp.Margin+guardTolerance:
		g.Status = GuardBreached
	case g.Interval.OK && g.Interval.Hi <= sp.Margin+guardTolerance && armDevelopers(cs) >= MinDevelopers:
		g.Status = GuardMet
	default:
		g.Status = GuardUnclear
	}
	return g
}

// Guards reads every guardrail of the table for one group's sessions.
func Guards(rows []Session) []Guard {
	specs := GuardSpecs()
	out := make([]Guard, len(specs))
	for i, sp := range specs {
		out[i] = GuardOf(rows, sp)
	}
	return out
}

// Pattern is what is measured on one group beside its guardrails: the share
// of pairs that went the way it aims in each arm, and the share that ended
// in an interruption (the v1 interruption metric).
type Pattern struct {
	Group              string
	Holdout, Treated   int // sessions
	HoldoutGood        float64
	TreatedGood        float64
	HoldoutInterrupted float64
	TreatedInterrupted float64
	// Effect is the treated share good minus the holdout one; positive is
	// the group working. Interval is its cluster bootstrap.
	Effect   float64
	Interval Interval
	Defined  bool
	Guards   []Guard
	// Flag is set when Effect is positive and a guardrail is breached; the
	// group is flagged for a person, never promoted and never hidden.
	Flag bool
	// Broken names the breached guardrails.
	Broken []string
}

// goodOf is the session's number for the effect: 1 when it went the way the
// group aims.
func goodOf(s Session) float64 {
	if s.Good {
		return 1
	}
	return 0
}

// PatternOf measures one group's sessions: the effect, the interruption
// rates and the guardrails, and flags the group whose effect is positive
// while a guardrail is breached (section 11).
func PatternOf(group string, rows []Session) Pattern {
	p := Pattern{Group: group, Guards: Guards(rows)}
	var hg, tg, hi, ti float64
	for _, r := range rows {
		switch r.Arm {
		case ArmHoldout:
			p.Holdout++
			hg, hi = hg+goodOf(r), hi+b2f(r.Interrupted)
		case ArmTreated:
			p.Treated++
			tg, ti = tg+goodOf(r), ti+b2f(r.Interrupted)
		}
	}
	if p.Holdout == 0 || p.Treated == 0 {
		return p
	}
	p.Defined = true
	p.HoldoutGood, p.TreatedGood = hg/float64(p.Holdout), tg/float64(p.Treated)
	p.HoldoutInterrupted, p.TreatedInterrupted = hi/float64(p.Holdout), ti/float64(p.Treated)
	p.Effect = p.TreatedGood - p.HoldoutGood
	p.Interval = effectInterval(rows)
	for _, g := range p.Guards {
		if g.Status == GuardBreached {
			p.Broken = append(p.Broken, g.Name)
		}
	}
	p.Flag = p.Effect > 0 && len(p.Broken) > 0
	return p
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// effectInterval is the cluster bootstrap of the effect on Good: the treated
// mean minus the holdout mean, the plain difference of a spec of no margin.
func effectInterval(rows []Session) Interval {
	sp := GuardSpec{Name: "good"}
	return resample(guardClusters(rows, sp), func(c gcluster) (string, string) { return c.repo, c.dev },
		func(d []gcluster) (float64, bool) { x, _, _, k := sp.harmOf(d); return x, k }, GuardAlpha)
}
