package acceptance

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const wrapSpec = `{"rashomon_spec": 1, "rules": [
 {"id": "keep-schema", "kind": "protect_path", "paths": ["db/*.sql"], "why": "w", "hard_control": "h"}],
 "gates": [{"id": "unit", "kind": "test", "argv": ["sh", "check.sh"]}]}`

// wrapRepo is a git repository with a file the trusted spec protects, one
// commit in, that e's commands run in.
func wrapRepo(t *testing.T) *env {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the wrapper is a script for sh")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	e := newEnv(t)
	dir, path := dghProject(t, wrapSpec)
	e.cwd = dir
	if res := e.watch(); res.exitCode != 0 {
		t.Fatalf("watch: %s", res.stderr)
	}
	e.trust(path)
	for name, text := range map[string]string{"db/a.sql": "x\n", "check.sh": "echo red; exit 4\n"} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const git = "git -c user.name=t -c user.email=t@example.com "
	if res := e.sh("rm -rf .git && git init -q . && git add -A && "+git+"commit -qm one", ""); res.exitCode != 0 {
		t.Fatalf("git: %s", res.stderr)
	}
	return e
}

// The script `wrap --print-shell` prints runs a command as if it were not
// there (its output, its own exit status), starts the gate the change asks for
// and says which rule and which gate the command broke. rashomon itself starts
// neither: TestTRU40_OsExecEntersOnlyThroughSanctionedImporters holds that.
func TestWrap_TheScriptWatchesACommand(t *testing.T) {
	e := wrapRepo(t)
	script := filepath.Join(t.TempDir(), "watched")
	res := e.run("", nil, "wrap", "--print-shell")
	if res.exitCode != 0 {
		t.Fatalf("wrap --print-shell: %s", res.stderr)
	}
	if err := os.WriteFile(script, []byte(res.stdout), 0o600); err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	res = e.sh("TMPDIR="+tmp+" sh "+script+` sh -c 'echo working; echo y >>db/a.sql; exit 7'`, "")
	if res.exitCode != 7 || res.stdout != "working\n" {
		t.Errorf("exit %d, stdout %q; want the command's own 7 and its own output alone", res.exitCode, res.stdout)
	}
	for _, want := range []string{"rule:keep-schema", "db/a.sql", "gate:unit", "the command ended with exit 7", "broken"} {
		if !strings.Contains(res.stderr, want) {
			t.Errorf("no %q in the report:\n%s", want, res.stderr)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(tmp, "*")); len(left) > 0 {
		t.Errorf("the run left %v", left)
	}
}

// The check stands in a real pre-commit hook: with --enforce git refuses the
// commit that breaks a rule and takes the one that does not; without it, git
// takes both.
func TestWrap_TheCommitHookStopsABrokenRuleAlone(t *testing.T) {
	e := wrapRepo(t)
	const commit = "git add -A && git -c user.name=t -c user.email=t@example.com commit -qm two"
	hook := func(args ...string) {
		t.Helper()
		res := e.run("", nil, append([]string{"wrap", "pre-commit", "--hook", ".git/hooks/pre-commit"}, args...)...)
		if res.exitCode != 0 {
			t.Fatalf("wrap pre-commit %v: %s", args, res.stderr)
		}
	}
	hook("--enforce")
	if res := e.sh("echo y >>db/a.sql; "+commit, ""); res.exitCode == 0 || !strings.Contains(res.stderr, "rule:keep-schema") {
		t.Errorf("a commit that breaks a rule: exit %d\n%s", res.exitCode, res.stderr)
	}
	if res := e.sh("git checkout -q HEAD db/a.sql; echo n >note.txt; "+commit, ""); res.exitCode != 0 {
		t.Errorf("a commit that breaks none was stopped:\n%s", res.stderr)
	}
	hook()
	if res := e.sh("echo y >>db/a.sql; "+commit, ""); res.exitCode != 0 || !strings.Contains(res.stderr, "rule:keep-schema") {
		t.Errorf("the check that only watches: exit %d\n%s", res.exitCode, res.stderr)
	}
}
