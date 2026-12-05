package recap

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestRC8_IndexedBitReadsTheStopsIndex: a replay that reads no index prints
// the no-gate sentence the Stop printed from its index, through the kept
// bit (StopView.Indexed, card RC-8).
func TestRC8_IndexedBitReadsTheStopsIndex(t *testing.T) {
	v := viewOf(verify.RowNoGate, wrote)
	if got, want := ValueLine(v, Impact{}, "sess-1", false), lineOf("2 files edited; no test or build is known for this project yet", ""); got != want {
		t.Fatalf("arrangement: no index and no bit:\n got %q\nwant %q", got, want)
	}
	v.Indexed = true
	if got, want := ValueLine(v, Impact{}, "sess-1", false), lineOf("2 files edited; no known test or build applies to these files", ""); got != want {
		t.Errorf("the kept bit:\n got %q\nwant %q", got, want)
	}
}

// TestRC8_KeptCountsNameNoFile: a gate whose reading was kept prints counts
// and says the names were read at the Stop and not kept, in number; the
// folders a walk skipped are said to be the last Stop's walk, not this
// report's.
func TestRC8_KeptCountsNameNoFile(t *testing.T) {
	green := gateAt("pytest:t", "test", verify.Green, verify.OK, 4, nil)
	one := green
	one.TreeChanged, one.TreeKept = make([]string, 1), true
	if got, want := changedAfter(&one), "1 file changed after that (its name was read at the Stop and is not kept)"; got != want {
		t.Errorf("one file:\n got %q\nwant %q", got, want)
	}
	three := green
	three.TreeChanged, three.TreeGone, three.TreeKept = make([]string, 3), 2, true
	if got, want := changedAfter(&three), "3 files changed after that (their names were read at the Stop and are not kept); 2 removed"; got != want {
		t.Errorf("three files:\n got %q\nwant %q", got, want)
	}
	ignored := green
	ignored.TreeIgnored, ignored.TreeKept = make([]string, 2), true
	got := GitIgnoredChanges(verify.StopView{}, ignored)
	if !strings.HasSuffix(got, "passed (call 4) (their names were read at the Stop and are not kept)") {
		t.Errorf("ignored files: %q", got)
	}
	skipped := green
	skipped.TreeSkipped, skipped.TreeSkippedNow, skipped.TreeKept = 1, 1, true
	if got := FileCheck(skipped); !strings.Contains(got, "(when the last Stop read the project)") {
		t.Errorf("a kept walk's skip: %q", got)
	}
	skipped.TreeKept = false
	if got := FileCheck(skipped); !strings.Contains(got, "(when this report read the project)") {
		t.Errorf("a walk read now: %q", got)
	}
	for _, g := range []verify.GateState{one, three} {
		if s := changedAfter(&g); strings.Contains(s, `""`) || strings.Contains(s, "''") {
			t.Errorf("an empty name printed: %q", s)
		}
	}
}
