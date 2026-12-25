package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/purge"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestForget_ANegativeDurationIsRefused (Wave IX M1): `forget --before -24h`
// reads as "before 24 hours ago", and was taken as before tomorrow, which
// removed every record. It is refused, as is --since's, with no record gone;
// the positive form keeps its meaning. Break: drop the sign check, and the
// record is forgotten.
func TestForget_ANegativeDurationIsRefused(t *testing.T) {
	root := t.TempDir()
	t.Setenv("RASHOMON_HOME", root)
	st, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AppendDeclaration(store.Declaration{Type: store.TypeDeclaration, SchemaVersion: store.SchemaVersion,
		ToolUseID: "toolu_1", SessionID: "sess-1", RecordedAtMS: time.Now().UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	held := func() int {
		run, err := st.ReadRun("sess-1")
		if err != nil {
			t.Fatal(err)
		}
		return len(run.Declarations)
	}
	for _, flag := range []string{"--before", "--since"} {
		var out, errOut bytes.Buffer
		code := run([]string{"forget", flag, "-24h"}, nil, &out, &errOut)
		if code == exitOK || !strings.Contains(errOut.String(), flag+` "-24h" is negative`) {
			t.Errorf("forget %s -24h exited %d: %s%s; want it refused as negative", flag, code, out.String(), errOut.String())
		}
		if held() != 1 {
			t.Fatalf("forget %s -24h removed the record", flag)
		}
	}
	now := time.Now()
	if got, err := parseInstant("--before", "24h", now); err != nil || !got.Equal(now.Add(-24*time.Hour)) {
		t.Errorf("24h = %v, %v; want 24 hours before %v", got, err, now)
	}
	if got, err := parseInstant("--before", "0s", now); err != nil || !got.Equal(now) {
		t.Errorf("0s = %v, %v; want now", got, err)
	}
}

// TestPurge_RemoveCommandNamesOnePathInPowerShell (Wave IX M3): the path was
// in double quotes, in which PowerShell expands $x and $(...), and unnamed, so
// [ab] was a pattern: a command printed for one path removed another. It is
// literal, with each character PowerShell takes for a single quote doubled.
// Break: go back to double quotes, drop -LiteralPath, or double ' alone.
func TestPurge_RemoveCommandNamesOnePathInPowerShell(t *testing.T) {
	for _, c := range []struct {
		path string
		kind removeKind
		want string
	}{
		{`C:\bin\rashomon.exe`, file, `Remove-Item -LiteralPath 'C:\bin\rashomon.exe'`},
		{`C:\Users\$x\$(calc)`, emptyDir, `Remove-Item -LiteralPath 'C:\Users\$x\$(calc)'`},
		{"C:\\a`b\"[ab]*", file, "Remove-Item -LiteralPath 'C:\\a`b\"[ab]*'"},
		{`C:\it's`, tree, `Remove-Item -Recurse -LiteralPath 'C:\it''s'`},
		{"C:\\\u2018a\u2019\u201ab\u201b", file, "Remove-Item -LiteralPath 'C:\\\u2018\u2018a\u2019\u2019\u201a\u201ab\u201b\u201b'"},
	} {
		if got := removeCommandOn("windows", c.path, c.kind); got != c.want {
			t.Errorf("removeCommandOn(%q) = %s, want %s", c.path, got, c.want)
		}
	}
	if got, want := removeCommandOn("linux", `/a/$x it's`, tree), `rm -r '/a/$x it'\''s'`; got != want {
		t.Errorf("removeCommandOn on linux = %s, want %s", got, want)
	}
}

// TestPurge_ThePlanPrintsNoControlRune (Wave IX L15): the plan is what the
// person answers yes to, and a file left in the store whose name holds an
// escape sequence or a newline could rewrite it. The name is quoted, and no
// command is given for it, since the command would hold the runes; a plain
// name beside it keeps its command. The lines printed once the purge has run
// name the same paths, and quote them too. Break: print a name as it is.
func TestPurge_ThePlanPrintsNoControlRune(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows keeps no control rune in a file name")
	}
	root := filepath.Join(t.TempDir(), "rashomon")
	for _, name := range []string{store.FileInstallMeta, store.FileInstallKey, "notes.txt", "x\x1b[2J\ny"} {
		if err := os.MkdirAll(root, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := purge.Build(root, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	plan.NotDirs = append(plan.NotDirs, "/n\x1b[1m")
	var out bytes.Buffer
	printPurgePlan(&out, purgeTarget{root: root, settingsPath: "/s/settings.json", binary: "/bin/rashomon",
		refusedDirs: []string{"/r\x1b[1m"}}, plan, true)
	got := out.String()
	if strings.Contains(got, "\x1b") {
		t.Errorf("the plan holds an escape rune: %q", got)
	}
	for _, want := range []string{`x\x1b[2J\ny" -- not written by rashomon`, `"/n\x1b[1m" -- `, `"/r\x1b[1m" -- `,
		"characters a terminal would act on", removeCommand(filepath.Join(root, "notes.txt"), file)} {
		if !strings.Contains(got, want) {
			t.Errorf("the plan lacks %q:\n%s", want, got)
		}
	}

	// The paths that come from the environment and not the store: the
	// settings file, kept or removed, and the binary, kept or removed.
	out.Reset()
	odd := purgeTarget{root: root, settingsPath: "/s\x1b[1m", binary: "/b\x1b[1m"}
	printPurgePlan(&out, odd, plan, false)
	odd.settingsGoes, plan.Binary = true, odd.binary
	printPurgePlan(&out, odd, plan, true)
	got = out.String()
	if strings.Contains(got, "\x1b") {
		t.Errorf("the plan holds an escape rune: %q", got)
	}
	for _, want := range []string{`  "/s\x1b[1m" -- kept; `, "  \"/s\\x1b[1m\"\n", "  \"/b\\x1b[1m\"\n",
		`"/b\x1b[1m" -- the binary, kept without --binary; remove it by hand; `} {
		if !strings.Contains(got, want) {
			t.Errorf("the plan lacks %q:\n%s", want, got)
		}
	}

	// What is said once the purge has run: each path, on a line of its own.
	out.Reset()
	printPurgeOutcome(&out, purge.Outcome{Removed: []string{"/a\x1b[1m"}, Left: []string{"/b\nc"}, NotDir: []string{"/d\x1b[1m"},
		Remaining: []string{"/e\x1b[1m"}, Stranded: []string{"/f\x1b[1m", "/plain"}})
	got = out.String()
	if strings.Contains(got, "\x1b") || strings.Count(got, "\n") != 6 {
		t.Errorf("the outcome holds an escape rune, or a path wrote a line: %q", got)
	}
	for _, want := range []string{`removed "/a\x1b[1m"`, `left "/b\nc" -- not empty`, `left "/d\x1b[1m" -- no longer`, `left "/e\x1b[1m" -- still there`,
		`left "/f\x1b[1m" -- could not be removed; remove it by hand; its name holds`,
		"left /plain -- could not be removed; remove it with: " + removeCommand("/plain", file)} {
		if !strings.Contains(got, want) {
			t.Errorf("the outcome lacks %q:\n%s", want, got)
		}
	}
}

// TestGraphSync_GitRootTakesOnlyARepositorysGit (Wave IX L1): any entry named
// .git was a root here, while the session is keyed by the nearest .git that is
// a directory or a gitdir: file, so an empty .git file below the root had a
// hook index one directory and look for the index in another. Break: stop at
// the first .git of any kind.
func TestGraphSync_GitRootTakesOnlyARepositorysGit(t *testing.T) {
	root := setupTree(t, map[string]string{".git/HEAD": firstRunHeadA, "sub/.git": "", "sub/d/x.txt": ""})
	if got, ok := gitRootOf(filepath.Join(root, "sub", "d")); got != root || !ok {
		t.Errorf("gitRootOf under an empty .git file = %q, %v; want %q, true", got, ok, root)
	}
	if got, ok := gitRootOf(root); got != root || !ok {
		t.Errorf("gitRootOf(the root) = %q, %v; want %q, true", got, ok, root)
	}
}

// TestGraphSync_TheHomeIsTheHomeUnderAnyName (Wave IX L5): the home directory
// was known by its spelling alone, so with HOME a link, or the session's
// directory reached through one, a home that holds .git was indexed. Break:
// compare the paths only.
func TestGraphSync_TheHomeIsTheHomeUnderAnyName(t *testing.T) {
	root := setupTree(t, map[string]string{".git/HEAD": firstRunHeadA, "src/x.txt": ""})
	home := filepath.Join(t.TempDir(), "home")
	if err := os.Symlink(root, home); err != nil {
		t.Skipf("no link can be made here: %v", err)
	}
	for _, c := range [][2]string{{home, root}, {root, home}} {
		t.Setenv("HOME", c[0])
		t.Setenv("USERPROFILE", c[0])
		if got, ok := gitRootOf(filepath.Join(c[1], "src")); ok {
			t.Errorf("with the home %q, gitRootOf(%q/src) = %q, true; want false", c[0], c[1], got)
		}
	}
	other := t.TempDir()
	t.Setenv("HOME", other)
	t.Setenv("USERPROFILE", other)
	if got, ok := gitRootOf(filepath.Join(root, "src")); got != root || !ok {
		t.Errorf("with another home, gitRootOf = %q, %v; want %q, true", got, ok, root)
	}
}

// TestGraphSync_ALockIsRemovedOnlyByItsHolder (Wave IX L4): a run that went
// on past firstRunStale had its lock taken over, and its unlock then removed
// the new holder's; two runs that saw one stale lock could each remove a lock
// and hold it. A removal is of the lock that was looked at and no other. Break:
// remove by name.
func TestGraphSync_ALockIsRemovedOnlyByItsHolder(t *testing.T) {
	rec := filepath.Join(t.TempDir(), graph.FirstRunSubdir, "r")
	lock := rec + graph.FirstRunLockExt
	age := func() {
		old := time.Now().Add(-firstRunStale - time.Minute)
		if err := os.Chtimes(lock, old, old); err != nil {
			t.Fatal(err)
		}
	}
	first, ok := firstRunLock(rec)
	if !ok {
		t.Fatal("the first run did not take a free lock")
	}
	age()
	second, ok := firstRunLock(rec)
	if !ok {
		t.Fatal("the second run did not take over a stale lock")
	}
	first()
	if _, err := os.Lstat(lock); err != nil {
		t.Fatalf("the first run's unlock removed the second's lock: %v", err)
	}
	if _, ok := firstRunLock(rec); ok {
		t.Error("a third run took the lock the second holds")
	}
	second()
	firstRunHas(t, lock, "")

	// A run looks at a stale lock, and another takes it over before the
	// first's removal.
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	age()
	seen, err := os.Lstat(lock)
	if err != nil {
		t.Fatal(err)
	}
	taken, ok := firstRunLock(rec)
	if !ok {
		t.Fatal("a run did not take over a stale lock")
	}
	defer taken()
	removeSame(lock, seen)
	if _, err := os.Lstat(lock); err != nil {
		t.Errorf("a removal of the stale lock took the new one: %v", err)
	}
}

// TestWatch_AnUndoReplacesTheFileWhole (Wave IX L7): what watch puts back
// when a later step fails was written over the file in place, so a stop part
// way left it torn: install.json among them, without which no uninstall
// starts. The old bytes are renamed over the new ones, and a file watch made
// is removed. A second name of the written file tells the two apart, since
// only a write in place reaches it. Break: write in place.
func TestWatch_AnUndoReplacesTheFileWhole(t *testing.T) {
	dir := t.TempDir()
	path, second := filepath.Join(dir, store.FileInstallMeta), filepath.Join(dir, "second")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeNew := func() error { return os.WriteFile(path, []byte("new"), 0o600) }
	undo, err := restorable(path, "", writeNew)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, second); err != nil {
		t.Skipf("no second name can be made here: %v", err)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	firstRunHas(t, path, "old")
	firstRunHas(t, second, "new")

	failed := errors.New("cut")
	if _, err := restorable(path, "", func() error { return errors.Join(writeNew(), failed) }); !errors.Is(err, failed) {
		t.Errorf("a failed write gave %v", err)
	}
	firstRunHas(t, path, "old")

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if undo, err = restorable(path, "", writeNew); err != nil {
		t.Fatal(err)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if left := setupList(t, dir); len(left) != 1 || left[0] != "second" {
		t.Errorf("the undo left %q, want the second name alone", left)
	}
}
