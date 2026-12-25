package learn

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// EffectsSchema is the schema of effects.json (FileEffects).
const EffectsSchema = "rashomon.learn.effects/1"

// ErrNoHoldoutComparison is the refusal of a raise that no holdout comparison
// backs (P10, PF-HD14): a lesson is relaxed to proven only on one.
var ErrNoHoldoutComparison = errors.New("learn: no holdout comparison backs the raise; nothing was raised")

// HoldoutVerdict is what one comparison of a lesson's two arms came to: what
// DecideFor said, and the numbers it said it on. A lesson keeps the one that last
// moved it, so its tier can be checked against its reason.
type HoldoutVerdict struct {
	Decision    Decision `json:"decision"`
	Reason      string   `json:"reason"`
	Effect      float64  `json:"effect"`
	IntervalLo  float64  `json:"interval_lo"`
	IntervalHi  float64  `json:"interval_hi"`
	IntervalOK  bool     `json:"interval_ok"`
	HoldoutN    int      `json:"holdout_n"`
	TreatedN    int      `json:"treated_n"`
	HoldoutRec  int      `json:"holdout_rec"`
	TreatedRec  int      `json:"treated_rec"`
	Avoidance   bool     `json:"avoidance"`
	Look        int      `json:"look"`
	EvaluatedAt int64    `json:"evaluated_at"` // Unix milliseconds
}

// AllowsPromote reports whether v backs a raise to proven. It reads the
// numbers again and does not take the decision's word: a lower bound above 0,
// at a look, with no avoidance. No verdict allows nothing.
func (v *HoldoutVerdict) AllowsPromote() bool {
	return v != nil && v.Decision == DecisionPromote && v.IntervalOK && v.IntervalLo > 0 && v.Look >= 20 && !v.Avoidance
}

// demotes reports whether v takes its lesson from the agent: harm, or an
// effect too small to keep giving it for.
func (v *HoldoutVerdict) demotes() bool {
	return v != nil && (v.Decision == DecisionDemote || v.Decision == DecisionPark)
}

// EffectsFile is effects.json: the last evaluation's verdict on each lesson
// that has a closed pair.
type EffectsFile struct {
	Schema      string                    `json:"schema"`
	UpdatedAtMS int64                     `json:"updated_at_ms"`
	Verdicts    map[string]HoldoutVerdict `json:"verdicts"`
}

// EffectMove is one tier move a verdict makes.
type EffectMove struct {
	ID       string
	From, To Tier
	Decision Decision
	Reason   string
}

// tierOf is the tier a lesson has by its labels and by the verdict it holds.
// The verdict comes first where it demotes. A promoting one lifts a lesson its
// labels do not demote, and must be read here and not only when it is applied:
// a keyed lesson's pairs move no tally, so its labels alone would send it back
// to probation at the next Open. With no such verdict a keyed lesson stops at
// probation; one with no key has no arms to compare and follows its labels.
func tierOf(ls Lesson, tally Tally) Tier {
	next := ls.Tier.Next(tally)
	switch {
	case next == TierProposed || next == TierDemoted:
		return next
	case ls.Holdout.demotes():
		return TierDemoted
	case ls.Holdout.AllowsPromote():
		return TierProven
	case ls.Key != nil:
		return TierProbation
	}
	return next
}

// EvaluateEffects is each lesson's verdict on obs and the tier moves the
// verdicts make, in the ledger's order. It changes nothing: it is what
// ApplyEffects would do. A lesson with no pair in obs has no verdict.
func EvaluateEffects(l *Ledger, obs []Obs, now time.Time) (EffectsFile, []EffectMove) {
	ef := EffectsFile{Schema: EffectsSchema, UpdatedAtMS: now.UnixMilli(), Verdicts: map[string]HoldoutVerdict{}}
	byLesson := map[string][]Obs{}
	for _, o := range obs {
		byLesson[o.Lesson] = append(byLesson[o.Lesson], o)
	}
	var moves []EffectMove
	for _, ls := range l.Lessons() {
		in := byLesson[ls.ID]
		if len(in) == 0 {
			continue
		}
		s, iv := EffectOf(in), Bootstrap(in, false, LookAlpha)
		d, why := DecideFor(ls.Tier, s, iv, ArmDevelopers(in))
		v := HoldoutVerdict{Decision: d, Reason: why, Effect: s.Effect,
			IntervalLo: iv.Lo, IntervalHi: iv.Hi, IntervalOK: iv.OK,
			HoldoutN: s.Holdout.N, TreatedN: s.Treated.N, HoldoutRec: s.Holdout.Recurred, TreatedRec: s.Treated.Recurred,
			Avoidance: s.Avoidance, Look: Look(s.Smaller()), EvaluatedAt: now.UnixMilli()}
		ef.Verdicts[ls.ID] = v
		if d == DecisionNone {
			continue
		}
		from := ls.Tier
		ls.Holdout = &v
		if to := tierOf(ls, l.tallies[ls.ID]); to != from {
			moves = append(moves, EffectMove{ID: ls.ID, From: from, To: to, Decision: d, Reason: why})
		}
	}
	return ef, moves
}

// ApplyEffects keeps the verdicts on obs in effects.json, makes the moves
// EvaluateEffects names, and saves the ledger. A lesson that moves holds its
// verdict, signed with the ledger; one that does not keeps the verdict it had,
// since "no move" must not undo the comparison that made it proven. The
// verdicts are written first: they are a function of the label rows, so on
// their own, after a Save that refused, they move nothing.
func ApplyEffects(l *Ledger, obs []Obs, now time.Time) ([]EffectMove, error) {
	if l.readOnly {
		return nil, ErrReadOnly
	}
	ef, moves := EvaluateEffects(l, obs, now)
	b, err := effectsBytes(ef)
	if err != nil {
		return nil, err
	}
	if err := ReplaceKept(l.root, l.project, FileEffects, b); err != nil {
		return nil, err
	}
	if len(moves) == 0 {
		return nil, nil
	}
	for _, mv := range moves {
		v := ef.Verdicts[mv.ID]
		if mv.To == TierProven {
			if err := l.RaiseTier(mv.ID, mv.To, &v, now); err != nil {
				return nil, err
			}
			continue
		}
		i := l.index(mv.ID)
		l.file.Lessons[i].Tier, l.file.Lessons[i].Holdout = mv.To, &v
	}
	if err := l.Save(); err != nil {
		return nil, err
	}
	return moves, nil
}

// effectsBytes is effects.json, one member to a line: ReplaceKept's screen
// reads a word at a time, and JSON with no space in it is one word. A verdict
// whose lesson id reads as a secret beside its quotes is left out, so one id
// cannot refuse the file for every other lesson.
func effectsBytes(ef EffectsFile) ([]byte, error) {
	kept := map[string]HoldoutVerdict{}
	for id, v := range ef.Verdicts {
		if screen(fmt.Appendf(nil, "%q: {", id)) == nil {
			kept[id] = v
		}
	}
	ef.Verdicts = kept
	b, err := json.MarshalIndent(ef, "", " ")
	return append(b, '\n'), err
}

// ReadEffects reads project's effects.json; false is that there is none.
func ReadEffects(root, project string) (EffectsFile, bool, error) {
	var ef EffectsFile
	if err := projectElement(project); err != nil {
		return ef, false, err
	}
	b, err := regfile.ReadCapped(filepath.Join(root, DirLearn, project, FileEffects), CapEffects)
	if errors.Is(err, fs.ErrNotExist) {
		return ef, false, nil
	}
	if err != nil {
		return ef, false, err
	}
	if err := decode(b, &ef); err != nil {
		return EffectsFile{}, false, fmt.Errorf("learn: %s does not parse: %w", FileEffects, err)
	}
	if ef.Schema != EffectsSchema {
		return EffectsFile{}, false, fmt.Errorf("learn: %s has schema %q, not %q", FileEffects, ef.Schema, EffectsSchema)
	}
	return ef, true, nil
}

// RaiseTier raises an approved lesson to target, which is proven: the one
// raise there is. It is refused with ErrNoHoldoutComparison without a verdict
// that allows it, and for a proposed lesson or a quarantined ledger, whatever
// the verdict: a person approves those first. The caller saves.
func (l *Ledger) RaiseTier(id string, target Tier, verdict *HoldoutVerdict, now time.Time) error {
	i := l.index(id)
	if i < 0 {
		return fmt.Errorf("no lesson %q", id)
	}
	if target != TierProven {
		return fmt.Errorf("learn: a lesson is raised to %s, not to %q", TierProven, target)
	}
	if l.Quarantined || l.file.Lessons[i].Tier == TierProposed {
		return fmt.Errorf("lesson %q awaits a person's approval: %w", id, ErrNoHoldoutComparison)
	}
	if !verdict.AllowsPromote() {
		return fmt.Errorf("lesson %q: %w", id, ErrNoHoldoutComparison)
	}
	v := *verdict
	if v.EvaluatedAt == 0 {
		v.EvaluatedAt = now.UnixMilli()
	}
	l.file.Lessons[i].Tier, l.file.Lessons[i].Holdout = target, &v
	return nil
}

// resetEvidence starts lesson i's evidence again at now, for an approval after
// a quarantine: the labels and pairs written before it are of a state this
// package cannot vouch for, so none of them counts from here.
func (l *Ledger) resetEvidence(i int, now time.Time) {
	ls := &l.file.Lessons[i]
	ls.ResetAtUnixMS, ls.Holdout = now.UnixMilli(), nil
	delete(l.tallies, ls.ID)
}

// tallySince is tallies(b) with the labels a lesson had before its evidence
// was reset left out. A lesson that never was keeps every label.
func (l *Ledger) tallySince(b []byte) map[string]Tally {
	out, since := tallies(b), l.resets()
	if len(since) == 0 {
		return out
	}
	for id := range since {
		delete(out, id)
	}
	for line := range bytes.SplitSeq(b, []byte("\n")) {
		r, err := ParseLabel(line)
		at, reset := since[r.LessonID]
		if err != nil || r.V != 1 || !reset || r.AtUnixMS < at {
			continue
		}
		t := out[r.LessonID]
		t.add(r.Label)
		out[r.LessonID] = t
	}
	return out
}

// resets is when each lesson's evidence was reset, for those it was.
func (l *Ledger) resets() map[string]int64 {
	since := map[string]int64{}
	for _, ls := range l.file.Lessons {
		if ls.ResetAtUnixMS > 0 {
			since[ls.ID] = ls.ResetAtUnixMS
		}
	}
	return since
}

// EffectRows is LabelRows without the rows of a lesson from before its
// evidence was reset: the pairs an effect may be read from. Without this a
// lesson approved again would be promoted on the pairs its quarantine voided.
func (l *Ledger) EffectRows() []LabelV3 {
	since := l.resets()
	var out []LabelV3
	for _, r := range l.rows {
		if r.AtUnixMS >= since[r.LessonID] {
			out = append(out, r)
		}
	}
	return out
}
