package hook

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
)

// TestIG16_ACoverageFileSetAsideKeepsTheCallSame (IGN, IG16): pytest writes
// .coverage, which the work tree's .gitignore names, while its call runs.
// The walk before the call has no such file; the walk after sets it aside,
// so the deciding rows' digest (StateDigest), the one callState compares,
// does not move, and the call reads same. Break: let an aside row reach
// StateDigest, or keep .coverage deciding.
func TestIG16_ACoverageFileSetAsideKeepsTheCallSame(t *testing.T) {
	files := map[string]string{".gitignore": ".coverage\n", "app.py": "x = 1\n", "test_app.py": "from app import x\n"}
	dir := ignRepo(t, files, nil)
	if !walkable(baseline.Key(dir)) {
		t.Skip("the test's folder is too wide to walk here")
	}
	key := []byte("tree walk test key")
	start := ignNow()
	before, _, ok := TreeWalk(key, dir, ignClock(start, start), time.Second)
	if !ok || len(before.AsideRels) != 0 {
		t.Fatalf("before the call: table %v, aside %q; want a table with no row aside", ok, before.AsideRels)
	}
	ignWrite(t, dir, ".coverage", "coverage data\n")
	after, _, ok := TreeWalk(key, dir, ignClock(start, start), time.Second)
	if !ok || !slices.Equal(after.AsideRels, []string{".coverage"}) {
		t.Fatalf("after the call: table %v, aside %q; want [.coverage]", ok, after.AsideRels)
	}
	if len(before.Skipped) != 0 || len(after.Skipped) != 0 {
		t.Fatalf("a walk skipped a folder: %d, %d", len(before.Skipped), len(after.Skipped))
	}
	if before.StateDigest() != after.StateDigest() {
		t.Error("the deciding rows' digest moved when only .coverage, set aside, was written; callState would read moved, want same")
	}
}

// TestIG17_EveryFileSetAsideIsOneGitIgnores (IGN, IG17): over a work tree
// whose own ignore files hold a wildcard, a negation, an anchored rule, a
// folder's .gitignore and info/exclude, gitIgnored's answer for each path is
// git check-ignore's, git being the second reading. git runs with a home and
// a config folder of the test's own and no system config, so no global
// ignore file (core.excludesFile), which gitIgnored never reads, can name a
// path; neither git nor gitIgnored sees a variable of gitEnvNames. Break:
// drop the negation, let a folder's rule reach above its folder, or skip
// info/exclude.
func TestIG17_EveryFileSetAsideIsOneGitIgnores(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	ignClearEnv(t)
	root, home := t.TempDir(), t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "XDG_CONFIG_HOME=" + home, "GIT_CONFIG_NOSYSTEM=1"}
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %s: %v", strings.Join(args, " "), err)
		}
		return string(out)
	}
	run("init", "-q")
	rules := map[string]string{
		".gitignore":        "*.log\n!keep.log\n/gen/*.py\n",
		"app/.gitignore":    "*.tmp\n",
		".git/info/exclude": "scratch.py\n",
	}
	for rel, body := range rules {
		ignWrite(t, root, rel, body)
	}
	rels := []string{"app.py", "a.log", "keep.log", "gen/out.py", "app/x.tmp", "app/y.py", "scratch.py", "app/b.log", "app/gen/z.py"}
	for _, rel := range rels {
		ignWrite(t, root, rel, "x\n")
	}
	want := []bool{false, true, false, true, true, false, true, true, false}
	got := gitIgnored(root, rels, ignBy, ignNow)
	if !slices.Equal(got, want) {
		t.Fatalf("gitIgnored %v, want %v", got, want)
	}
	named := strings.Fields(run(append([]string{"check-ignore", "--"}, rels...)...))
	for i, rel := range rels {
		if git := slices.Contains(named, rel); got[i] != git {
			t.Errorf("%s: gitIgnored %v, git check-ignore %v", rel, got[i], git)
		}
	}
}
