package learn

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/secretshape"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// Promotion (PF-HD12): an approved lesson is its person's own until they widen
// it, one tier at a time. A lesson whose text came from what a tool printed is
// text another party may have written, so it crosses a tier only once a person
// says they have read it: the barrier is on the crossing and not on the text's
// shape, since no screen tells an instruction from a fact.

// ScopeTier is how far a lesson may be shared. It is not its Tier, which is
// how well its evidence stands.
type ScopeTier string

const (
	ScopePersonal     ScopeTier = "personal"
	ScopeRepository   ScopeTier = "repository"
	ScopeOrganisation ScopeTier = "organisation"
)

var (
	// ErrNotApproved is the refusal of a lesson no person has approved here.
	ErrNotApproved = errors.New("the lesson awaits a person's approval")
	// ErrInvalidTierStep is the refusal of any move but one tier wider.
	ErrInvalidTierStep = errors.New("a lesson moves one tier at a time, personal to repository to organisation")
	// ErrDemotedLesson is the refusal of a lesson at TierDemoted: one its own
	// comparison found to do harm (DecisionDemote) or to make no difference worth
	// its place (DecisionPark), or one its labels refute. It keeps its approval
	// stamp, so AwaitsApproval does not refuse it.
	ErrDemotedLesson = errors.New("the lesson is demoted: its record shows harm or no benefit, so it goes no wider")
	// ErrTaintedLesson is the refusal of text a tool printed and no person has
	// cleared.
	ErrTaintedLesson = errors.New("the lesson's text came from tool output and no person has cleared it")
)

// EffectiveScope is ls's scope, ScopePersonal where it was never promoted.
func (ls Lesson) EffectiveScope() ScopeTier {
	if ls.Scope == "" {
		return ScopePersonal
	}
	return ls.Scope
}

// IsTainted is whether ls's text came from tool output, another party's team
// pack, or a pre-upgrade mined lesson, and no person has cleared it (H3/M1).
func (ls Lesson) IsTainted() bool {
	return (ls.Tainted || ls.Source == SourcePack || strings.HasPrefix(ls.ID, "mined-")) && !ls.TaintScrubbed
}

// nextScope is the one tier a lesson at s may move to, "" for none.
func nextScope(s ScopeTier) ScopeTier {
	switch s {
	case ScopePersonal:
		return ScopeRepository
	case ScopeRepository:
		return ScopeOrganisation
	}
	return ""
}

// MaskForShare is text as it may leave the project: what is secret-shaped in
// it is redacted, and text that names a host or an address is refused. The
// secret check runs again on the result, so nothing passes on the mask's word.
func MaskForShare(text string) (string, error) {
	masked, _ := secretshape.Redact(text)
	if err := slot.RefuseHosts(masked); err != nil {
		return "", fmt.Errorf("learn: the text cannot be shared: %w", err)
	}
	if secretshape.Secretish(masked) {
		return "", fmt.Errorf("learn: the text cannot be shared: %w", slot.ErrSecretShaped)
	}
	return masked, nil
}

// maskedLesson is ls with its text masked, refused where what is left could
// not reach an agent (Message). A redaction's own mark is one such text, so a
// lesson that held a secret is refused and not passed on with a hole in it.
func maskedLesson(ls Lesson) (Lesson, error) {
	text, err := MaskForShare(ls.Text)
	if err != nil {
		return Lesson{}, err
	}
	ls.Text = text
	if _, err := Message(ls); err != nil {
		return Lesson{}, fmt.Errorf("learn: the text cannot be shared: %w", err)
	}
	return ls, nil
}

// PreviewPromote is lesson id as Promote would leave it, or Promote's refusal.
// It changes nothing: a person is shown this before they are asked.
func (l *Ledger) PreviewPromote(id string, to ScopeTier, scrubConfirmed bool) (Lesson, error) {
	i := l.index(id)
	if i < 0 {
		return Lesson{}, fmt.Errorf("no lesson %q", id)
	}
	ls := l.file.Lessons[i]
	if ls.AwaitsApproval() {
		return Lesson{}, fmt.Errorf("lesson %q: %w", id, ErrNotApproved)
	}
	if ls.Tier == TierDemoted {
		return Lesson{}, fmt.Errorf("lesson %q: %w", id, ErrDemotedLesson)
	}
	from := ls.EffectiveScope()
	if to == "" || to != nextScope(from) {
		return Lesson{}, fmt.Errorf("lesson %q is at %s, not one step from %q: %w", id, from, to, ErrInvalidTierStep)
	}
	if ls.IsTainted() && !scrubConfirmed {
		return Lesson{}, fmt.Errorf("lesson %q: %w", id, ErrTaintedLesson)
	}
	next, err := maskedLesson(ls)
	if err != nil {
		return Lesson{}, err
	}
	next.Scope = to
	next.TaintScrubbed = ls.TaintScrubbed || ls.IsTainted() && scrubConfirmed
	return next, nil
}

// Promote moves an approved lesson one tier wider. scrubConfirmed is that a
// person has read a tainted lesson's text and clears it; the caller has asked
// them, and this does not. The time is taken as Approve takes it and is not
// kept: no reader asks when. The caller saves.
func (l *Ledger) Promote(id string, to ScopeTier, scrubConfirmed bool, _ time.Time) (Lesson, error) {
	if l.readOnly {
		return Lesson{}, ErrReadOnly
	}
	next, err := l.PreviewPromote(id, to, scrubConfirmed)
	if err != nil {
		return Lesson{}, err
	}
	row := &l.file.Lessons[l.index(id)]
	row.Text, row.Scope, row.TaintScrubbed = next.Text, next.Scope, next.TaintScrubbed
	return next, nil
}
