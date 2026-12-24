package join

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

const (
	learnedTest = "learned:test:47b7c28de015@efcffc244e38"
	learnedLint = "learned:lint:9f0e1d2c3b4a@efcffc244e38"
)

// ran is a required learned gate in state s, last run by runner at seq.
func ran(gate string, s verify.State, runner string, seq int64) verify.GateState {
	return verify.GateState{Gate: gate, Source: "learned", Required: true, State: s, LastWrite: &verify.WriteRef{},
		LastRun: &verify.RunRef{Seq: seq, RunnerName: verify.RunnerWord(shape.RunnerNameID(runner))}}
}

// gateLine is a line of pattern p keyed key, whose gate slot is the word word.
func gateLine(t *testing.T, p pattern.ID, key, word string, seq int64) []byte {
	return line(t, func(l *steer.Line) {
		l.Pattern, l.Key, l.AfterSeq, l.Slots = string(p), key, seq, nil
		if word != "" {
			l.Slots = map[string]json.RawMessage{"gate": json.RawMessage(`"` + word + `"`)}
		}
	})
}

func toldRows(l Lines) []string {
	var rows []string
	for _, e := range l.Told {
		rows = append(rows, e.Row)
	}
	slices.Sort(rows)
	return rows
}

// A gate the product learned is told of by its key and by its runner's word.
// Before its names were given, the note on it was lost and the gate read as
// one nobody had been told of ("never sent: 1") beside the note that fixed it.
func TestJoin_ANoteOnALearnedGateIsThatGates(t *testing.T) {
	for _, c := range []struct {
		name string
		log  func(t *testing.T) []byte
	}{
		{"by its key", func(t *testing.T) []byte { return gateLine(t, pattern.RegressionLocation, learnedTest, "go", 9) }},
		{"by its key, with no word", func(t *testing.T) []byte { return gateLine(t, pattern.StaleEvidence, learnedTest, "", 9) }},
		{"by its program, in a preflight", func(t *testing.T) []byte { return gateLine(t, pattern.TaskPreflight, "", "go", 9) }},
	} {
		g := NewGraph("github.com/x/y", "c1")
		saw := g.Gates([]verify.GateState{ran(learnedTest, verify.Green, "go test", 21)}, 23)
		told := g.Told([][]byte{c.log(t)}, nil, nil)
		if got := toldRows(told); !reflect.DeepEqual(got, []string{"gate:" + learnedTest}) || len(told.Unplaced) != 0 {
			t.Errorf("%s: told %v, unplaced %v", c.name, got, told.Unplaced)
			continue
		}
		r := gad.Judge([]gad.Session{{ID: "s1", Known: g.Known(), Told: told.Told, Saw: saw}}, gad.Options{})
		if len(r.Groups) != 1 || r.Groups[0].Bucket != gad.Compliance || len(r.Groups[0].Causes) != 0 {
			t.Errorf("%s: groups %+v, want one compliance with no cause", c.name, r.Groups)
		}
	}
}

// Two gates of one program: its word is neither's, and each key is its own. A
// key with no row is counted as lost, though its word is another gate's.
func TestTold_AGateIsNotJoinedByAWordTwoShare(t *testing.T) {
	g := NewGraph("github.com/x/y", "c1")
	g.Gates([]verify.GateState{ran(learnedTest, verify.Green, "go test", 4), ran(learnedLint, verify.Green, "go vet", 5)}, 9)
	if got := g.Told([][]byte{gateLine(t, pattern.TaskPreflight, "", "go", 2)}, nil, nil); len(got.Told) != 0 || !reflect.DeepEqual(got.Unplaced, []string{"go"}) {
		t.Errorf("a shared word: told %v, unplaced %v", toldRows(got), got.Unplaced)
	}
	if got := g.Told([][]byte{gateLine(t, pattern.MaskedStatus, learnedLint, "go", 2)}, nil, nil); !reflect.DeepEqual(toldRows(got), []string{"gate:" + learnedLint}) || len(got.Unplaced) != 0 {
		t.Errorf("a key: told %v, unplaced %v", toldRows(got), got.Unplaced)
	}

	one := NewGraph("github.com/x/y", "c1")
	one.Gates([]verify.GateState{ran(learnedTest, verify.Green, "go test", 4)}, 9)
	if got := one.Told([][]byte{gateLine(t, pattern.RegressionLocation, learnedLint, "go", 2)}, nil, nil); len(got.Told) != 0 || !reflect.DeepEqual(got.Unplaced, []string{learnedLint}) {
		t.Errorf("another gate's key: told %v, unplaced %v", toldRows(got), got.Unplaced)
	}
}

// Two gates a spec declares share their program's word whichever of them ran:
// the one that did is not the one the word names. A gate alone on its program
// has the word, run or not. Break: claim a program only from a run.
func TestTold_AWordTwoDeclaredGatesShareIsNeithers(t *testing.T) {
	declared := func(gates ...spec.Declared) *Graph {
		g := NewGraph("github.com/x/y", "c1")
		sp := compiled()
		sp.Gates = gates
		g.AddSpec(sp)
		return g
	}
	unit := spec.Declared{ID: "spec:unit", Gate: spec.Gate{ID: "unit", Argv: []string{"go", "test", "./..."}}}
	vet := spec.Declared{ID: "spec:vet", Gate: spec.Gate{ID: "vet", Argv: []string{"go", "vet", "./..."}}}
	runs := []verify.GateState{ran("spec:unit", verify.Green, "go test", 4)}
	word := [][]byte{gateLine(t, pattern.TaskPreflight, "", "go", 2)}

	both := declared(unit, vet)
	both.Gates(runs, 9)
	if got := both.Told(word, nil, nil); len(got.Told) != 0 || !reflect.DeepEqual(got.Unplaced, []string{"go"}) {
		t.Errorf("two declared, one ran: told %v, unplaced %v", toldRows(got), got.Unplaced)
	}
	if got := both.Told([][]byte{gateLine(t, pattern.TaskPreflight, "", "go test", 2)}, nil, nil); !reflect.DeepEqual(toldRows(got), []string{"gate:unit"}) {
		t.Errorf("the command's two words: told %v, unplaced %v", toldRows(got), got.Unplaced)
	}

	one := declared(unit)
	if got := one.Told(word, nil, nil); !reflect.DeepEqual(toldRows(got), []string{"gate:unit"}) {
		t.Errorf("one declared, none ran: told %v, unplaced %v", toldRows(got), got.Unplaced)
	}
	one.Gates(runs, 9)
	if got := one.Told(word, nil, nil); !reflect.DeepEqual(toldRows(got), []string{"gate:unit"}) {
		t.Errorf("one declared, and it ran: told %v, unplaced %v", toldRows(got), got.Unplaced)
	}
}

// The keys of a completion and of a boundary's warning are no gate's id, so the
// line's word decides, as it does for any other pattern.
func TestGateKeyPattern(t *testing.T) {
	for _, c := range []struct {
		pat  pattern.ID
		key  string
		want bool
	}{
		{pattern.RegressionLocation, "spec:unit", true}, {pattern.StaleEvidence, "spec:unit", true}, {pattern.MaskedStatus, "spec:unit", true},
		{pattern.SubtaskGate, "spec:unit", true}, {pattern.SubtaskGate, "todo", false}, {pattern.SubtaskGate, "task:T1", false},
		{pattern.SubtaskGate, "boundary:push:go test:9", false}, {pattern.SubtaskGate, "", false}, {pattern.RegressionLocation, "", false},
		{pattern.PlatformRule, "spec:unit", false}, {pattern.ClaimVsRecord, "stop", false},
	} {
		if got := gateKeyPattern(string(c.pat), c.key); got != c.want {
			t.Errorf("%s %q: %v, want %v", c.pat, c.key, got, c.want)
		}
	}
}

// Only a strict claim that a gate went against is a row, once per class.
func TestClaims_OnlyWhatTheRecordDoesNotBack(t *testing.T) {
	claim := func(c verify.ClaimClass, strict bool, v verify.Verdict) verify.ClaimVerdict {
		return verify.ClaimVerdict{Class: c, Strict: strict, Verdict: v}
	}
	red, stale, green := verify.Verdict(verify.Red), verify.Verdict(verify.Stale), verify.Verdict(verify.Green)
	g := NewGraph("github.com/x/y", "c1")
	check(t, "nothing unbacked", g.Claims([]verify.ClaimVerdict{claim(verify.ClaimTestsPass, true, green),
		claim(verify.ClaimScanClean, true, verify.NoGateKnown), claim(verify.ClaimBuildOK, false, red)}, 20), nil)
	if len(g.Known()) != 0 {
		t.Errorf("rows for claims the record backs: %+v", g.Known())
	}
	got := g.Claims([]verify.ClaimVerdict{claim(verify.ClaimTestsPass, true, stale), claim(verify.ClaimTestsPass, true, stale), claim(verify.ClaimDone, true, red)}, 20)
	check(t, "unbacked", got, []brief{{"claim:tests_pass", gad.ObsClaim, gad.Broken, 20, gad.ByRecord}, {"claim:done", gad.ObsClaim, gad.Broken, 20, gad.ByRecord}})
	if len(got) == 2 && (got[0].Predicate != "claim_backed" || got[0].Subject != "tests_pass" || got[0].Reason != "stale") {
		t.Errorf("observation %+v", got[0])
	}
	if k := known(t, g, "claim:done"); k.Kind != "claim" || k.Tier != gad.Declared || k.Source != "claim check" || k.Claim != "" {
		t.Errorf("row %+v", k)
	}
}

// A record check is joined to the claim it answered, or to the gate the product
// inferred, by its key. One on a claim this Stop does not hold is not lost.
func TestTold_ARecordCheckIsItsClaims(t *testing.T) {
	fresh := func() *Graph {
		g := NewGraph("github.com/x/y", "c1")
		g.Gates([]verify.GateState{{Gate: "inferred:test", Source: "inferred", Required: true, State: verify.Absent, LastWrite: &verify.WriteRef{}}}, 20)
		g.Claims([]verify.ClaimVerdict{{Class: verify.ClaimDone, Strict: true, Verdict: verify.Verdict(verify.Red)}}, 20)
		return g
	}
	for _, c := range []struct {
		key        string
		want, lost []string
	}{
		{"done", []string{"claim:done"}, nil},
		{"tests_pass", nil, nil},
		{"last-turn", nil, nil},
		{"stop", nil, nil},
		{"inferred:test@12", []string{"gate:inferred:test"}, nil},
		{"inferred:lint@12", nil, []string{"inferred:lint@12"}},
	} {
		got := fresh().Told([][]byte{gateLine(t, pattern.ClaimVsRecord, c.key, "", 7)}, nil, nil)
		if !reflect.DeepEqual(toldRows(got), c.want) || !reflect.DeepEqual(got.Unplaced, c.lost) {
			t.Errorf("%s: told %v, unplaced %v; want %v, %v", c.key, toldRows(got), got.Unplaced, c.want, c.lost)
		}
	}
}
