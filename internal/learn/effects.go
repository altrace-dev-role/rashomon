package learn

import (
	"math"
	"slices"
)

// The pre-registered constants of LEARNING.md section 8 (8.1 looks, 8.2
// intervals, 8.3 decisions, 8.4 the early rules of the offline fit). They
// are consts so a change to one shows in a diff.
const (
	// MinDevelopers is the fewest developers an interval is reported for, and
	// the fewest each arm must have for an effect's interval (Bootstrap) and
	// for a guardrail to read met (GuardOf). Only those who share a repository
	// with another count (spread).
	MinDevelopers = 8
	// LookAlpha is the two-sided level of one of three looks (0.05/3).
	LookAlpha = 0.05 / 3
	// BootDraws is the number of cluster resamples, BootSeed the fixed seed.
	BootDraws        = 2000
	BootSeed  uint64 = 0x9e3779b97f4a7c15
	// ParkBand is the half-width inside which an effect is parked; ParkAt the
	// pairs in the smaller arm after which a missing lower bound parks.
	ParkBand = 0.10
	ParkAt   = 160
	// FitRule names the offline fit; PromoteP, ParkP and EarlyMin are its
	// early-move thresholds, FitDraws and FitSeed its posterior sampling.
	FitRule         = "eb-beta-binomial/1"
	PromoteP        = 0.975
	ParkP           = 0.9
	EarlyMin        = 20
	FitDraws        = 4000
	FitSeed  uint64 = 0xd1b54a32d192ed03
)

// Obs is one closed (lesson, session) pair, scored as recurred or not
// (section 7.2), with the covariates the intervals cluster on. Kind groups
// lessons for the pooled fit. CheckKnown says whether Checked was recorded:
// a check_regression opportunity followed by a run of the key's act (section
// 4.4). A row of the label ledger does not carry it, so it is false there.
type Obs struct {
	Lesson, Kind, Mode, Arm string
	Developer, Repo         string
	Recurred, Opportunity   bool
	CheckKnown, Checked     bool
}

// Observations reads the closed pairs of label rows: the latest row of each
// (lesson, session) pair, in the order the pairs first appear, version 3
// rows only (a row of learned-fact/1 has no arm). Recurred is the refuted
// label, Opportunity at least one opportunity. Kind is the row's mode until
// a row carries its key's kind. Developer and Repo name the cluster and
// stratum the rows came from.
func Observations(rows []LabelV3, developer, repo string) []Obs {
	type pair struct{ lesson, session string }
	at := map[pair]int{}
	var last []LabelV3
	for _, r := range rows {
		if r.V != 3 {
			continue
		}
		p := pair{r.LessonID, r.SessionID}
		i, seen := at[p]
		switch {
		case !seen:
			at[p] = len(last)
			last = append(last, r)
		case rank(r.Label) >= rank(last[i].Label):
			last[i] = r
		}
	}
	var out []Obs
	for _, r := range last {
		if !r.Closed {
			continue
		}
		out = append(out, Obs{Lesson: r.LessonID, Kind: r.Mode, Mode: r.Mode, Arm: r.Arm,
			Developer: developer, Repo: repo, Recurred: r.Label == "refuted", Opportunity: r.Opportunities > 0})
	}
	return out
}

// Arm is the pairs of one arm. CheckN counts the opportunities whose check
// was recorded and Checked those that were followed by the check.
type Arm struct {
	N, Recurred, Opps, CheckN, Checked int
}

// RecRate is the share of pairs that recurred, 0 for none.
func (a Arm) RecRate() float64 { return ratio(a.Recurred, a.N) }

// OppRate is the share of pairs with an opportunity (section 8.2).
func (a Arm) OppRate() float64 { return ratio(a.Opps, a.N) }

// CheckRate is the share of recorded opportunities that were checked.
func (a Arm) CheckRate() float64 { return ratio(a.Checked, a.CheckN) }

func ratio(k, n int) float64 {
	if n == 0 {
		return 0
	}
	return float64(k) / float64(n)
}

func (a *Arm) add(o Obs) {
	a.N++
	if o.Recurred {
		a.Recurred++
	}
	if o.Opportunity {
		a.Opps++
		if o.CheckKnown {
			a.CheckN++
			if o.Checked {
				a.Checked++
			}
		}
	}
}

// Stat is an effect and what is reported beside it (section 8.2): Effect is
// the holdout recurrence rate minus the treated one over closed pairs.
// Avoidance is the flag of a treated check rate lower than the holdout's,
// read only when both arms recorded checks (CheckKnown).
type Stat struct {
	Holdout, Treated Arm
	Effect           float64
	CheckKnown       bool
	Avoidance        bool
	defined          bool
}

// Defined reports whether both arms have a pair, so the effect is a number.
func (s Stat) Defined() bool { return s.defined }

// Smaller is the pairs in the smaller arm, where the looks are counted.
func (s Stat) Smaller() int { return min(s.Holdout.N, s.Treated.N) }

func arms(obs []Obs) (h, t Arm) {
	for _, o := range obs {
		switch o.Arm {
		case ArmHoldout:
			h.add(o)
		case ArmTreated:
			t.add(o)
		}
	}
	return h, t
}

func statOf(h, t Arm, effect float64, defined bool) Stat {
	s := Stat{Holdout: h, Treated: t, Effect: effect, defined: defined}
	s.CheckKnown = h.CheckN > 0 && t.CheckN > 0
	s.Avoidance = s.CheckKnown && t.CheckRate() < h.CheckRate()
	return s
}

// EffectOf is the effect of one lesson's pairs: holdout minus treated
// recurrence, with each arm's opportunity and check rates.
func EffectOf(obs []Obs) Stat {
	h, t := arms(obs)
	if h.N == 0 || t.N == 0 {
		return statOf(h, t, 0, false)
	}
	return statOf(h, t, h.RecRate()-t.RecRate(), true)
}

// PooledEffect is the feature-level answer for one mode: the difference
// stratified by repository, each stratum weighted by its pairs, over the
// pairs of that mode only. Preventive and corrective are never pooled.
func PooledEffect(obs []Obs, mode string) Stat {
	in := InMode(obs, mode)
	h, t := arms(in)
	e, ok := stratified(clusters(in))
	return statOf(h, t, e, ok)
}

// InMode is the pairs of one mode, for the interval of PooledEffect.
func InMode(obs []Obs, mode string) []Obs {
	var in []Obs
	for _, o := range obs {
		if o.Mode == mode {
			in = append(in, o)
		}
	}
	return in
}

// cluster is one developer's pairs in one repository: counts per arm.
type cluster struct {
	repo, dev string
	h, t      [2]int // pairs, recurrences
}

func clusters(obs []Obs) []cluster {
	var out []cluster
	idx := map[[2]string]int{}
	for _, o := range obs {
		k := [2]string{o.Repo, o.Developer}
		i, ok := idx[k]
		if !ok {
			i = len(out)
			idx[k] = i
			out = append(out, cluster{repo: o.Repo, dev: o.Developer})
		}
		var a *[2]int
		switch o.Arm {
		case ArmHoldout:
			a = &out[i].h
		case ArmTreated:
			a = &out[i].t
		default:
			continue
		}
		a[0]++
		if o.Recurred {
			a[1]++
		}
	}
	return out
}

// plain is the difference over all clusters pooled; ok is false when an arm
// has no pair.
func plain(cs []cluster) (float64, bool) {
	var h, t [2]int
	for _, c := range cs {
		h[0], h[1], t[0], t[1] = h[0]+c.h[0], h[1]+c.h[1], t[0]+c.t[0], t[1]+c.t[1]
	}
	if h[0] == 0 || t[0] == 0 {
		return 0, false
	}
	return ratio(h[1], h[0]) - ratio(t[1], t[0]), true
}

// stratified is the weighted mean of the per-repository differences over the
// repositories with both arms, each weighted by its pairs; ok is false when
// none has both.
func stratified(cs []cluster) (float64, bool) {
	type tot struct{ h, t [2]int }
	by := map[string]*tot{}
	for _, c := range cs {
		s := by[c.repo]
		if s == nil {
			s = &tot{}
			by[c.repo] = s
		}
		s.h[0], s.h[1], s.t[0], s.t[1] = s.h[0]+c.h[0], s.h[1]+c.h[1], s.t[0]+c.t[0], s.t[1]+c.t[1]
	}
	// Floating-point addition is not associative, so the sums run in the
	// order of the repository names: a map walk would hand the same data a
	// different last digit from one call to the next.
	repos := make([]string, 0, len(by))
	for r := range by {
		repos = append(repos, r)
	}
	slices.Sort(repos)
	var num, den float64
	for _, r := range repos {
		s := by[r]
		if s.h[0] == 0 || s.t[0] == 0 {
			continue
		}
		w := float64(s.h[0] + s.t[0])
		num += w * (ratio(s.h[1], s.h[0]) - ratio(s.t[1], s.t[0]))
		den += w
	}
	if den == 0 {
		return 0, false
	}
	return num / den, true
}

// Interval is a bootstrap interval; OK is false when there are too few
// developers to give one (section 8.2).
type Interval struct {
	Lo, Hi float64
	OK     bool
}

// splitmix is the fixed-seed generator of every resample here.
type splitmix struct{ s uint64 }

func (r *splitmix) next() uint64 {
	r.s += 0x9e3779b97f4a7c15
	z := r.s
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

// float is uniform in (0, 1).
func (r *splitmix) float() float64 { return (float64(r.next()>>11) + 0.5) / (1 << 53) }

func (r *splitmix) intn(n int) int { return int(r.next() % uint64(n)) }

// Bootstrap is the cluster bootstrap of obs at two-sided level alpha: it
// resamples developers with replacement inside each repository stratum,
// BootDraws times from BootSeed, and takes the percentile interval of the
// estimator, the plain difference or, when pooled, the stratified one. With
// fewer than MinDevelopers developers in either arm (armDevelopers), or too few
// resamples with both arms, OK is false. Pooled, only the repositories that hold
// both arms are counted and drawn (twoArmed): the stratified estimate reads no
// other, so a developer of one says nothing of the interval.
func Bootstrap(obs []Obs, pooled bool, alpha float64) Interval {
	est, cs := plain, clusters(obs)
	if pooled {
		est, cs = stratified, twoArmed(cs)
	}
	if armDevelopers(cs) < MinDevelopers {
		return Interval{}
	}
	return resample(cs, est, alpha)
}

// twoArmed is the clusters of the repositories with a pair in each arm, whoever's
// each is: those stratified gives a weight.
func twoArmed(cs []cluster) []cluster {
	type has struct{ h, t bool }
	by := map[string]has{}
	for _, c := range cs {
		h, t := c.inArms()
		by[c.repo] = has{by[c.repo].h || h, by[c.repo].t || t}
	}
	return slices.DeleteFunc(slices.Clone(cs), func(c cluster) bool { return by[c.repo] != has{true, true} })
}

// clustered is one developer's rows in one repository, the unit a resample
// draws: whose they are, and which arms hold any.
type clustered interface {
	unit() (repo, dev string)
	inArms() (holdout, treated bool)
}

func (c cluster) unit() (repo, dev string)        { return c.repo, c.dev }
func (c cluster) inArms() (holdout, treated bool) { return c.h[0] > 0, c.t[0] > 0 }

// spread is the clusters whose repository has two developers or more. A
// repository's only developer is drawn as themselves every time, so they add
// nothing to the spread an interval is made of, and eight of them in eight
// repositories gave one of no width.
func spread[C clustered](all []C) []C {
	devs := map[string]map[string]bool{}
	for _, c := range all {
		repo, dev := c.unit()
		if devs[repo] == nil {
			devs[repo] = map[string]bool{}
		}
		devs[repo][dev] = true
	}
	var out []C
	for _, c := range all {
		if repo, _ := c.unit(); len(devs[repo]) >= 2 {
			out = append(out, c)
		}
	}
	return out
}

// armDevelopers is the developers with a row in each arm, the fewer of the two
// counts, of those that spread counts: what the floor of an effect's interval
// and of a met guardrail is held against.
func armDevelopers[C clustered](all []C) int {
	h, t := map[string]bool{}, map[string]bool{}
	for _, c := range spread(all) {
		_, dev := c.unit()
		holdout, treated := c.inArms()
		if holdout {
			h[dev] = true
		}
		if treated {
			t[dev] = true
		}
	}
	return min(len(h), len(t))
}

// resample is the cluster bootstrap of any unit: all are the clusters and est
// is the estimator over a resample. It is the one resampler of the effects and
// of the guardrails, so both read the same fixed draws. MinDevelopers is held
// against the developers of both arms that spread counts; every cluster is
// drawn.
func resample[C clustered](all []C, est func([]C) (float64, bool), alpha float64) Interval {
	devs := map[string]bool{}
	byRepo := map[string][]C{}
	for _, c := range spread(all) {
		_, dev := c.unit()
		devs[dev] = true
	}
	for _, c := range all {
		repo, _ := c.unit()
		byRepo[repo] = append(byRepo[repo], c)
	}
	if len(devs) < MinDevelopers {
		return Interval{}
	}
	repos := make([]string, 0, len(byRepo))
	for r := range byRepo {
		repos = append(repos, r)
	}
	slices.Sort(repos)
	rng := splitmix{BootSeed}
	vals := make([]float64, 0, BootDraws)
	draw := make([]C, 0, len(all))
	for range BootDraws {
		draw = draw[:0]
		for _, r := range repos {
			cs := byRepo[r]
			for range cs {
				draw = append(draw, cs[rng.intn(len(cs))])
			}
		}
		if v, ok := est(draw); ok {
			vals = append(vals, v)
		}
	}
	if len(vals) < BootDraws/2 {
		return Interval{}
	}
	slices.Sort(vals)
	m := len(vals)
	lo := int(math.Floor(alpha / 2 * float64(m)))
	hi := int(math.Ceil((1-alpha/2)*float64(m))) - 1
	return Interval{Lo: vals[min(max(lo, 0), m-1)], Hi: vals[min(max(hi, 0), m-1)], OK: true}
}

// Decision is what section 8.3 or 8.4 says to do with a lesson.
type Decision string

const (
	DecisionNone    Decision = ""
	DecisionPromote Decision = "promote"
	DecisionDemote  Decision = "demote"
	DecisionPark    Decision = "park"
)

// Look is the latest look (20, 40 or 80 pairs in the smaller arm) reached,
// 0 before the first (section 8.1).
func Look(smaller int) int {
	switch {
	case smaller >= 80:
		return 80
	case smaller >= 40:
		return 40
	case smaller >= 20:
		return 20
	}
	return 0
}

// Decide is the tier rule of section 8.3 for a lesson at tier, its stat and
// its interval at LookAlpha, with the reason in words. Only probation and
// proven lessons move by effect, and only at a look. Demotion is read first
// (harm, or the avoidance flag), then promotion from probation, then parking
// from probation: the interval inside (-ParkBand, +ParkBand), or no lower
// bound above 0 after ParkAt pairs in the smaller arm. Parked is not
// retired, and retiring is a person's.
func Decide(tier Tier, s Stat, iv Interval) (Decision, string) {
	if tier != TierProbation && tier != TierProven {
		return DecisionNone, "only probation and proven lessons move by effect"
	}
	n := s.Smaller()
	if Look(n) == 0 {
		return DecisionNone, "before the first look, at 20 pairs in the smaller arm"
	}
	switch {
	case s.Avoidance:
		return DecisionDemote, "the treated arm ran the check less often"
	case iv.OK && iv.Hi < 0:
		return DecisionDemote, "the upper bound is below 0"
	case tier == TierProven:
		return DecisionNone, "proven and no sign of harm"
	case iv.OK && iv.Lo > 0:
		return DecisionPromote, "the lower bound is above 0"
	case iv.OK && iv.Lo > -ParkBand && iv.Hi < ParkBand:
		return DecisionPark, "the interval sits inside the park band"
	case n >= ParkAt:
		return DecisionPark, "no lower bound above 0 after 160 pairs"
	}
	return DecisionNone, "the interval does not decide yet"
}

// Fitted is one lesson's posterior from the offline pooled fit (section
// 8.4): the effect shrunk toward the pooled effect of its kind, the
// probability it is above 0 and inside the park band, and the early move
// that implies.
type Fitted struct {
	Lesson, Kind string
	Smaller      int
	Effect       float64
	PPositive    float64
	PPark        float64
	Early        Decision
}

type armData struct{ k, n int }

type fitLesson struct {
	lesson, kind string
	h, t         armData
}

// FitEffects is the empirical-Bayes beta-binomial fit (FitRule). Each kind
// has one beta prior per arm, fitted over all its lessons by the analysis of
// variance estimator, so a lesson's two arms shrink toward the kind's two
// rates and its effect toward the kind's pooled effect. The posterior is
// sampled FitDraws times from FitSeed, lessons in the order they first
// appear. A lesson with an empty arm is left out.
func FitEffects(obs []Obs) []Fitted {
	var ls []fitLesson
	at := map[string]int{}
	for _, o := range obs {
		i, ok := at[o.Lesson]
		if !ok {
			i = len(ls)
			at[o.Lesson] = i
			ls = append(ls, fitLesson{lesson: o.Lesson, kind: o.Kind})
		}
		var a *armData
		switch o.Arm {
		case ArmHoldout:
			a = &ls[i].h
		case ArmTreated:
			a = &ls[i].t
		default:
			continue
		}
		a.n++
		if o.Recurred {
			a.k++
		}
	}
	type prior struct{ ha, hb, ta, tb float64 }
	priors := map[string]prior{}
	for _, l := range ls {
		if _, done := priors[l.kind]; done {
			continue
		}
		var hs, ts []armData
		for _, m := range ls {
			if m.kind == l.kind && m.h.n > 0 && m.t.n > 0 {
				hs, ts = append(hs, m.h), append(ts, m.t)
			}
		}
		var p prior
		p.ha, p.hb = fitBeta(hs)
		p.ta, p.tb = fitBeta(ts)
		priors[l.kind] = p
	}
	var out []Fitted
	rng := splitmix{FitSeed}
	for _, l := range ls {
		if l.h.n == 0 || l.t.n == 0 {
			continue
		}
		p := priors[l.kind]
		ha, hb := p.ha+float64(l.h.k), p.hb+float64(l.h.n-l.h.k)
		ta, tb := p.ta+float64(l.t.k), p.tb+float64(l.t.n-l.t.k)
		var pos, park int
		for range FitDraws {
			d := rng.beta(ha, hb) - rng.beta(ta, tb)
			if d > 0 {
				pos++
			}
			if math.Abs(d) < ParkBand {
				park++
			}
		}
		f := Fitted{Lesson: l.lesson, Kind: l.kind, Smaller: min(l.h.n, l.t.n),
			Effect: ha/(ha+hb) - ta/(ta+tb), PPositive: float64(pos) / FitDraws, PPark: float64(park) / FitDraws}
		switch {
		case f.PPositive >= PromoteP && f.Smaller >= EarlyMin:
			f.Early = DecisionPromote
		case f.PPark >= ParkP:
			f.Early = DecisionPark
		}
		out = append(out, f)
	}
	return out
}

// fitBeta is the beta prior of one arm over lessons' (recurrences, pairs):
// the mean is the pooled rate and the concentration comes from the
// between-lesson variance beyond binomial noise (the analysis of variance
// estimator of the intraclass correlation). With fewer than two lessons, or
// no spare pairs, the prior is weak: a concentration of 2.
func fitBeta(xs []armData) (a, b float64) {
	var k, n, n2 float64
	for _, x := range xs {
		k += float64(x.k)
		n += float64(x.n)
		n2 += float64(x.n) * float64(x.n)
	}
	if n == 0 {
		return 1, 1
	}
	p := min(max(k/n, 0.01), 0.99)
	K := float64(len(xs))
	conc := 2.0
	if K >= 2 && n > K {
		var msb, msw float64
		for _, x := range xs {
			pi := float64(x.k) / float64(x.n)
			msb += float64(x.n) * (pi - k/n) * (pi - k/n)
			msw += float64(x.n) * pi * (1 - pi)
		}
		msb /= K - 1
		msw /= n - K
		n0 := (n - n2/n) / (K - 1)
		rho := 0.0
		if den := msb + (n0-1)*msw; den > 0 {
			rho = (msb - msw) / den
		}
		conc = min(max(1/max(rho, 1e-9)-1, 1), 1000)
	}
	return p * conc, (1 - p) * conc
}

// beta draws from Beta(a, b) as a ratio of gammas.
func (r *splitmix) beta(a, b float64) float64 {
	x, y := r.gamma(a), r.gamma(b)
	return x / (x + y)
}

// gamma draws from Gamma(shape, 1), Marsaglia and Tsang's method, with the
// boost for a shape below 1.
func (r *splitmix) gamma(shape float64) float64 {
	if shape < 1 {
		return r.gamma(shape+1) * math.Pow(r.float(), 1/shape)
	}
	d := shape - 1.0/3
	c := 1 / math.Sqrt(9*d)
	for {
		x := math.Sqrt(-2*math.Log(r.float())) * math.Cos(2*math.Pi*r.float())
		v := 1 + c*x
		if v <= 0 {
			continue
		}
		v = v * v * v
		u := r.float()
		if math.Log(u) < 0.5*x*x+d-d*v+d*math.Log(v) {
			return d * v
		}
	}
}
