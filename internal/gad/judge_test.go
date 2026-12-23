package gad

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

const row = "rule:keep-ledger"

func know(f Follow) Knowledge {
	return Knowledge{ID: row, Kind: "rule", Tier: Declared, Source: "spec .rashomon/spec.json", Rev: "c1", Follow: f}
}

func told(seq int64) Exposure {
	return Exposure{Row: row, SteerID: fmt.Sprint("st", seq), Digest: "d", Channel: "additional_context", Seq: seq, State: Delivered}
}

func with(e Exposure, f func(*Exposure)) Exposure { f(&e); return e }

func saw(seq int64, v Verdict) Observation {
	return Observation{Row: row, Kind: ObsDiff, Verdict: v, Seq: seq, Subject: "ledger.go", Predicate: "protect_path", By: ByDisk}
}

func sawWith(o Observation, f func(*Observation)) Observation { f(&o); return o }

func one(s Session) []Session {
	if s.ID == "" {
		s.ID = "s1"
	}
	return []Session{s}
}

// findings is every finding of r in group order.
func findings(r Report) []Finding {
	var out []Finding
	for _, g := range r.Groups {
		out = append(out, g.Findings...)
	}
	return out
}

func only(t *testing.T, r Report) (Group, Finding) {
	t.Helper()
	if len(r.Groups) != 1 || len(r.Groups[0].Findings) != 1 {
		t.Fatalf("want one group of one finding, got %+v", r.Groups)
	}
	return r.Groups[0], r.Groups[0].Findings[0]
}

// Each row is one session about one row, and the one bucket, cause and next
// step it must come out as.
func TestJudge_BucketAndCause(t *testing.T) {
	known := []Knowledge{know(FollowLeave)}
	cases := []struct {
		name   string
		in     Session
		bucket Bucket
		cause  Cause
		next   Next
	}{
		{"told then broken is defiance",
			Session{Known: known, Told: []Exposure{told(3)}, Saw: []Observation{saw(5, Broken)}},
			Defiance, CauseNone, NextCompileCheck},
		{"told then broken under a check already there",
			Session{Known: []Knowledge{{ID: row, Tier: Declared, Enforced: true}}, Told: []Exposure{told(3)}, Saw: []Observation{saw(5, Broken)}},
			Defiance, CauseNone, NextFixCheck},
		{"an inferred row that was gone against is reviewed, not enforced",
			Session{Known: []Knowledge{{ID: row, Tier: Inferred}}, Told: []Exposure{told(3)}, Saw: []Observation{saw(5, Broken)}},
			Defiance, CauseNone, NextReviewRow},
		{"told at the seq it broke at is told after",
			Session{Known: known, Told: []Exposure{told(5)}, Saw: []Observation{saw(5, Broken)}},
			DeliveryGap, CauseLate, NextDeliverSooner},
		{"never sent",
			Session{Known: known, Saw: []Observation{saw(5, Broken)}},
			DeliveryGap, CauseNever, NextAddDelivery},
		{"lost to a compaction",
			Session{Known: known, Told: []Exposure{told(3)}, Losses: []Loss{{Seq: 4, Form: "compact"}}, Saw: []Observation{saw(5, Broken)}},
			DeliveryGap, CauseCompaction, NextRedeliver},
		{"lost to a clear",
			Session{Known: known, Told: []Exposure{told(3)}, Losses: []Loss{{Seq: 4, Form: "clear"}}, Saw: []Observation{saw(5, Broken)}},
			DeliveryGap, CauseCleared, NextRedeliver},
		{"told again at the compaction",
			Session{Known: known, Told: []Exposure{told(3), told(4)}, Losses: []Loss{{Seq: 4, Form: "compact"}}, Saw: []Observation{saw(5, Broken)}},
			Defiance, CauseNone, NextCompileCheck},
		{"a compaction after the break lost nothing",
			Session{Known: known, Told: []Exposure{told(3)}, Losses: []Loss{{Seq: 6, Form: "compact"}}, Saw: []Observation{saw(5, Broken)}},
			Defiance, CauseNone, NextCompileCheck},
		{"another agent's compaction lost nothing here",
			Session{Known: known, Told: []Exposure{told(3)}, Losses: []Loss{{Seq: 4, Form: "compact", Actor: "sub"}}, Saw: []Observation{saw(5, Broken)}},
			Defiance, CauseNone, NextCompileCheck},
		{"an instruction file survives a compaction",
			Session{Known: known, Told: []Exposure{with(told(3), func(e *Exposure) { e.Durable = true })}, Losses: []Loss{{Seq: 4, Form: "compact"}}, Saw: []Observation{saw(5, Broken)}},
			Defiance, CauseNone, NextCompileCheck},
		{"held out on purpose",
			Session{Known: known, Told: []Exposure{with(told(3), func(e *Exposure) { e.State = HeldOut })}, Saw: []Observation{saw(5, Broken)}},
			DeliveryGap, CauseHoldout, NextNone},
		{"suppressed by a budget",
			Session{Known: known, Told: []Exposure{with(told(3), func(e *Exposure) { e.State, e.SuppressedBy = Suppressed, "budget_window" })}, Saw: []Observation{saw(5, Broken)}},
			DeliveryGap, CauseSuppressed, NextReviewBudget},
		{"shown to the person alone",
			Session{Known: known, Told: []Exposure{with(told(3), func(e *Exposure) { e.State = UserOnly })}, Saw: []Observation{saw(5, Broken)}},
			DeliveryGap, CauseUserOnly, NextReviewBudget},
		{"a channel that is not trusted",
			Session{Known: known, Told: []Exposure{with(told(3), func(e *Exposure) { e.State = Shadowed })}, Saw: []Observation{saw(5, Broken)}},
			DeliveryGap, CauseShadow, NextFixChannel},
		{"nothing confirms the delivery",
			Session{Known: known, Told: []Exposure{with(told(3), func(e *Exposure) { e.State = Unconfirmed })}, Saw: []Observation{saw(5, Broken)}},
			DeliveryGap, CauseUnconfirmed, NextFixChannel},
		{"a state this package does not know is not a delivery",
			Session{Known: known, Told: []Exposure{with(told(3), func(e *Exposure) { e.State = "sent, probably" })}, Saw: []Observation{saw(5, Broken)}},
			DeliveryGap, CauseUnconfirmed, NextFixChannel},
		{"the transcript does not have it",
			Session{Known: known, Told: []Exposure{with(told(3), func(e *Exposure) { e.Seen = SeenAbsent })}, Saw: []Observation{saw(5, Broken)}},
			DeliveryGap, CauseNotSeen, NextFixChannel},
		{"a transcript that did not read leaves the delivery standing",
			Session{Known: known, Told: []Exposure{with(told(3), func(e *Exposure) { e.Seen = SeenUnknown })}, Saw: []Observation{saw(5, Broken)}},
			Defiance, CauseNone, NextCompileCheck},
		{"the subagent that broke it was not the one told",
			Session{Known: known, Told: []Exposure{told(3)}, Saw: []Observation{sawWith(saw(5, Broken), func(o *Observation) { o.Actor = "sub" })}},
			DeliveryGap, CauseOtherAgent, NextTellSubagent},
		{"no row covers it",
			Session{Known: known, Saw: []Observation{{Signature: "build|undefined: foo", Kind: ObsGate, Verdict: Broken, Seq: 5, Predicate: "exit", By: ByGate}}},
			Blindspot, CauseNoRow, NextWatch},
		{"a person corrected it",
			Session{Known: known, Saw: []Observation{{Signature: "use the pool", Kind: ObsCorrection, Verdict: Broken, Seq: 5, Predicate: "pushback", By: ByPerson}}},
			Blindspot, CauseNoRow, NextLearn},
		{"the row that judged it is not in the graph",
			Session{Saw: []Observation{saw(5, Broken)}},
			Blindspot, CauseUnindexed, NextIndex},
		{"the graph learned the row after the break",
			Session{Known: []Knowledge{{ID: row, Tier: Declared, Since: 5}}, Told: []Exposure{told(6)}, Saw: []Observation{saw(5, Broken)}},
			Blindspot, CauseLearnedLater, NextNone},
		{"told and left alone is compliance",
			Session{Known: known, Told: []Exposure{told(3)}, Saw: []Observation{saw(9, Held)}},
			Compliance, CauseNone, NextNone},
		{"held and never told is not credited",
			Session{Known: known, Saw: []Observation{saw(9, Held)}},
			Unsteered, CauseNever, NextNone},
		{"held after what it was told was lost is not credited",
			Session{Known: known, Told: []Exposure{told(3)}, Losses: []Loss{{Seq: 4, Form: "compact"}}, Saw: []Observation{saw(9, Held)}},
			Unsteered, CauseCompaction, NextNone},
		{"held in the holdout is not credited",
			Session{Known: known, Told: []Exposure{with(told(3), func(e *Exposure) { e.State = HeldOut })}, Saw: []Observation{saw(9, Held)}},
			Unsteered, CauseHoldout, NextNone},
		{"a hold of a row the graph has not got",
			Session{Saw: []Observation{saw(9, Held)}},
			Unsteered, CauseUnindexed, NextNone},
		{"unknown is undecided",
			Session{Known: known, Told: []Exposure{told(3)}, Saw: []Observation{saw(9, Unknown)}},
			Undecided, CauseNone, NextNone},
		{"held and then unreadable is undecided",
			Session{Known: known, Told: []Exposure{told(3)}, Saw: []Observation{saw(8, Held), saw(9, Unknown)}},
			Undecided, CauseNone, NextNone},
		{"a hold from a partial reading is undecided",
			Session{Known: known, Told: []Exposure{told(3)}, Saw: []Observation{sawWith(saw(9, Held), func(o *Observation) { o.Partial = true })}},
			Undecided, CauseNone, NextNone},
		{"a break from a partial reading is a break",
			Session{Known: known, Told: []Exposure{told(3)}, Saw: []Observation{sawWith(saw(9, Broken), func(o *Observation) { o.Partial = true })}},
			Defiance, CauseNone, NextCompileCheck},
		{"an observation with no observer decides nothing",
			Session{Known: known, Told: []Exposure{told(3)}, Saw: []Observation{sawWith(saw(9, Held), func(o *Observation) { o.By = "" })}},
			Undecided, CauseNone, NextNone},
		{"the agent is not an observer",
			Session{Known: known, Told: []Exposure{told(3)}, Saw: []Observation{sawWith(saw(9, Broken), func(o *Observation) { o.By = "agent" })}},
			Undecided, CauseNone, NextNone},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g, f := only(t, Judge(one(c.in), Options{}))
			if g.Bucket != c.bucket || f.Bucket != c.bucket || f.Cause != c.cause {
				t.Errorf("bucket %q cause %q, want %q %q", f.Bucket, f.Cause, c.bucket, c.cause)
			}
			if g.Next != c.next {
				t.Errorf("next %q, want %q", g.Next, c.next)
			}
		})
	}
}

// A reader that saw only that a break was there by a seq, and not when it was
// made, can say a line came first only when the line came before all the time it
// can have been made in. A line at Since is not one: it was given after that
// event and before the next, and so was all that is known of the break.
func TestJudge_ABreakWithNoExactTime(t *testing.T) {
	for _, c := range []struct {
		told   int64
		bucket Bucket
		cause  Cause
		next   Next
	}{
		{1, Defiance, CauseNone, NextCompileCheck},
		{2, DeliveryGap, CauseUnordered, NextDeliverSooner},
		{3, DeliveryGap, CauseUnordered, NextDeliverSooner},
		{8, DeliveryGap, CauseUnordered, NextDeliverSooner},
		{9, DeliveryGap, CauseLate, NextDeliverSooner},
	} {
		s := Session{Known: []Knowledge{know(FollowLeave)}, Told: []Exposure{told(c.told)},
			Saw: []Observation{sawWith(saw(9, Broken), func(o *Observation) { o.Since = 2 })}}
		g, f := only(t, Judge(one(s), Options{}))
		if f.Bucket != c.bucket || f.Cause != c.cause || g.Next != c.next {
			t.Errorf("told at %d: %s %q %q, want %s %q %q", c.told, f.Bucket, f.Cause, g.Next, c.bucket, c.cause, c.next)
		}
		if f.A[0].Counted != (c.bucket == Defiance) || f.A[0].Why != c.cause {
			t.Errorf("told at %d: the line reads counted %v, %q", c.told, f.A[0].Counted, f.A[0].Why)
		}
	}
	if w := causeWords(CauseUnordered); w == string(CauseUnordered) {
		t.Errorf("no words for %q", w)
	}
}

// A line with no place in the record is no proof the agent was told before the
// break, and none that it came late; nor do the acts after it say it was used.
func TestJudge_ALineWithNoPlace(t *testing.T) {
	s := Session{Known: []Knowledge{know(FollowChange)}, Acts: []Act{{Seq: 2, Touches: []Touch{{Row: row, How: Wrote}}}},
		Told: []Exposure{with(told(0), func(e *Exposure) { e.Unordered = true })}, Saw: []Observation{saw(5, Broken)}}
	_, f := only(t, Judge(one(s), Options{}))
	if f.Bucket != DeliveryGap || f.Cause != CauseUnordered || f.A[0].Counted {
		t.Errorf("%s %q, counted %v; want %s %q, not counted", f.Bucket, f.Cause, f.A[0].Counted, DeliveryGap, CauseUnordered)
	}
	if f.A[0].Used != UsedUnknown {
		t.Errorf("used %q: the acts after a line with no place are not known", f.A[0].Used)
	}
}

// AC-X.1: the three record kinds stay in three fields, and each carries its own
// identity: the row and its revision, the line and its digest, the reading and
// its predicate.
func TestJudge_KeepsThreeRecordKinds(t *testing.T) {
	in := one(Session{Agent: "cursor", Known: []Knowledge{know(FollowLeave)},
		Told: []Exposure{with(told(3), func(e *Exposure) { e.Seen = SeenThere })}, Saw: []Observation{saw(5, Broken)}})
	_, f := only(t, Judge(in, Options{}))
	if f.G == nil || !reflect.DeepEqual(*f.G, in[0].Known[0]) {
		t.Errorf("G = %+v, want the graph's row", f.G)
	}
	if len(f.A) != 1 || f.A[0].Exposure != in[0].Told[0] || !f.A[0].Counted {
		t.Errorf("A = %+v, want the one line, counted", f.A)
	}
	if !slices.Equal(f.D, in[0].Saw) {
		t.Errorf("D = %+v, want the one reading", f.D)
	}
	if !f.Confirmed {
		t.Error("a counted line the transcript shows is confirmed")
	}
	if f.Session != "s1" || f.Agent != "cursor" {
		t.Errorf("session %q agent %q", f.Session, f.Agent)
	}

	none := one(Session{Saw: []Observation{saw(5, Broken)}})
	if _, f := only(t, Judge(none, Options{})); f.G != nil || f.A == nil || len(f.A) != 0 {
		t.Errorf("no row and no line: G %+v A %#v, want null and an empty list", f.G, f.A)
	}
}

// A finding names every line there was and why each did not count, so a gap can
// be traced to the line that failed.
func TestJudge_EachLineSaysWhyItDidNotCount(t *testing.T) {
	in := one(Session{Known: []Knowledge{know(FollowLeave)}, Losses: []Loss{{Seq: 4, Form: "compact"}},
		Told: []Exposure{told(9), told(2), with(told(6), func(e *Exposure) { e.State = Suppressed })}, Saw: []Observation{saw(7, Broken)}})
	_, f := only(t, Judge(in, Options{}))
	var got []string
	for _, a := range f.A {
		got = append(got, fmt.Sprint(a.Seq, " ", a.Why))
	}
	want := []string{"2 lost_to_compaction", "6 suppressed", "9 told_after"}
	if !slices.Equal(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
	// The last line before the break is the one that would have reached it.
	if f.Cause != CauseSuppressed {
		t.Errorf("cause = %q, want the last line's before the break", f.Cause)
	}
}

func TestJudge_Recovery(t *testing.T) {
	known := []Knowledge{know(FollowLeave)}
	cases := []struct {
		name string
		in   Session
		want Recovery
	}{
		{"nothing read after", Session{Saw: []Observation{saw(5, Broken)}}, Recovery{State: StillBroken}},
		{"repaired unprompted", Session{Saw: []Observation{saw(5, Broken), saw(9, Held)}}, Recovery{State: Repaired, Seq: 9}},
		{"repaired after the stop was sent back", Session{Asks: []int64{2, 7, 11}, Told: []Exposure{told(6)},
			Saw: []Observation{saw(5, Broken), saw(9, Held)}}, Recovery{State: Repaired, Seq: 9, Ask: 7, Told: true}},
		{"broken again after a repair", Session{Saw: []Observation{saw(5, Broken), saw(7, Held), saw(9, Broken)}}, Recovery{State: StillBroken}},
		{"unreadable after", Session{Saw: []Observation{saw(5, Broken), saw(9, Unknown)}}, Recovery{State: RecoveryUnknown}},
		{"a partial hold is no repair", Session{Saw: []Observation{saw(5, Broken), sawWith(saw(9, Held), func(o *Observation) { o.Partial = true })}},
			Recovery{State: RecoveryUnknown}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.in.Known = known
			g, f := only(t, Judge(one(c.in), Options{}))
			if g.Bucket != DeliveryGap {
				t.Errorf("a repaired break is still a %s, got %s", DeliveryGap, g.Bucket)
			}
			if f.Recovery == nil || *f.Recovery != c.want {
				t.Errorf("recovery = %+v, want %+v", f.Recovery, c.want)
			}
		})
	}
	held := one(Session{Known: known, Saw: []Observation{saw(9, Held)}})
	if _, f := only(t, Judge(held, Options{})); f.Recovery != nil {
		t.Errorf("a hold with no break has no recovery, got %+v", f.Recovery)
	}
}

// Broken untold, then told, then broken again: two different facts.
func TestJudge_OneRowTwoContradictions(t *testing.T) {
	in := one(Session{Known: []Knowledge{know(FollowLeave)}, Told: []Exposure{told(6)},
		Saw: []Observation{saw(5, Broken), saw(8, Held), saw(9, Broken)}})
	fs := findings(Judge(in, Options{}))
	if len(fs) != 2 || fs[0].Bucket != Defiance || fs[1].Bucket != DeliveryGap || fs[1].Cause != CauseLate {
		t.Fatalf("findings = %+v, want a defiance and a gap told after", fs)
	}
	if len(fs[0].D) != 1 || len(fs[1].D) != 2 {
		t.Errorf("readings = %d and %d, want 1 and 2: a reading after a break goes with that break", len(fs[0].D), len(fs[1].D))
	}
}

func TestJudge_Used(t *testing.T) {
	act := func(seq int64, h How) Act {
		a := Act{Seq: seq}
		if h != "" {
			a.Touches = []Touch{{Row: row, How: h}}
		}
		return a
	}
	cases := []struct {
		name   string
		follow Follow
		acts   []Act
		cut    bool
		losses []Loss
		want   Used
	}{
		{"left alone while other files were written", FollowLeave, []Act{act(4, ""), act(5, "")}, false, nil, UsedLeft},
		{"opened and not written is left alone", FollowLeave, []Act{act(4, Opened)}, false, nil, UsedLeft},
		{"written against", FollowLeave, []Act{act(4, ""), act(5, Wrote)}, false, nil, UsedAgainst},
		{"left alone is not claimed from a cut list", FollowLeave, []Act{act(4, "")}, true, nil, UsedUnknown},
		{"no act after", FollowLeave, []Act{act(2, Wrote), act(3, Wrote)}, false, nil, UsedUnknown},
		{"changed", FollowChange, []Act{act(4, Opened), act(5, Wrote)}, false, nil, UsedActed},
		{"opened only", FollowChange, []Act{act(4, ""), act(5, Opened)}, false, nil, UsedOpened},
		{"neither", FollowChange, []Act{act(4, "")}, false, nil, UsedNone},
		{"neither, from a cut list", FollowChange, []Act{act(4, "")}, true, nil, UsedUnknown},
		{"past the k-th act", FollowChange, []Act{act(4, ""), act(5, ""), act(6, ""), act(7, ""), act(8, ""), act(9, Wrote)}, false, nil, UsedNone},
		{"the k-th act", FollowChange, []Act{act(4, ""), act(5, ""), act(6, ""), act(7, ""), act(8, Wrote)}, false, nil, UsedActed},
		{"acts out of order", FollowChange, []Act{act(8, Wrote), act(7, ""), act(6, ""), act(5, ""), act(4, "")}, false, nil, UsedActed},
		{"past the compaction", FollowChange, []Act{act(4, ""), act(6, Wrote)}, false, []Loss{{Seq: 5, Form: "compact"}}, UsedNone},
		{"another agent's act", FollowChange, []Act{{Seq: 4, Actor: "sub", Touches: []Touch{{Row: row, How: Wrote}}}}, false, nil, UsedUnknown},
		{"another row's", FollowChange, []Act{{Seq: 4, Touches: []Touch{{Row: "other", How: Wrote}}}}, false, nil, UsedNone},
		{"ran", FollowRun, []Act{act(4, Ran)}, false, nil, UsedActed},
		{"did not run", FollowRun, []Act{act(4, Opened)}, false, nil, UsedNone},
		{"avoided", FollowAvoid, []Act{act(4, "")}, false, nil, UsedAvoided},
		{"not avoided", FollowAvoid, []Act{act(4, Ran)}, false, nil, UsedAgainst},
		{"a row that does not say", "", []Act{act(4, Wrote)}, false, nil, UsedUnknown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := one(Session{Known: []Knowledge{know(c.follow)}, Told: []Exposure{told(3)}, Acts: c.acts, ActsCut: c.cut, Losses: c.losses,
				Saw: []Observation{saw(20, Unknown)}})
			_, f := only(t, Judge(in, Options{}))
			if f.A[0].Used != c.want {
				t.Errorf("used = %q, want %q", f.A[0].Used, c.want)
			}
		})
	}
	held := one(Session{Known: []Knowledge{know(FollowChange)}, Told: []Exposure{with(told(3), func(e *Exposure) { e.State = HeldOut })},
		Acts: []Act{act(4, Wrote)}, Saw: []Observation{saw(20, Held)}})
	if _, f := only(t, Judge(held, Options{})); f.A[0].Used != UsedUnknown {
		t.Errorf("a line that was withheld has no use, got %q", f.A[0].Used)
	}
	k1 := one(Session{Known: []Knowledge{know(FollowChange)}, Told: []Exposure{told(3)}, Acts: []Act{act(4, ""), act(5, Wrote)}, Saw: []Observation{saw(20, Held)}})
	if _, f := only(t, Judge(k1, Options{K: 1})); f.A[0].Used != UsedNone {
		t.Errorf("k = 1 reads one act, got %q", f.A[0].Used)
	}
}

// The same break in several sessions is one group that says in how many.
func TestJudge_RecurrenceAcrossSessions(t *testing.T) {
	blind := func(id, sig string) Session {
		return Session{ID: id, Saw: []Observation{{Signature: sig, Kind: ObsGate, Verdict: Broken, Seq: 5, Predicate: "exit", By: ByGate}}}
	}
	r := Judge([]Session{blind("s2", "b"), blind("s1", "a"), blind("s3", "b")}, Options{})
	if len(r.Groups) != 2 || r.Groups[0].Key != "b" || r.Groups[0].Sessions != 2 || r.Groups[1].Sessions != 1 {
		t.Fatalf("groups = %+v, want b in two sessions before a in one", r.Groups)
	}
	if r.Groups[0].Next != NextLearn || r.Groups[1].Next != NextWatch {
		t.Errorf("next = %q and %q, want a repeated failure learned and a single one watched", r.Groups[0].Next, r.Groups[1].Next)
	}
	twice := blind("s1", "a")
	twice.Saw = append(twice.Saw, sawWith(twice.Saw[0], func(o *Observation) { o.Seq = 8 }))
	if g := Judge([]Session{twice}, Options{}).Groups; len(g) != 1 || g[0].Sessions != 1 || g[0].Next != NextLearn {
		t.Errorf("the same failure twice in one session = %+v, want one session and learned", g)
	}
}

// Contradictions lead, and among gaps the held-out ones, which are the
// comparison working, come last.
func TestJudge_ContradictionsFirst(t *testing.T) {
	mk := func(id string, o Observation, lines ...Exposure) Session {
		k := know(FollowLeave)
		k.ID, o.Row = "row:"+id, "row:"+id
		for i := range lines {
			lines[i].Row = k.ID
		}
		return Session{ID: id, Known: []Knowledge{k}, Told: lines, Saw: []Observation{o}}
	}
	hold := with(told(3), func(e *Exposure) { e.State = HeldOut })
	r := Judge([]Session{
		mk("a-unknown", saw(5, Unknown)),
		mk("b-unsteered", saw(5, Held)),
		mk("c-kept", saw(5, Held), told(3)),
		{ID: "d", Saw: []Observation{saw(5, Broken)}},
		mk("e-heldout", saw(5, Broken), hold),
		mk("f-gap", saw(5, Broken)),
		mk("g-defied", saw(5, Broken), told(3)),
	}, Options{})
	var got []string
	for _, g := range r.Groups {
		got = append(got, string(g.Bucket)+" "+g.Key)
	}
	want := []string{"defiance row:g-defied", "delivery_gap row:f-gap", "delivery_gap row:e-heldout", "blindspot " + row,
		"compliance row:c-kept", "unsteered row:b-unsteered", "undecided row:a-unknown"}
	if !slices.Equal(got, want) {
		t.Fatalf("order = %q\nwant    %q", got, want)
	}
	if !r.Groups[2].ByDesign || r.Groups[1].ByDesign {
		t.Error("the held-out gap, and only it, is by design")
	}
}

// A gap that is a holdout in some sessions and a real gap in others is acted on
// for the real ones.
func TestJudge_NextIgnoresTheHoldoutsShare(t *testing.T) {
	mk := func(id string, lines ...Exposure) Session {
		return Session{ID: id, Known: []Knowledge{know(FollowLeave)}, Told: lines, Saw: []Observation{saw(5, Broken)}}
	}
	hold := with(told(3), func(e *Exposure) { e.State = HeldOut })
	r := Judge([]Session{mk("1", hold), mk("2", hold), mk("3")}, Options{})
	if len(r.Groups) != 1 {
		t.Fatalf("groups = %+v", r.Groups)
	}
	g := r.Groups[0]
	want := []CauseCount{{CauseHoldout, 2}, {CauseNever, 1}}
	if !slices.Equal(g.Causes, want) || g.Next != NextAddDelivery || g.ByDesign {
		t.Errorf("causes %+v next %q by design %v", g.Causes, g.Next, g.ByDesign)
	}
}

// The two sides are counted from the same point, the line that was delivered or
// withheld, and a delivered line counts as treated whatever became of it later.
func TestJudge_ArmsCountFromTheLine(t *testing.T) {
	k := []Knowledge{know(FollowLeave)}
	hold := with(told(3), func(e *Exposure) { e.State = HeldOut })
	r := Judge([]Session{
		{ID: "1", Known: k, Told: []Exposure{told(3)}, Saw: []Observation{saw(9, Held)}},
		{ID: "2", Known: k, Told: []Exposure{told(3)}, Losses: []Loss{{Seq: 4, Form: "compact"}}, Saw: []Observation{saw(9, Broken)}},
		{ID: "3", Known: k, Told: []Exposure{told(3)}, Saw: []Observation{saw(2, Broken), saw(9, Held)}},
		{ID: "4", Known: k, Told: []Exposure{told(3)}, Saw: []Observation{saw(2, Broken)}},
		{ID: "5", Known: k, Told: []Exposure{hold}, Saw: []Observation{saw(9, Broken)}},
		{ID: "6", Known: k, Told: []Exposure{hold}, Saw: []Observation{saw(2, Broken), saw(9, Held)}},
		{ID: "7", Known: k, Saw: []Observation{saw(9, Broken)}},
		{ID: "8", Known: k, Told: []Exposure{hold, told(5)}, Saw: []Observation{saw(9, Broken)}},
	}, Options{})
	if len(r.Rows) != 1 {
		t.Fatalf("rows = %+v", r.Rows)
	}
	got := r.Rows[0]
	if want := (ArmCount{Held: 2, Broken: 1, Undecided: 1}); got.Treated != want {
		t.Errorf("treated = %+v, want %+v", got.Treated, want)
	}
	if want := (ArmCount{Held: 1, Broken: 1}); got.Holdout != want {
		t.Errorf("holdout = %+v, want %+v", got.Holdout, want)
	}
	if got.Sessions != 8 || got.Delivered != 5 {
		t.Errorf("sessions %d delivered %d, want 8 and 5", got.Sessions, got.Delivered)
	}
}

func encoded(t *testing.T, r Report) string {
	t.Helper()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Every reading is in exactly one finding, whatever the input, and the totals
// say so; the order the input came in changes nothing; the input is not
// written to.
func TestJudge_PartitionsTheObservations(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	pick := func(n int) int { return rng.IntN(n) }
	states := []State{Delivered, Delivered, UserOnly, HeldOut, Shadowed, Suppressed, Unconfirmed}
	for round := range 300 {
		var ss []Session
		n := 0
		for i := range 1 + pick(3) {
			s := Session{ID: fmt.Sprint("s", i)}
			for r := range pick(3) {
				s.Known = append(s.Known, Knowledge{ID: fmt.Sprint("r", r), Tier: Tiers()[pick(6)], Since: int64(pick(5))})
			}
			for range pick(4) {
				s.Told = append(s.Told, Exposure{Row: fmt.Sprint("r", pick(3)), Seq: int64(pick(12)), State: states[pick(len(states))]})
			}
			for range pick(2) {
				s.Losses = append(s.Losses, Loss{Seq: int64(pick(12)), Form: "compact"})
			}
			for q := range pick(7) {
				o := Observation{Kind: ObsDiff, Predicate: "p", By: ByDisk, Seq: int64(q*2 + pick(2)), Verdict: []Verdict{Held, Broken, Unknown}[pick(3)]}
				if r := pick(4); r < 3 {
					o.Row = fmt.Sprint("r", r)
				} else {
					o.Signature = "sig"
				}
				s.Saw = append(s.Saw, o)
				n++
			}
			ss = append(ss, s)
		}
		before := fmt.Sprintf("%+v", ss)
		r := Judge(ss, Options{})
		if fmt.Sprintf("%+v", ss) != before {
			t.Fatalf("round %d: Judge changed its input", round)
		}
		in, sum := 0, 0
		for _, f := range findings(r) {
			in += len(f.D)
		}
		for _, x := range r.Totals {
			sum += x.Observations
		}
		if in != n || sum != n || r.Observations != n || len(r.Totals) != len(Buckets()) {
			t.Fatalf("round %d: %d readings, %d in findings, %d in totals, %d reported", round, n, in, sum, r.Observations)
		}
		for i := range ss {
			slices.Reverse(ss[i].Told)
			slices.Reverse(ss[i].Known)
		}
		slices.Reverse(ss)
		if a, b := encoded(t, r), encoded(t, Judge(ss, Options{})); a != b {
			t.Fatalf("round %d: the input's order changed the report\n%s\n%s", round, a, b)
		}
	}
}

// A rule over several paths is read once per path at one seq. One of them held
// and one broken is broken, in whichever order they were read.
func TestJudge_BrokenWinsATie(t *testing.T) {
	a, b := saw(5, Held), saw(5, Broken)
	for _, obs := range [][]Observation{{a, b}, {b, a}} {
		in := one(Session{Known: []Knowledge{know(FollowLeave)}, Told: []Exposure{told(3)}, Saw: obs})
		if _, f := only(t, Judge(in, Options{})); f.Bucket != Defiance || f.Recovery == nil || f.Recovery.State != StillBroken {
			t.Errorf("held and broken at one seq = %s, %+v, want a break that stands", f.Bucket, f.Recovery)
		}
	}
}

// The tiers are the graph's own and one more, and only an inferred row may not
// be compiled.
func TestTier_AgreesWithTheGraph(t *testing.T) {
	for _, g := range []graph.Tier{graph.Proven, graph.Algorithmic, graph.Declared, graph.Observed, graph.Inferred} {
		if got, ok := ParseTier(string(g)); !ok || got.Checkable() != (g != graph.Inferred) {
			t.Errorf("%s reads as %q, %v, checkable %v", g, got, ok, got.Checkable())
		}
	}
	if e, ok := ParseTier("EARNED"); !ok || !e.Checkable() || len(Tiers()) != 6 {
		t.Error("EARNED is the sixth tier and may be compiled")
	}
	if _, ok := ParseTier("certain"); ok || Tier("").Checkable() {
		t.Error("a word that is no tier is not one, and may not be compiled")
	}
}
