package recap

import (
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// flaggedView is EV6's view with its one unmet kind: a strict done claim on
// a verified row, so the done flag fires over a view whose state sentence
// prints too.
func flaggedView() verify.StopView {
	v := viewOf(verify.RowVerified, wrote, gateAt("go:test", "test", verify.Green, verify.OK, 3, nil))
	v.Scan = doneClaim(verify.Green)
	v.Expected = []verify.Expected{{Kind: "real_data_run", State: verify.ObligationUnmet, Reason: "no gate declares it"}}
	return withRows(v)
}

// TestENDLINE1a_FillTakesTheFlagsPartsUntilItsEvidenceIsShown (card
// ENDLINE1): where the done flag fires and shown is not its evidence, Fill
// sets part 1, its owed lines and the view from the done window, and no
// state part; where shown is its evidence, part 1 is left out and the state
// sentence is part 3. Both return the evidence digest, for the done marks.
func TestENDLINE1a_FillTakesTheFlagsPartsUntilItsEvidenceIsShown(t *testing.T) {
	v := flaggedView()
	s, dv, ok := doneSentence(v)
	evidence := verify.DoneEvidence(v)
	if !ok || s == "" || evidence == "" {
		t.Fatalf("premise: the flag does not fire on the view (%q, %v), or its evidence is %q", s, ok, evidence)
	}
	p := EndParts{View: v, Speaks: true, Summary: true}
	if got := p.Fill(""); got != evidence {
		t.Errorf("Fill(\"\") = %q, want the evidence %q", got, evidence)
	}
	if p.Flag != s || p.FlagOwed != owedLines(dv) || !reflect.DeepEqual(p.View, dv) {
		t.Errorf("Fill(\"\") set flag %q, owed %q; want the done window's %q, %q and its view", p.Flag, p.FlagOwed, s, owedLines(dv))
	}
	if p.State != "" || p.StateOwed != "" || p.Untrusted != "" {
		t.Errorf("Fill(\"\") set the state's parts %q, %q, %q beside the flag; want none", p.State, p.StateOwed, p.Untrusted)
	}

	state := fitted(v, prefix)
	if state == "" {
		t.Fatal("premise: the verified row's sentence is empty")
	}
	p = EndParts{View: v, Speaks: true, Summary: true}
	if got := p.Fill(evidence); got != evidence {
		t.Errorf("Fill(evidence) = %q, want the evidence %q", got, evidence)
	}
	if p.Flag != "" || p.FlagOwed != "" || p.State != state {
		t.Errorf("Fill(evidence) set flag %q, owed %q, state %q; want no flag and the state %q", p.Flag, p.FlagOwed, p.State, state)
	}
}

// TestENDLINE1b_SwitchOffKeepsOnlyTheFlag (card ENDLINE1, R2): with the
// summary switch off, a done claim the record does not show still prints,
// as part 1 after the prefix and with no counts; with no flag, Fill sets no
// part and returns no evidence, and the end line is empty.
func TestENDLINE1b_SwitchOffKeepsOnlyTheFlag(t *testing.T) {
	v := flaggedView()
	s, _, ok := doneSentence(v)
	if !ok {
		t.Fatal("premise: the flag does not fire on the view")
	}
	p := EndParts{Digest: &digest.Digest{}, View: v, Speaks: true}
	if got := p.Fill(""); got != verify.DoneEvidence(v) || p.Flag != s || p.State != "" {
		t.Errorf("switch off: Fill = %q, flag %q, state %q; want the evidence, the flag %q and no state", got, p.Flag, p.State, s)
	}
	line, flag, counts := EndLine(p, "sess-1", false)
	if !flag || counts || !strings.HasPrefix(line, prefix+s+"\n") {
		t.Errorf("switch off: EndLine = %q, flag %v, counts %v; want the flag's sentence first, flagged, no counts", line, flag, counts)
	}

	plain := viewOf(verify.RowVerified, wrote, gateAt("go:test", "test", verify.Green, verify.OK, 3, nil))
	if _, _, fires := doneSentence(plain); fires || fitted(plain, prefix) == "" {
		t.Fatal("premise: the plain view fires the flag, or its row has no sentence")
	}
	p = EndParts{Digest: &digest.Digest{}, View: plain, Speaks: true}
	if got := p.Fill(""); got != "" {
		t.Errorf("switch off, no flag: Fill = %q, want \"\"", got)
	}
	if p.Flag != "" || p.FlagOwed != "" || p.State != "" || p.StateOwed != "" || p.GitIgnored != "" || p.Unbound != "" || p.Untrusted != "" {
		t.Errorf("switch off, no flag: Fill set a part: %+v", p)
	}
	if line, _, _ := EndLine(p, "sess-1", false); line != "" {
		t.Errorf("switch off, no flag: EndLine = %q, want \"\"", line)
	}
}

// TestENDLINE1c_FillReadsTheRowAndTheSpec (card ENDLINE1): on RowNone Fill
// sets no state part; on the no-gate row an untrusted spec's line is part
// 3's rider, and the end line opens as SUF1b's value line does.
func TestENDLINE1c_FillReadsTheRowAndTheSpec(t *testing.T) {
	p := EndParts{View: viewOf(verify.RowNone, wrote), Speaks: true, Summary: true}
	if got := p.Fill(""); got != "" || p.State != "" || p.StateOwed != "" || p.Untrusted != "" {
		t.Errorf("RowNone: Fill = %q, state %q, owed %q, untrusted %q; want none", got, p.State, p.StateOwed, p.Untrusted)
	}

	v := viewOf(verify.RowNoGate, wrote)
	v.Untrusted = []verify.UntrustedGate{{ID: "spec:unit", Spec: ".claude/rashomon/spec.json"}}
	u := untrustedLine(v)
	if u == "" {
		t.Fatal("premise: no untrusted-spec line on the no-gate row")
	}
	p = EndParts{Digest: &digest.Digest{}, View: v, Speaks: true, Summary: true}
	p.Fill("")
	if p.State == "" || p.Untrusted != u {
		t.Errorf("untrusted spec: state %q, rider %q; want the state and %q", p.State, p.Untrusted, u)
	}
	want := prefix + "2 files edited; 'unit' does not count.\n" + indent + "The spec is not trusted; review it, then run rashomon spec trust.\n"
	if line, _, _ := EndLine(p, "sess-1", false); !strings.HasPrefix(line, want) {
		t.Errorf("EndLine =\n%s\nwant it to open as SUF1b's\n%s", line, want)
	}
}

// TestENDLINE1d_OwedLinesFollowTheStateLine (the PM's word of 8:03 PM
// 11-29): the owed lines follow the state line directly, ahead of the
// git-ignored and untrusted-spec lines, which decide nothing; and an end
// line with no flag and no problem sentence is the value line, byte for
// byte.
func TestENDLINE1d_OwedLinesFollowTheStateLine(t *testing.T) {
	g := gateAt("go:test", "test", verify.Green, verify.OK, 3, nil)
	g.TreeIgnored = []string{"build/out.txt"}
	v := viewOf(verify.RowNoGate, wrote, g)
	v.Snap.ProjectRoot = "/repo"
	v.Owed = []verify.OwedGate{{Gate: "go:test", Root: "/repo/sub", Files: []string{"a.go"}}}
	v.Untrusted = []verify.UntrustedGate{{ID: "spec:unit", Spec: ".claude/rashomon/spec.json"}}
	owed, ignored, untrusted := valueOwed(v), ignoredLine(v), untrustedLine(v)
	if owed == "" || ignored == "" || untrusted == "" {
		t.Fatalf("premise: a part is empty: owed %q, git-ignored %q, untrusted %q", owed, ignored, untrusted)
	}
	line := ValueLine(v, Impact{}, "sess-1", false)
	head, rest, _ := strings.Cut(line, "\n")
	if !strings.HasPrefix(head, prefix) || !strings.HasPrefix(rest, owed+ignored+untrusted) {
		t.Errorf("ValueLine =\n%s\nwant the state line, then\n%s", line, owed+ignored+untrusted)
	}
	p := EndParts{Digest: &digest.Digest{}, View: v, Speaks: true, Summary: true}
	p.Fill("")
	if end, _, _ := EndLine(p, "sess-1", false); end != line {
		t.Errorf("EndLine =\n%s\nwant ValueLine's\n%s", end, line)
	}
}
