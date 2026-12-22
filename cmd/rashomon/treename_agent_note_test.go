package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/recap"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestTREENAME1d_ASecretShapedIgnoredNameReachesNoAgentNote (TREENAME1,
// cA3 owe 3): a Stop reaches the model only through the note it leaves the
// next prompt (owedNote, kept as recap.Owed, then owedFinding). Over a view
// whose inferred gate is stale, so a note is owed, and whose git-ignored
// files hold a name clean in shape but secret-shaped, the person's report
// line names the file, while the Owed is the one the view owes without it
// and the note's text is the runner's and the file's it was read from,
// with nothing of the ignored name. Break: let owedNote or owedFinding
// read GateState.TreeIgnored.
func TestTREENAME1d_ASecretShapedIgnoredNameReachesNoAgentNote(t *testing.T) {
	const name = "cache/AKIAIOSFODNN7EXAMPLE.json"
	declared := &verify.InferredGate{Argv: []string{"pytest", "-q"}, From: ".github/workflows/ci.yml", Declared: true}
	v := verify.StopView{Programs: map[string]string{verify.InferredGateID: "pytest"}}
	v.Snap.Point.Seq = 12
	v.Snap.Gates = []verify.GateState{{Gate: verify.InferredGateID, State: verify.Stale, WritesSinceGreen: 1, LastGreen: &verify.RunRef{Seq: 4}, TreeIgnored: []string{name}}}
	v.Turn.Writes = 1
	if line := recap.GitIgnoredChanges(v, v.Snap.Gates[0]); !strings.Contains(line, name) {
		t.Fatalf("the person's report line %q does not name %s: the row needs the name on the person's side", line, name)
	}
	want := recap.Owed{Seq: 12, Stale: true, Gate: "pytest", From: ".github/workflows/ci.yml"}
	owed := owedNote(v, declared)
	if !reflect.DeepEqual(owed, want) {
		t.Errorf("owedNote = %+v, want %+v, the note the view owes without the file", owed, want)
	}
	finding, ok := owedFinding(owed, 14, nil)
	if !ok {
		t.Fatal("no finding for the owed note: the row needs a note to the agent")
	}
	const text = "rashomon record: the check 'pytest' (from '.github/workflows/ci.yml') was not run after the last edit."
	if got := finding.Message.Text(); got != text {
		t.Errorf("the note's text %q, want %q", got, text)
	}
}
