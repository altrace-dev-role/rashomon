package acceptance

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDAY0_WatchNamesTheFirstIndexAndTheFlagBuildsIt: `rashomon watch --yes` in
// a Go module that has no index and no pgraph ends with the command that indexes
// it and writes nothing there, the install new or in place already; with --index
// the install is the same and the module is indexed, the plain install and
// --agent's alike. --show writes nothing even so. Break: run the step for a
// screen that was only shown, or drop it where the install changed nothing.
func TestDAY0_WatchNamesTheFirstIndexAndTheFlagBuildsIt(t *testing.T) {
	const hint = "rashomon: index this Go repo now: rashomon graph index --source  (or full SSA: pgraph sync . && rashomon graph index)\n"
	setup := func(t *testing.T) (*env, string) {
		t.Helper()
		e := newEnv(t)
		e.cwd = t.TempDir()
		e.writeProject("a.go")
		for name, text := range map[string]string{"go.mod": "module m\n", ".git/HEAD": strings.Repeat("a", 40) + "\n"} {
			p := filepath.Join(e.cwd, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.MkdirAll(filepath.Join(e.fakeHome, ".cursor"), 0o700); err != nil {
			t.Fatal(err)
		}
		return e, filepath.Join(e.cwd, ".rashomon")
	}
	watch := func(t *testing.T, e *env, args ...string) string {
		t.Helper()
		res := e.run("", nil, append([]string{"watch"}, args...)...)
		if res.exitCode != 0 {
			t.Fatalf("watch %v: exit %d\n%s%s", args, res.exitCode, res.stdout, res.stderr)
		}
		return res.stdout
	}
	for _, agent := range [][]string{nil, {"--agent", "cursor"}} {
		t.Run(strings.Join(append([]string{"watch"}, agent...), " "), func(t *testing.T) {
			e, dir := setup(t)
			if out := watch(t, e, append(agent, "--show", "--index")...); strings.Contains(out, hint) || strings.Contains(out, "indexed 1 file(s)") {
				t.Errorf("--show ran the index step:\n%s", out)
			}
			for _, when := range []string{"a new install", "an install in place"} {
				if out := watch(t, e, append(agent, "--yes")...); strings.Count(out, hint) != 1 || !strings.HasSuffix(out, hint) {
					t.Errorf("%s does not end with the hint:\n%s", when, out)
				}
			}
			if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("without --index watch wrote in the repository (%v)", err)
			}
			if out := watch(t, e, append(agent, "--yes", "--index")...); !strings.Contains(out, "indexed 1 file(s)") || strings.Contains(out, hint) {
				t.Errorf("--index printed:\n%s", out)
			}
			if _, err := os.Stat(filepath.Join(dir, "graph.jsonl")); err != nil {
				t.Errorf("--index wrote no index: %v", err)
			}
		})
	}
}
