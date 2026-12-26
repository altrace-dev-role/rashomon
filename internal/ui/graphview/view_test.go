package graphview

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/altrace-ai/rashomon/internal/graph/knowledge"
	"github.com/altrace-ai/rashomon/internal/trace"
)

// ran is one shell call as the adapter hands it over, and its result.
func ran(line string, background, failed bool) []trace.Step {
	input, err := json.Marshal(map[string]any{"command": line, "run_in_background": background})
	if err != nil {
		panic(err)
	}
	return []trace.Step{
		{Kind: trace.Call, Call: &trace.CallStep{ID: line, Tool: "Bash", Class: trace.ActExec, Input: input, Command: line}},
		{Kind: trace.Result, Result: &trace.ResultStep{CallID: line, Failed: failed}},
	}
}

// unended is ran's steps for a command that had not ended when it was answered.
func unended(line string) []trace.Step {
	steps := ran(line, false, false)
	steps[1].Result.Running = true
	return steps
}

// An exit status of 0 says something about an edit only when the command is one
// that tests, ran to its end, and its status is the test's.
func TestOnlyAPassingTestRunCountsAsAPassedTest(t *testing.T) {
	for name, c := range map[string]struct {
		steps []trace.Step
		want  bool
	}{
		"a test run":                   {ran("go test ./...", false, false), true},
		"a test run that failed":       {ran("go test ./...", false, true), false},
		"a listing":                    {ran("ls -la", false, false), false},
		"a status":                     {ran("git status", false, false), false},
		"a build":                      {ran("go build ./...", false, false), false},
		"a test whose status is piped": {ran("go test ./... | tail -5", false, false), false},
		"a test started in background": {ran("go test ./...", true, false), false},
		"a test with no result yet":    {ran("go test ./...", false, false)[:1], false},
		"a test left running":          {unended("go test ./..."), false},
	} {
		got := frames(c.steps, "/work/x", Deps{}, ClassifyPassedTests(c.steps))
		if len(got) != 1 || got[0].Tested != c.want {
			t.Errorf("%s: frames %+v, want one with tested %v", name, got, c.want)
		}
	}
}

// A unit is known on the page by its whole path. Two long paths that a label
// cuts alike are two units, each found in the index by its own name: the one
// that was edited shows what depends on it. Only the label is cut.
func TestAUnitIsKnownByItsWholePathAndShownByItsLabel(t *testing.T) {
	deep := strings.Repeat("pkg/", 25)
	a, b, caller := deep+"alpha", deep+"beta", "cmd/tool"
	if unitLabel(a) != unitLabel(b) {
		t.Fatalf("premise: the labels of the two units differ: %q and %q", unitLabel(a), unitLabel(b))
	}
	d := Deps{
		Units:   map[string]bool{a: true, b: true, caller: true},
		Files:   map[string]bool{},
		Callers: map[string]map[string]bool{a: {caller: true}},
		Callees: map[string]map[string]bool{caller: {a: true}},
	}
	edit := func(unit string) trace.Step {
		return trace.Step{Kind: trace.Call, Call: &trace.CallStep{ID: unit, Class: trace.ActEdit,
			Changes: []trace.Change{{Path: "/w/" + unit + "/f.go", Old: "a", New: "b"}}}}
	}
	fs := frames([]trace.Step{edit(a), edit(b)}, "/w", d, nil)
	if len(fs) != 2 || !slices.Equal(fs[0].Units, []string{a}) || !slices.Equal(fs[1].Units, []string{b}) {
		t.Fatalf("frames name %+v, want each edit on its own unit by its whole path", fs)
	}
	roles := selectUnits(fs, d)
	if roles[a] != "edited" || roles[b] != "edited" || roles[caller] != "dependent" {
		t.Errorf("roles %v, want both long units edited and the caller of one a dependent", roles)
	}
	shown := map[string]Unit{}
	for _, u := range units(roles, d) {
		shown[u.Path] = u
	}
	if len(shown) != 3 {
		t.Fatalf("%d units shown, want 3: %v", len(shown), shown)
	}
	if u := shown[a]; u.Callers != 1 || u.Label != unitLabel(a) || len(u.Label) >= len(a) {
		t.Errorf("the edited unit: %d callers, label %q; want its one caller, and a label cut to fit", u.Callers, u.Label)
	}
	if !slices.Equal(shown[caller].Calls, []string{a}) {
		t.Errorf("the caller calls %v, want the unit by its whole path", shown[caller].Calls)
	}

	// A path the index does not hold came from a transcript: it is whole too,
	// and cleaned as every word from one is.
	if got := unitKey(deep+"gamma", d); got != deep+"gamma" {
		t.Errorf("the key of a unit outside the index is %q, want the whole path", got)
	}
	if got := unitKey("a\tb/c", d); got != "a b/c" {
		t.Errorf("the key of a unit outside the index is %q, want it cleaned", got)
	}
}

// A session longer than the page holds keeps its newest acts, and the view
// says how many earlier ones are left out. One that fits leaves out none.
func TestTheViewSaysHowManyEarlierStepsAreCut(t *testing.T) {
	for n, cut := range map[int]int{maxFrames: 0, maxFrames + 7: 7} {
		var steps []trace.Step
		for i := range n {
			steps = append(steps, trace.Step{Kind: trace.Call, Call: &trace.CallStep{ID: strconv.Itoa(i), Class: trace.ActExec, Command: "make " + strconv.Itoa(i)}})
		}
		v := Build(Input{Name: "x", Steps: steps})
		if v.Cut != cut || len(v.Frames) != maxFrames || v.Frames[0].Text != "make "+strconv.Itoa(cut) {
			t.Errorf("%d steps: %d cut, %d frames from %q; want %d cut and the newest %d", n, v.Cut, len(v.Frames), v.Frames[0].Text, cut, maxFrames)
		}
	}
}

// The page knows a note by its id, so no two have one: a second ADR-0001, and
// a long id cut as another is, are numbered. A decision retired or superseded
// applies nowhere, and a row's kind, status and the words on where the graph
// is from are cleaned as every word is.
func TestNotesHaveIdsOfTheirOwnAndRetiredRowsNone(t *testing.T) {
	d := Deps{Units: map[string]bool{"api": true}}
	row := func(id, status string) knowledge.Row {
		return knowledge.Row{ID: id, Kind: knowledge.KindDecision, Title: id, Status: status, AppliesTo: []string{"file:api/x"}}
	}
	long := strings.Repeat("a-long-id-", 5)
	rows := []knowledge.Row{row("ADR-0001", ""), row("ADR-0001 (2)", ""), row("ADR-0001", "accepted\u202e\x1b"), row("ADR-0001", ""),
		row(long+"x", ""), row(long+"y", ""), row("OLD", knowledge.StatusSuperseded), row("GONE", knowledge.StatusRetired)}
	got := notes(rows, map[string]string{"api": "edited"}, d)
	var ids []string
	for _, n := range got {
		ids = append(ids, n.ID)
	}
	cut := long[:40] + "…"
	if want := []string{"ADR-0001", "ADR-0001 (2)", "ADR-0001 (3)", "ADR-0001 (4)", cut, cut + " (2)"}; !slices.Equal(ids, want) {
		t.Fatalf("ids %q, want %q", ids, want)
	}
	if got[2].Status != "accepted" {
		t.Errorf("status %q, want it cleaned", got[2].Status)
	}
	if v := Build(Input{From: "saved\u202e index\x1b"}); v.From != "saved index" {
		t.Errorf("from %q, want it cleaned", v.From)
	}
}

// Handing work on, asking the person and planning are counted in the order of
// work and are no frame of the replay. The view names each such step that is
// in the order, with what the agent does at it, so that the page can say why
// picking it finds no step of the replay. A step the replay holds is not
// named, and a view built for a page carries the page's sample mark and its
// way back.
func TestTheViewNamesTheStepsOfTheOrderThatAreNeverReplayed(t *testing.T) {
	call := func(class trace.ActClass, line string) trace.Step {
		return trace.Step{Kind: trace.Call, Call: &trace.CallStep{ID: line, Class: class, Command: line}}
	}
	steps := []trace.Step{
		call(trace.ActPlan, ""), call(trace.ActEdit, ""), call(trace.ActDelegate, ""),
		call(trace.ActExec, "make check"), call(trace.ActAsk, ""), call(trace.ActRead, ""),
	}
	v := Build(Input{Name: "x", Steps: steps, History: [][]trace.Step{steps}, Sample: true, Back: "rashomon-xray.html"})
	if len(v.Flow.Nodes) != 6 {
		t.Fatalf("premise: the order of work has %d steps, want 6: %+v", len(v.Flow.Nodes), v.Flow.Nodes)
	}
	if len(v.Unreplayed) != 3 {
		t.Errorf("unreplayed = %v, want the three steps the replay never holds", v.Unreplayed)
	}
	for _, n := range []string{"delegate", "ask you", "plan"} {
		if v.Unreplayed[n] == "" {
			t.Errorf("the step %q is not named as never replayed: %v", n, v.Unreplayed)
		}
	}
	for _, f := range v.Frames {
		if v.Unreplayed[f.Step] != "" {
			t.Errorf("the replay holds a frame of %q, which is named as never replayed", f.Step)
		}
	}
	if len(v.Frames) != 3 {
		t.Errorf("%d frames, want the edit, the command and the read", len(v.Frames))
	}
	if !v.Sample || v.Back != "rashomon-xray.html" {
		t.Errorf("sample %v, back %q; want the page's sample mark and its way back", v.Sample, v.Back)
	}

	// An order with none of the three names none: the page then draws no
	// hollow step and says nothing of them.
	plain := Build(Input{Name: "x", Steps: steps[1:2], History: [][]trace.Step{steps[1:2]}})
	if len(plain.Unreplayed) != 0 || plain.Sample || plain.Back != "" {
		t.Errorf("unreplayed %v, sample %v, back %q; want none of them", plain.Unreplayed, plain.Sample, plain.Back)
	}
}
