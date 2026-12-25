package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// planDeep is a directory whose files' paths are over the 60 runes a line
// shows, and planDeepA and planDeepB two of them, alike for the first 60.
const planDeep = "qwertyui/a_directory_named_at_some_length/and_another_one_below_it"

const (
	planDeepA = planDeep + "/zorkheld_alpha.go"
	planDeepB = planDeep + "/zorkheld_bravo.go"
)

// TestPlanFacts_ALongPathIsWholeAndItsDisplayMarked: Path is what a note names
// and keys by, so it is never cut; only the shown text is, and ends in "…".
// Break: cut Path as the display is, and two files of one deep directory are
// one, under the name of no file.
func TestPlanFacts_ALongPathIsWholeAndItsDisplayMarked(t *testing.T) {
	p := newPlanFx(t)
	if err := os.MkdirAll(filepath.Join(p.root, filepath.FromSlash(planDeep)), 0o755); err != nil {
		t.Fatal(err)
	}
	sp := spec1(spec.Managed, spec.Rule{ID: "p1", Kind: string(spec.ProtectPath), Why: "w", HardControl: "h", Paths: []string{"qwertyui/**"}})
	facts, ok := PlanFacts([]byte("add "+planDeepA+" and "+planDeepB), p.root, sp)
	if !ok || len(facts) != 2 {
		t.Fatalf("facts = %+v ok=%v, want one of each file", facts, ok)
	}
	var paths []string
	for _, f := range facts {
		paths = append(paths, f.Path)
		if want := planDeepA[:60] + "…"; f.Subject != want || f.Over || !strings.Contains(planFactText(f), want) {
			t.Errorf("subject %q, over %v, text %q; want %q shown", f.Subject, f.Over, planFactText(f), want)
		}
	}
	slices.Sort(paths)
	if want := []string{planDeepA, planDeepB}; !slices.Equal(paths, want) {
		t.Errorf("paths %q, want %q", paths, want)
	}
	items, _ := planPort().Check([]byte("add "+planDeepA+" and "+planDeepB), p.root, sp, hook.TrustedRoot{})
	if len(items) != 2 || items[0].Path == items[1].Path {
		t.Errorf("the port hands over %+v, want the two files", items)
	}
}

// TestPlan_APathNoNoteCanCarryIsCounted: one past maxPlanPath gives no Path,
// so it costs the note no other, and the answer over MCP counts it.
func TestPlan_APathNoNoteCanCarryIsCounted(t *testing.T) {
	at := strings.Repeat("a", maxPlanPath)
	if got, over := planPath(at); got != at || over {
		t.Errorf("a path at the bound: %q, over %v", got, over)
	}
	if got, over := planPath(at + "b"); got != "" || !over {
		t.Errorf("a path past the bound: %q, over %v; want it counted and not named", got, over)
	}
	text := conflictsText(planNames{}, nil, []PlanFact{
		{Path: "a.go", Subject: "a.go", RuleID: "p1", Kind: PlanKindProtect},
		{Subject: planWord(at + "b"), Over: true, RuleID: "p1", Kind: PlanKindProtect},
	}, 1, nil)
	if !strings.Contains(text, "2 conflicts met") || !strings.Contains(text, "a.go") || !strings.Contains(text, "- and 1 more") || strings.Contains(text, "aaaa") {
		t.Errorf("the answer:\n%s\nwant the second counted and not named", text)
	}
}

// TestPlan_TheNoteNamesALongPathWhole: the real post entry names the file, and
// a plan naming another file of that directory is another note, not the same
// one said again.
func TestPlan_TheNoteNamesALongPathWhole(t *testing.T) {
	s := newPlanSession(t, store.RecordScopeV5)
	const doc = `{"rashomon_spec": 1, "rules": [{"id": "r1", "kind": "protect_path", "paths": ["qwertyui/**"], "why": "w", "hard_control": "h"}]}`
	cfBindSpecText(t, s.root, s.project, doc)
	if err := os.MkdirAll(filepath.Join(s.project, filepath.FromSlash(planDeep)), 0o755); err != nil {
		t.Fatal(err)
	}
	for i, path := range []string{planDeepA, planDeepB} {
		out := s.plan(true, []string{"toolu_a", "toolu_b"}[i], "# Plan\nAdd "+path+".")
		if !strings.Contains(out, path) || len(s.steerLines()) != i+1 {
			t.Errorf("plan %d printed %q with %d lines, want a note naming %s", i, out, len(s.steerLines()), path)
		}
	}
}

// TestPlan_ABoundaryLineIsOneLine: a unit's id is the index's word, which a
// repository can commit, so one holding a line break or an escape is quoted.
func TestPlan_ABoundaryLineIsOneLine(t *testing.T) {
	got := planFactText(PlanFact{Subject: "unit:go:a\u202eb", To: "unit:go:c\x1b[2J", RuleID: "b1", Kind: PlanKindBoundary})
	if strings.ContainsAny(got, "\x1b\u202e\n") || !strings.Contains(got, "b1") {
		t.Errorf("the line is %q, want no control or format character in it", got)
	}
}

// TestPlanFactText_ReordersNothing (Wave X-C L7): a path or a rule's id that
// holds a character which reorders what is read is quoted in every line, not in
// the boundary's alone. Break: print planWord's text as it is.
func TestPlanFactText_ReordersNothing(t *testing.T) {
	const odd = "a\u202eb"
	for _, f := range []PlanFact{
		{Subject: odd, RuleID: odd, Planned: true, Kind: PlanKindProtect},
		{Subject: odd, RuleID: odd, Kind: PlanKindProtect},
		{Subject: odd, RuleID: odd, Source: odd, Kind: PlanKindUntouched},
		{Subject: odd, RuleID: odd, Kind: PlanKindDecision},
		{Subject: odd, To: odd, RuleID: odd, Kind: PlanKindBoundary},
	} {
		if got := planFactText(f); strings.Contains(got, "\u202e") || !strings.Contains(got, `"a\u202eb"`) {
			t.Errorf("%s: %q", f.Kind, got)
		}
	}
}
