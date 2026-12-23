package learn

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/steer"
)

const pairLesson = "mined-pytest.abcde"

// pairSession is the session of mistake: the act fails (steps 0 and 1) and
// is run again and passes (steps 2 and 3). The record kept each call and
// each result at a seq of its own, and the lesson's trigger fired at the
// failure, whose execution landed at seq 11.
func pairSession(t *testing.T) (PairSession, []Lesson) {
	t.Helper()
	steps, k, _ := mistake(t)
	ls := Lesson{ID: pairLesson, Tier: TierProbation, Text: "x", ApprovedUnixMS: 1, Key: &k, Mode: ModeCorrective}
	return PairSession{ID: "s1", Steps: steps, Seqs: []int64{10, 11, 20, 21}, AtUnixMS: 77,
		Shown: []Shown{{Key: pairLesson, AfterSeq: 11, Held: true}}}, []Lesson{ls, {ID: "plain", Tier: TierProbation, Text: "y"}}
}

// again makes the mistake once more at the end of s, at seqs 30 to 41.
func again(s *PairSession) {
	run(&s.Steps, rerunCmd, false)
	run(&s.Steps, rerunCmd, true)
	s.Seqs = append(s.Seqs, 30, 31, 40, 41)
}

// TestROW8_APairsFirstRowIsItsTrigger: a lesson given at a trigger makes a
// pair, and the pair's first row says what the window after the trigger
// shows so far. Every seq of the row is the record's: the trigger and the
// given list are the line's after_seq, the evidence is the seq of the step
// that shows the label, and the row's own seq is the last the session
// reached, so a row is in one order with the steer lines it joins.
func TestROW8_APairsFirstRowIsItsTrigger(t *testing.T) {
	s, lessons := pairSession(t)
	rows, left := PairRows(lessons, nil, s)
	want := []LabelV3{{V: 3, LessonID: pairLesson, SessionID: "s1", AtUnixMS: 77, Seq: 21, Label: steer.LabelConfirmed, Rule: RuleV2,
		EvidenceSeq: 20, Arm: ArmHoldout, Mode: ModeCorrective, TriggerSeq: 11, Given: []int64{11}, Opportunities: 1}}
	if !reflect.DeepEqual(rows, want) || len(left) != 0 {
		t.Fatalf("rows %+v, left %+v\nwant %+v", rows, left, want)
	}
	if _, err := rows[0].Line(); err != nil {
		t.Errorf("the row is not one the ledger takes: %v", err)
	}
	// The arm is the first line's: a note that was given is the treated arm.
	s.Shown[0].Held = false
	if rows, _ := PairRows(lessons, nil, s); len(rows) != 1 || rows[0].Arm != ArmTreated {
		t.Errorf("a given note: %+v, want the treated arm", rows)
	}
	// A lesson with no key is the prompt path's and makes no pair; neither
	// does a key that names no lesson of the ledger.
	s.Shown = []Shown{{Key: "plain", AfterSeq: 11}, {Key: UncheckedKey, AfterSeq: 11}, {Key: "gone", AfterSeq: 11}}
	if rows, left := PairRows(lessons, nil, s); len(rows) != 0 || len(left) != 0 {
		t.Errorf("lines of no keyed lesson: rows %+v, left %+v; want none", rows, left)
	}
}

// TestROW8_ARowIsAppendedOnlyWhereTheLabelMovesOrThePairCloses: section 7.2
// (a row at each Stop where the label moves up) and 7.1 (only a closed pair
// moves a tier). The effects reader takes a pair by its latest row and
// counts it only when that row is closed (Observations), so a session that
// ends with its label where it was still gets one closing row, and then no
// more.
func TestROW8_ARowIsAppendedOnlyWhereTheLabelMovesOrThePairCloses(t *testing.T) {
	s, lessons := pairSession(t)
	ledger, _ := PairRows(lessons, nil, s)
	if rows, _ := PairRows(lessons, ledger, s); len(rows) != 0 {
		t.Fatalf("a second Stop with nothing new wrote %+v", rows)
	}
	// The mistake comes back, and the lesson is given again after a
	// compaction: one pair still, refuted at the failure's seq.
	again(&s)
	s.Shown = append(s.Shown, Shown{Key: DeliveryKey(pairLesson, "0f3c2a9e1b77"), AfterSeq: 31, Held: true})
	rows, _ := PairRows(lessons, ledger, s)
	if len(rows) != 1 || rows[0].Label != steer.LabelRefuted || rows[0].EvidenceSeq != 31 || rows[0].Closed ||
		rows[0].TriggerSeq != 11 || !reflect.DeepEqual(rows[0].Given, []int64{11, 31}) || rows[0].Seq != 41 {
		t.Fatalf("after the recurrence: %+v; want one open refuted row, evidence 31, trigger 11, given [11 31], seq 41", rows)
	}
	ledger = append(ledger, rows...)
	// The session ends: the label is where it was, and the pair closes.
	s.Closed = true
	rows, _ = PairRows(lessons, ledger, s)
	if len(rows) != 1 || rows[0].Label != steer.LabelRefuted || !rows[0].Closed {
		t.Fatalf("at the session's end: %+v; want one closing row, still refuted", rows)
	}
	ledger = append(ledger, rows...)
	if rows, _ := PairRows(lessons, ledger, s); len(rows) != 0 {
		t.Errorf("a closed pair was written again: %+v", rows)
	}
	if obs := Observations(ledger, "dev", "repo"); len(obs) != 1 || !obs[0].Recurred || obs[0].Arm != ArmHoldout {
		t.Errorf("the effects reader counts %+v; want the one closed pair, recurred, held back", obs)
	}
	// A row of another session, or of another lesson, is not this pair's.
	other := []LabelV3{{V: 3, LessonID: pairLesson, SessionID: "s2", Label: steer.LabelRefuted, Closed: true},
		{V: 3, LessonID: "plain", SessionID: "s1", Label: steer.LabelRefuted, Closed: true}}
	if rows, _ := PairRows(lessons, other, s); len(rows) != 1 {
		t.Errorf("rows of other pairs stood in for this one: %+v", rows)
	}
}

// TestROW8_APairThatCannotBeLabeledIsNamed: a pair whose trigger the steps
// do not hold, one of a session that ran with every note withheld, and one
// whose key's kind has no rule get no row, and each is named with its
// reason, so a count of pairs never drops one in silence.
func TestROW8_APairThatCannotBeLabeledIsNamed(t *testing.T) {
	for name, c := range map[string]struct {
		edit func(*PairSession, []Lesson)
		why  string
	}{
		"the trigger's seq is in no step": {func(s *PairSession, _ []Lesson) { s.Shown[0].AfterSeq = 99 }, WhyUnplaced},
		"the line has no seq":             {func(s *PairSession, _ []Lesson) { s.Shown[0].AfterSeq = 0; s.Seqs[0] = 0 }, WhyUnplaced},
		"the steer arm was off":           {func(s *PairSession, _ []Lesson) { s.Shown[0].SteerOff = true }, WhySteerOff},
		"the kind has no rule": {func(_ *PairSession, ls []Lesson) {
			ls[0].Key = &episode.Key{V: episode.KeyVersion, Kind: "learn_test_no_rule"}
		}, WhyNoRule},
	} {
		s, lessons := pairSession(t)
		c.edit(&s, lessons)
		rows, left := PairRows(lessons, nil, s)
		if len(rows) != 0 || !reflect.DeepEqual(left, []Unlabeled{{pairLesson, c.why}}) {
			t.Errorf("%s: rows %+v, left %+v; want no row and the reason %q", name, rows, left, c.why)
		}
	}
}

// TestROW8_ShownAtReadsTheLinesOfATrigger: a learned-fact line that was
// delivered, whatever its delivery, or that an arm withheld, is a lesson
// shown at a trigger, in file order, with the seq its decision saw. A line
// the budget withheld leaves the lesson armed and is not one; nor is a line
// of another pattern, or one with no after_seq to place it by.
func TestROW8_ShownAtReadsTheLinesOfATrigger(t *testing.T) {
	line := func(pat, key, state, by, arm string, seq any) []byte {
		m := map[string]any{"pattern": pat, "key": key, "state": state, "suppressed_by": nil, "arm": arm, "delivery": "delivered"}
		if by != "" {
			m["suppressed_by"] = by
		}
		if seq != nil {
			m["after_seq"] = seq
		}
		b, _ := json.Marshal(m)
		return b
	}
	got := ShownAt([][]byte{
		line("learned-fact", "l1", "delivered", "", "live", 7),
		line("learned-fact", "l2", "suppressed", "arm_off", "live", 9),
		line("learned-fact", "l3", "suppressed", "budget_window", "live", 11),
		line("task-preflight", "l4", "delivered", "", "live", 12),
		line("learned-fact", "l5", "delivered", "", "live", nil),
		line("learned-fact", "l1#0f3c2a9e1b77", "suppressed", "arm_off", "off", 40),
		[]byte("not json"),
	})
	want := []Shown{{Key: "l1", AfterSeq: 7}, {Key: "l2", AfterSeq: 9, Held: true}, {Key: "l1#0f3c2a9e1b77", AfterSeq: 40, Held: true, SteerOff: true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ShownAt = %+v\nwant %+v", got, want)
	}
}

// TestROW8_ASessionClosesAtItsEndOrAfterADayIdle: section 7.1. An end
// recorded after the session's last act closes it; one recorded before it
// does not, since the session was taken up again; and with no end, a day
// with no act does.
func TestROW8_ASessionClosesAtItsEndOrAfterADayIdle(t *testing.T) {
	last := time.UnixMilli(realStamp)
	for name, c := range map[string]struct {
		ended, now time.Time
		want       bool
	}{
		"an end after the last act":    {last.Add(time.Second), last.Add(time.Minute), true},
		"an end at the last act":       {last, last.Add(time.Minute), true},
		"taken up again after its end": {last.Add(-time.Hour), last.Add(time.Minute), false},
		"no end, an hour idle":         {time.Time{}, last.Add(time.Hour), false},
		"no end, a day idle":           {time.Time{}, last.Add(IdleClose), true},
		"resumed, then a day idle":     {last.Add(-time.Hour), last.Add(IdleClose), true},
	} {
		if got := SessionClosed(c.ended, last, c.now); got != c.want {
			t.Errorf("%s: closed %v, want %v", name, got, c.want)
		}
	}
	if SessionClosed(time.Time{}, time.Time{}, last) {
		t.Error("a session with no act and no end was closed")
	}
}
