package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repo is module(files) as a repository: a .git directory at its root, which
// is how the hook finds the project from anywhere inside it. It gives the
// test a store that holds a consent, without which the hook does nothing.
func repo(t *testing.T, files map[string]string) string {
	t.Helper()
	consented(t)
	root := module(t, files)
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

// payload is a PostToolUse payload naming cwd, as Claude Code writes it on
// the hook's stdin; "" leaves cwd out.
func payload(cwd string) string {
	p := map[string]string{"hook_event_name": "PostToolUse", "tool_name": "Edit"}
	if cwd != "" {
		p["cwd"] = cwd
	}
	b, _ := json.Marshal(p)
	return string(b)
}

// hookRun runs `pgraph sync -hook` with in on its stdin and
// CLAUDE_PROJECT_DIR unset unless the test set it.
func hookRun(t *testing.T, in string, extra ...string) (int, string, string) {
	t.Helper()
	old := hookInput
	hookInput = strings.NewReader(in)
	defer func() { hookInput = old }()
	var out, errb bytes.Buffer
	code := run(append([]string{"sync", "-hook"}, extra...), &out, &errb)
	return code, out.String(), errb.String()
}

// TestPW1b_TheHookWritesSilentlyAndAlwaysExitsZero (card PW1b-ON-230):
// Claude Code runs `pgraph sync -hook` at session start and after each
// reply, so whatever happens it exits 0 and prints nothing on stdout (a
// SessionStart hook's stdout goes to the model); a sync it cannot write is
// one line on stderr and leaves the last pair as it was; a project with no
// go.mod at its root, or no .git above the call, is left alone; and -hook
// takes no root, since the payload names it. Break: let the hook exit 1 on
// a type error, print its summary, or sync a project with no go.mod, and
// this fails.
func TestPW1b_TheHookWritesSilentlyAndAlwaysExitsZero(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	root := repo(t, smallModule)
	code, out, errs := hookRun(t, payload(filepath.Join(root, "a")))
	if code != 0 || out != "" || errs != "" {
		t.Fatalf("hook: exit %d, stdout %q, stderr %q; want 0 and silence", code, out, errs)
	}
	logPath := filepath.Join(root, ".pgraph", "pgraph.log")
	first := read(t, logPath)
	if len(first) == 0 {
		t.Fatal("the hook wrote an empty log")
	}
	write(t, filepath.Join(root, "a", "broken.go"), "package a\n\nvar Y int = \"s\"\n")
	code, out, errs = hookRun(t, payload(root))
	if code != 0 || out != "" || !strings.HasPrefix(errs, "pgraph: ") || strings.Count(errs, "\n") != 1 || len(errs) > 81 {
		t.Errorf("a type error: exit %d, stdout %q, stderr %q; want 0, silence, one line", code, out, errs)
	}
	if !bytes.Equal(read(t, logPath), first) {
		t.Error("a refused sync rewrote the log")
	}
	for name, files := range map[string]map[string]string{
		"go.mod below the root only": {"sub/go.mod": "module example.com/s\n", "sub/s.go": "package s\n"},
		"no go.mod":                  {"a/a.go": "package a\n"},
	} {
		dir := repo(t, files)
		if code, out, errs := hookRun(t, payload(dir)); code != 0 || out != "" || errs != "" {
			t.Errorf("%s: exit %d, %q %q; want 0 and silence", name, code, out, errs)
		}
		if entries, _ := filepath.Glob(filepath.Join(dir, "*", ".pgraph")); len(entries) > 0 {
			t.Errorf("%s: wrote %v", name, entries)
		}
		if _, err := os.Stat(filepath.Join(dir, ".pgraph")); err == nil {
			t.Errorf("%s: .pgraph was written", name)
		}
	}
	bare := module(t, smallModule)
	if code, _, _ := hookRun(t, payload(bare)); code != 0 {
		t.Errorf("no .git: exit %d, want 0", code)
	}
	if _, err := os.Stat(filepath.Join(bare, ".pgraph")); err == nil {
		t.Error("no .git: .pgraph was written")
	}
	for _, args := range [][]string{{"sync", "-hook", root}, {"sync", "-nosuch", "-hook"}, {"-hook"}} {
		var o, e bytes.Buffer
		if code := run(args, &o, &e); code != 0 || o.Len() > 0 || !strings.Contains(e.String(), "usage: ") {
			t.Errorf("%q: exit %d, %q %q; want 0 and the usage on stderr", args, code, o.String(), e.String())
		}
	}
}

// consented points the hook at a store of the test's own that holds a
// consent and no pause, and returns its root.
func consented(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, consentFile), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RASHOMON_HOME", home)
	return home
}

// TestPW1b_TheHookAsksTheStoreFirst (CRIT-5.3): the hook writes in a
// repository only where the store holds a consent and no pause, found as
// rashomon finds it (RASHOMON_HOME, then XDG_STATE_HOME, then the home
// directory); a person's own sync asks neither. Break: drop either check, or
// one of the roots, and a graph is written where none may be or none where
// one may.
func TestPW1b_TheHookAsksTheStoreFirst(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	root := repo(t, smallModule)
	base := t.TempDir()
	home := os.Getenv("RASHOMON_HOME")
	step := func(what string, want bool) {
		t.Helper()
		state := filepath.Join(root, ".pgraph")
		if err := os.RemoveAll(state); err != nil {
			t.Fatal(err)
		}
		if code, out, errs := hookRun(t, payload(root)); code != 0 || out != "" || errs != "" {
			t.Errorf("%s: exit %d, %q %q; want 0 and silence", what, code, out, errs)
		}
		if _, err := os.Stat(state); (err == nil) != want {
			t.Errorf("%s: graph written %v, want %v", what, err == nil, want)
		}
	}
	step("consent and no pause", true)
	write(t, filepath.Join(home, pauseFile), "1\n")
	step("paused", false)
	if err := os.Remove(filepath.Join(home, consentFile)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(home, pauseFile)); err != nil {
		t.Fatal(err)
	}
	step("no consent", false)
	if code, _, errs := sync(root); code != 0 {
		t.Errorf("a person's sync with no consent on file: exit %d: %s", code, errs)
	}
	t.Setenv("RASHOMON_HOME", "")
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "xdg"))
	step("no store under XDG_STATE_HOME", false)
	write(t, filepath.Join(base, "xdg", "rashomon", consentFile), "{}\n")
	step("consent under XDG_STATE_HOME", true)
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", filepath.Join(base, "home"))
	if hookAllowed() {
		t.Error("the hook may write with no store under the home directory")
	}
	write(t, filepath.Join(base, "home", ".local", "state", "rashomon", consentFile), "{}\n")
	if !hookAllowed() {
		t.Error("the hook may not write with a consent under the home directory")
	}
}

// panics is a payload whose read panics.
type panics struct{}

func (panics) Read([]byte) (int, error) { panic("zq7leak") }

// TestPW1b_APanicEndsTheHookWithZero (CRIT-2): a Go program that panics
// exits 2, which a Stop hook's caller reads as an order to go on. Break: do
// not recover, and the test binary itself ends here.
func TestPW1b_APanicEndsTheHookWithZero(t *testing.T) {
	old := hookInput
	hookInput = panics{}
	defer func() { hookInput = old }()
	var out, errb bytes.Buffer
	if code := run([]string{"sync", "-hook"}, &out, &errb); code != 0 || out.Len() > 0 {
		t.Errorf("exit %d, stdout %q; want 0 and silence", code, out.String())
	}
	if errs := errb.String(); strings.Count(errs, "\n") != 1 || !strings.HasPrefix(errs, "pgraph: ") || strings.Contains(errs, "zq7leak") {
		t.Errorf("stderr %q; want one line that says nothing of the panic", errs)
	}
}

// TestPW1b_AStopsLongReplyIsReadWhole: a Stop's payload carries the reply,
// and its cwd is found behind two megabytes of it. Break: read one megabyte.
func TestPW1b_AStopsLongReplyIsReadWhole(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "/elsewhere")
	in := `{"last_assistant_message":"` + strings.Repeat("x", 2<<20) + `","cwd":"/here"}`
	if got := hookStart(strings.NewReader(in)); got != "/here" {
		t.Errorf("the project is looked for from %q, want /here", got)
	}
}

// TestPW1b_TheHookSyncsTheProjectTheCallRanIn: the project is the nearest
// .git above the payload's cwd, the root rashomon's recorder keys the
// session's project by (baseline.KeyOf), so the graph is where the Stop
// reads it even after the agent moved to another repository; a payload with
// no cwd falls back to CLAUDE_PROJECT_DIR. Break: read only
// CLAUDE_PROJECT_DIR, or only the payload, and this fails.
func TestPW1b_TheHookSyncsTheProjectTheCallRanIn(t *testing.T) {
	a, b := repo(t, smallModule), repo(t, smallModule)
	t.Setenv("CLAUDE_PROJECT_DIR", a)
	if code, _, errs := hookRun(t, payload(filepath.Join(b, "b"))); code != 0 || errs != "" {
		t.Fatalf("hook: exit %d, %q", code, errs)
	}
	if _, err := os.Stat(filepath.Join(b, ".pgraph", "pgraph.log")); err != nil {
		t.Error("the repository the call ran in was not synced")
	}
	if _, err := os.Stat(filepath.Join(a, ".pgraph")); err == nil {
		t.Error("CLAUDE_PROJECT_DIR was synced although the payload named another repository")
	}
	if code, _, errs := hookRun(t, payload("")); code != 0 || errs != "" {
		t.Fatalf("hook with no cwd: exit %d, %q", code, errs)
	}
	if _, err := os.Stat(filepath.Join(a, ".pgraph", "pgraph.log")); err != nil {
		t.Error("a payload with no cwd did not fall back to CLAUDE_PROJECT_DIR")
	}
}

// TestPW1b_ASyncRemovesWhatACutRunLeft: Claude Code ends a background hook
// still running when the session exits (se1/pw1b-async-probe.txt), so a run
// can stop inside writeAtomic and leave its temp file in .pgraph, three
// megabytes for this repository's log. The next sync, which holds the root
// lock so no live writer has one open, removes every such file and nothing
// else. Break: drop the sweep, or widen it past writeAtomic's names, and
// this fails.
func TestPW1b_ASyncRemovesWhatACutRunLeft(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	root := repo(t, smallModule)
	if code, _, errs := hookRun(t, payload(root)); code != 0 || errs != "" {
		t.Fatalf("first hook: exit %d, stderr %q", code, errs)
	}
	dir := filepath.Join(root, ".pgraph")
	cut := []string{".pgraph.log.tmp-123", ".pgraph.digests.tmp-9", ".pgraph.symbols.tmp-4", ".pgraph.walk.tmp-77"}
	kept := []string{"pgraph.log.tmp-1", ".pgraph.log.tmpx", "..gitignore.tmp-5", ".notes"}
	for _, n := range append(append([]string(nil), cut...), kept...) {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("cut"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, ".pgraph.log.tmp-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	kept = append(kept, ".pgraph.log.tmp-dir")
	if err := os.WriteFile(filepath.Join(root, "a", "c.go"), []byte("package a\n\nfunc C() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := hookRun(t, payload(root)); code != 0 || errs != "" {
		t.Fatalf("hook after a Go edit: exit %d, stderr %q", code, errs)
	}
	for _, n := range cut {
		if _, err := os.Lstat(filepath.Join(dir, n)); err == nil {
			t.Errorf("%s, a cut run's temp file, is still in .pgraph after a sync", n)
		}
	}
	for _, n := range kept {
		if _, err := os.Lstat(filepath.Join(dir, n)); err != nil {
			t.Errorf("%s was removed: only writeAtomic's temp files go (%v)", n, err)
		}
	}
}

// TestPW1b_AnUnchangedTreeIsNotLoadedAgain: the hook fires after every
// reply, most of which change no Go file, so a tree whose walk the walk
// file already holds is not loaded: a README or a test file edit costs a
// walk, a Go edit a load. A tree whose sync was refused is not loaded again
// until it changes, so code that does not compile costs one load, not one
// per reply. A pair
// moved aside since is not current. A person's sync writes the walk file
// too. Break: drop the fast path, count test files, or forget a refusal,
// and the load count moves where it must not.
func TestPW1b_AnUnchangedTreeIsNotLoadedAgain(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	root := repo(t, smallModule)
	step := func(what string, wantLoads int) {
		t.Helper()
		before := loads
		if code, out, _ := hookRun(t, payload(root)); code != 0 || out != "" {
			t.Fatalf("%s: exit %d, stdout %q", what, code, out)
		}
		if got := loads - before; got != wantLoads {
			t.Errorf("%s: %d loads, want %d", what, got, wantLoads)
		}
	}
	step("first hook", 1)
	step("unchanged tree", 0)
	write(t, filepath.Join(root, "README.md"), "notes\n")
	step("a README edit", 0)
	write(t, filepath.Join(root, "a", "a_test.go"), "package a\n\nfunc helper() {}\n")
	step("a test file edit", 0)
	write(t, filepath.Join(root, "a", "later.go"), "package a\n\nfunc Later() {}\n")
	step("a Go edit", 1)
	write(t, filepath.Join(root, "a", "broken.go"), "package a\n\nvar Y int = \"s\"\n")
	step("code that does not compile", 1)
	step("the same code, unchanged", 0)
	if err := os.Remove(filepath.Join(root, "a", "broken.go")); err != nil {
		t.Fatal(err)
	}
	step("the code fixed", 1)
	if err := os.Rename(filepath.Join(root, ".pgraph", "pgraph.log"), filepath.Join(root, "moved.log")); err != nil {
		t.Fatal(err)
	}
	step("the log moved aside", 1)
	write(t, filepath.Join(root, "b", "more.go"), "package b\n\nfunc More() {}\n")
	if code, _, errs := sync(root); code != 0 {
		t.Fatalf("a person's sync: exit %d: %s", code, errs)
	}
	step("after a person's sync of the same tree", 0)
}
