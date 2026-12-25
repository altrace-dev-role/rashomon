package learn

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// callAt is the one-call event a hook sees: the call and, for a result, its
// answer.
func callAt(cmd string, failed bool, out string) Event {
	call := trace.Step{Kind: trace.Call, Session: "s1", Cwd: "/w", Call: &trace.CallStep{ID: "c", Tool: "shell", Class: trace.ActExec, Command: cmd}}
	res := trace.Step{Kind: trace.Result, Session: "s1", Cwd: "/w", Result: &trace.ResultStep{CallID: "c", Failed: failed, Text: out, Output: out}}
	return NewEvent([]trace.Step{call, res}, "/w")
}

func keyOfRun(t *testing.T, cmd string) episode.Key {
	t.Helper()
	var steps []trace.Step
	run(&steps, cmd, false)
	run(&steps, cmd, true)
	es := episode.Detect(steps, episode.Options{})
	if len(es) != 1 {
		t.Fatalf("episodes %+v", es)
	}
	return es[0].Key
}

func keyed(t *testing.T, cmd, mode string) Lesson {
	k := keyOfRun(t, cmd)
	return Lesson{ID: "l-" + mode, Tier: TierProbation, Text: "a fact", ApprovedUnixMS: 1, Key: &k, Mode: mode}
}

func TestLRNT_PreventiveFiresAtTheKindsOpportunity(t *testing.T) {
	ls := keyed(t, rerunCmd, ModePreventive)
	if !Trigger(ls, callAt(rerunCmd, false, "")) {
		t.Error("an act matching the key's act does not fire a preventive lesson")
	}
	if Trigger(ls, callAt("go test ./...", false, "")) {
		t.Error("another kind of act fires it")
	}
	ls.Key = nil
	if Trigger(ls, callAt(rerunCmd, false, "")) {
		t.Error("a lesson with no key fires")
	}
}

func TestLRNT_CorrectiveFiresAtTheFirstMatchingFailureOnly(t *testing.T) {
	ls := keyed(t, rerunCmd, ModeCorrective)
	if Trigger(ls, callAt(rerunCmd, false, "")) {
		t.Error("a success fires a corrective lesson")
	}
	if !Trigger(ls, callAt(rerunCmd, true, "Error: no such host")) {
		t.Error("the failure the key names does not fire it")
	}
	if Trigger(ls, callAt(rerunCmd, true, "Traceback: something else entirely broke here")) {
		t.Error("a failure with another fingerprint fires it")
	}
	if Trigger(ls, callAt("go test ./...", true, "Error: no such host")) {
		t.Error("the same failure of another act fires it")
	}
}

func TestLRNT_ArmIsAFunctionOfThePairAndTheTier(t *testing.T) {
	ls := Lesson{ID: "a", Tier: TierProbation}
	n, held := 2000, 0
	for i := 0; i < n; i++ {
		s := "session-" + strconv.Itoa(i)
		if HeldBack(ls, s) != HeldBack(ls, s) {
			t.Fatal("the arm changes between two asks")
		}
		if HeldBack(ls, s) {
			held++
		}
	}
	if held < n*45/100 || held > n*55/100 {
		t.Errorf("probation holds back %d of %d, want about half", held, n)
	}
	ls.Tier = TierProven
	held = 0
	for i := 0; i < n; i++ {
		if HeldBack(ls, "session-"+strconv.Itoa(i)) {
			held++
		}
	}
	if held < n*7/100 || held > n*13/100 {
		t.Errorf("proven holds back %d of %d, want about a tenth", held, n)
	}
	ls.Tier = TierDemoted
	if !HeldBack(ls, "x") {
		t.Error("a lesson that is not live is given")
	}
	if HeldBack(Lesson{ID: "a", Tier: TierProbation}, "s1") == HeldBack(Lesson{ID: "b", Tier: TierProbation}, "s1") &&
		HeldBack(Lesson{ID: "a", Tier: TierProbation}, "s2") == HeldBack(Lesson{ID: "b", Tier: TierProbation}, "s2") &&
		HeldBack(Lesson{ID: "a", Tier: TierProbation}, "s3") == HeldBack(Lesson{ID: "b", Tier: TierProbation}, "s3") &&
		HeldBack(Lesson{ID: "a", Tier: TierProbation}, "s4") == HeldBack(Lesson{ID: "b", Tier: TierProbation}, "s4") &&
		HeldBack(Lesson{ID: "a", Tier: TierProbation}, "s5") == HeldBack(Lesson{ID: "b", Tier: TierProbation}, "s5") &&
		HeldBack(Lesson{ID: "a", Tier: TierProbation}, "s6") == HeldBack(Lesson{ID: "b", Tier: TierProbation}, "s6") {
		t.Error("the lesson id is not in the draw")
	}
}

func TestLRNT_AtMostFiveOnProbationInAStableOrder(t *testing.T) {
	k := episode.Key{V: episode.KeyVersion, Kind: episode.ActFailure}
	var a Active
	for i := 0; i < 8; i++ {
		a.Lessons = append(a.Lessons, Lesson{ID: "p" + strconv.Itoa(7-i), Tier: TierProbation, ApprovedUnixMS: int64(10 + i/2), Key: &k})
	}
	a.Lessons = append(a.Lessons, Lesson{ID: "pv", Tier: TierProven, ApprovedUnixMS: 99, Key: &k},
		Lesson{ID: "text", Tier: TierProbation, ApprovedUnixMS: 1}, Lesson{ID: "unapproved", Tier: TierProbation, Key: &k})
	got := OnTrial(a)
	if want := "pv=proven p6=probation p7=probation p4=probation p5=probation p2=probation"; lessonIDs(got) != want {
		t.Errorf("on trial: %s\nwant %s", lessonIDs(got), want)
	}
	if again := OnTrial(a); lessonIDs(again) != lessonIDs(got) {
		t.Error("the order is not stable")
	}
}

// The stamps are a signed file's numbers, so the order must hold at any of
// them: a difference of two of them need not fit the type it is taken in.
func TestLRNT_ProbationOrderHoldsWhereASubtractionWraps(t *testing.T) {
	k := episode.Key{V: episode.KeyVersion, Kind: episode.ActFailure}
	for _, c := range []struct {
		name         string
		early, later int64
	}{
		{"the least stamp and a small one", math.MinInt64, 1},
		{"a negative stamp and the greatest", -2, math.MaxInt64},
		{"either end", math.MinInt64, math.MaxInt64},
	} {
		a := Active{Lessons: []Lesson{
			{ID: "later", Tier: TierProbation, ApprovedUnixMS: c.later, Key: &k},
			{ID: "early", Tier: TierProbation, ApprovedUnixMS: c.early, Key: &k},
		}}
		if got, want := lessonIDs(OnTrial(a)), "early=probation later=probation"; got != want {
			t.Errorf("%s: on trial %s, want %s", c.name, got, want)
		}
	}
}

func TestLRNT_CompactionReArmsAndNothingElseDoes(t *testing.T) {
	line := func(key, state, by string) []byte {
		m := map[string]any{"pattern": "learned-fact", "key": key, "state": state}
		if by != "" {
			m["suppressed_by"] = by
		}
		b, _ := json.Marshal(m)
		return b
	}
	given := Delivered([][]byte{line("l1", "delivered", ""), line("l2", "suppressed", "arm_off"), line("l3", "suppressed", "budget_window")})
	if Armed(given, "l1", "") || Armed(given, "l2", "") {
		t.Error("a lesson given, or withheld by its arm, is armed again with no compaction")
	}
	if !Armed(given, "l3", "") {
		t.Error("a lesson the budget withheld is not armed")
	}
	if !Armed(given, "l1", "ab12") || !Armed(given, "l2", "ab12") {
		t.Error("a compaction does not re-arm a lesson given before it")
	}
	given = Delivered([][]byte{line("l1", "delivered", ""), line(DeliveryKey("l1", "ab12"), "delivered", "")})
	if Armed(given, "l1", "ab12") {
		t.Error("a lesson given after the compaction is armed in the same epoch")
	}
	if !Armed(given, "l1", "cd34") {
		t.Error("a second compaction does not re-arm it")
	}
	if BaseID(DeliveryKey("l1", "ab12")) != "l1" || BaseID(UncheckedKey) != UncheckedKey || BaseID("l1") != "l1" {
		t.Error("BaseID is not DeliveryKey's inverse")
	}
}

func TestLRNT_DeliveryIsAnApprovedNoteWithItsArm(t *testing.T) {
	ls := keyed(t, rerunCmd, ModePreventive)
	ls.Text = "pytest on tests/test_api.py failed with no such host before"
	f, ok := Delivery(ls, "ab12", "s1", 7)
	if !ok || f.Key != "l-preventive#ab12" || f.AfterSeq != 7 || f.MaxLevel != steer.LevelNudge || f.Check() != nil {
		t.Fatalf("finding %+v, ok %v, check %v", f, ok, f.Check())
	}
	if f.ArmOff != HeldBack(ls, "s1") {
		t.Error("the finding's arm is not the pair's")
	}
	g, _ := Delivery(ls, "", "s1", 9)
	if g.ArmOff != f.ArmOff {
		t.Error("the arm changes after a compaction")
	}
	ls.Text = "the store at 10.0.0.5 refused the call"
	if _, ok := Delivery(ls, "", "s1", 7); ok {
		t.Error("a text that breaks the render rules is delivered")
	}
}

func TestLRNT_ImportKeepsAKeyOfTheCurrentVersionOnly(t *testing.T) {
	k := keyOfRun(t, rerunCmd)
	bad := k
	bad.V = 1
	long := k
	long.Act.Program = string(make([]byte, maxKeyField+1))
	rows := []Lesson{
		{ID: "ok", Text: "t1", Key: &k, Mode: ModeCorrective},
		{ID: "oldv", Text: "t2", Key: &bad, Mode: ModeCorrective},
		{ID: "long", Text: "t3", Key: &long},
		{ID: "plain", Text: "t4", Mode: ModeCorrective},
		{ID: "dflt", Text: "t5", Key: &k, Mode: "odd"},
	}
	b, _ := json.Marshal(lessonsFile{Schema: "x", Lessons: rows})
	l := open(t, t.TempDir(), t0)
	if _, _, err := l.Import(bytes.NewReader(b), t0, ""); err != nil {
		t.Fatal(err)
	}
	got := map[string]Lesson{}
	for _, ls := range l.Lessons() {
		got[ls.ID] = ls
	}
	if got["ok"].Key == nil || got["ok"].Mode != ModeCorrective {
		t.Errorf("ok: %+v", got["ok"])
	}
	if got["oldv"].Key != nil || got["oldv"].Mode != "" || got["long"].Key != nil || got["plain"].Mode != "" {
		t.Errorf("a key outside the contract was kept: %+v", got)
	}
	if got["dflt"].Mode != ModePreventive {
		t.Errorf("dflt mode %q", got["dflt"].Mode)
	}
}

func TestLRNT_PromptPathLeavesAKeyedLessonToItsTrigger(t *testing.T) {
	k := keyOfRun(t, rerunCmd)
	a := Active{Lessons: []Lesson{{ID: "keyed", Tier: TierProven, Text: "a fact", ApprovedUnixMS: 1, Key: &k}}}
	if ls, _, ok := Pick(a, func(string) bool { return false }, nil); ok {
		t.Errorf("the prompt gave %s, which its trigger gives", ls.ID)
	}
	a.Lessons[0].Key = nil
	if _, _, ok := Pick(a, func(string) bool { return false }, nil); !ok {
		t.Error("a plain-text lesson is no longer given at the prompt")
	}
}
