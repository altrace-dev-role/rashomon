package report

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestRP2zm_RedactDigestsAGateIdEverywhereItReaches (census g3 W1, STEP-15): a
// trusted spec's gate id is a hostname-shaped word, and besides the autosteer
// gate name and Stop sentence it reaches a finding's gate slot, a check's gate
// key and its reason, the knowledge block's gate keys, and a gate's
// git-ignored line, quoted as the gate and bare in a file's name. Under
// --redact none of them carries it and the words around it stay, but for the
// sentence and that line, digested whole; the original report keeps it.
// Break: skip any one field's digest (the RP-2 mutants name each).
func TestRP2zm_RedactDigestsAGateIdEverywhereItReaches(t *testing.T) {
	const id = "a.example.com"
	gate := "spec:" + id
	ignored := "1 git-ignored file changed after '" + id + "' passed (call 6): logs/" + id + ".log"
	rep := &Report{Sessions: []Session{{SessionID: "s1",
		Autosteer: &Autosteer{
			Stop:     &AutosteerStop{Seq: 6, Row: "verified", Sentence: "verified - '" + id + "' passed"},
			Gates:    []AutosteerGate{{Name: "'" + id + "'", Kind: "test", State: "green", GitIgnoredChanges: ignored}},
			Findings: []AutosteerFinding{{ID: "n1", Pattern: "stale_evidence", Title: "stale", Gate: id, State: "open"}},
			Checks: []AutosteerCheck{{Kind: "real_data_run", State: "unmet", Gate: gate,
				Reason: "no green run of " + gate + " since the last edit"},
				{Kind: "cross_check", State: "met", Gate: "learned:go-test"}},
		},
		Knowledge: &Knowledge{GateStates: []GateStates{
			{Gate: gate, Changes: 2, LastFrom: "red", LastTo: "green", LastSeq: 9},
			{Gate: "learned:go-test", Changes: 1, LastFrom: "red", LastTo: "green", LastSeq: 4}}},
	}}}
	red := Redact(rep, []byte("install-key"))
	body, err := json.Marshal(red)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), id) {
		t.Errorf("gate id survived --redact:\n%s", locate(string(body), id))
	}
	a, k := red.Sessions[0].Autosteer, red.Sessions[0].Knowledge
	if !strings.HasPrefix(a.Checks[0].Gate, "spec:") || !strings.HasPrefix(k.GateStates[0].Gate, "spec:") {
		t.Errorf("a gate key lost its spec: prefix: %q, %q", a.Checks[0].Gate, k.GateStates[0].Gate)
	}
	if want := "no green run of " + a.Checks[0].Gate + " since the last edit"; a.Checks[0].Reason != want {
		t.Errorf("reason = %q, want %q", a.Checks[0].Reason, want)
	}
	if a.Checks[1].Gate != "learned:go-test" || k.GateStates[1].Gate != "learned:go-test" {
		t.Errorf("a learned gate key was digested: %q, %q", a.Checks[1].Gate, k.GateStates[1].Gate)
	}
	if a.Findings[0].Pattern != "stale_evidence" || a.Findings[0].Gate == "" {
		t.Errorf("a closed word changed or the gate was dropped: %+v", a.Findings[0])
	}
	if line := a.Gates[0].GitIgnoredChanges; line == "" || line == ignored {
		t.Errorf("the git-ignored line was dropped or kept as is: %q", line)
	}
	orig, _ := json.Marshal(rep)
	if strings.Count(string(orig), id) != 8 {
		t.Errorf("the original report lost the id: %s", orig)
	}
}

// TestRP2zm_RedactWhyDigestsAGateId: a why view's key, gate slot, gate source
// and resolution carry the same id and are digested too.
func TestRP2zm_RedactWhyDigestsAGateId(t *testing.T) {
	const id = "a.example.com"
	v := &WhyView{Key: "spec:" + id, Slots: []WhySlot{{Name: "gate", Value: id}, {Name: "exit", Value: "1"}},
		Source:     WhySource{Kind: "gate", Detail: id},
		Resolution: &WhyResolution{Gate: "spec:" + id, State: "green", PointSeq: 3}}
	red := RedactWhy(v, []byte("install-key"))
	body, _ := json.Marshal(red)
	if strings.Contains(string(body), id) {
		t.Errorf("gate id survived why --redact:\n%s", body)
	}
	if red.Slots[1].Value != "1" || red.Resolution.State != "green" {
		t.Errorf("the rest changed: %+v", red)
	}
	if o, _ := json.Marshal(v); strings.Count(string(o), id) != 4 {
		t.Errorf("the original lost the id: %s", o)
	}
}

// TestRP2zm_RedactWhyDigestsAPathInTheKey (W11-A2-H3): the key of a line about
// a rule names the file as the path slot does, and is digested as the slot is,
// in the text and in the JSON; a lesson's key is its id, which the source line
// prints, and stays. Break: leave the key as it is.
func TestRP2zm_RedactWhyDigestsAPathInTheKey(t *testing.T) {
	const file = "customers/acme-corp/billing.go"
	for _, k := range []string{"spec:frozen|" + file, "frozen|" + file} {
		v := &WhyView{Key: k, Slots: []WhySlot{{Name: "path", Value: file}}, Source: WhySource{Kind: "rules", Detail: "frozen"}}
		red := RedactWhy(v, []byte("install-key"))
		var text strings.Builder
		if err := WhyText(&text, red); err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(red)
		for form, out := range map[string]string{"text": text.String(), "json": string(body)} {
			if strings.Contains(out, "acme-corp") || strings.Contains(out, "billing") {
				t.Errorf("key %q: the %s names the file:\n%s", k, form, out)
			}
		}
		if red.Key == "" || v.Key != k {
			t.Errorf("key %q: redacted to %q, the original now %q", k, red.Key, v.Key)
		}
	}
	lesson := &WhyView{Key: "npm-ci", Source: WhySource{Kind: "lesson", Detail: "npm-ci"}}
	if red := RedactWhy(lesson, []byte("install-key")); red.Key != "npm-ci" || red.Source.Detail != "npm-ci" {
		t.Errorf("a lesson's id was digested: %+v", red)
	}
}
