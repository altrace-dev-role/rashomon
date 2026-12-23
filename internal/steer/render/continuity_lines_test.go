package render

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// TestCSL2_EachNoteKeepsItsOwnLineCount: a continuity briefing holds its
// header and eight lines and no ninth, in the check, in the mirror and
// through New, and a preflight still holds its header and five. Break: give
// either note the other's count, and this fails.
func TestCSL2_EachNoteKeepsItsOwnLineCount(t *testing.T) {
	note := func(lines int) string { return MessagePrefix + "header" + strings.Repeat("\n- a.", lines) }
	for _, c := range []struct {
		lines                 int
		continuity, preflight bool
	}{{5, true, true}, {6, true, false}, {8, true, false}, {9, false, false}} {
		if err := ValidateContinuity(note(c.lines)); (err == nil) != c.continuity {
			t.Errorf("a continuity briefing of %d lines: %v, want taken %v", c.lines, err, c.continuity)
		}
		if _, err := MirrorBriefing(note(c.lines)); (err == nil) != c.continuity {
			t.Errorf("the mirror of %d lines: %v, want taken %v", c.lines, err, c.continuity)
		}
		if err := ValidateBriefing(note(c.lines)); (err == nil) != c.preflight {
			t.Errorf("a preflight of %d lines: %v, want taken %v", c.lines, err, c.preflight)
		}
	}
	said := func(w string) slot.Said { return slot.NewSaid(w, "") }
	m, err := New(pattern.ContinuityBriefing, ContinuitySaid8Binding{Said1: said("one"), Said2: said("two"), Said3: said("three"),
		Said4: said("four"), Said5: said("five"), Said6: said("six"), Said7: said("seven"), Said8: said("eight")})
	if want := "\n'one'\n'two'\n'three'\n'four'\n'five'\n'six'\n'seven'\n'eight'"; err != nil || !strings.HasSuffix(m.Text(), want) {
		t.Errorf("eight quotes render %q, %v; want the header over%s", m.Text(), err, want)
	}
}
