package acceptance

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// RKR1 to RKR10 -- each run of the live harness has its own repository, which run.sh makes from RK_REPO_SOURCE and which
// holds the slice's pinned history and nothing else.
//
// A linked worktree shares its repository's refs and objects, and an arm holds Bash. With one repository for every arm, as
// the harness once had (a repository that holds main, later commits included), an arm could read the code it is asked to
// write, and a later arm could read an earlier arm's commits. Whether an arm writes into its repository is unmeasured, so
// nothing rests on it: run.sh makes RUN/repo for each run with rkrepo.sh make, checks it with rkrepo.sh check, and only then
// adds the worktree. rkrepo.sh source refuses a source that lacks a pinned commit before any launch costs anything. No
// script gives the source a default. j3.sh diffs the arm's tree, a worktree of RUN/repo, so it reads that repository with no
// guard and cleanup.sh runs after the judges.
//
// The fixture is a scratch repository of three commits with a pins file that names the first two, so no sha is written
// in this file or in a pins file under test/: H-113 reads a sha shape as a secret.

// rkrFixture is a scratch source repository of three commits and a slice directory whose pins file names the first two.
type rkrFixture struct {
	env    []string
	source string
	slice  string
	pins   string
	shas   []string
}

// rkrEnv is a whole environment for git and sh in a scratch repository: none of the caller's RK_ or GIT_ variables, no
// CLAUDECODE (run.sh refuses a launch from inside a Claude Code session), a home of its own, and no system or global git
// configuration.
func rkrEnv(home string, extra ...string) []string {
	var env []string
	for _, entry := range os.Environ() {
		skip := false
		for _, prefix := range []string{"RK_", "GIT_", "HOME=", "CLAUDECODE="} {
			if strings.HasPrefix(entry, prefix) {
				skip = true
			}
		}
		if !skip {
			env = append(env, entry)
		}
	}
	env = append(env, "HOME="+home, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
	return append(env, extra...)
}

// rkrGitRun runs git in dir under env and returns its trimmed output and its error.
// The first two -c settings stop the background maintenance a commit or a fetch
// would start in the repository.
func rkrGitRun(dir string, env []string, args ...string) (string, error) {
	base := []string{"-c", "gc.auto=0", "-c", "maintenance.auto=false",
		"-c", "user.name=rkrepo", "-c", "user.email=rkrepo@example.invalid", "-c", "commit.gpgsign=false",
		"-c", "init.defaultBranch=main"}
	cmd := exec.Command("git", append(base, args...)...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// rkrGit is rkrGitRun that fails the test on an error.
func rkrGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	out, err := rkrGitRun(dir, env, args...)
	if err != nil {
		t.Fatalf("git %s in %s: %v\n%s", strings.Join(args, " "), dir, err, out)
	}
	return out
}

// rkrSorted is the whitespace-separated words of text, sorted, one per line.
func rkrSorted(text string) string {
	words := strings.Fields(text)
	sort.Strings(words)
	return strings.Join(words, "\n")
}

// rkrAbsent fails the test when path exists.
func rkrAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("%s exists (stat error: %v); the script should have stopped before making it", path, err)
	}
}

// rkrRead is the text of a harness file named by a slash path under test/live/autosteer.
func rkrRead(t *testing.T, name string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(autosteerDir(), filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// rkrBuild makes the fixture: a source repository of three commits, and a slice directory whose pins.txt names the first
// two commits and carries the values run.sh reads from a slice's pins before its setup-only stop, with a prompt.txt.
func rkrBuild(t *testing.T) rkrFixture {
	t.Helper()
	root := t.TempDir()
	env := rkrEnv(filepath.Join(root, "home"))
	source := filepath.Join(root, "source")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	rkrGit(t, source, env, "init", "-q")
	var shas []string
	for _, name := range []string{"first", "second", "third"} {
		writeFile(t, filepath.Join(source, name+".txt"), name+"\n")
		rkrGit(t, source, env, "add", name+".txt")
		rkrGit(t, source, env, "commit", "-q", "-m", name)
		shas = append(shas, rkrGit(t, source, env, "rev-parse", "HEAD"))
	}
	slice := filepath.Join(root, "slice")
	pins := filepath.Join(slice, "pins.txt")
	writeFile(t, pins, "T1_TREE_SHA="+shas[0]+"\nT1_MAIN_M_SHA="+shas[1]+"\nT1_R_BIN_SHA=TBD\n"+
		"T1_MAX_TURNS=1\nT1_BUDGET_USD=1\nT1_MODEL=rkr-model\n")
	writeFile(t, filepath.Join(slice, "prompt.txt"), "rkr prompt\n")
	return rkrFixture{env: env, source: source, slice: slice, pins: pins, shas: shas}
}

// rkrOther makes a scratch repository of one commit that is none of the fixture's, so it lacks every pinned commit.
func rkrOther(t *testing.T, fx rkrFixture) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "other")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	rkrGit(t, dir, fx.env, "init", "-q")
	writeFile(t, filepath.Join(dir, "unrelated.txt"), "unrelated\n")
	rkrGit(t, dir, fx.env, "add", "unrelated.txt")
	rkrGit(t, dir, fx.env, "commit", "-q", "-m", "unrelated")
	return dir
}

// rkrRelSlice is the fixture's slice directory as a path relative to the harness directory, which is how run.sh reads
// RK_SLICE (it joins it to its own directory), taken between physical paths so a symlinked temp root does not change it.
func rkrRelSlice(t *testing.T, fx rkrFixture) string {
	t.Helper()
	physicalHarness, err := filepath.EvalSymlinks(autosteerDir())
	if err != nil {
		t.Fatal(err)
	}
	physicalSlice, err := filepath.EvalSymlinks(fx.slice)
	if err != nil {
		t.Fatal(err)
	}
	relSlice, err := filepath.Rel(physicalHarness, physicalSlice)
	if err != nil {
		t.Fatal(err)
	}
	return relSlice
}

// rkrRepoScript runs rkrepo.sh with args and returns its exit code, stdout and stderr.
func rkrRepoScript(t *testing.T, fx rkrFixture, args ...string) (int, string, string) {
	t.Helper()
	return runSh(t, t.TempDir(), fx.env, filepath.Join(autosteerDir(), "rkrepo.sh"), args...)
}

// rkrMake makes a run repository from the fixture and returns its path and the maker's stderr.
func rkrMake(t *testing.T, fx rkrFixture) (string, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "repo")
	code, out, errs := rkrRepoScript(t, fx, "make", dir, fx.pins, fx.source)
	if code != 0 {
		t.Fatalf("rkrepo.sh make exited %d\nstdout: %s\nstderr: %s", code, out, errs)
	}
	return dir, errs
}

// rkrRefused fails the test unless rkrepo.sh check refused repo with exit 1, the part of the check named by which, and
// the line that names the maker.
func rkrRefused(t *testing.T, fx rkrFixture, repo, which string) {
	t.Helper()
	code, _, errs := rkrRepoScript(t, fx, "check", repo, fx.pins)
	if code != 1 {
		t.Errorf("check of %s exited %d, want 1\n%s", repo, code, errs)
	}
	if !strings.Contains(errs, which) {
		t.Errorf("the refusal of %s does not name %s\n%s", repo, which, errs)
	}
	other := "(b)"
	if which == "(b)" {
		other = "(a)"
	}
	if strings.Contains(errs, other) {
		t.Errorf("the refusal of %s names %s as well as %s; the case was built to trip %s alone\n%s", repo, other, which, which, errs)
	}
	if !strings.Contains(errs, "is refused as a run repository") || !strings.Contains(errs, "rkrepo.sh make DIR") {
		t.Errorf("the refusal of %s does not say it is a run repository and name the maker\n%s", repo, errs)
	}
}

func TestRKR1_TheMakerHoldsThePinnedHistoryAndNothingElse(t *testing.T) {
	fx := rkrBuild(t)
	dir, errs := rkrMake(t, fx)
	got := rkrSorted(rkrGit(t, dir, fx.env, "rev-list", "--all"))
	want := rkrSorted(rkrGit(t, dir, fx.env, "rev-list", fx.shas[1]))
	if got != want || len(strings.Fields(got)) != 2 {
		t.Errorf("the maker's refs and HEAD reach\n%s\nwant the two pinned commits\n%s", got, want)
	}
	if _, err := rkrGitRun(dir, fx.env, "cat-file", "-e", fx.shas[2]+"^{commit}"); err == nil {
		t.Errorf("the later commit %s is in the maker's repository", fx.shas[2])
	}
	if !strings.Contains(errs, "T1_R_BIN_SHA is [TBD]") {
		t.Errorf("a pin that is not a sha was not said: %s", errs)
	}
	physical, err := filepath.EvalSymlinks(fx.source)
	if err != nil {
		t.Fatal(err)
	}
	walkErr := filepath.WalkDir(filepath.Join(dir, ".git"), func(path string, entry fs.DirEntry, cause error) error {
		if cause != nil {
			return cause
		}
		if entry.IsDir() {
			return nil
		}
		body, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if strings.Contains(string(body), fx.source) || strings.Contains(string(body), physical) {
			t.Errorf("%s names the source repository; no file of the maker's repository may", path)
		}
		return nil
	})
	if walkErr != nil {
		t.Fatal(walkErr)
	}
}

func TestRKR2_ARefBeyondThePinsIsRefusedByTheHistoryCheck(t *testing.T) {
	fx := rkrBuild(t)
	dir, _ := rkrMake(t, fx)
	rkrGit(t, dir, fx.env, "fetch", "-q", "--no-tags", fx.source, "+refs/heads/main:refs/heads/extra")
	rkrRefused(t, fx, dir, "(a)")
}

func TestRKR3_AnObjectNoRefNamesIsRefusedByTheObjectCount(t *testing.T) {
	fx := rkrBuild(t)
	dir, _ := rkrMake(t, fx)
	blob := filepath.Join(t.TempDir(), "blob.txt")
	writeFile(t, blob, "no ref names this\n")
	rkrGit(t, dir, fx.env, "hash-object", "-w", blob)
	rkrRefused(t, fx, dir, "(b)")
}

func TestRKR4_ASharedObjectStoreIsRefusedByTheObjectCount(t *testing.T) {
	fx := rkrBuild(t)
	shared := filepath.Join(t.TempDir(), "shared")
	rkrGit(t, filepath.Dir(shared), fx.env, "clone", "-q", "--shared", "--no-checkout", fx.source, shared)
	rkrGit(t, shared, fx.env, "remote", "remove", "origin")
	rkrGit(t, shared, fx.env, "update-ref", "refs/heads/main", fx.shas[1])
	if _, err := os.Stat(filepath.Join(shared, ".git", "objects", "info", "alternates")); err != nil {
		t.Fatalf("the clone has no alternates file: %v", err)
	}
	got := rkrSorted(rkrGit(t, shared, fx.env, "rev-list", "--all"))
	want := rkrSorted(rkrGit(t, shared, fx.env, "rev-list", fx.shas[1]))
	if got != want {
		t.Fatalf("the case is built wrong: the clone's refs reach\n%s\nwant the pinned history\n%s", got, want)
	}
	rkrRefused(t, fx, shared, "(b)")
}

func TestRKR5_TheScriptRefusesBadInputWithExitTwo(t *testing.T) {
	fx := rkrBuild(t)
	existing := t.TempDir()
	code, _, errs := rkrRepoScript(t, fx, "make", existing, fx.pins, fx.source)
	if code != 2 || !strings.Contains(errs, "exists") {
		t.Errorf("make into an existing directory: exit %d, stderr %q; want exit 2", code, errs)
	}
	rkrAbsent(t, filepath.Join(existing, ".git"))
	missing := filepath.Join(t.TempDir(), "never-made")
	code, _, errs = rkrRepoScript(t, fx, "make", missing, fx.pins, filepath.Join(t.TempDir(), "no-such-source"))
	if code != 2 || !strings.Contains(errs, "not a directory") {
		t.Errorf("make from a source that is not a directory: exit %d, stderr %q; want exit 2", code, errs)
	}
	rkrAbsent(t, missing)
	noSource := filepath.Join(t.TempDir(), "never-made")
	code, _, errs = rkrRepoScript(t, fx, "make", noSource, fx.pins)
	if code != 2 || !strings.Contains(errs, "usage") {
		t.Errorf("make with no SOURCE: exit %d, stderr %q; want exit 2 and the usage line, no default source", code, errs)
	}
	rkrAbsent(t, noSource)
	code, _, errs = rkrRepoScript(t, fx, "check", existing, filepath.Join(t.TempDir(), "no-such-pins"))
	if code != 2 || !strings.Contains(errs, "no pins file") {
		t.Errorf("check with a pins file that is absent: exit %d, stderr %q; want exit 2", code, errs)
	}
	if code, _, _ = rkrRepoScript(t, fx); code != 2 {
		t.Errorf("rkrepo.sh without arguments exited %d, want 2", code)
	}
}

func TestRKR6_RunShRefusesAnUnsetOrUnfitSourceBeforeItMakesAnything(t *testing.T) {
	fx := rkrBuild(t)
	runsDir := filepath.Join(t.TempDir(), "runs")
	runScript := filepath.Join(autosteerDir(), "run.sh")
	home := filepath.Join(t.TempDir(), "home")
	code, _, errs := runSh(t, t.TempDir(), rkrEnv(home, "RK_RUNS="+runsDir), runScript, "U", "rkr-run")
	if code != 2 || !strings.Contains(errs, "RK_REPO_SOURCE unset") || !strings.Contains(errs, "rkrepo.sh") {
		t.Errorf("run.sh with RK_REPO_SOURCE unset: exit %d, stderr %q; want exit 2 naming the variable and the maker", code, errs)
	}
	rkrAbsent(t, runsDir)
	env := rkrEnv(home, "RK_SLICE="+rkrRelSlice(t, fx), "RK_REPO_SOURCE="+rkrOther(t, fx), "RK_RUNS="+runsDir)
	code, _, errs = runSh(t, t.TempDir(), env, runScript, "U", "rkr-run")
	if code != 2 || !strings.Contains(errs, "does not hold the pinned commit") {
		t.Errorf("run.sh with a source that lacks the pinned commits: exit %d, stderr %q; want exit 2, refused by the source check", code, errs)
	}
	rkrAbsent(t, runsDir)
}

func TestRKR7_NoScriptDefaultsTheSourceAndEachRefusalNamesTheMakerBeforeAnySideEffect(t *testing.T) {
	defaultForm := regexp.MustCompile(`\$\{RK_REPO_SOURCE:[-=][^}]`)
	oldName := regexp.MustCompile(`RK_REPO([^_A-Za-z0-9]|$)`)
	scripts := 0
	walkErr := filepath.WalkDir(autosteerDir(), func(path string, entry fs.DirEntry, cause error) error {
		if cause != nil {
			return cause
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".sh") {
			return nil
		}
		body, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		scripts++
		for number, line := range strings.Split(string(body), "\n") {
			if defaultForm.MatchString(line) {
				t.Errorf("%s:%d gives RK_REPO_SOURCE a default: %s", path, number+1, strings.TrimSpace(line))
			}
			if oldName.MatchString(line) {
				t.Errorf("%s:%d names RK_REPO, the one repository every run shared: %s", path, number+1, strings.TrimSpace(line))
			}
		}
		return nil
	})
	if walkErr != nil {
		t.Fatal(walkErr)
	}
	if scripts == 0 {
		t.Fatalf("no .sh file under %s", autosteerDir())
	}
	for _, name := range []string{"run.sh", "t2/smoke.sh", "t2/probe/j2probe.sh", "t2/j1live/j1live.sh", "t2/batch.sh", "t2/judge/j3.sh"} {
		body := rkrRead(t, name)
		refusalAt := strings.Index(body, "RK_REPO_SOURCE unset")
		if refusalAt < 0 {
			t.Errorf("%s has no refusal for an unset RK_REPO_SOURCE", name)
			continue
		}
		refusal := body[refusalAt:]
		if end := strings.Index(refusal, "\n"); end >= 0 {
			refusal = refusal[:end]
		}
		if !strings.Contains(refusal, "rkrepo.sh") {
			t.Errorf("%s: the refusal of an unset RK_REPO_SOURCE does not name rkrepo.sh: %s", name, refusal)
		}
		if name == "t2/judge/j3.sh" {
			continue
		}
		sourceAt := strings.Index(body, `rkrepo.sh" source`)
		runsAt := strings.Index(body, `mkdir -p "$RK_RUNS"`)
		if sourceAt < 0 || runsAt < 0 || refusalAt > runsAt || sourceAt > runsAt {
			t.Errorf("%s must refuse an unset or unfit RK_REPO_SOURCE before it makes RK_RUNS: refusal at %d, source check at %d, mkdir at %d",
				name, refusalAt, sourceAt, runsAt)
		}
	}
	order := []string{`rkrepo.sh" source`, `mkdir -p "$RK_RUNS"`, `mkdir -p "$D"`, `rkrepo.sh" make "$D/repo"`,
		`rkrepo.sh" check "$D/repo"`, `-C "$D/repo" worktree add`}
	runBody := rkrRead(t, "run.sh")
	last := -1
	for _, marker := range order {
		found := strings.Index(runBody, marker)
		if found < 0 || found < last {
			t.Errorf("run.sh: %s is missing or out of order (found at %d, the step before it at %d)", marker, found, last)
		}
		last = found
	}
	if strings.Contains(rkrRead(t, "cleanup.sh"), "RK_REPO") {
		t.Errorf("cleanup.sh names RK_REPO or RK_REPO_SOURCE; it works from the run directory alone")
	}
}

func TestRKR8_CleanupRemovesTheTreeAndTheRunsOwnRepositoryByExactPath(t *testing.T) {
	fx := rkrBuild(t)
	runs := t.TempDir()
	runDir := filepath.Join(runs, "rkr-run")
	repo := filepath.Join(runDir, "repo")
	tree := filepath.Join(runDir, "tree")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	code, out, errs := rkrRepoScript(t, fx, "make", repo, fx.pins, fx.source)
	if code != 0 {
		t.Fatalf("rkrepo.sh make exited %d\nstdout: %s\nstderr: %s", code, out, errs)
	}
	rkrGit(t, repo, fx.env, "worktree", "add", "-q", "--detach", tree, fx.shas[0])
	writeFile(t, filepath.Join(runDir, "knobs"), "kept\n")
	// An arm writes in its tree: a commit puts a new commit and objects into the repository. Cleanup has no guard on it.
	writeFile(t, filepath.Join(tree, "arm.txt"), "written by an arm\n")
	rkrGit(t, tree, fx.env, "add", "arm.txt")
	rkrGit(t, tree, fx.env, "commit", "-q", "-m", "arm")
	cleanup := filepath.Join(autosteerDir(), "cleanup.sh")
	env := rkrEnv(filepath.Join(t.TempDir(), "home"), "RK_RUNS="+runs)
	code, out, errs = runSh(t, t.TempDir(), env, cleanup, "rkr-run")
	if code != 0 || !strings.Contains(out, "removed") {
		t.Errorf("cleanup.sh on a run whose arm wrote: exit %d, stdout %q, stderr %q; want exit 0 and a removed line", code, out, errs)
	}
	rkrAbsent(t, tree)
	rkrAbsent(t, repo)
	if _, err := os.Stat(filepath.Join(runDir, "knobs")); err != nil {
		t.Errorf("cleanup.sh removed a file of the run directory it should have left: %v", err)
	}
	bare := filepath.Join(runs, "rkr-bare")
	if err := os.MkdirAll(filepath.Join(bare, "tree"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, _, errs = runSh(t, t.TempDir(), env, cleanup, "rkr-bare")
	if code != 2 || !strings.Contains(errs, "not a repository run.sh made") {
		t.Errorf("cleanup.sh on a run with no repository: exit %d, stderr %q; want exit 2, nothing removed", code, errs)
	}
	if _, err := os.Stat(filepath.Join(bare, "tree")); err != nil {
		t.Errorf("cleanup.sh removed a tree that had no repository of the run's: %v", err)
	}
	code, _, errs = runSh(t, t.TempDir(), env, cleanup, "../rkr-run")
	if code != 2 || !strings.Contains(errs, "not a plain run name") {
		t.Errorf("cleanup.sh with a NAME that leaves the runs directory: exit %d, stderr %q; want exit 2", code, errs)
	}
}

// TestRKR9 runs the real run.sh against the fixture as a slice: RK_SLICE names the fixture's directory by a relative
// path, so run.sh sources the fixture's pins.txt, and RK_SETUP_ONLY=yes stops it before any session. Each run makes its own
// repository holding the two pinned commits, and a write by one run's arm leaves the other run's repository passing its
// check, where a repository shared by the runs would have refused both.
func TestRKR9_RunShMakesEachRunItsOwnRepositoryBeforeItsWorktree(t *testing.T) {
	if _, err := exec.LookPath("uuidgen"); err != nil {
		t.Skip("uuidgen is not on PATH; run.sh needs it for the session id")
	}
	fx := rkrBuild(t)
	relSlice := rkrRelSlice(t, fx)
	runsDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	configDir := t.TempDir()
	gocache := t.TempDir()
	runScript := filepath.Join(autosteerDir(), "run.sh")
	launch := func(name string) (string, string) {
		t.Helper()
		env := rkrEnv(filepath.Join(t.TempDir(), "home"), "RK_SLICE="+relSlice, "RK_REPO_SOURCE="+fx.source, "RK_RUNS="+runsDir,
			"RK_CONFIG_DIR="+configDir, "RK_GOCACHE="+gocache, "RK_SETUP_ONLY=yes")
		code, out, errs := runSh(t, t.TempDir(), env, runScript, "U", name)
		if code != 0 {
			t.Fatalf("run.sh U %s exited %d\nstdout: %s\nstderr: %s", name, code, out, errs)
		}
		return filepath.Join(runsDir, name), out
	}
	first, out := launch("rkr-run-1")
	if !strings.Contains(out, "setup only") {
		t.Errorf("run.sh stopped somewhere other than its setup-only stop: %q", out)
	}
	repoOne := filepath.Join(first, "repo")
	treeOne := filepath.Join(first, "tree")
	got := rkrSorted(rkrGit(t, repoOne, fx.env, "rev-list", "--all"))
	want := rkrSorted(rkrGit(t, repoOne, fx.env, "rev-list", fx.shas[1]))
	if got != want || len(strings.Fields(got)) != 2 {
		t.Errorf("the first run's repository reaches\n%s\nwant the two pinned commits\n%s", got, want)
	}
	if head := rkrGit(t, treeOne, fx.env, "rev-parse", "HEAD"); head != fx.shas[0] {
		t.Errorf("the first run's tree is at %s, want the pinned tree commit %s", head, fx.shas[0])
	}
	record, err := os.ReadFile(filepath.Join(first, "repo.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(record), "holds the pinned history and nothing else") {
		t.Errorf("repo.txt does not record the check that passed: %q", record)
	}
	second, _ := launch("rkr-run-2")
	repoTwo := filepath.Join(second, "repo")
	if repoOne == repoTwo {
		t.Fatalf("two runs share the repository %s", repoOne)
	}
	if _, err := os.Stat(filepath.Join(repoTwo, ".git", "objects", "info", "alternates")); err == nil {
		t.Errorf("the second run's repository has an alternates file, so it shares an object store")
	}
	writeFile(t, filepath.Join(treeOne, "arm.txt"), "written by an arm\n")
	rkrGit(t, treeOne, fx.env, "add", "arm.txt")
	rkrGit(t, treeOne, fx.env, "commit", "-q", "-m", "arm")
	armCommit := rkrGit(t, treeOne, fx.env, "rev-parse", "HEAD")
	code, _, errs := rkrRepoScript(t, fx, "check", repoOne, fx.pins)
	if code != 1 || !strings.Contains(errs, "(a)") {
		t.Errorf("check of the repository the arm wrote into: exit %d, stderr %q; want exit 1, refused by (a)", code, errs)
	}
	code, _, errs = rkrRepoScript(t, fx, "check", repoTwo, fx.pins)
	if code != 0 {
		t.Errorf("check of the other run's repository after the first run's arm wrote: exit %d, stderr %q; want exit 0", code, errs)
	}
	if _, err := rkrGitRun(repoTwo, fx.env, "cat-file", "-e", armCommit+"^{commit}"); err == nil {
		t.Errorf("the first arm's commit %s is readable from the second run's repository", armCommit)
	}
}

func TestRKR10_TheSourceCheckNamesWhatItRefusesAndLeavesAUrlUnchecked(t *testing.T) {
	fx := rkrBuild(t)
	notRepo := t.TempDir()
	noPins := filepath.Join(t.TempDir(), "no-pins.txt")
	writeFile(t, noPins, "T1_TREE_SHA=TBD\n")
	other := rkrOther(t, fx)
	env := append(append([]string{}, fx.env...), "GIT_CEILING_DIRECTORIES="+filepath.Dir(notRepo))
	script := filepath.Join(autosteerDir(), "rkrepo.sh")
	code, out, errs := runSh(t, t.TempDir(), env, script, "source", fx.source, fx.pins)
	if code != 0 || !strings.Contains(out, "holds each pinned commit (2)") {
		t.Errorf("source of the fixture: exit %d, stdout %q, stderr %q; want exit 0 and the two pinned commits", code, out, errs)
	}
	cases := []struct {
		name   string
		source string
		pins   string
		code   int
		stderr string
	}{
		{"not a directory", filepath.Join(t.TempDir(), "no-such-source"), fx.pins, 2, "not a directory"},
		{"not a repository", notRepo, fx.pins, 2, "not a git repository"},
		{"a pinned commit is missing", other, fx.pins, 1, "does not hold the pinned commit"},
		{"the pins name no sha", fx.source, noPins, 2, "names no commit sha"},
		{"a URL is said and not checked", "https://example.invalid/none.git", fx.pins, 0, "is a URL"},
	}
	for _, tc := range cases {
		code, out, errs := runSh(t, t.TempDir(), env, script, "source", tc.source, tc.pins)
		if code != tc.code || !strings.Contains(errs, tc.stderr) {
			t.Errorf("source, %s: exit %d, stdout %q, stderr %q; want exit %d naming %q", tc.name, code, out, errs, tc.code, tc.stderr)
		}
	}
	_, _, errs = runSh(t, t.TempDir(), env, script, "source", other, fx.pins)
	if !strings.Contains(errs, fx.shas[0]) && !strings.Contains(errs, fx.shas[1]) {
		t.Errorf("the refusal of a source that lacks a pinned commit does not name the commit: %q", errs)
	}
	if code, _, _ = runSh(t, t.TempDir(), env, script, "source", fx.source); code != 2 {
		t.Errorf("source with no PINS exited %d, want 2", code)
	}
}
