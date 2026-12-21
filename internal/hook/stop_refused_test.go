package hook

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/treestate"
)

// TestIGN_TheStopRefusedReadsEveryAsideFileChanged (IGN, the Stop-refused
// row): the run's walk sets .coverage and local_settings.py aside, as the
// work tree's .gitignore names them. At the Stop a variable of gitEnvNames
// is present, so gitIgnored refuses and the Stop's walk sets nothing aside;
// every refusal reads as this one, as no reason is kept. Each file the run
// set aside then crosses into the deciding rows, and TreeStates names it
// changed, the rewritten .coverage and the unmoved local_settings.py alike:
// the gate reads stale, never fresh, and no file is named as one git
// ignores (IgnoredChanged and IgnoredGone stay empty). Break: read a
// refusal at the Stop as the run's rows still aside, or let AsideChanged
// name a file that crossed.
func TestIGN_TheStopRefusedReadsEveryAsideFileChanged(t *testing.T) {
	files := map[string]string{".gitignore": ".coverage\nlocal_settings.py\n", "app.py": "x = 1\n", ".coverage": "coverage data\n", "local_settings.py": "DEBUG = True\n"}
	dir := ignRepo(t, files, nil)
	if !walkable(baseline.Key(dir)) {
		t.Skip("the test's folder is too wide to walk here")
	}
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const session, toolUseID = "s1", "toolu_stop_refused"
	if err := os.MkdirAll(st.RunDir(session), 0o700); err != nil {
		t.Fatal(err)
	}
	key := st.Key()
	start := ignNow()

	// The run's post, as takeRunTable keeps it: the walk, its table under
	// the call's name, and the table's digest on the record.
	walked, root, ok := TreeWalk(key, dir, ignClock(start, start), treeWalkBudget)
	aside := slices.Clone(walked.AsideRels)
	slices.Sort(aside)
	if !ok || !slices.Equal(aside, []string{".coverage", "local_settings.py"}) {
		t.Fatalf("the run's walk: table %v, aside %q; want .coverage and local_settings.py aside", ok, aside)
	}
	header := treestate.Header{Family: treestate.FamilyKey(key, "pytest", dir), Root: treestate.RootKey(key, root)}
	if err := st.WriteTreeState(session, treestate.FileName(key, treestate.RoleRun, toolUseID), walked.Encode(header)); err != nil {
		t.Fatal(err)
	}
	digest := walked.Digest()
	record := store.Execution{ToolUseID: toolUseID}
	record.TreeState = &digest
	run := &store.Run{Executions: []store.Execution{record}}

	// After the run, .coverage is rewritten and local_settings.py is not;
	// then the Stop, with the decision refused.
	ignWrite(t, dir, ".coverage", "coverage data, rewritten\n")
	t.Setenv("GIT_INDEX_FILE", filepath.Join(t.TempDir(), "index"))
	got, _ := TreeStates(st, session, run, dir, ignClock(start, start))
	verdict, ok := got[toolUseID]
	if !ok {
		t.Fatalf("the Stop gave no verdict for the run: %v", got)
	}
	if !slices.Equal(verdict.Changed, []string{".coverage", "local_settings.py"}) || verdict.Gone != 0 || verdict.Same() {
		t.Errorf("deciding rows: changed %q, gone %d; want both files the run set aside named changed and none gone", verdict.Changed, verdict.Gone)
	}
	if len(verdict.IgnoredChanged) != 0 || verdict.IgnoredGone != 0 {
		t.Errorf("git-ignored rows: changed %q, gone %d; want none, as a file that crossed is the deciding rows' alone", verdict.IgnoredChanged, verdict.IgnoredGone)
	}
}
