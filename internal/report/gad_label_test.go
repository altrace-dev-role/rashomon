package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gad"
)

// TestGADText_ALearnedGateIsNamedByItsFamily: the text of what was known, told
// and seen names a learned gate by its family, as the knowledge block and
// `report --why` do (gateLabel). The two hashes of its key depend on where
// the project sits, so a text that printed them differed between two replays
// of one session (TestDEMO2_FullReplayEqualsTheShellReplay, red from 19698fe7
// until this). The key is cut in the group's name, the row's claim, what was
// seen of it and the rows given; a rule whose own words begin the same way
// keeps them; and the report handed in is left whole, since the JSON is made
// from it.
func TestGADText_ALearnedGateIsNamedByItsFamily(t *testing.T) {
	const key = "learned:test:47b7c28de015@efcffc244e38"
	gate := gad.Knowledge{ID: "gate:" + key, Kind: "gate", Tier: gad.Observed, Source: "gate index (learned)",
		Rev: "the report's time", Claim: key}
	rule := gad.Knowledge{ID: "rule:spec:keep", Kind: "rule", Tier: gad.Observed, Source: "spec", Rev: "the report's time",
		Claim: "learned:test:the hard way, keep the ledger"}
	r := &gad.Report{V: gad.ReportVersion, Sessions: 1, Observations: 2, Groups: []gad.Group{
		{Bucket: gad.DeliveryGap, Key: gate.ID, Sessions: 1, Findings: []gad.Finding{{Session: "s", Bucket: gad.DeliveryGap, G: &gate,
			A: []gad.ExposureRead{{Exposure: gad.Exposure{Row: gate.ID, SteerID: "st1", Channel: "Stop", Seq: 2}}},
			D: []gad.Observation{{Row: gate.ID, Kind: gad.ObsGate, Verdict: gad.Broken, Seq: 1, Subject: key, Predicate: "gate_green"}}}}},
		{Bucket: gad.Compliance, Key: rule.ID, Sessions: 1, Findings: []gad.Finding{{Session: "s", Bucket: gad.Compliance, G: &rule,
			D: []gad.Observation{{Row: rule.ID, Kind: gad.ObsDiff, Verdict: gad.Held, Seq: 3, Subject: key, Predicate: "kept"}}}}},
	}, Rows: []gad.Row{{G: gate, Sessions: 1, Delivered: 1}}}

	var b bytes.Buffer
	writeGAD(&b, r)
	text := b.String()
	for _, hash := range []string{"47b7c28de015", "efcffc244e38"} {
		// The rule's observation is of a file a person named like a key; it
		// alone may hold the hashes, and it holds both on one line.
		for _, l := range strings.Split(text, "\n") {
			if strings.Contains(l, hash) && !strings.Contains(l, "kept on "+key) {
				t.Errorf("the text prints a learned gate's hash %s: %q", hash, l)
			}
		}
	}
	for _, want := range []string{
		"gate:learned:test, 1 session",                   // the group's name
		`"learned:test"`,                                 // the row's claim
		"gate_green on learned:test,",                    // what was seen of it
		"st1 on Stop after seq 2",                        // the line about it is still printed
		"gate:learned:test: delivered in 1 of 1 session", // the rows given
		`"learned:test:the hard way, keep the ledger"`,   // a rule's own words stay whole
		"kept on " + key,                                 // and so does what a rule was seen on
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the text has no %q:\n%s", want, text)
		}
	}
	f := r.Groups[0].Findings[0]
	if r.Groups[0].Key != gate.ID || f.G.ID != gate.ID || f.G.Claim != key || f.D[0].Subject != key ||
		r.Rows[0].G.ID != gate.ID || r.Rows[0].G.Claim != key {
		t.Errorf("the report the text was made from lost a key, and the JSON is made from it: %+v", r)
	}
}
