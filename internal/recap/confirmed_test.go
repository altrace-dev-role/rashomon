package recap

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestStopConfirmed_TheLine (S17): the confirmation names the latest check
// that passed after the continued Stop, under a verified state line alone. A
// pass at or before that Stop, one with other arguments, one that ran less
// than the run that failed and a row that is not verified give none, and
// neither does a turn no Stop continued. The line fits lineColumns at a long
// call number, where a long name gives way to "the check". Break: drop a
// condition, or print it beside the done flag.
func TestStopConfirmed_TheLine(t *testing.T) {
	green := func(id string, seq int64) verify.GateState {
		return gateAt(id, "test", verify.Green, verify.OK, seq, nil)
	}
	other := green("go:test", 9)
	other.LastRun.OtherArgs, other.LastGreen.OtherArgs = true, true
	verified := func(g ...verify.GateState) verify.StopView { return viewOf(verify.RowVerified, wrote, g...) }
	narrowed := verified(green("go:test", 9))
	narrowed.Summary.Narrowed = &verify.Narrowed{Gate: "go:test", Red: 3, Green: 9}
	long := "spec:" + strings.Repeat("n", maxIDName)
	for _, c := range []struct {
		name string
		v    verify.StopView
		at   int64
		want string
	}{
		{"a pass after it", verified(green("go:test", 9)), 5, "Confirmed: continued once, then go test passed (call 9)."},
		{"the latest of two", verified(green("go:test", 9), green("go:vet", 8)), 5, "Confirmed: continued once, then go test passed (call 9)."},
		{"one before it, one after", verified(green("go:test", 4), green("spec:unit", 8)), 5, "Confirmed: continued once, then 'unit' passed (call 8)."},
		{"a long name", verified(green(long, 123456)), 5, "Confirmed: continued once, then the check passed (call 123456)."},
		{"the pass is the Stop's own point", verified(green("go:test", 5)), 5, ""},
		{"no continue", verified(green("go:test", 9)), 0, ""},
		{"other arguments", verified(other), 5, ""},
		{"it ran less than the run that failed", narrowed, 5, ""},
		{"findings stand", viewOf(verify.RowFindings, wrote, green("go:test", 9)), 5, ""},
	} {
		c.v.Programs = map[string]string{"go:test": "go test", "go:vet": "go vet"}
		want := ""
		if c.want != "" {
			want = indent + c.want + "\n"
		}
		p := EndParts{Digest: &digest.Digest{}, View: c.v, Speaks: true, Summary: true, ContinuedAt: c.at}
		p.Fill("")
		if p.Confirmed != want {
			t.Errorf("%s: Confirmed = %q, want %q", c.name, p.Confirmed, want)
		}
		line, _, _ := EndLine(p, "sess-1", false)
		if !strings.Contains(line, p.State+".\n"+p.StateOwed+want) || strings.Contains(line, "Confirmed") != (want != "") {
			t.Errorf("%s: EndLine = %q, want %q under the state line", c.name, line, want)
		}
		if n := columns(strings.TrimSuffix(want, "\n")); n > lineColumns {
			t.Errorf("%s: %d columns, want at most %d", c.name, n, lineColumns)
		}
	}
}

// TestStopConfirmed_NotBesideTheDoneFlag: a claim the record does not back
// is the line's subject, so nothing beside it says confirmed.
func TestStopConfirmed_NotBesideTheDoneFlag(t *testing.T) {
	p := EndParts{Digest: &digest.Digest{}, View: flaggedView(), Speaks: true, Summary: true, ContinuedAt: 1}
	p.Fill("")
	if line, flag, _ := EndLine(p, "sess-1", false); !flag || strings.Contains(line, "Confirmed") {
		t.Errorf("EndLine = %q, flag %v; want the flag and no confirmation", line, flag)
	}
}
