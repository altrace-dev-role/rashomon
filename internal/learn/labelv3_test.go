package learn

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// run appends a command and its result to steps and returns the call's index.
func run(steps *[]trace.Step, cmd string, ok bool) int {
	id := "c" + strconv.Itoa(len(*steps))
	*steps = append(*steps,
		trace.Step{Kind: trace.Call, Session: "s1", Cwd: "/w", Call: &trace.CallStep{ID: id, Tool: "shell", Class: trace.ActExec, Command: cmd}},
		trace.Step{Kind: trace.Result, Session: "s1", Cwd: "/w", Result: &trace.ResultStep{CallID: id, Failed: !ok, Output: "Error: no such host"}})
	return len(*steps) - 2
}

const rerunCmd = "pytest ./tests/test_api.py"

// mistake is a session that fails the act and runs it again, with its
// act_failure key and the step of the failure.
func mistake(t *testing.T) (steps []trace.Step, k episode.Key, trigger int) {
	t.Helper()
	trigger = run(&steps, rerunCmd, false)
	run(&steps, rerunCmd, true)
	es := episode.Detect(steps, episode.Options{})
	if len(es) != 1 || es[0].From != trigger {
		t.Fatalf("episodes %+v", es)
	}
	return steps, es[0].Key, trigger
}

func TestLearnedFact2_UnresolvedConfirmedRefuted(t *testing.T) {
	steps, k, trigger := mistake(t)

	// No step after the trigger: nothing to make the mistake again with.
	v, err := LabelV2(Pair{Key: k, Steps: steps[:trigger+2], Trigger: trigger + 1})
	if err != nil || v.Label != steer.LabelUnresolved || !v.Moved || v.Opportunities != 0 {
		t.Errorf("no opportunity: %+v, %v", v, err)
	}

	// The act is run again and passes: an opportunity, no recurrence.
	v, err = LabelV2(Pair{Key: k, Steps: steps, Trigger: trigger})
	if err != nil || v.Label != steer.LabelConfirmed || !v.Moved || v.Opportunities != 1 || v.EvidenceSeq != trigger+2 {
		t.Errorf("opportunity: %+v, %v; want confirmed at %d", v, err, trigger+2)
	}

	// The detector emits the key again after the trigger: refuted, at the
	// failure that shows it.
	again := run(&steps, rerunCmd, false)
	run(&steps, rerunCmd, true)
	v, err = LabelV2(Pair{Key: k, Steps: steps, Trigger: trigger})
	if err != nil || v.Label != steer.LabelRefuted || v.EvidenceSeq != again+1 {
		t.Errorf("recurrence: %+v, %v; want refuted at %d", v, err, again+1)
	}
}

// TestLearnedFact2_OnlyMovesUp: a later Stop that reads less than the row it has
// keeps that row and appends none.
func TestLearnedFact2_OnlyMovesUp(t *testing.T) {
	steps, k, trigger := mistake(t)
	for _, c := range []struct {
		prev  steer.Label
		want  steer.Label
		moved bool
	}{
		{"", steer.LabelConfirmed, true},
		{steer.LabelUnresolved, steer.LabelConfirmed, true},
		{steer.LabelConfirmed, steer.LabelConfirmed, false},
		{steer.LabelRefuted, steer.LabelRefuted, false},
	} {
		v, err := LabelV2(Pair{Key: k, Steps: steps, Trigger: trigger, Prev: c.prev})
		if err != nil || v.Label != c.want || v.Moved != c.moved {
			t.Errorf("prev %q: %+v, %v; want %s moved=%v", c.prev, v, err, c.want, c.moved)
		}
	}
}

// ruleSeq gives each run of the dispatch test a kind of its own: the registry
// is process-wide, and a second run (-count=3) must not meet the first one's.
var ruleSeq atomic.Int32

type allOpportunity struct{ kind episode.Kind }

func (r allOpportunity) Kind() episode.Kind                           { return r.kind }
func (allOpportunity) Opportunity(episode.Key, episode.StepView) bool { return true }

// TestLearnedFact2_DispatchesOnTheKindsRule: the rule is the kind's, found in the
// registry, and a kind with none gives an error, not a label.
func TestLearnedFact2_DispatchesOnTheKindsRule(t *testing.T) {
	steps, _, trigger := mistake(t)
	rule := allOpportunity{episode.Kind("learn_test_kind_" + strconv.Itoa(int(ruleSeq.Add(1))))}
	k := episode.Key{V: episode.KeyVersion, Kind: rule.Kind()}
	if _, err := LabelV2(Pair{Key: k, Steps: steps, Trigger: trigger}); err == nil {
		t.Fatal("a kind with no rule was labeled")
	}
	episode.Register(rule)
	v, err := LabelV2(Pair{Key: k, Steps: steps, Trigger: trigger})
	if err != nil || v.Label != steer.LabelConfirmed || v.Opportunities != len(steps)-trigger-1 {
		t.Errorf("registered rule: %+v, %v", v, err)
	}
}

// edited appends an edit that landed to steps.
func edited(steps *[]trace.Step) {
	id := "c" + strconv.Itoa(len(*steps))
	*steps = append(*steps,
		trace.Step{Kind: trace.Call, Session: "s1", Cwd: "/w", Call: &trace.CallStep{ID: id, Tool: "edit", Class: trace.ActEdit,
			Paths: []string{"/w/a.go"}, Changes: []trace.Change{{Path: "/w/a.go", Old: "x", New: "y"}}}},
		trace.Step{Kind: trace.Result, Session: "s1", Cwd: "/w", Result: &trace.ResultStep{CallID: id}})
}

// checkKey is a check_regression key over the whole repository.
func checkKey(program, verb string) episode.Key {
	return episode.Key{V: episode.KeyVersion, Kind: episode.CheckRegression,
		Act: episode.ActSig{Class: trace.ActExec, Program: program, Verb: verb}}
}

// TestLearnedFact2_ReadsWhetherTheCheckFollowedTheEdit (section 4.4's check
// rate): a check_regression pair with an opportunity says whether a run of the
// key's act came after it, passed or not. Another program, another verb, or a
// run before the edit is not that check. A pair with no opportunity, of another
// kind, or of a key with no program, says nothing either way.
func TestLearnedFact2_ReadsWhetherTheCheckFollowedTheEdit(t *testing.T) {
	const edit, failing = "EDIT", "FAIL "
	other := checkKey("go", "test")
	other.Kind = episode.SelfRevert
	for _, c := range []struct {
		name           string
		key            episode.Key
		after          []string // what follows the trigger, a run of go test
		known, checked bool
	}{
		{"the edit is the last act", checkKey("go", "test"), []string{edit}, true, false},
		{"the check follows", checkKey("go", "test"), []string{edit, "go test ./..."}, true, true},
		{"the check follows and fails", checkKey("go", "test"), []string{edit, failing + "go test ./..."}, true, true},
		{"the check ran before the edit alone", checkKey("go", "test"), []string{"go test ./...", edit}, true, false},
		{"another verb follows", checkKey("go", "test"), []string{edit, "go build ./..."}, true, false},
		{"another program follows", checkKey("go", "test"), []string{edit, "make test"}, true, false},
		{"a key with no verb takes any", checkKey("go", ""), []string{edit, "go build ./..."}, true, true},
		{"no edit, so no opportunity", checkKey("go", "test"), []string{"go test ./..."}, false, false},
		{"a key with no program", checkKey("", ""), []string{edit, "go test ./..."}, false, false},
		{"another kind with the same opportunity", other, []string{edit, "go test ./..."}, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			var steps []trace.Step
			trigger := run(&steps, "go test ./...", true)
			for _, a := range c.after {
				if a == edit {
					edited(&steps)
					continue
				}
				cmd, fails := strings.CutPrefix(a, failing)
				run(&steps, cmd, !fails)
			}
			v, err := LabelV2(Pair{Key: c.key, Steps: steps, Trigger: trigger})
			if err != nil {
				t.Fatal(err)
			}
			if v.CheckKnown != c.known || v.Checked != c.checked {
				t.Errorf("check known %v, checked %v (%d opportunities); want %v and %v", v.CheckKnown, v.Checked, v.Opportunities, c.known, c.checked)
			}
			if r := v.Row(LabelV3{}); r.CheckKnown != c.known || r.Checked != c.checked {
				t.Errorf("the row says check known %v, checked %v; want %v and %v", r.CheckKnown, r.Checked, c.known, c.checked)
			}
		})
	}
}

const rowV3 = `{"v":3,"lesson_id":"L7","session_id":"s1","at_unix_ms":1000,"seq":412,"label":"refuted","rule":"learned-fact/2","evidence_seq":412,"arm":"holdout","mode":"preventive","trigger_seq":398,"given":[398,1210],"opportunities":2,"closed":false}`

func TestLearnedFact3_RoundTrip(t *testing.T) {
	want := LabelV3{V: 3, LessonID: "L7", SessionID: "s1", AtUnixMS: 1000, Seq: 412, Label: steer.LabelRefuted,
		Rule: RuleV2, EvidenceSeq: 412, Arm: ArmHoldout, Mode: ModePreventive, TriggerSeq: 398,
		Given: []int64{398, 1210}, Opportunities: 2}
	b, err := want.Line()
	if err != nil || string(b) != rowV3 {
		t.Fatalf("Line = %s, %v; want %s", b, err, rowV3)
	}
	got, err := ParseLabel(b)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("ParseLabel = %+v, %v; want %+v", got, err, want)
	}
	// A lesson never shown has an empty list, not null.
	want.Given = nil
	if b, err := want.Line(); err != nil || !json.Valid(b) || !reflect.DeepEqual(mustMap(t, b)["given"], []any{}) {
		t.Errorf("empty given: %s, %v", b, err)
	}
}

func mustMap(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := decode(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestLearnedFact3_Refuses(t *testing.T) {
	ok := LabelV3{V: 3, LessonID: "L7", SessionID: "s1", Label: steer.LabelConfirmed, Rule: RuleV2, Arm: ArmTreated, Mode: ModeCorrective}
	if _, err := ok.Line(); err != nil {
		t.Fatalf("a valid row: %v", err)
	}
	for name, mut := range map[string]func(*LabelV3){
		"version":   func(r *LabelV3) { r.V = 2 },
		"label":     func(r *LabelV3) { r.Label = "maybe" },
		"lesson":    func(r *LabelV3) { r.LessonID = "" },
		"session":   func(r *LabelV3) { r.SessionID = "" },
		"arm":       func(r *LabelV3) { r.Arm = "" },
		"mode":      func(r *LabelV3) { r.Mode = "later" },
		"rule":      func(r *LabelV3) { r.Rule = "" },
		"opportune": func(r *LabelV3) { r.Opportunities = -1 },
	} {
		r := ok
		mut(&r)
		if _, err := r.Line(); err == nil {
			t.Errorf("a row with a bad %s was written", name)
		}
	}
	if _, err := ParseLabel([]byte(`{"v":2,"lesson_id":"L","session_id":"s","label":"confirmed"}`)); err == nil {
		t.Error("an unknown version parsed")
	}
}

// TestLearnedFact1_StillParses: a row written before v3 has no version, rule or
// pair fields; it parses as learned-fact/1, and the ledger's own reading of
// labels.ndjson takes it and a v3 row alike.
func TestLearnedFact1_StillParses(t *testing.T) {
	v1 := `{"lesson_id":"les:inc-212","session_id":"s9","at_unix_ms":77,"label":"confirmed","basis":"the session wrote a path"}`
	got, err := ParseLabel([]byte(v1))
	want := LabelV3{V: 1, LessonID: "les:inc-212", SessionID: "s9", AtUnixMS: 77, Label: steer.LabelConfirmed, Rule: RuleV1}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("ParseLabel(v1) = %+v, %v; want %+v", got, err, want)
	}
	x := indexLabels([]byte(v1 + "\n" + rowV3 + "\n"))
	if !x.sessions["les:inc-212"]["s9"] || x.last["L7"].Label != steer.LabelRefuted || x.last["L7"].SessionID != "s1" {
		t.Errorf("indexLabels over v1 and v3 rows: %+v", x)
	}
	b, _ := json.Marshal(Label{LessonID: "a", SessionID: "b", AtUnixMS: 1, Label: steer.LabelRefuted})
	if string(b) != `{"lesson_id":"a","session_id":"b","at_unix_ms":1,"label":"refuted"}` {
		t.Errorf("the v1 row's shape changed: %s", b)
	}
}

// TestVerdictRow: a verdict fills the fields the rule decides and keeps the
// rest of the row the writer made.
func TestVerdictRow(t *testing.T) {
	base := LabelV3{LessonID: "L7", SessionID: "s1", Seq: 9, Arm: ArmHoldout, Mode: ModePreventive, TriggerSeq: 3, Given: []int64{3}}
	r := Verdict{Label: steer.LabelConfirmed, EvidenceSeq: 6, Opportunities: 2}.Row(base)
	if r.V != 3 || r.Rule != RuleV2 || r.Label != steer.LabelConfirmed || r.EvidenceSeq != 6 || r.Opportunities != 2 || r.Seq != 9 || r.Arm != ArmHoldout {
		t.Errorf("row %+v", r)
	}
}
