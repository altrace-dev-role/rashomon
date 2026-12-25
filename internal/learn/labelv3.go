package learn

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// The label rules a row names. A row written before rows had a version was
// labeled by RuleV1 (Judge); RuleV2 is LEARNING.md section 7.2.
const (
	RuleV1 = "learned-fact/1"
	RuleV2 = "learned-fact/2"
)

// ErrNoRule is LabelV2's refusal of a key whose kind has no rule registered
// (episode.RuleFor): there is no opportunity to read, so no label to give.
var ErrNoRule = errors.New("learn: no kind rule is registered for the key's kind")

// Pair is one (lesson, session) pair to label: the lesson's key, the
// session's steps from its start, and the step of the first trigger. The
// window is the steps after it. Step indexes are the seqs of the row.
type Pair struct {
	Key     episode.Key
	Steps   []trace.Step
	Trigger int
	Options episode.Options
	// Prev is the pair's label so far, "" for none.
	Prev steer.Label
}

// Verdict is what learned-fact/2 reads of a pair.
type Verdict struct {
	Label steer.Label
	// Moved is whether the label is above Prev, so a row is appended.
	Moved bool
	// EvidenceSeq is the step that shows the label: the recurrence for
	// refuted, the first opportunity for confirmed, the trigger otherwise.
	EvidenceSeq int
	// Opportunities counts the steps after the trigger at which the kind's
	// Opportunity holds.
	Opportunities int
	// CheckKnown is whether Checked was read: a check_regression pair with an
	// opportunity, whose key names a program. Checked is whether a run of the
	// key's act followed the first opportunity (section 4.4's check rate).
	CheckKnown, Checked bool
}

// rank orders the labels the rule moves up through.
func rank(l steer.Label) int {
	switch l {
	case steer.LabelUnresolved:
		return 1
	case steer.LabelConfirmed:
		return 2
	case steer.LabelRefuted:
		return 3
	}
	return 0
}

// LabelV2 is the label rule learned-fact/2 (section 7.2), over the window
// after the trigger: refuted when the kind's detector emits the lesson's key
// there, else confirmed when the kind's Opportunity holds at a step there,
// else unresolved. A label only moves up, so a pair already higher keeps its
// label and Moved is false. It is pure: a function of the pair.
func LabelV2(p Pair) (Verdict, error) {
	r, ok := episode.RuleFor(p.Key.Kind)
	if !ok {
		return Verdict{}, fmt.Errorf("%w: %q", ErrNoRule, p.Key.Kind)
	}
	v := Verdict{Label: steer.LabelUnresolved, EvidenceSeq: p.Trigger}
	first := -1
	views := episode.Views(p.Steps, p.Options.Root)
	for i, sv := range views {
		if i > p.Trigger && r.Opportunity(p.Key, sv) {
			v.Opportunities++
			if first < 0 {
				first = i
			}
		}
	}
	if first >= 0 {
		v.Label, v.EvidenceSeq = steer.LabelConfirmed, first
		if v.CheckKnown = hasCheck(p.Key); v.CheckKnown {
			v.Checked = slices.ContainsFunc(views[first+1:], func(sv episode.StepView) bool { return runsCheck(p.Key.Act, sv) })
		}
	}
	if at, ok := episode.Recurred(p.Key, p.Steps, p.Trigger, p.Options); ok {
		v.Label, v.EvidenceSeq = steer.LabelRefuted, at
	}
	v.Moved = rank(v.Label) > rank(p.Prev)
	if !v.Moved && p.Prev != "" {
		v.Label = p.Prev
	}
	return v, nil
}

// hasCheck is whether k names a check a later step can be read as a run of: a
// check_regression key that names its act's program, which only a command's
// signature has.
func hasCheck(k episode.Key) bool {
	return k.Kind == episode.CheckRegression && k.Act.Program != ""
}

// runsCheck is whether the step is a run of check, passed or not: the same
// class and program, and the same verb where check has one.
func runsCheck(check episode.ActSig, sv episode.StepView) bool {
	act, ok := sv.Act()
	return ok && act.Class == check.Class && act.Program == check.Program && (check.Verb == "" || act.Verb == check.Verb)
}

// The arms and modes of a label row (sections 7.3 and 8).
const (
	ArmHoldout = "holdout"
	ArmTreated = "treated"

	ModePreventive = "preventive"
	ModeCorrective = "corrective"
)

// LabelV3 is a row of labels.ndjson at version 3 (section 7.3), and the
// shape a row of an earlier version parses into. Given lists the seqs where
// the lesson was shown, or would have been, including after compactions.
type LabelV3 struct {
	V             int         `json:"v"`
	LessonID      string      `json:"lesson_id"`
	SessionID     string      `json:"session_id"`
	AtUnixMS      int64       `json:"at_unix_ms"`
	Seq           int64       `json:"seq"`
	Label         steer.Label `json:"label"`
	Rule          string      `json:"rule"`
	EvidenceSeq   int         `json:"evidence_seq"`
	Arm           string      `json:"arm"`
	Mode          string      `json:"mode"`
	TriggerSeq    int         `json:"trigger_seq"`
	Given         []int64     `json:"given"`
	Opportunities int         `json:"opportunities"`
	Closed        bool        `json:"closed"`
	// CheckKnown and Checked are the verdict's. A row without them, one of
	// another kind or of an earlier build, reads as not known.
	CheckKnown bool `json:"check_known,omitempty"`
	Checked    bool `json:"checked,omitempty"`
}

// Row is base with the fields the verdict decides: its version, rule, label,
// evidence, opportunity count and check. The rest is the writer's.
func (v Verdict) Row(base LabelV3) LabelV3 {
	base.V, base.Rule, base.Label = 3, RuleV2, v.Label
	base.EvidenceSeq, base.Opportunities = v.EvidenceSeq, v.Opportunities
	base.CheckKnown, base.Checked = v.CheckKnown, v.Checked
	return base
}

// check is why r is not a row a writer may append, nil when it is.
func (r LabelV3) check() error {
	switch {
	case r.V != 3:
		return fmt.Errorf("learn: label row version %d is not 3", r.V)
	case !slices.Contains(steer.AllLabels(), r.Label):
		return fmt.Errorf("learn: label %q is not one this ledger takes", r.Label)
	case r.LessonID == "" || r.SessionID == "" || r.Rule == "":
		return errors.New("learn: a label row names its lesson, session and rule")
	case r.Arm != ArmHoldout && r.Arm != ArmTreated:
		return fmt.Errorf("learn: arm %q is neither %s nor %s", r.Arm, ArmHoldout, ArmTreated)
	case r.Mode != ModePreventive && r.Mode != ModeCorrective:
		return fmt.Errorf("learn: mode %q is neither %s nor %s", r.Mode, ModePreventive, ModeCorrective)
	case r.Opportunities < 0:
		return errors.New("learn: a label row's opportunities are not negative")
	}
	return nil
}

// Line is the row as one line of labels.ndjson, without the newline.
func (r LabelV3) Line() ([]byte, error) {
	if err := r.check(); err != nil {
		return nil, err
	}
	if r.Given == nil {
		r.Given = []int64{}
	}
	return json.Marshal(r)
}

// ParseLabel reads one line of labels.ndjson. A line with no version is a row
// of learned-fact/1 (Label): it comes back as version 1, rule RuleV1, with
// the fields of a pair empty. A version 3 line must be a row Line would
// write. Any other version is an error.
func ParseLabel(line []byte) (LabelV3, error) {
	var r LabelV3
	if err := decode(line, &r); err != nil {
		return LabelV3{}, err
	}
	switch r.V {
	case 0, 1:
		if !slices.Contains(steer.AllLabels(), r.Label) || r.LessonID == "" {
			return LabelV3{}, errors.New("learn: not a label row")
		}
		return LabelV3{V: 1, LessonID: r.LessonID, SessionID: r.SessionID, AtUnixMS: r.AtUnixMS, Label: r.Label, Rule: RuleV1}, nil
	case 3:
		return r, r.check()
	}
	return LabelV3{}, fmt.Errorf("learn: label row version %d is not known", r.V)
}
