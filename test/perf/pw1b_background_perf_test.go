//go:build perf

package perf

import (
	"bytes"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/budget"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
)

// pgraphFixture is a module of two packages, one calling the other, with a
// .git directory at its root, as the hook finds a project.
var pgraphFixture = map[string]string{
	"go.mod":  "module example.com/fixture\n\ngo 1.22\n",
	"a/a.go":  "package a\n\nimport \"example.com/fixture/b\"\n\n// A calls B.\nfunc A() int { return b.B() + 1 }\n",
	"b/b.go":  "package b\n\n// B is two.\nfunc B() int { return 2 }\n",
	"b/c.go":  "package b\n\n// C is B's caller in its own package.\nfunc C() int { return B() * B() }\n",
	"a/x.txt": "not Go\n",
}

// graphSyncFixture is a Python package of a module and its caller, with a
// test and a build folder beside them: seven files, the small repository the
// rashomon graph sync -hook row was first measured on (budgets.json, its
// basis).
var graphSyncFixture = map[string]string{
	"pyproject.toml":  "[project]\nname = \"hookrepo\"\nversion = \"0.1\"\n",
	"pkg/__init__.py": "",
	"pkg/m.py":        "def target():\n    return 1\n",
	"pkg/user.py":     "from pkg.m import target\n\n\ndef go():\n    return target()\n",
	"build/gen.py":    "def generated():\n    return 1\n",
	"build/more.py":   "def more():\n    return 2\n",
	"tests/test_m.py": "from pkg.m import target\n\n\ndef test_target():\n    assert target() == 1\n",
}

// backgroundCase is how this test runs one background row's hook: the
// binary and its arguments as hooks.json names them, the payload and the
// environment, on a fixture the first run loads. state reads what a load
// writes, so the nine runs after it can show they left it as it was. early,
// when set, is a payload whose cwd has no repository at or above it: the
// same process exiting before the work, logged beside the reading as the
// part of the row that is the process start.
type backgroundCase struct {
	bin   string
	args  []string
	stdin []byte
	env   []string
	state func() ([]string, error)
	early []byte
}

// backgroundCases holds this test's case for each background row, by the
// row's command as TestPW1b_EveryAsyncHookHasABackgroundRow keys it.
var backgroundCases = map[string]func(t *testing.T) backgroundCase{
	"pgraph sync -hook":         pgraphHookCase,
	"rashomon graph sync -hook": graphSyncCase,
}

// TestPW1b_TheBackgroundHookStaysWithinItsRow: each background hook, built
// with the release flags, on a fixture its first run already read: the
// median peak RSS of nine runs stays within its background row on the
// reference platform and reports elsewhere (backgroundBudget). The nine
// readings, the wall median and the first run's load are logged, since the
// row's information figures come from this log. Each of the nine must leave
// the graph as it was: a run that loaded again is not the run the row
// prices. A row this test has no case for fails, since its gate would go
// unrun; so does a case with no row, after its reading is logged.
func TestPW1b_TheBackgroundHookStaysWithinItsRow(t *testing.T) {
	b := loadBudgets(t)
	rows := map[string]budget.Background{}
	for _, r := range b.Background {
		rows[strings.Join(r.Command, " ")] = r
	}
	for _, hook := range slices.Sorted(maps.Keys(rows)) {
		if _, ok := backgroundCases[hook]; !ok {
			t.Errorf("background row %s names %q, which this test has no case for, so no perf run measures it", rows[hook].ID, hook)
		}
	}
	for _, hook := range slices.Sorted(maps.Keys(backgroundCases)) {
		row, ok := rows[hook]
		name := row.ID
		if !ok {
			name = hook
		}
		t.Run(name, func(t *testing.T) {
			got, floorRSS, floorWhy := measureBackground(t, hook, backgroundCases[hook](t))
			if !ok {
				t.Fatalf("budgets.json has no background row for %s", hook)
			}
			if floorWhy != "" {
				reportOnlyRSS(t, BackgroundGate(row.ID), row.ID, floorRSS, floorWhy)
				return
			}
			budgetMiB, gated, why := backgroundBudget(platform(), row)
			if gated {
				overBudget(t, b, BackgroundGate(row.ID), row.ID, got, budgetMiB)
			} else {
				reportOnlyRSS(t, BackgroundGate(row.ID), row.ID, got, why)
			}
		})
	}
}

// measureBackground runs c once to load its fixture, then nine times on the
// unchanged tree, and returns the median peak RSS of the nine; or, where the
// reaper could not attribute a reading to the child (floorOutcome), that
// reading and the reaper's reason in place of a median.
func measureBackground(t *testing.T, hook string, c backgroundCase) (median, floorRSS float64, floorWhy string) {
	t.Helper()
	run := func(stdin []byte) (rss, ms float64, err error) {
		cmd := exec.Command(c.bin, c.args...)
		cmd.Stdin = bytes.NewReader(stdin)
		cmd.Env = measuredEnv(c.env, runtime.GOOS)
		var out, errb bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errb
		start := time.Now()
		rss, err = reaper.Run(cmd)
		ms = float64(time.Since(start).Microseconds()) / 1000
		if err == nil && (out.Len() != 0 || errb.Len() != 0) {
			t.Fatalf("%s printed: stdout %q, stderr %q", hook, out.String(), errb.String())
		}
		return rss, ms, err
	}
	loadRSS, loadMs, err := run(c.stdin)
	if err != nil {
		t.Fatalf("the first run: %v", err)
	}
	before, err := c.state()
	if err != nil {
		t.Fatalf("the first run wrote no graph: %v", err)
	}
	var xs, walls []float64
	for i := 0; i < runs; i++ {
		rss, ms, err := run(c.stdin)
		if notAttributable, why := floorOutcome(err); notAttributable {
			return 0, rss, why
		}
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		xs, walls = append(xs, rss), append(walls, ms)
	}
	after, err := c.state()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(before, after) {
		t.Fatal("a run on the unchanged fixture wrote the graph again: it loaded, so it is not the run the row prices")
	}
	median, _ = Median(xs)
	wall, _ := Median(walls)
	t.Logf("%s: first run (load) %.2f MiB, %.0f ms; unchanged tree, nine peak RSS readings in MiB: %.2f, median %.2f; wall median %.1f ms",
		hook, loadRSS, loadMs, xs, median, wall)
	if c.early != nil {
		var es, ews []float64
		for i := 0; i < runs; i++ {
			rss, ms, err := run(c.early)
			if err != nil {
				t.Logf("%s exiting before the work: run %d: %v; no baseline logged", hook, i, err)
				return median, 0, ""
			}
			es, ews = append(es, rss), append(ews, ms)
		}
		em, _ := Median(es)
		ew, _ := Median(ews)
		t.Logf("%s exiting before the work (no .git at or above the cwd): nine peak RSS readings in MiB: %.2f, median %.2f, the unchanged run %+.2f past it; wall median %.1f ms",
			hook, es, em, median-em, ew)
	}
	return median, 0, ""
}

// pgraphHookCase is pgraph sync -hook, built here with the release flags, on
// pgraphFixture with a .git directory at its root. A load writes
// .pgraph/pgraph.walk and .pgraph/pgraph.log: the walk is compared by its
// bytes, the log by its time.
func pgraphHookCase(t *testing.T) backgroundCase {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "pgraph")
	build := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w", "-o", bin, "./cmd/pgraph")
	build.Dir = filepath.Join(root, "pgraph")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building pgraph: %v\n%s", err, out)
	}
	repo := filepath.Join(dir, "repo")
	writeFixture(t, repo, pgraphFixture)
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	// The hook writes only under a consent on file; without one it exits
	// before the work this row budgets.
	home := filepath.Join(dir, "store")
	writeFixture(t, home, map[string]string{"consent.json": "{}\n"})
	env := []string{"RASHOMON_HOME=" + home}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "CLAUDE") && !strings.HasPrefix(kv, "RASHOMON_HOME=") {
			env = append(env, kv)
		}
	}
	return backgroundCase{
		bin:   bin,
		args:  []string{"sync", "-hook"},
		stdin: []byte(`{"hook_event_name":"Stop","cwd":` + strconv.Quote(filepath.Join(repo, "a")) + `}`),
		env:   env,
		state: func() ([]string, error) {
			walk, err := os.ReadFile(filepath.Join(repo, ".pgraph", "pgraph.walk"))
			if err != nil {
				return nil, err
			}
			fi, err := os.Stat(filepath.Join(repo, ".pgraph", "pgraph.log"))
			if err != nil {
				return nil, err
			}
			return []string{string(walk), strconv.FormatInt(fi.ModTime().UnixNano(), 10)}, nil
		},
	}
}

// graphSyncCase is rashomon graph sync -hook, the binary TestMain built with
// the release flags, with a store whose consent covers this build (newRig),
// on graphSyncFixture at a repository's root, called from its package
// folder. The .git directory holds HEAD and the branch's ref, all the hook
// reads of it: it reads both without running git. A load writes the index,
// .rashomon/graph.jsonl, and the inferred .rashomon/graph.json; each is
// compared by its bytes and its time.
func graphSyncCase(t *testing.T) backgroundCase {
	t.Helper()
	rg := newRig(t)
	repo := filepath.Join(t.TempDir(), "repo")
	writeFixture(t, repo, graphSyncFixture)
	writeFixture(t, repo, map[string]string{
		".git/HEAD":            "ref: refs/heads/main\n",
		".git/refs/heads/main": "0123456789abcdef0123456789abcdef01234567\n",
	})
	c := backgroundCase{
		bin:   rashomonBin,
		args:  []string{"graph", "sync", "-hook"},
		stdin: []byte(`{"hook_event_name":"Stop","cwd":` + strconv.Quote(filepath.Join(repo, "pkg")) + `}`),
		env:   rg.env,
		state: func() ([]string, error) {
			var out []string
			for _, name := range []string{graph.GraphFile, index.ConfigFile} {
				p := filepath.Join(repo, filepath.FromSlash(name))
				body, err := os.ReadFile(p)
				if err != nil {
					return nil, err
				}
				fi, err := os.Stat(p)
				if err != nil {
					return nil, err
				}
				out = append(out, string(body), strconv.FormatInt(fi.ModTime().UnixNano(), 10))
			}
			return out, nil
		},
	}
	// The baseline's cwd must have no repository above it: there the hook
	// would index that repository, not exit.
	if outside := t.TempDir(); !gitAtOrAbove(outside) {
		c.early = []byte(`{"hook_event_name":"Stop","cwd":` + strconv.Quote(outside) + `}`)
	} else {
		t.Logf("%s has a .git at or above it, so no early-exit baseline is taken", outside)
	}
	return c
}

// writeFixture writes files, each by its slash path under dir, making the
// folders they need.
func writeFixture(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// gitAtOrAbove is whether dir or a directory above it holds .git.
func gitAtOrAbove(dir string) bool {
	for dir = filepath.Clean(dir); ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		if filepath.Dir(dir) == dir {
			return false
		}
	}
}
