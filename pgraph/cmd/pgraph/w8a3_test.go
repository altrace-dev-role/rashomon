package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/build/constraint"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/pgraph"
)

// The regression tests of the Wave VIII-A3 review of this command, one per
// finding, each named by the finding's id.

// TestW8A3_P1_ASyncRefusesALogWithAForgedProducer: a .pgraph can arrive with
// the repository, and a PROVEN line in it under a name no sync retracts
// (evil@1) used to be read, kept and written back. The log is refused as one
// that does not decode and is left as it is, as any other is. Break: decode
// any name at any tier, and the sync exits 0 with the forged fact live.
func TestW8A3_P1_ASyncRefusesALogWithAForgedProducer(t *testing.T) {
	root := module(t, smallModule)
	if code, _, errs := sync(root); code != 0 {
		t.Fatalf("first sync: exit %d: %s", code, errs)
	}
	logPath := filepath.Join(root, ".pgraph", "pgraph.log")
	forged := string(read(t, logPath)) + "+\tfunc:example.com/m/b.G\tcalls\tfunc:example.com/m/a.Nope\tPROVEN\t" +
		pgraph.Config{}.String() + "\ttree:x\tevil@1\n"
	write(t, logPath, forged)
	code, _, errs := sync(root)
	if code != 1 || !strings.Contains(errs, "does not decode") {
		t.Errorf("a log with a forged PROVEN line: exit %d, stderr %q; want 1 and the log named as one that does not decode", code, errs)
	}
	if string(read(t, logPath)) != forged {
		t.Error("the refused log was rewritten")
	}
}

// walkLine is root's walk file with its walk line set to walk, and the line
// it held.
func walkLine(t *testing.T, root, walk string) (was string) {
	t.Helper()
	p := filepath.Join(root, ".pgraph", walkFile)
	lines := strings.Split(string(read(t, p)), "\n")
	if len(lines) < 2 || !strings.HasPrefix(lines[1], "walk\t") {
		t.Fatalf("the walk file has no walk line: %q", lines)
	}
	was = strings.TrimPrefix(lines[1], "walk\t")
	lines[1] = "walk\t" + walk
	write(t, p, strings.Join(lines, "\n"))
	return was
}

// TestW8A3_P2_AWalkFileOfAnotherPgraphVouchesForNothing: the walk line binds
// the tree and what else decides a sync's facts: the build configuration,
// the extractors' versions and the toolchain. A walk file that names the
// tree's digest alone is what a pgraph before this wrote, and what one of
// another version, GOOS or toolchain writes differs the same way: over the
// same log, digests and symbols it lets a hook skip nothing and a sync reuse
// no fact. Break: write and compare the tree's digest alone, and the hook
// here loads nothing and the sync reuses both packages.
func TestW8A3_P2_AWalkFileOfAnotherPgraphVouchesForNothing(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	root := repo(t, smallModule)
	hook := func(what string, wantLoads int) {
		t.Helper()
		before := loads
		if code, out, errs := hookRun(t, payload(root)); code != 0 || out != "" || errs != "" {
			t.Fatalf("%s: exit %d, stdout %q, stderr %q", what, code, out, errs)
		}
		if got := loads - before; got != wantLoads {
			t.Errorf("%s: %d loads, want %d", what, got, wantLoads)
		}
	}
	hook("first hook", 1)
	hook("unchanged tree", 0)
	tree, err := pgraph.WalkDigest(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if was := walkLine(t, root, tree); was != vouched(tree) || was == tree {
		t.Fatalf("the walk line was %s; want vouched(%s) = %s", was, tree, vouched(tree))
	}
	if last := readWalk(filepath.Join(root, ".pgraph")); !last.synced || last.walk != tree {
		t.Fatalf("the rewritten walk file reads %+v; want it to vouch for the three files still", last)
	}
	hook("a walk file that names the tree alone", 1)
	hook("then unchanged", 0)

	walkLine(t, root, tree)
	code, out, errs := sync(root, "-timings")
	if code != 0 {
		t.Fatalf("a person's sync: exit %d: %s", code, errs)
	}
	if _, cached := timingsOf(t, out); cached != "0/2" {
		t.Errorf("a sync over a walk file that names the tree alone reused %s packages, want 0/2", cached)
	}
	if _, out, _ := sync(root, "-timings"); !strings.Contains(out, "cached 2/2 pkgs") {
		t.Errorf("the control, a sync over its own walk file: %q, want 2/2 reused", out)
	}
	if vouched("a") == vouched("b") || len(vouched("a")) != 64 || vouched("a") == chaBehind(vouched("a")) {
		t.Error("vouched is not a sha256 of its walk, or is its own chaBehind")
	}
}

// TestW8A3_P5_ASyncRefusesTwoModulesOfOnePath: two modules of one module
// path under one root would share every id, and the sync wrote a symbols
// file that named func:example.test/m.F twice, which no reader takes. The
// sync is refused, names both module directories as paths under the root,
// and writes nothing. Break: sync them as one package, and this exits 0.
func TestW8A3_P5_ASyncRefusesTwoModulesOfOnePath(t *testing.T) {
	gomod := "module example.test/m\n\ngo 1.25.0\n"
	root := module(t, map[string]string{
		"go.mod": "module example.test/r\n\ngo 1.25.0\n", "r.go": "package r\n",
		"a/go.mod": gomod, "a/m.go": "package m\n\nfunc F() {}\n",
		"b/go.mod": gomod, "b/m.go": "package m\n\nfunc F() {}\n",
	})
	code, out, errs := sync(root)
	if code != 1 || out != "" {
		t.Fatalf("two modules of one path: exit %d, stdout %q, stderr %q; want 1", code, out, errs)
	}
	for _, want := range []string{"example.test/m", "./a", "./b"} {
		if !strings.Contains(errs, want) {
			t.Errorf("stderr %q does not name %s", errs, want)
		}
	}
	if strings.Contains(errs, root) {
		t.Errorf("stderr %q names the root's absolute path", errs)
	}
	if _, err := os.Stat(filepath.Join(root, ".pgraph")); err == nil {
		t.Error("a refused sync wrote .pgraph")
	}
}

// TestW8A3_P6_OnlyTheTreesOwnRefusalIsRemembered: a refusal in the walk file
// keeps every hook off the tree until a Go file changes, which is right for
// code that does not compile and wrong for a machine with no go command, a
// cold module cache or a write that failed: put right, the hook would still
// skip. So only a *pgraph.LoadError is remembered, and not a cold cache's or
// one of a load cut off by its deadline. Here the hook runs with no go on
// PATH over a tree that needs a sync, then with it back: the second run
// loads and syncs. Break: remember every failure that is not a timeout, and
// the second run loads nothing.
func TestW8A3_P6_OnlyTheTreesOwnRefusalIsRemembered(t *testing.T) {
	loadError := &pgraph.LoadError{Messages: []string{"a: cannot use s as int"}}
	done, cancel := context.WithCancel(context.Background())
	cancel()
	live := context.Background()
	for _, c := range []struct {
		name string
		ctx  context.Context
		err  error
		want bool
	}{
		{"no error", live, nil, false},
		{"a type error", live, fmt.Errorf("module .: %w", loadError), true},
		{"a type error wrapped twice", live, fmt.Errorf("outer: %w", fmt.Errorf("module a: %w", loadError)), true},
		{"a cold module cache", live, &pgraph.LoadError{Messages: []string{"dependency x: " + coldCache}}, false},
		{"a cold module cache wrapped", live, fmt.Errorf("module .: %w", &pgraph.LoadError{Messages: []string{coldCache}}), false},
		{"no go command", live, errors.New(`pgraph: err: exec: "go": executable file not found in $PATH`), false},
		{"a write that failed", live, &os.PathError{Op: "rename", Path: "pgraph.log", Err: os.ErrPermission}, false},
		{"a log that is no regular file", live, fmt.Errorf("pgraph.log is %w", errNotRegular), false},
		{"another sync's lock", live, errLocked, false},
		{"the deadline's error", live, context.DeadlineExceeded, false},
		{"a load cut off by its deadline", done, loadError, false},
	} {
		if got := treeRefused(c.ctx, c.err); got != c.want {
			t.Errorf("%s: treeRefused = %v, want %v", c.name, got, c.want)
		}
	}

	t.Setenv("CLAUDE_PROJECT_DIR", "")
	root := repo(t, smallModule)
	hook := func(what string, wantLoads int) string {
		t.Helper()
		before := loads
		code, out, errs := hookRun(t, payload(root))
		if code != 0 || out != "" {
			t.Fatalf("%s: exit %d, stdout %q", what, code, out)
		}
		if got := loads - before; got != wantLoads {
			t.Errorf("%s: %d loads, want %d", what, got, wantLoads)
		}
		return errs
	}
	if errs := hook("first hook", 1); errs != "" {
		t.Fatalf("first hook: stderr %q", errs)
	}
	dir := filepath.Join(root, ".pgraph")
	synced := read(t, filepath.Join(dir, walkFile))
	write(t, filepath.Join(root, "a", "later.go"), "package a\n\nfunc Later() {}\n")

	path := os.Getenv("PATH")
	t.Setenv("PATH", t.TempDir())
	errs := hook("no go command on PATH", 1)
	t.Setenv("PATH", path)
	if !strings.HasPrefix(errs, "pgraph: not synced (") || strings.Count(errs, "\n") != 1 {
		t.Fatalf("no go command on PATH: stderr %q; want the one line of a sync that failed", errs)
	}
	if got := read(t, filepath.Join(dir, walkFile)); !bytes.Equal(got, synced) {
		t.Errorf("a sync that found no go command rewrote the walk file:\n%s", got)
	}
	if last := readWalk(dir); last.refused {
		t.Errorf("a machine with no go command is remembered as a refusal of %s", last.walk)
	}
	if errs := hook("the same tree, with go back on PATH", 1); errs != "" {
		t.Errorf("the same tree, with go back on PATH: stderr %q", errs)
	}
	hook("then unchanged", 0)
}

// TestW8A3_P7_ASyncWithNoLockLeavesTempFilesAlone: removeCut removes the
// temp files a cut-off sync left, which is safe only under the root's lock:
// with none held (Windows, Solaris, AIX, a file system with no flock), a
// file of that name may be one another sync has closed and not yet renamed.
// A sync told it holds no lock leaves them; one that holds it sweeps them.
// Break: sweep whatever the lock, and the first sync here removes the file.
func TestW8A3_P7_ASyncWithNoLockLeavesTempFilesAlone(t *testing.T) {
	root := module(t, smallModule)
	if code, _, errs := sync(root); code != 0 {
		t.Fatalf("first sync: exit %d: %s", code, errs)
	}
	tmp := filepath.Join(root, ".pgraph", ".pgraph.log.tmp-123")
	write(t, tmp, "another sync's, between its close and its rename")
	for _, c := range []struct {
		locked, left bool
	}{{false, true}, {true, false}} {
		tree, err := pgraph.WalkTree(context.Background(), root)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := syncLocked(context.Background(), root, tree, 0, c.locked); err != nil {
			t.Fatalf("a sync with locked=%v: %v", c.locked, err)
		}
		if _, err := os.Lstat(tmp); (err == nil) != c.left {
			t.Errorf("a sync with locked=%v: the temp file is there %v, want %v", c.locked, err == nil, c.left)
		}
	}
}

// buildsOn is whether the Go file at path, whose first line is its build
// constraint, is built for goos. Three systems carry a second tag: the go
// command builds android files tagged linux, ios ones tagged darwin and
// illumos ones tagged solaris.
func buildsOn(t *testing.T, path, goos string) bool {
	t.Helper()
	line, _, _ := strings.Cut(string(read(t, path)), "\n")
	expr, err := constraint.Parse(line)
	if err != nil {
		t.Fatalf("%s: its first line %q is no build constraint: %v", path, line, err)
	}
	implied := map[string]string{"android": "linux", "ios": "darwin", "illumos": "solaris"}
	unix := strings.Fields("aix android darwin dragonfly freebsd hurd illumos ios linux netbsd openbsd solaris")
	return expr.Eval(func(tag string) bool {
		return tag == goos || tag == implied[goos] || tag == "unix" && slices.Contains(unix, goos)
	})
}

// TestW8A3_P11_EverySystemBuildsOneLockRoot: lock_unix.go calls
// syscall.Flock, which Solaris and AIX, both unix, do not have, so under
// "//go:build unix" the command did not build there. Each system builds
// exactly one of the two files, and the flock one only where the syscall
// package has Flock. Break: put "unix" back on lock_unix.go, and solaris and
// aix build the file that calls it.
func TestW8A3_P11_EverySystemBuildsOneLockRoot(t *testing.T) {
	flock := strings.Fields("android darwin dragonfly freebsd illumos ios linux netbsd openbsd")
	none := strings.Fields("aix js plan9 solaris wasip1 windows")
	for _, goos := range append(append([]string(nil), flock...), none...) {
		with, without := buildsOn(t, "lock_unix.go", goos), buildsOn(t, "lock_other.go", goos)
		if with == without {
			t.Errorf("%s builds lock_unix.go %v and lock_other.go %v; want exactly one lockRoot", goos, with, without)
		}
		if want := slices.Contains(flock, goos); with != want {
			t.Errorf("%s builds the flock lockRoot %v, want %v", goos, with, want)
		}
	}
}

// TestW8A3_P15_WhatItPrintsHoldsNoControlRuneAndNoHalfRune: an error names
// files, and a directory may be named with an escape sequence, which printed
// raw a terminal obeys; and a word longer than a line was cut at a byte,
// which in the middle of a rune prints two halves that are each nothing.
// Control runes read as "?", and a long word is cut between two runes.
// Break: print the message as it is, or cut at the byte, and this fails.
func TestW8A3_P15_WhatItPrintsHoldsNoControlRuneAndNoHalfRune(t *testing.T) {
	clean := func(what, text string) {
		t.Helper()
		if !utf8.ValidString(text) {
			t.Errorf("%s: %q is not UTF-8", what, text)
		}
		for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
			if len(line) > columns {
				t.Errorf("%s: a line of %d bytes: %q", what, len(line), line)
			}
			for _, r := range line {
				if unicode.IsControl(r) || r == utf8.RuneError {
					t.Errorf("%s: %q holds the rune %U", what, line, r)
				}
			}
		}
	}
	got := fitted("no module at ./a\x1b[2Jb\x07 or at c\u009bd, nor \xff here")
	clean("an escape sequence", got)
	if want := "pgraph: no module at ./a?[2Jb? or at c?d, nor ? here\n"; got != want {
		t.Errorf("fitted = %q, want %q", got, want)
	}
	// The x puts the line's last byte inside a rune, not between two.
	long := fitted("x" + strings.Repeat("é", 100) + " tail")
	clean("a word of two-byte runes longer than a line", long)
	if strings.Count(long, "é") != 100 || !strings.HasSuffix(long, " tail\n") {
		t.Errorf("a word of two-byte runes longer than a line lost a rune: %q", long)
	}
	clean("three-byte runes", fitted("x"+strings.Repeat("語", 60)))
	if got := sanitize("pgraph: bad\x1b]0;title\x07 name\tkept", "", ""); got != "bad?]0;title? name\tkept" {
		t.Errorf("sanitize = %q; want the control runes read as ? and the tab kept", got)
	}
}

// TestW8A3_P19_TheHookFlagIsFoundInEveryFormItParsesIn: the flag package
// takes -hook=true and --hook=1 as it takes -hook, so a hook entry written
// that way, with an argument that does not parse, ended with the usage
// error's 2, which Claude Code reads from a Stop hook as an order to go on.
// -hook=false is no hook. Break: look for the bare flag alone, and the
// valued forms exit 2.
func TestW8A3_P19_TheHookFlagIsFoundInEveryFormItParsesIn(t *testing.T) {
	for _, c := range []struct {
		arg  string
		want bool
	}{
		{"-hook", true}, {"--hook", true}, {"-hook=true", true}, {"--hook=true", true}, {"-hook=1", true}, {"--hook=T", true},
		{"-hook=maybe", true}, {"-hook=", true},
		{"-hook=false", false}, {"--hook=0", false}, {"-hooks", false}, {"hook", false}, {"-timings", false}, {"--hooked=true", false},
	} {
		if got := hookCall([]string{"sync", c.arg}); got != c.want {
			t.Errorf("hookCall(sync %s) = %v, want %v", c.arg, got, c.want)
		}
	}
	for _, args := range [][]string{{"sync", "-hook=true", "-bogus"}, {"sync", "--hook=1", "-bogus"}, {"sync", "-hook=maybe"}} {
		var out, errb bytes.Buffer
		if code := run(args, &out, &errb); code != 0 || out.Len() > 0 || !strings.Contains(errb.String(), "usage: ") {
			t.Errorf("%q: exit %d, %q %q; want 0 and the usage on stderr", args, code, out.String(), errb.String())
		}
	}
	var out, errb bytes.Buffer
	if code := run([]string{"sync", "-hook=false", "-bogus"}, &out, &errb); code != 2 {
		t.Errorf("sync -hook=false -bogus: exit %d, want the usage error's 2: it is no hook", code)
	}
}
