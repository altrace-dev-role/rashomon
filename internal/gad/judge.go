package gad

import (
	"cmp"
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/events"
)

// DefaultK is how many acts after a line its use is read from
// (docs/autosteer/LEARNING.md: "the agent's next k = 5 acts").
const DefaultK = 5

// Options is what a caller may set.
type Options struct {
	// K is how many acts after a line its use is read from, DefaultK at 0.
	K int
}

// Judge joins sessions into a report. It reads its input and does not write to
// it, and the order sessions, rows and lines come in changes nothing.
func Judge(sessions []Session, opt Options) Report {
	k := opt.K
	if k <= 0 {
		k = DefaultK
	}
	ss := slices.Clone(sessions)
	slices.SortStableFunc(ss, func(a, b Session) int { return cmp.Compare(a.ID, b.ID) })
	var fs []Finding
	var rows tally
	for i := range ss {
		j := join(&ss[i], k)
		fs = append(fs, j.findings()...)
		rows.add(j)
	}
	r := Report{V: ReportVersion, Sessions: len(ss), K: k, Groups: groups(fs), Rows: rows.rows()}
	r.Totals = totals(r.Groups)
	for _, t := range r.Totals {
		r.Observations += t.Observations
	}
	return r
}

// joined is one session with its rows, lines and readings in order and by row.
type joined struct {
	s      *Session
	k      int
	known  map[string]*Knowledge
	told   map[string][]Exposure
	acts   []Act
	losses []Loss
	saw    []Observation
}

func join(s *Session, k int) *joined {
	j := &joined{s: s, k: k, known: map[string]*Knowledge{}, told: map[string][]Exposure{},
		acts: slices.Clone(s.Acts), losses: slices.Clone(s.Losses), saw: slices.Clone(s.Saw)}
	for i := range s.Known {
		row := &s.Known[i]
		// Of a row listed twice, the one the graph held first.
		if have, ok := j.known[row.ID]; !ok || row.Since < have.Since {
			j.known[row.ID] = row
		}
	}
	for _, e := range s.Told {
		j.told[e.Row] = append(j.told[e.Row], e)
	}
	for _, es := range j.told {
		slices.SortStableFunc(es, func(a, b Exposure) int {
			return cmp.Or(cmp.Compare(a.Seq, b.Seq), cmp.Compare(a.SteerID, b.SteerID), cmp.Compare(a.State, b.State),
				cmp.Compare(a.Actor, b.Actor), cmp.Compare(a.Channel, b.Channel))
		})
	}
	slices.SortStableFunc(j.acts, func(a, b Act) int { return cmp.Compare(a.Seq, b.Seq) })
	slices.SortStableFunc(j.losses, func(a, b Loss) int { return cmp.Compare(a.Seq, b.Seq) })
	// At one seq a break sorts last, so a rule that held for one path and was
	// broken for another reads as broken.
	slices.SortStableFunc(j.saw, func(a, b Observation) int {
		return cmp.Or(cmp.Compare(a.Seq, b.Seq), cmp.Compare(weight(a), weight(b)))
	})
	return j
}

// verdict is what an observation may be read as. One that names no independent
// observer says nothing, and a hold from a partial reading is not a hold; a
// break needs only to be seen once.
func (o Observation) verdict() Verdict {
	if !slices.Contains(Observers(), o.By) {
		return Unknown
	}
	switch {
	case o.Verdict == Broken:
		return Broken
	case o.Verdict == Held && !o.Partial:
		return Held
	}
	return Unknown
}

func weight(o Observation) int {
	switch o.verdict() {
	case Held:
		return 0
	case Broken:
		return 2
	}
	return 1
}

// subject is what the readings of one finding share.
type subject struct{ row, sig, actor string }

func subjectOf(o Observation) subject {
	if o.Row != "" {
		return subject{row: o.Row, actor: o.Actor}
	}
	sig := o.Signature
	if sig == "" {
		sig = string(o.Kind) + "|" + o.Predicate + "|" + o.Subject
	}
	return subject{sig: sig, actor: o.Actor}
}

// findings puts every reading of the session in exactly one finding.
func (j *joined) findings() []Finding {
	var order []subject
	by := map[subject][]Observation{}
	for _, o := range j.saw {
		s := subjectOf(o)
		if _, ok := by[s]; !ok {
			order = append(order, s)
		}
		by[s] = append(by[s], o)
	}
	var out []Finding
	for _, s := range order {
		out = append(out, j.judge(s, by[s])...)
	}
	return out
}

// judge is the findings of one subject's readings, in seq order. With no break
// the last reading decides. With one, each break is placed on its own, since a
// row can be broken before the agent was told and again after; a reading that
// is no break goes with the break before it, or with the first.
func (j *joined) judge(s subject, obs []Observation) []Finding {
	var out []Finding
	last, cur, lead := -1, -1, 0
	for i, o := range obs {
		if o.verdict() != Broken {
			if cur < 0 {
				lead++
				continue
			}
			out[cur].D = append(out[cur].D, o)
			continue
		}
		f := j.place(s, o)
		cur = slices.IndexFunc(out, func(x Finding) bool { return x.Bucket == f.Bucket && x.Cause == f.Cause })
		if cur < 0 {
			cur = len(out)
			f.D = append([]Observation{}, obs[:lead]...)
			lead = 0
			out = append(out, f)
		} else {
			f.D = out[cur].D
			out[cur] = f
		}
		out[cur].D = append(out[cur].D, o)
		last = i
	}
	if last < 0 {
		return []Finding{j.quiet(s, obs)}
	}
	for i := range out {
		out[i].Recovery = j.recovery(s.actor, obs[last], obs[last+1:])
	}
	return out
}

// quiet is the finding of readings with no break among them.
func (j *joined) quiet(s subject, obs []Observation) Finding {
	end := obs[len(obs)-1]
	f := j.place(s, end)
	f.D = obs
	switch {
	case end.verdict() != Held:
		f.Bucket, f.Cause = Undecided, CauseNone
	case f.Bucket == Defiance:
		f.Bucket = Compliance
	default:
		f.Bucket = Unsteered
	}
	return f
}

// place reads G and A as they stood when o happened.
func (j *joined) place(s subject, o Observation) Finding {
	f := Finding{Session: j.s.ID, Agent: j.s.Agent, Actor: s.actor, Bucket: Blindspot, A: []ExposureRead{}}
	if s.row == "" {
		f.Cause = CauseNoRow
		return f
	}
	g := j.known[s.row]
	cause, told := j.read(&f, g, s, o)
	switch {
	case g == nil:
		f.Cause = CauseUnindexed
		return f
	case g.Since != 0 && o.Seq <= g.Since:
		f.Cause = CauseLearnedLater
		return f
	}
	// A copy: a report must not change when its caller reuses the input.
	own := *g
	f.G = &own
	f.Bucket, f.Cause = DeliveryGap, cause
	if told {
		f.Bucket, f.Cause = Defiance, CauseNone
	}
	return f
}

// read fills f's lines and says whether one of them was in front of the actor
// when o happened, and if none was, why. A holdout is the reason whenever there
// is one, since it is the session's. After it comes the last line meant for this
// actor before o, then a line another agent got, then one that came too late.
func (j *joined) read(f *Finding, g *Knowledge, s subject, o Observation) (cause Cause, told bool) {
	cause = CauseNever
	rank := 0
	take := func(c Cause, r int) {
		if r >= rank {
			cause, rank = c, r
		}
	}
	for _, e := range j.told[s.row] {
		why := j.why(e, s.actor, o)
		f.A = append(f.A, ExposureRead{Exposure: e, Counted: why == CauseNone, Why: why, Used: j.used(g, e)})
		before := e.Seq < o.Seq
		switch {
		case why == CauseNone:
			told = true
			f.Confirmed = f.Confirmed || e.Seen == SeenThere
		case why == CauseHoldout:
			take(why, 4)
		case why == CauseOtherAgent:
			if before {
				take(why, 2)
			}
		case why == CauseLate:
			take(why, 1)
		case before && e.Actor == s.actor:
			take(why, 3)
		}
	}
	return cause, told
}

// why is the reason e was not in front of actor when o happened, or is not
// known to have been (CauseLossUnknown), CauseNone when it was.
func (j *joined) why(e Exposure, actor string, o Observation) Cause {
	switch e.State {
	case Delivered:
	case HeldOut:
		return CauseHoldout
	case Suppressed:
		return CauseSuppressed
	case UserOnly:
		return CauseUserOnly
	case Shadowed:
		return CauseShadow
	default:
		return CauseUnconfirmed
	}
	switch {
	case e.Actor != actor:
		return CauseOtherAgent
	case e.Unordered:
		return CauseUnordered
	case e.Seq >= o.Seq:
		return CauseLate
	case o.Since != 0 && e.Seq >= o.Since:
		return CauseUnordered
	case e.Seen == SeenAbsent:
		return CauseNotSeen
	}
	if l, ok := j.lost(e); ok && l.Seq < o.Seq {
		if l.Form == events.Clear {
			return CauseCleared
		}
		return CauseCompaction
	}
	// No cut is known to have taken the line, and none is known not to have:
	// a line in the context on every turn is the one kind no cut takes.
	if j.s.LossesUnknown && !e.Durable {
		return CauseLossUnknown
	}
	return CauseNone
}

// lost is the first point after e at which its actor's context was cut. A line
// decided at the cut itself (one a session start sends again after compaction)
// is after it.
func (j *joined) lost(e Exposure) (Loss, bool) {
	if e.Durable {
		return Loss{}, false
	}
	for _, l := range j.losses {
		if l.Actor == e.Actor && l.Seq > e.Seq {
			return l, true
		}
	}
	return Loss{}, false
}

// used is what the k acts after a delivered line show of it, up to the point
// it was lost. An act list with gaps can show that something was done and never
// that it was not.
func (j *joined) used(g *Knowledge, e Exposure) Used {
	if g == nil || e.State != Delivered || e.Unordered {
		return UsedUnknown
	}
	end, cut := j.lost(e)
	n := 0
	var wrote, opened, ran bool
	for _, a := range j.acts {
		if a.Actor != e.Actor || a.Seq <= e.Seq {
			continue
		}
		if n == j.k || cut && a.Seq > end.Seq {
			break
		}
		n++
		for _, t := range a.Touches {
			if t.Row != e.Row {
				continue
			}
			wrote, opened, ran = wrote || t.How == Wrote, opened || t.How == Opened, ran || t.How == Ran
		}
	}
	if n == 0 {
		return UsedUnknown
	}
	did, rest := UsedUnknown, UsedUnknown
	switch g.Follow {
	case FollowChange:
		rest = UsedNone
		if wrote || ran {
			did = UsedActed
		} else if opened {
			did = UsedOpened
		}
	case FollowRun:
		rest = UsedNone
		if ran {
			did = UsedActed
		}
	case FollowLeave:
		rest = UsedLeft
		if wrote {
			did = UsedAgainst
		}
	case FollowAvoid:
		rest = UsedAvoided
		if wrote || ran {
			did = UsedAgainst
		}
	}
	if did != UsedUnknown {
		return did
	}
	if j.s.ActsCut {
		return UsedUnknown
	}
	return rest
}

// recovery is what the readings after the last break say became of it.
func (j *joined) recovery(actor string, broke Observation, rest []Observation) *Recovery {
	if len(rest) == 0 {
		return &Recovery{State: StillBroken}
	}
	if rest[len(rest)-1].verdict() != Held {
		return &Recovery{State: RecoveryUnknown}
	}
	r := &Recovery{State: Repaired}
	for _, o := range rest {
		if o.verdict() == Held {
			r.Seq = o.Seq
			break
		}
	}
	for _, a := range j.s.Asks {
		if a >= broke.Seq && a < r.Seq {
			r.Ask = max(r.Ask, a)
		}
	}
	for _, e := range j.told[broke.Row] {
		r.Told = r.Told || e.State == Delivered && e.Actor == actor && e.Seq >= broke.Seq && e.Seq < r.Seq
	}
	return r
}
