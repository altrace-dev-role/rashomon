package shape

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The rows below were run in bash 3.2.57. A row of guardHiddenRows ends 0 on a
// path where its runner never ran: `[ -f x ] || exit 0; npm test` in a folder
// with no x, which a pass-only reading of the runner's exit would call a
// verified run. A row of guardRunsRows ends 0 only where its runner ran and
// passed, or ends 1 first, so the runner's exit speaks for the line.

// guardHiddenRows: a guard, or the lack of a branch, ends the line 0 with the
// runner not run. status_masked names the runner's kind.
var guardHiddenRows = []string{
	// A test, then `|| exit 0`, then the runner.
	`[ -f nosuch.lock ] || exit 0; npm test`,
	`[ -f nosuch ] || exit 0; pytest -q`,
	`test -n "$CI" || exit 0; pytest -q`,
	`command -v nosuchtool >/dev/null || exit 0; pytest -q`,
	`source nosuch 2>/dev/null || exit 0; pytest -q`,
	`set -e; [ -f nosuch ] || exit 0; pytest -q`,
	`grep -q nosuch a.py || exit 0; pytest -q`,
	`[ -d node_modules ] || exit 0; npm test`,
	`pgrep -f nosuchserver >/dev/null || exit 0; npm test`,
	`diff -q a.ts b.ts >/dev/null || exit 0; npm test`,
	`set -euo pipefail; [ -d node_modules ] || exit 0; npm test`,
	`[ -f nosuch ] || exit 0; go test ./...`,
	`[ -d nosuch ] || exit 0; mvn test`,
	`[ -f package.json ] || exit 0; npm test`,
	"[ -n \"$CI\" ] || exit 0\nnpm test",
	// A guard that is a pipeline (its last stage's status, or under pipefail any
	// stage's), or a subshell (its last command's).
	`ls nosuch 2>/dev/null | grep -q x || exit 0; npm test`,
	`set -o pipefail; ls nosuch 2>/dev/null | cat || exit 0; npm test`,
	`([ -f nosuch ]) || exit 0; npm test`,
	// A cd that fails, then an exit 0.
	`cd app || exit 0; npm test`,
	// A group that says why and exits 0.
	`[ -d venv ] || { echo "skipping"; exit 0; }; pytest -q`,
	`test -d node_modules || { echo "run npm install first"; exit 0; }; npm test`,
	// An if with no else, or an else that is not the runner.
	`if [ -f nosuch ]; then pytest -q; fi`,
	`if command -v nosuchtool >/dev/null; then npm test; fi`,
	`if [ -n "$CI" ]; then npm test; fi`,
	`if [ -d nosuch ]; then cargo test; fi`,
	`if [ -f package.json ]; then npm test; fi`,
	`if [ -d node_modules ]; then npm test; else echo "no node_modules"; fi`,
	`if [ -d node_modules ] && [ -f package-lock.json ]; then npm test; else echo "skip"; fi`,
	// A negated test, as the if's condition or before an ||.
	`if ! [ -d node_modules ]; then echo "no node_modules"; exit 0; fi; npm test`,
	`if ! command -v nosuchtool >/dev/null 2>&1; then echo "not installed"; exit 0; fi; npm test`,
	`if ! [ -d node_modules ]; then echo "no node_modules"; else npm test; fi`,
	`! [ -d node_modules ] || npm test`,
}

// guardRunsRows: every path that ends the line 0 ran the runner, or ends it
// non-zero first. These read none, as they did before.
var guardRunsRows = []string{
	// The runner follows a `;` or a newline, so it runs whatever came before.
	`[ -d node_modules ] || mkdir node_modules; npm test`,
	`if [ ! -d dist ]; then mkdir dist; fi; npm test`,
	`[ -d node_modules ] || echo "no node_modules"; npm test`,
	`source .env 2>/dev/null || true; npm test`,
	`pgrep -f nosuchserver >/dev/null || true; npm test`,
	`test -n "$CI" || export CI=1; npm test`,
	`[ -d venv ] || mkdir venv; pytest -q`,
	`echo start; npm test`,
	`git status; npm test`,
	`export CI=1; npm test`,
	`cd app; npm test`,
	`echo "running"; go test ./...`,
	`git diff --quiet || echo changed; npm test`,
	// The guard that fails ends the line non-zero.
	`[ -f package.json ] || exit 1; npm test`,
	`[ -f package.json ] || { echo "wrong folder"; exit 1; }; npm test`,
	`set -e; [ -f package.json ]; npm test`,
	`command -v node >/dev/null || exit 127; npm test`,
	`command -v pytest >/dev/null || exit 1; pytest -q`,
	`cd app || exit 1; npm test`,
	`if [ -f package.json ]; then npm test; else exit 1; fi`,
	`[ -f package.json ] && npm test`,
	`mkdir -p out && npm test`,
	`mkdir -p out && pytest -q`,
	`cd packages/app && npm test`,
	`npm ci && npm test`,
	`ls && pytest -q`,
	// Both branches run the runner.
	`if [ -f nosuch ]; then npm test; else npm test; fi`,
}

// TestRunsAround_AGuardThatSkipsTheRunnerHidesIt: where the line can end 0 with
// the runner not run, its exit does not speak for the line, and status_masked
// says the runner's kind.
func TestRunsAround_AGuardThatSkipsTheRunnerHidesIt(t *testing.T) {
	for _, cmd := range guardHiddenRows {
		if got, _ := maskedOf(t, cmd); got != MaskedTest {
			t.Errorf("%q: status_masked %s, want %q: a path ends the line 0 with the runner not run", cmd, got, MaskedTest)
		}
	}
}

// TestRunsAround_ALineWhoseEveryZeroRanTheRunnerStaysNone: the rule is on the
// runner's not running, not on a guard's being there. These lines have guards,
// and read none.
func TestRunsAround_ALineWhoseEveryZeroRanTheRunnerStaysNone(t *testing.T) {
	for _, cmd := range guardRunsRows {
		if got, _ := maskedOf(t, cmd); got != MaskedNone {
			t.Errorf("%q: status_masked %s, want %q: every path that ends the line 0 ran the runner", cmd, got, MaskedNone)
		}
	}
}

// TestRunsAround_TheEdgesOfTheRule: the forms the paths are read around.
func TestRunsAround_TheEdgesOfTheRule(t *testing.T) {
	for _, tc := range []struct {
		cmd, want, why string
	}{
		{`([ -f x ] || exit 0); npm test`, MaskedNone, "the exit ends the subshell, and the runner runs after it"},
		{`set -e; [ -f x ]; npm test`, MaskedNone, "errexit ends the line 1 where the test fails"},
		{`! [ -d x ] || npm test`, MaskedTest, "bash: the test fails, the ! makes it 0, and || skips the runner"},
		{`[ -f x ] || exit $RC; npm test`, MaskedTest, "the exit's status is not on the line: RC=0 in the environment skips the runner and ends the line 0"},
		{`[ -f x ] || exit $?; npm test`, MaskedNone, "$? is the test's own 1"},
		{`[ -f x ] && exit 0; npm test`, "null", "the first walk exits before the runner: not reached, which says nothing, as before"},
	} {
		if got, _ := maskedOf(t, tc.cmd); got != tc.want {
			t.Errorf("%q: status_masked %s, want %q (%s)", tc.cmd, got, tc.want, tc.why)
		}
	}
}

// guardsAnd is n tests joined by && in front of npm test.
func guardsAnd(n int) string {
	parts := make([]string, 0, n+1)
	for i := 0; i < n; i++ {
		parts = append(parts, "[ a"+strconv.Itoa(i)+" ]")
	}
	return strings.Join(append(parts, "npm test"), " && ")
}

// independentIfs is n `if [ -f aN ]; then :; fi` in front of npm test: each
// is a choice that does not end the line, so a line of n has two to the n paths
// to the runner, which runs on every one of them.
func independentIfs(n int) string {
	var line strings.Builder
	for i := 0; i < n; i++ {
		line.WriteString("if [ -f a" + strconv.Itoa(i) + " ]; then :; fi; ")
	}
	line.WriteString("npm test")
	return line.String()
}

// walksOf is how many walks runsAround makes of the one runner group of cmd on
// a fresh budget, and its answer.
func walksOf(t *testing.T, cmd string) (walks int, hides bool) {
	t.Helper()
	p, body, _, _, ok := maskedRun(&listReading{cmd: cmd}, nil)
	if !ok || len(p.runners) != 1 {
		t.Fatalf("%q: not read to one runner group", cmd)
	}
	hides = p.runsAround(body, 0, &walks)
	return walks, hides
}

// TestRunsAround_TheWalkBudget: the budget counts walks, not choices. A chain
// of tests joined by && has one end for each test, and the runner never runs on
// the ones that end 1, so twelve in front of the runner take thirteen walks and
// read none. Eight independent ifs are two hundred and fifty-six paths, the
// budget exactly, and read none; a ninth is past it, and the answer is hidden
// though bash ran the runner on every one of those paths: past the budget the
// line says less of a pass, never more.
func TestRunsAround_TheWalkBudget(t *testing.T) {
	for _, tc := range []struct {
		name  string
		cmd   string
		walks int
		hides bool
		want  string
	}{
		{"twelve tests joined by &&", guardsAnd(12), 13, false, MaskedNone},
		{"five tests joined by &&, then true, then the runner after a ;", `[ a ] && [ b ] && [ c ] && [ d ] && [ e ] && true; npm test`, 6, false, MaskedNone},
		{"a last command that may fail takes a walk of its own", `npm test && echo done`, 2, false, MaskedNone},
		{"a test under errexit ends the line where it fails", `set -e; [ -f a ]; npm test`, 2, false, MaskedNone},
		{"eight independent ifs", independentIfs(8), 256, false, MaskedNone},
		{"nine independent ifs", independentIfs(9), 256, true, MaskedTest},
	} {
		if walks, hides := walksOf(t, tc.cmd); walks != tc.walks || hides != tc.hides {
			t.Errorf("%s: %d walks, hidden %v; want %d walks, hidden %v", tc.name, walks, hides, tc.walks, tc.hides)
		}
		if got, _ := maskedOf(t, tc.cmd); got != tc.want {
			t.Errorf("%s: status_masked %s, want %q", tc.name, got, tc.want)
		}
	}
}

// TestRunsAround_TheBudgetIsTheLinesNotTheGroups: two runners that both run on
// every path share one budget. The first takes all of it, so the second is
// past it and reads hidden, though bash ran it each time; a budget of its own
// for each group would read the line none.
func TestRunsAround_TheBudgetIsTheLinesNotTheGroups(t *testing.T) {
	cmd := independentIfs(8) + " && pytest -q"
	if got, _ := maskedOf(t, cmd); got != MaskedTest {
		t.Errorf("%q: status_masked %s, want %q: the second group is past the line's budget", cmd, got, MaskedTest)
	}
}

// TestRunsAround_ThePathBudgetIsPinned: 256 is the runs runShells makes for a
// line of the most groups it reads (maxRunnerGroups, 64), four each. A change
// is made here on purpose.
func TestRunsAround_ThePathBudgetIsPinned(t *testing.T) {
	if pathBudget != 256 {
		t.Errorf("pathBudget = %d, want 256", pathBudget)
	}
}

// TestRunsAround_RunShellsIsStillThePassWalk: the walk that decides whether the
// runner's failure reaches the line is unchanged: every command but the runner
// succeeds, so the guard is passed and the runner runs.
func TestRunsAround_RunShellsIsStillThePassWalk(t *testing.T) {
	cmd := `[ -f x ] || exit 0; npm test`
	p, body, hidden, reach, ok := maskedRun(&listReading{cmd: cmd}, nil)
	if !ok {
		t.Fatalf("%q: not read", cmd)
	}
	f, pass, ran := p.runShells(body, 0)
	if f != 1 || pass != 0 || !ran {
		t.Errorf("%q: runShells gives %d, %d, ran %v; want 1, 0, true", cmd, f, pass, ran)
	}
	if len(hidden) != 1 || hidden[0] != 0 || reach != -1 {
		t.Errorf("%q: hidden %v, reach %d; want [0], -1: the path walk hides what the pass walk reaches", cmd, hidden, reach)
	}
}

// TestRunsAround_SettleMakesEachChoiceOnce: a status that is pending takes the
// walk's next choice, once; one that is not is left as it is.
func TestRunsAround_SettleMakesEachChoiceOnce(t *testing.T) {
	ev := &evaluator{choose: true, vec: []bool{true, false}}
	st := &evalState{}
	ev.settle(st)
	if ev.used != 0 || st.status != 0 || st.either {
		t.Errorf("a status not pending: used %d, status %d, pending %v; want 0, 0, false", ev.used, st.status, st.either)
	}
	st = &evalState{either: true}
	ev.settle(st)
	if ev.used != 1 || st.status != 1 || st.either {
		t.Errorf("the first choice, failure: used %d, status %d, pending %v; want 1, 1, false", ev.used, st.status, st.either)
	}
	ev.settle(st)
	if ev.used != 1 || st.status != 1 {
		t.Errorf("a second settle of the same status: used %d, status %d; want 1, 1", ev.used, st.status)
	}
	st = &evalState{either: true}
	ev.settle(st)
	if ev.used != 2 || st.status != 0 || st.either {
		t.Errorf("the second choice, success: used %d, status %d, pending %v; want 2, 0, false", ev.used, st.status, st.either)
	}
	st = &evalState{either: true}
	ev.settle(st)
	if ev.used != 3 || st.status != 0 || st.either {
		t.Errorf("a choice past the end of the walk's choices, read as success: used %d, status %d, pending %v; want 3, 0, false", ev.used, st.status, st.either)
	}
}

// TestRunsAround_AStatusReadAsDollarQuestionIsSettled: `$?` after a command
// that may have failed is the choice the walk made for it.
func TestRunsAround_AStatusReadAsDollarQuestionIsSettled(t *testing.T) {
	ev := &evaluator{choose: true, vec: []bool{true}}
	st := &evalState{either: true}
	if got := ev.value(st, value{kind: valStatus}); got != 1 || st.either || ev.used != 1 {
		t.Errorf("$? of a pending status, failed: got %d, pending %v, used %d; want 1, false, 1", got, st.either, ev.used)
	}
}

// TestRunsAround_NextChoices: the walks go depth first, the last success of the
// choices a walk read becoming a failure, with the ones after it dropped.
func TestRunsAround_NextChoices(t *testing.T) {
	for _, tc := range []struct {
		cur  []bool
		used int
		want []bool
		ok   bool
	}{
		{nil, 0, nil, false},
		{nil, 1, []bool{true}, true},
		{nil, 3, []bool{false, false, true}, true},
		{[]bool{false, true}, 2, []bool{true}, true},
		{[]bool{true}, 1, nil, false},
		{[]bool{false, false, true}, 3, []bool{false, true}, true},
		{[]bool{true, true}, 2, nil, false},
		{[]bool{false}, 3, []bool{false, false, true}, true},
	} {
		got, ok := nextChoices(tc.cur, tc.used)
		if ok != tc.ok || !slices.Equal(got, tc.want) {
			t.Errorf("nextChoices(%v, %d) = %v, %v; want %v, %v", tc.cur, tc.used, got, ok, tc.want, tc.ok)
		}
	}
}

// TestRunsAround_TheWalkIsBoundedInAllocation: a line of twenty independent ifs
// is a million paths to the runner; the budget makes it two hundred and fifty-six
// walks. The gate is allocation, not wall time, as this package's other bounds
// are. The bound is not measured: it is set from the walk's cost, a few
// hundred bytes and a map for each of 256 walks, with room to spare, and its
// first run is the first.
func TestRunsAround_TheWalkIsBoundedInAllocation(t *testing.T) {
	const bound = 32 << 20
	in := bashInput(t, independentIfs(20))
	if alloc := allocated(func() { Derive("Bash", in, benchKey) }); alloc > bound {
		t.Errorf("twenty independent ifs allocated %d MiB, want at most %d: the paths of the line are not bounded", alloc>>20, bound>>20)
	}
	s := Derive("Bash", in, benchKey)
	if s.StatusMasked == nil || *s.StatusMasked != MaskedTest {
		t.Errorf("twenty independent ifs: status_masked %v, want %q: past the budget the line is hidden", show(s.StatusMasked), MaskedTest)
	}
}
