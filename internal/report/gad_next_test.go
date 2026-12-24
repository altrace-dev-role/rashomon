package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gad"
)

// TestNextCommand_EachNextHasOneCommand: every thing a contradiction can ask
// for next has a command line that starts on it, and nothing to do has none.
// A line that was sent is asked about by its id, and the session's id is one
// word under a shell whatever it holds.
func TestNextCommand_EachNextHasOneCommand(t *testing.T) {
	sent := []gad.Finding{{Session: "s 1", A: []gad.ExposureRead{{Exposure: gad.Exposure{SteerID: "abc123def"}}}}}
	for _, c := range []struct {
		next gad.Next
		key  string
		f    []gad.Finding
		want string
	}{
		{gad.NextNone, "rule:x", sent, ""},
		{gad.NextNone, "claim:done", nil, ""},
		{gad.NextCompileCheck, "rule:x", sent, "rashomon diagnose"},
		{gad.NextReviewRow, "rule:x", sent, "rashomon diagnose"},
		{gad.NextAddDelivery, "gate:x", nil, "rashomon diagnose"},
		{gad.NextFixCheck, "rule:x", sent, "rashomon why --session 's 1' abc123def"},
		{gad.NextRedeliver, "rule:x", sent, "rashomon why --session 's 1' abc123def"},
		{gad.NextReviewBudget, "rule:x", sent, "rashomon why --session 's 1' abc123def"},
		{gad.NextDeliverSooner, "rule:x", sent, "rashomon why --session 's 1' abc123def"},
		{gad.NextFixChannel, "rule:x", sent, "rashomon why --session 's 1' abc123def"},
		{gad.NextTellSubagent, "rule:x", nil, "rashomon steer log --all"},
		{gad.NextLearn, "sig", nil, "rashomon learn mine"},
		{gad.NextIndex, "rule:x", nil, "rashomon graph index"},
		{gad.NextWatch, "sig", nil, "rashomon report --session 's 1' --timeline"},
		{gad.NextAddDelivery, "claim:done", nil, "rashomon report --session 's 1' --timeline"},
	} {
		if got := NextCommand("s 1", &gad.Group{Next: c.next, Key: c.key, Findings: c.f}); got != c.want {
			t.Errorf("%s of %s: %q, want %q", c.next, c.key, got, c.want)
		}
	}
}

// TestGADText_AContradictionNamesItsCommand: the command is the line under
// Next, on a contradiction alone, and the report handed in is left as it was.
func TestGADText_AContradictionNamesItsCommand(t *testing.T) {
	rule := gad.Knowledge{ID: "rule:ledger", Kind: "rule", Tier: gad.Declared, Source: "spec", Rev: "now"}
	finding := func(b gad.Bucket, v gad.Verdict) []gad.Finding {
		return []gad.Finding{{Session: "s", Bucket: b, G: &rule, D: []gad.Observation{{Row: rule.ID, Kind: gad.ObsDiff, Verdict: v, Seq: 1, Predicate: "protect_path", By: gad.ByRecord}}}}
	}
	r := &gad.Report{V: gad.ReportVersion, Sessions: 1, Observations: 2, Groups: []gad.Group{
		{Bucket: gad.Defiance, Key: rule.ID, Sessions: 1, Next: gad.NextCompileCheck, Findings: finding(gad.Defiance, gad.Broken)},
		{Bucket: gad.Compliance, Key: rule.ID, Sessions: 1, Findings: finding(gad.Compliance, gad.Held)},
	}}
	var b bytes.Buffer
	writeGAD(&b, r)
	lines := strings.Split(b.String(), "\n")
	n := 0
	for i, l := range lines {
		if strings.Contains(l, "Next: ") && strings.TrimSpace(lines[i+1]) != "rashomon diagnose" {
			t.Errorf("under Next is %q", lines[i+1])
		}
		if strings.Contains(l, "rashomon ") {
			n++
		}
	}
	if n != 1 || r.Groups[0].Command != "" {
		t.Errorf("%d commands, the report's own %q; want one and none:\n%s", n, r.Groups[0].Command, b.String())
	}
}

// TestRedactGAD_AClaimKeepsItsKindAndLosesItsWords: a claim's row still says it
// is one, and the agent's sentence is in no form of the redacted report.
func TestRedactGAD_AClaimKeepsItsKindAndLosesItsWords(t *testing.T) {
	key := []byte("install-key")
	const said = "All tests pass on corp.example."
	k := gad.Knowledge{ID: "claim:tests_pass", Kind: "claim", Tier: gad.Declared, Source: "claim check", Claim: said}
	r := &gad.Report{Groups: []gad.Group{{Key: k.ID, Findings: []gad.Finding{{G: &k, D: []gad.Observation{{Row: k.ID, Subject: "tests_pass"}}}}}},
		Rows: []gad.Row{{G: k}}}
	got := redactGAD(r, key)
	g := got.Groups[0]
	for what, id := range map[string]string{"group": g.Key, "row": g.Findings[0].G.ID, "observation": g.Findings[0].D[0].Row, "tally": got.Rows[0].G.ID} {
		if !strings.HasPrefix(id, "claim:") {
			t.Errorf("the %s's id is %q, want its kind kept", what, id)
		}
	}
	if g.Findings[0].G.Claim != "" || got.Rows[0].G.Claim != "" {
		t.Errorf("the sentence is kept: %q, %q", g.Findings[0].G.Claim, got.Rows[0].G.Claim)
	}
	if k.Claim != said || r.Groups[0].Key != "claim:tests_pass" {
		t.Error("the report handed in was changed")
	}
}
