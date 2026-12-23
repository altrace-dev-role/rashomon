package learn

import (
	"cmp"
	"slices"
	"sync"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/jsonscan"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// The writer of a pair's label rows (docs/autosteer/LEARNING.md, sections
// 7.1 to 7.3; row 8 of section 16). Everything here is a pure function of
// its arguments: the steer lines, the steps, the record's seqs and the clock
// are the caller's, which is the command.

// Shown is one steer line that gave a lesson at its trigger, or withheld it:
// the line's delivery key (DeliveryKey), the record seq of the call the
// trigger fired at (the line's after_seq), whether an arm withheld the note
// (suppressed_by arm_off), and whether the session's own steer arm was off,
// the lab arm that withholds every note. The last is the session's, the
// same on each of its lines (ShownAt), and is not read from the line alone:
// a line a pair's arm withheld is written as the lab arm writes one.
type Shown struct {
	Key      string
	AfterSeq int64
	Held     bool
	SteerOff bool
}

// PairSession is one session as the pair writer reads it.
type PairSession struct {
	ID string
	// Shown is the session's lines that gave a lesson at a trigger (ShownAt).
	Shown []Shown
	// Steps are the session's steps from its start. Seqs holds the record
	// seq of each: the seq the record keeps for a call (its declaration) or
	// for a result (its execution), 0 for a step it keeps none of.
	Steps []trace.Step
	Seqs  []int64
	// Options are the detectors', as the miner that made the keys set them.
	Options episode.Options
	// Closed is whether the session is closed (SessionClosed).
	Closed bool
	// AtUnixMS is the writer's clock.
	AtUnixMS int64
}

// Unlabeled is a lesson a session's lines gave at a trigger that PairRows
// made no row for, and why.
type Unlabeled struct{ LessonID, Why string }

// Why a pair has no row.
const (
	WhySteerOff = "the session ran with every note withheld (a lab arm), so its arms do not differ in the lesson alone"
	WhyUnplaced = "the session's steps do not hold the call the lesson's trigger fired at"
	WhyNoRule   = "no rule is registered for the kind of the lesson's key"
)

// IdleClose is how long a session with no recorded end stays open (section
// 7.1).
const IdleClose = 24 * time.Hour

// shownKeys is the one KeySet a steer line is read with for ShownAt, built on
// its first call and never at init (RES-2). It is not the delivery path's
// set (deliveredKeys): that one is read at every post, and this one only by
// the label writer.
func shownKeys() *jsonscan.KeySet {
	shownKeysOnce.Do(func() {
		shownKeysOnce.v = jsonscan.NewKeySet("pattern", "state", "key", "suppressed_by", "arm", "after_seq")
	})
	return shownKeysOnce.v
}

var shownKeysOnce struct {
	sync.Once
	v *jsonscan.KeySet
}

const (
	skPattern = iota
	skState
	skKey
	skSuppressedBy
	skArm
	skAfterSeq
	skCount
)

// ShownAt is the lessons a session's steer lines gave at a trigger, in file
// order: each learned-fact line in state delivered, whatever its delivery,
// and each one an arm withheld (suppressed_by arm_off), the rule Delivered
// reads a given lesson by, so a line here is one that disarmed its lesson. A
// line the budget withheld left the lesson armed and is not one. A line with
// no after_seq places no trigger and is left out. Lines are located with
// jsonscan, never decoded (RES-5).
//
// SteerOff is set on every line when the session ran in the lab arm. The
// router writes the arm of the call on each line, and arm off on a line a
// pair's own arm withheld (steer's lineOf), so that line says nothing of the
// session: any other line that carries arm off does. PairRows reads the
// rest, from the draw of each held-back line (labHeld).
func ShownAt(lines [][]byte) []Shown {
	var out []Shown
	var sp [skCount]jsonscan.Span
	lab := false
	for _, b := range lines {
		if jsonscan.Top(b, shownKeys(), sp[:]) != nil {
			continue
		}
		fact := spanText(b, sp[skPattern]) == string(pattern.LearnedFact)
		held := fact && spanText(b, sp[skSuppressedBy]) == string(steer.SuppressedByArmOff)
		if !held && spanText(b, sp[skArm]) == string(steer.ArmOff) {
			lab = true
		}
		if !fact || !held && spanText(b, sp[skState]) != string(steer.LineStateDelivered) {
			continue
		}
		key := spanText(b, sp[skKey])
		seq, ok := afterSeq(b, sp[skAfterSeq])
		if !ok || key == "" {
			continue
		}
		out = append(out, Shown{Key: key, AfterSeq: seq, Held: held})
	}
	for i := range out {
		out[i].SteerOff = lab
	}
	return out
}

// labHeld is whether sh is a line the lab arm withheld, which no pair's own
// arm can have: a held-back line of a lesson with no key, which has no pair
// and so no arm, or of a pair whose draw (HeldBack) is in the holdout share
// of no tier a lesson is given at. The tier a lesson had at its trigger is
// not kept and a session is labeled after it, so the draw is asked at each
// tier: a pair's own held-back line is never taken for the lab arm's.
func labHeld(lessons []Lesson, sh Shown, session string) bool {
	if !sh.Held {
		return false
	}
	id := BaseID(sh.Key)
	if i := slices.IndexFunc(lessons, func(ls Lesson) bool { return ls.ID == id }); i >= 0 && lessons[i].Key == nil {
		return true
	}
	return !HeldBack(Lesson{ID: id, Tier: TierProbation}, session) && !HeldBack(Lesson{ID: id, Tier: TierProven}, session)
}

// PairRows is the rows to append for the session s, given the ledger's
// lessons and its version 3 rows, and the pairs it could make no row for.
//
// A pair is a lesson with a key that a line of s gave at a trigger, or held
// back (section 7.1); a lesson given again after a compaction keeps its
// pair. Its label is LabelV2's over the steps after the first trigger, never
// below the label its latest row holds. A row is made where the label moved
// up (section 7.2), and once more where the session is closed and the
// pair's latest row is not: the effects reader counts a pair by its latest
// row and only when that row is closed (Observations), so a session that
// ends with its label where it was still closes its pair.
//
// The arm is the first line's (intention to treat): holdout when an arm
// withheld the note, treated otherwise, and it is not read again from a
// later line. A session whose own steer arm was off gave no note of any
// kind, so its pairs would differ from the treated ones in more than the
// lesson (section 6.1), and none of them gets a row: the session is one a
// line says ran in the lab arm (Shown.SteerOff), or one in which the lab arm
// withheld a lesson (labHeld).
//
// Every seq of a row is the record's, the order the steer lines are in:
// trigger_seq and given are the lines' after_seq, evidence_seq is the seq of
// the step that shows the label, and seq is the last the session reached.
// The rule reads steps by their place (Pair), and seqAt turns a place back.
func PairRows(lessons []Lesson, rows []LabelV3, s PairSession) (out []LabelV3, left []Unlabeled) {
	var ids []string
	lines := map[string][]Shown{}
	for _, sh := range s.Shown {
		id := BaseID(sh.Key)
		if _, seen := lines[id]; !seen {
			ids = append(ids, id)
		}
		lines[id] = append(lines[id], sh)
	}
	lab := slices.ContainsFunc(s.Shown, func(sh Shown) bool { return sh.SteerOff || labHeld(lessons, sh, s.ID) })
	for _, id := range ids {
		i := slices.IndexFunc(lessons, func(ls Lesson) bool { return ls.ID == id })
		if i < 0 || lessons[i].Key == nil {
			continue
		}
		if lab {
			left = append(left, Unlabeled{LessonID: id, Why: WhySteerOff})
			continue
		}
		row, why := s.pairRow(lessons[i], lines[id], rows)
		switch {
		case why != "":
			left = append(left, Unlabeled{LessonID: id, Why: why})
		case row.V != 0:
			out = append(out, row)
		}
	}
	return out, left
}

// pairRow is the row to append for the pair of ls, whose lines in s are
// lines: the zero row for none, and why when the pair cannot be labeled.
func (s PairSession) pairRow(ls Lesson, lines []Shown, rows []LabelV3) (row LabelV3, why string) {
	first := slices.MinFunc(lines, func(a, b Shown) int { return cmp.Compare(a.AfterSeq, b.AfterSeq) })
	trigger := slices.Index(s.Seqs, first.AfterSeq)
	if first.AfterSeq <= 0 || trigger < 0 || trigger >= len(s.Steps) {
		return row, WhyUnplaced
	}
	prev, had := latestRow(rows, ls.ID, s.ID)
	v, err := LabelV2(Pair{Key: *ls.Key, Steps: s.Steps, Trigger: trigger, Options: s.Options, Prev: prev.Label})
	if err != nil {
		return row, WhyNoRule
	}
	if closes := s.Closed && !(had && prev.Closed); !v.Moved && !closes {
		return row, ""
	}
	row = v.Row(LabelV3{LessonID: ls.ID, SessionID: s.ID, AtUnixMS: s.AtUnixMS, Arm: ArmTreated, Mode: ModePreventive,
		TriggerSeq: int(first.AfterSeq), Closed: s.Closed})
	if first.Held {
		row.Arm = ArmHoldout
	}
	if ls.Mode == ModeCorrective {
		row.Mode = ModeCorrective
	}
	for _, sh := range lines {
		if !slices.Contains(row.Given, sh.AfterSeq) {
			row.Given = append(row.Given, sh.AfterSeq)
		}
	}
	slices.Sort(row.Given)
	row.EvidenceSeq = int(s.seqAt(v.EvidenceSeq))
	row.Seq = s.seqAt(len(s.Steps) - 1)
	return row, ""
}

// seqAt is the record seq of step i: its own, or that of the nearest step
// before it that has one, since a step the record keeps no seq of (words,
// a line of the person's) follows that call in the record's order. 0 when
// no step at or before i has one.
func (s PairSession) seqAt(i int) int64 {
	for i = min(i, len(s.Seqs)-1); i >= 0; i-- {
		if s.Seqs[i] > 0 {
			return s.Seqs[i]
		}
	}
	return 0
}

// latestRow is the pair's label so far: its version 3 row of the highest
// label, the later of two that hold the same one, which is the row the
// effects reader takes for the pair (Observations).
func latestRow(rows []LabelV3, lesson, session string) (last LabelV3, had bool) {
	for _, r := range rows {
		if r.V != 3 || r.LessonID != lesson || r.SessionID != session {
			continue
		}
		if !had || rank(r.Label) >= rank(last.Label) {
			last, had = r, true
		}
	}
	return last, had
}

// SessionClosed is section 7.1's rule: a session is closed when its end is
// recorded, or when it has been idle for IdleClose. ended is when the end
// was recorded (zero for never), last the session's last act. An end
// recorded before the last act closes nothing: the session was taken up
// again after it. A session with no act and no end is not closed.
func SessionClosed(ended, last, now time.Time) bool {
	if !ended.IsZero() && !ended.Before(last) {
		return true
	}
	return !last.IsZero() && now.Sub(last) >= IdleClose
}
