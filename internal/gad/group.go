package gad

import (
	"cmp"
	"slices"
)

// keyOf is the row a finding is about, or the failure's signature.
func keyOf(f Finding) string {
	s := subjectOf(f.D[0])
	if s.row != "" {
		return s.row
	}
	return s.sig
}

// groups gathers findings of one row, or one failure, in one bucket, across
// sessions, in report order: contradictions first, what was withheld on purpose
// after what was not, then what recurred in the most sessions.
func groups(fs []Finding) []Group {
	type key struct {
		b Bucket
		k string
	}
	at := map[key]int{}
	out := []Group{}
	for _, f := range fs {
		k := key{f.Bucket, keyOf(f)}
		i, ok := at[k]
		if !ok {
			i = len(out)
			at[k] = i
			out = append(out, Group{Bucket: k.b, Key: k.k})
		}
		out[i].Findings = append(out[i].Findings, f)
	}
	for i := range out {
		out[i].finish()
	}
	order := Buckets()
	slices.SortStableFunc(out, func(a, b Group) int {
		return cmp.Or(cmp.Compare(slices.Index(order, a.Bucket), slices.Index(order, b.Bucket)),
			last(a.ByDesign, b.ByDesign), cmp.Compare(b.Sessions, a.Sessions),
			cmp.Compare(len(b.Findings), len(a.Findings)), cmp.Compare(a.Key, b.Key))
	})
	return out
}

// last orders the true one after the false one.
func last(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// finish counts a group's sessions and causes and says what to do about it.
func (g *Group) finish() {
	slices.SortStableFunc(g.Findings, func(a, b Finding) int {
		return cmp.Or(cmp.Compare(a.Session, b.Session), cmp.Compare(a.Actor, b.Actor), cmp.Compare(a.Cause, b.Cause))
	})
	g.Causes = []CauseCount{}
	g.ByDesign = true
	for i, f := range g.Findings {
		if i == 0 || f.Session != g.Findings[i-1].Session {
			g.Sessions++
		}
		g.ByDesign = g.ByDesign && f.Cause == CauseHoldout
		if f.Cause == CauseNone {
			continue
		}
		c := slices.IndexFunc(g.Causes, func(c CauseCount) bool { return c.Cause == f.Cause })
		if c < 0 {
			c = len(g.Causes)
			g.Causes = append(g.Causes, CauseCount{Cause: f.Cause})
		}
		g.Causes[c].N++
	}
	slices.SortFunc(g.Causes, func(a, b CauseCount) int {
		return cmp.Or(cmp.Compare(b.N, a.N), cmp.Compare(a.Cause, b.Cause))
	})
	switch g.Bucket {
	case Defiance:
		g.Next = g.nextDefied()
	case DeliveryGap:
		g.Next = nextGap(g.main())
	case Blindspot:
		g.Next = g.nextBlind()
	}
}

// main is the most frequent cause that something can be done about: not a
// holdout, which is the comparison working, and not a row the graph has since
// been given.
func (g *Group) main() Cause {
	for _, c := range g.Causes {
		if c.Cause != CauseHoldout && c.Cause != CauseLearnedLater {
			return c.Cause
		}
	}
	return CauseNone
}

// nextDefied: a row that a check already stops needs the check looked at, and a
// row not certain enough to stop an agent needs a person before it is made one.
func (g *Group) nextDefied() Next {
	n := NextCompileCheck
	for _, f := range g.Findings {
		if f.G.Enforced {
			return NextFixCheck
		}
		if !f.G.Tier.Checkable() {
			n = NextReviewRow
		}
	}
	return n
}

func nextGap(c Cause) Next {
	switch c {
	case CauseCompaction, CauseCleared:
		return NextRedeliver
	case CauseSuppressed, CauseUserOnly:
		return NextReviewBudget
	case CauseLate, CauseUnordered:
		return NextDeliverSooner
	case CauseNotSeen, CauseShadow, CauseUnconfirmed:
		return NextFixChannel
	case CauseOtherAgent:
		return NextTellSubagent
	case CauseNever:
		return NextAddDelivery
	}
	return NextNone
}

// nextBlind: a failure no row covers is worth a row once it has happened twice,
// or once a person has said so.
func (g *Group) nextBlind() Next {
	switch g.main() {
	case CauseUnindexed:
		return NextIndex
	case CauseNoRow:
		n := 0
		for _, f := range g.Findings {
			for _, o := range f.D {
				if o.verdict() != Broken {
					continue
				}
				if o.Kind == ObsCorrection {
					return NextLearn
				}
				n++
			}
		}
		if n > 1 {
			return NextLearn
		}
		return NextWatch
	}
	return NextNone
}

// totals counts each bucket, every bucket listed.
func totals(gs []Group) []Total {
	out := []Total{}
	for _, b := range Buckets() {
		t := Total{Bucket: b}
		for _, g := range gs {
			if g.Bucket != b {
				continue
			}
			t.Groups++
			t.Findings += len(g.Findings)
			for _, f := range g.Findings {
				t.Observations += len(f.D)
			}
		}
		out = append(out, t)
	}
	return out
}

// tally counts each row across sessions.
type tally struct{ by map[string]*Row }

// add counts j's rows that a line or a reading is about. A session is on the
// side its lines put it on, and one with lines of both kinds is on neither. The
// treated side is every session a line was delivered to, whatever became of the
// line, and both sides are read from the first line on: dropping the sessions
// that lost the line would drop failures from one side alone.
func (t *tally) add(j *joined) {
	if t.by == nil {
		t.by = map[string]*Row{}
	}
	for id, g := range j.known {
		obs := slices.DeleteFunc(slices.Clone(j.saw), func(o Observation) bool { return o.Row != id })
		lines := j.told[id]
		if len(lines) == 0 && len(obs) == 0 {
			continue
		}
		r := t.by[id]
		if r == nil {
			r = &Row{}
			t.by[id] = r
		}
		r.G = *g
		r.Sessions++
		var given, held bool
		from := int64(-1)
		for _, e := range lines {
			if e.State != Delivered && e.State != HeldOut {
				continue
			}
			if from < 0 {
				from = e.Seq
			}
			held = held || e.State == HeldOut
			if e.State == Delivered {
				given = true
				r.use(j.used(g, e))
			}
		}
		if given {
			r.Delivered++
		}
		switch {
		case given && !held:
			r.Treated.add(obs, from)
		case held && !given:
			r.Holdout.add(obs, from)
		}
	}
}

func (r *Row) use(u Used) {
	i := slices.IndexFunc(r.Used, func(c UsedCount) bool { return c.Used == u })
	if i < 0 {
		i = len(r.Used)
		r.Used = append(r.Used, UsedCount{Used: u})
	}
	r.Used[i].N++
}

// add counts one session by its readings after seq from: broken if any was,
// held if the last held, undecided otherwise.
func (a *ArmCount) add(obs []Observation, from int64) {
	v := Unknown
	for _, o := range obs {
		if o.Seq <= from {
			continue
		}
		if v = o.verdict(); v == Broken {
			break
		}
	}
	switch v {
	case Held:
		a.Held++
	case Broken:
		a.Broken++
	default:
		a.Undecided++
	}
}

func (t *tally) rows() []Row {
	out := []Row{}
	for _, r := range t.by {
		slices.SortFunc(r.Used, func(a, b UsedCount) int {
			return cmp.Or(cmp.Compare(b.N, a.N), cmp.Compare(a.Used, b.Used))
		})
		if r.Used == nil {
			r.Used = []UsedCount{}
		}
		out = append(out, *r)
	}
	slices.SortFunc(out, func(a, b Row) int { return cmp.Compare(a.G.ID, b.G.ID) })
	return out
}
