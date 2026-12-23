package learn

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer"
)

// TestROW8_APairsRowsMoveNoTier: a version 3 row is a pair's label so far
// (LEARNING.md section 7.2), not one fire of a lesson. A pair writes a row
// each time its label moves up, a pair of the holdout arm writes rows for a
// lesson that was never shown, and a pair moves a tier only once it is
// closed, by the effect (sections 7.1 and 7.2). So the tally, which the tier
// rule of learned-fact/1 reads, counts none of them: thirty confirmed fires
// keep a lesson proven whatever forty held-back pairs came to, and the
// effects reader still gets every one of their rows.
func TestROW8_APairsRowsMoveNoTier(t *testing.T) {
	root := t.TempDir()
	l := open(t, root, t0)
	importText(t, l, twoLessons)
	if err := l.Approve("npm-ci", t1); err != nil {
		t.Fatal(err)
	}
	writeLabels(t, l, "npm-ci", 30, 0)
	var rows string
	for i := range 40 {
		for _, lb := range []steer.Label{steer.LabelUnresolved, steer.LabelRefuted} {
			b, err := LabelV3{V: 3, LessonID: "npm-ci", SessionID: fmt.Sprint("held", i), Label: lb, Rule: RuleV2,
				Arm: ArmHoldout, Mode: ModePreventive, Closed: lb == steer.LabelRefuted}.Line()
			if err != nil {
				t.Fatal(err)
			}
			rows += string(b) + "\n"
		}
	}
	if err := appendLine(filepath.Join(l.dir, FileLabels), rows); err != nil {
		t.Fatal(err)
	}
	if err := l.write(); err != nil { // signs the rows put there by hand, as Save does not
		t.Fatal(err)
	}
	l = open(t, root, t1)
	if l.Quarantined {
		t.Fatal("the signed state read as quarantined")
	}
	if got, want := l.Tally("npm-ci"), (Tally{Fires: 30, Confirmed: 30}); got != want {
		t.Errorf("tally %+v, want %+v: a pair's row was counted as a fire", got, want)
	}
	if got := tiers(l); got != "go-test-cwd=proposed npm-ci=proven" {
		t.Errorf("tiers %q: rows of pairs the lesson was held back from moved its tier", got)
	}
	if n := len(l.LabelRows()); n != 80 {
		t.Errorf("the effects reader got %d rows, want all 80", n)
	}
}
