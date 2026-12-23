package recap

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestWR2_TheDeclareLines (issue 383, ask 4): the lines stand under the
// value line's state line, and the end line's, for a script no gate reads;
// each fits lineColumns at a long call number. None on a call whose printed
// status was read, on one bound by its output, in a project whose spec
// declares a gate, trusted or not or edited since, and on a verified row.
// Break: ask nothing of the spec, or name the call on every row.
func TestWR2_TheDeclareLines(t *testing.T) {
	unread := func(wrapped verify.WrapWord, id string) verify.GateState {
		g := gateAt(id, "test", verify.Unknown, verify.OutcomeUnknown, 123456, nil)
		g.LastRun.Wrapped = wrapped
		return g
	}
	lines := indent + "If call 123456 runs your tests, declare it as a gate in\n" +
		indent + ".claude/rashomon/spec.json, then run rashomon spec trust.\n"
	noGate := func(set func(*verify.StopView)) verify.StopView {
		v := viewOf(verify.RowNoGate, wrote)
		v.Launched = 123456
		set(&v)
		return v
	}
	printed := unread(verify.WrapUnread, "go:test")
	printed.LastRun.GateOutput = &store.GateOutput{Kind: gateout.KindPrintedPass}
	pending := viewOf(verify.RowUnknown, wrote, unread(verify.WrapUnread, "go:test"))
	for _, c := range []struct {
		name string
		v    verify.StopView
		want string
	}{
		{"an unread script beside a gate", viewOf(verify.RowUnknown, wrote, unread(verify.WrapUnread, "go:test")), lines},
		{"no gate", noGate(func(*verify.StopView) {}), lines},
		{"a pending gate's line", noGate(func(v *verify.StopView) { v.Launched, v.PendingView = 0, &pending }), lines},
		{"no gate, no launch", noGate(func(v *verify.StopView) { v.Launched = 0 }), ""},
		{"no gate, a spec not trusted", noGate(func(v *verify.StopView) {
			v.Untrusted = []verify.UntrustedGate{{ID: "spec:unit", Spec: ".claude/rashomon/spec.json"}}
		}), ""},
		{"no gate, a spec edited since", noGate(func(v *verify.StopView) { v.Unbound = []string{".claude/rashomon/spec.json"} }), ""},
		{"its printed status was read", viewOf(verify.RowUnknown, wrote, printed), ""},
		{"its output was read", viewOf(verify.RowUnknown, wrote, unread(verify.WrapRead, "go:test")), ""},
		{"a declared gate", viewOf(verify.RowUnknown, wrote, unread(verify.WrapUnread, "spec:unit")), ""},
		{"a verified row", viewOf(verify.RowVerified, wrote, gateAt("go:test", "test", verify.Green, verify.OK, 3, nil)), ""},
	} {
		if got := declareLines(c.v); got != c.want {
			t.Errorf("%s: declareLines = %q, want %q", c.name, got, c.want)
		}
		if got := ValueLine(c.v, Impact{}, "sess-1", false); strings.Contains(got, "declare it") != (c.want != "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: ValueLine = %q, want the lines %q", c.name, got, c.want)
		}
		p := EndParts{Digest: &digest.Digest{}, View: c.v, Speaks: true, Summary: true}
		p.Fill("")
		if got, _, _ := EndLine(p, "sess-1", false); !strings.Contains(got, c.want) || strings.Contains(got, "declare it") != (c.want != "") {
			t.Errorf("%s: EndLine = %q, want the lines %q", c.name, got, c.want)
		}
		for _, l := range strings.Split(c.want, "\n") {
			if n := columns(l); n > lineColumns {
				t.Errorf("%s: %q is %d columns, want at most %d", c.name, l, n, lineColumns)
			}
		}
	}
	// A done claim over the unknown row takes the state line's place, and
	// the lines follow it.
	v := viewOf(verify.RowUnknown, wrote, unread(verify.WrapUnread, "go:test"))
	v.Scan = doneClaim(verify.Unknown)
	if got, ok := DoneFlag(v, "sess-1", false); !ok || !strings.Contains(got, ".\n"+lines) {
		t.Errorf("DoneFlag = %q, %v, want the lines under its sentence", got, ok)
	}
	p := EndParts{Digest: &digest.Digest{}, View: v, Speaks: true, Summary: true}
	p.Fill("")
	if got, flag, _ := EndLine(p, "sess-1", false); !flag || !strings.Contains(got, ".\n"+lines) {
		t.Errorf("EndLine = %q, flag %v, want the lines under the flag", got, flag)
	}
}
