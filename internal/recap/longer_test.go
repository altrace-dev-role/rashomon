package recap

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestWRAP_LongerThanCallWords: the unknown row of a gate whose runner's row
// read a summary that states a run longer than the call took (WrapLonger)
// names the call in the form its siblings use, "call N's output names no
// run": "call N's lines state a run longer than the call took" (ruling
// 189 item 10; the words are ruling 217 item 4's). A test-kind delegate's
// own refusal (RefusedOwnRun) prints the same sentence (longerThanCall).
func TestWRAP_LongerThanCallWords(t *testing.T) {
	g := gateAt("go:test", "test", verify.Unknown, verify.OutcomeUnknown, 7, nil)
	g.LastRun.Wrapped = verify.WrapLonger
	got := ValueLine(viewOf(verify.RowUnknown, wrote, g), Impact{}, "sess-1", false)
	if want := lineOf("go unknown: call 7's lines state a run longer than the call took", ""); got != want {
		t.Errorf("\n got %q\nwant %q", got, want)
	}
}
