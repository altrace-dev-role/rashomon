package learn

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
)

// ShareSchema names the form of a shared lesson's file.
const ShareSchema = "rashomon.learn.share/1"

// errRefusedDelta is the refusal of a lesson whose fix is one no lesson may
// carry (episode.Delta.Packable).
var errRefusedDelta = errors.New("what resolved the lesson's mistakes is not something to share")

// ShareBundle is one lesson as a person hands it to another: what it says,
// what fixed the mistake, how its labels stand, and the day it was made. It
// names no session, no install and no project, holds no command line, and its
// date has no time of day. A field added here leaves the machine.
type ShareBundle struct {
	Schema    string         `json:"schema"`
	LessonID  string         `json:"lesson_id"`
	Scope     ScopeTier      `json:"scope"`
	Text      string         `json:"text"`
	Delta     *episode.Delta `json:"delta,omitempty"`
	Tally     Tally          `json:"tally"`
	CreatedOn string         `json:"created_on"` // YYYY-MM-DD, UTC
}

// BuildShareBundle is lesson id's bundle, its bytes, and their SHA-256 in hex.
// The bytes are encoded once, here: the caller shows them and writes them, and
// never encodes the bundle again, so what a person agreed to is what is in the
// file. A lesson no person approved, one that was demoted (the bundle would not
// say so), one that is tainted, and one whose delta
// may not be learned or does not pass the text's own mask are refused.
func BuildShareBundle(l *Ledger, id string, now time.Time) (ShareBundle, []byte, string, error) {
	i := l.index(id)
	if i < 0 {
		return ShareBundle{}, nil, "", fmt.Errorf("no lesson %q", id)
	}
	ls := l.file.Lessons[i]
	if ls.AwaitsApproval() {
		return ShareBundle{}, nil, "", fmt.Errorf("lesson %q: %w", id, ErrNotApproved)
	}
	if ls.Tier == TierDemoted {
		return ShareBundle{}, nil, "", fmt.Errorf("lesson %q: %w", id, ErrDemotedLesson)
	}
	if ls.IsTainted() {
		return ShareBundle{}, nil, "", fmt.Errorf("lesson %q: %w", id, ErrTaintedLesson)
	}
	if !shareableDelta(ls.Delta) {
		return ShareBundle{}, nil, "", fmt.Errorf("lesson %q: %w", id, errRefusedDelta)
	}
	masked, err := maskedLesson(ls)
	if err != nil {
		return ShareBundle{}, nil, "", err
	}
	bundle := ShareBundle{
		Schema: ShareSchema, LessonID: ls.ID, Scope: ls.EffectiveScope(), Text: masked.Text,
		Delta: ls.Delta, Tally: l.tallies[id], CreatedOn: now.UTC().Format(time.DateOnly),
	}
	b, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return ShareBundle{}, nil, "", err
	}
	b = append(b, '\n')
	return bundle, b, digestHex(b), nil
}

// shareableDelta is whether d may go in a bundle: none, or one that may be
// packed and whose words the mask leaves as they are. A word it would change
// is refused and not masked, since a delta with a hole in it states another
// fix.
func shareableDelta(d *episode.Delta) bool {
	if d == nil {
		return true
	}
	if !d.Packable() {
		return false
	}
	for _, w := range [...]string{d.Name, d.Value} {
		if masked, err := MaskForShare(w); err != nil || masked != w {
			return false
		}
	}
	return true
}
