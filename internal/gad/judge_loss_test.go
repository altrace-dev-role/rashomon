package gad

import "testing"

// TestW7A2b_H3_LossesNotReadWithholdDefiance: where a session's context was cut
// is read from its own file, and a file that does not read left no cut, which
// read as none: a line a compaction had taken still counted, and its break was
// the agent's defiance. With the losses unknown a line told before the break is
// not known to have still been there, so the break is a delivery gap with that
// for its cause, and a hold credits no line. A cut that is known keeps its own
// cause, a line no cut takes still counts, and a line with a reason of its own
// keeps that.
// Break: return CauseNone from why whatever Session.LossesUnknown says.
func TestW7A2b_H3_LossesNotReadWithholdDefiance(t *testing.T) {
	known := []Knowledge{know(FollowLeave)}
	durable := with(told(3), func(e *Exposure) { e.Durable = true })
	for _, c := range []struct {
		name    string
		in      Session
		bucket  Bucket
		cause   Cause
		counted bool
	}{
		{"told then broken, the losses not read",
			Session{Known: known, Told: []Exposure{told(3)}, Saw: []Observation{saw(5, Broken)}},
			DeliveryGap, CauseLossUnknown, false},
		{"a cut that is known keeps its cause",
			Session{Known: known, Told: []Exposure{told(3)}, Losses: []Loss{{Seq: 4, Form: "compact"}}, Saw: []Observation{saw(5, Broken)}},
			DeliveryGap, CauseCompaction, false},
		{"an instruction file is lost to no cut",
			Session{Known: known, Told: []Exposure{durable}, Saw: []Observation{saw(5, Broken)}},
			Defiance, CauseNone, true},
		{"told after keeps its own reason",
			Session{Known: known, Told: []Exposure{told(5)}, Saw: []Observation{saw(5, Broken)}},
			DeliveryGap, CauseLate, false},
		{"held out keeps its own reason",
			Session{Known: known, Told: []Exposure{with(told(3), func(e *Exposure) { e.State = HeldOut })}, Saw: []Observation{saw(5, Broken)}},
			DeliveryGap, CauseHoldout, false},
		{"a hold credits no line",
			Session{Known: known, Told: []Exposure{told(3)}, Saw: []Observation{saw(9, Held)}},
			Unsteered, CauseLossUnknown, false},
		{"a hold credits an instruction file",
			Session{Known: known, Told: []Exposure{durable}, Saw: []Observation{saw(9, Held)}},
			Compliance, CauseNone, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.in.LossesUnknown = true
			g, f := only(t, Judge(one(c.in), Options{}))
			if g.Bucket != c.bucket || f.Bucket != c.bucket || f.Cause != c.cause {
				t.Errorf("bucket %q cause %q, want %q %q", f.Bucket, f.Cause, c.bucket, c.cause)
			}
			if len(f.A) != 1 || f.A[0].Counted != c.counted || f.A[0].Why != c.cause {
				t.Errorf("the line reads %+v, want counted %v for %q", f.A, c.counted, c.cause)
			}
			if c.cause == CauseLossUnknown && g.Next != NextNone {
				t.Errorf("next %q: nothing is to be done about a row whose losses did not read", g.Next)
			}
		})
	}
	// With the losses read and none found, the same session is the agent's.
	_, f := only(t, Judge(one(Session{Known: known, Told: []Exposure{told(3)}, Saw: []Observation{saw(5, Broken)}}), Options{}))
	if f.Bucket != Defiance {
		t.Errorf("control: losses read and none found is %q, want %q", f.Bucket, Defiance)
	}
	if w := causeWords(CauseLossUnknown); w == string(CauseLossUnknown) {
		t.Errorf("no words for %q", w)
	}
}
