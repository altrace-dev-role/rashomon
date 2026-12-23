package learn

import (
	"encoding/json"
	"reflect"
	"slices"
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
	// A given note is never read as the lab arm's, whatever the session's
	// draw: s3 is in no tier's holdout share, where a line that was held
	// back could only be the lab arm's.
	s.ID = "s3"
	for _, tier := range []Tier{TierProbation, TierProven} {
		if HeldBack(Lesson{ID: pairLesson, Tier: tier}, s.ID) {
			t.Fatalf("premise: the draw of %s holds in %s at %s", pairLesson, s.ID, tier)
		}
	}
	if rows, left := PairRows(lessons, nil, s); len(rows) != 1 || rows[0].Arm != ArmTreated || len(left) != 0 {
		t.Errorf("a given note in a session of no holdout draw: rows %+v, left %+v; want one treated row", rows, left)
	}
	// A step the record keeps no seq of takes the seq of the nearest step
	// before it that has one, so the row's own seq is still the record's.
	s.Seqs[3] = 0
	if rows, _ := PairRows(lessons, nil, s); len(rows) != 1 || rows[0].Seq != 20 {
		t.Errorf("the last step has no seq: %+v, want one row at seq 20", rows)
	}
	// A session that holds fewer seqs than steps is read to the last seq it
	// holds, and not past it.
	short := s
	short.Seqs = s.Seqs[:3]
	if rows, _ := PairRows(lessons, nil, short); len(rows) != 1 || rows[0].Seq != 20 {
		t.Errorf("one seq fewer than the steps: %+v, want one row at seq 20", rows)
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
//
// The lab arm's line and a pair's own held-back line are written alike
// (suppressed arm_off, arm off), so the session's arm is read from what a
// pair's arm cannot have written: a held-back line of a lesson with no pair,
// and one of a pair whose draw is in no tier's holdout share.
func TestROW8_APairThatCannotBeLabeledIsNamed(t *testing.T) {
	const labSession = "s3"
	for _, tier := range []Tier{TierProbation, TierProven} {
		if HeldBack(Lesson{ID: pairLesson, Tier: tier}, labSession) || !HeldBack(Lesson{ID: pairLesson, Tier: TierProbation}, "s1") {
			t.Fatalf("premise: the draw of %s holds in %s at %s, or does not in s1", pairLesson, labSession, tier)
		}
	}
	for name, c := range map[string]struct {
		edit func(*PairSession, []Lesson)
		why  string
	}{
		"the trigger's seq is in no step": {func(s *PairSession, _ []Lesson) { s.Shown[0].AfterSeq = 99 }, WhyUnplaced},
		"the line has no seq":             {func(s *PairSession, _ []Lesson) { s.Shown[0].AfterSeq = 0; s.Seqs[0] = 0 }, WhyUnplaced},
		"the steer arm was off":           {func(s *PairSession, _ []Lesson) { s.Shown[0].SteerOff = true }, WhySteerOff},
		"the pair's draw is no holdout's, so the lab arm withheld its line": {func(s *PairSession, _ []Lesson) { s.ID = labSession }, WhySteerOff},
		"the lab arm withheld a lesson that has no pair": {func(s *PairSession, _ []Lesson) {
			s.Shown = append(s.Shown, Shown{Key: "plain", AfterSeq: 21, Held: true})
		}, WhySteerOff},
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
//
// A line a pair's arm withheld carries arm off, as the router writes it
// (steer's lineOf), in a session whose other lines carry the arm it ran in:
// it is held back, and it does not say the session's own arm was off. Any
// other line that carries arm off does, for every lesson of the session.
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
	lines := [][]byte{
		line("learned-fact", "l1", "delivered", "", "live", 7),
		line("learned-fact", "l2", "suppressed", "arm_off", "off", 9),
		line("learned-fact", "l3", "suppressed", "budget_window", "live", 11),
		line("task-preflight", "l4", "delivered", "", "live", 12),
		line("learned-fact", "l5", "delivered", "", "live", nil),
		line("learned-fact", "l1#0f3c2a9e1b77", "suppressed", "arm_off", "off", 40),
		[]byte("not json"),
	}
	want := []Shown{{Key: "l1", AfterSeq: 7}, {Key: "l2", AfterSeq: 9, Held: true}, {Key: "l1#0f3c2a9e1b77", AfterSeq: 40, Held: true}}
	if got := ShownAt(lines); !reflect.DeepEqual(got, want) {
		t.Errorf("ShownAt = %+v\nwant %+v", got, want)
	}
	for name, lab := range map[string][]byte{
		"a note of another pattern the lab arm withheld": line("task-preflight", "l6", "suppressed", "arm_off", "off", 50),
		"a lesson's line the budget withheld, arm off":   line("learned-fact", "l7", "suppressed", "budget_window", "off", 51),
		"a line no arm withheld, in a call of arm off":   line("gate-regressed", "l8", "candidate", "", "off", nil),
	} {
		got := ShownAt(append(slices.Clone(lines), lab))
		if len(got) != len(want) || slices.ContainsFunc(got, func(sh Shown) bool { return !sh.SteerOff }) {
			t.Errorf("%s: ShownAt = %+v; want the same %d lines, each of a session whose steer arm was off", name, got, len(want))
		}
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
