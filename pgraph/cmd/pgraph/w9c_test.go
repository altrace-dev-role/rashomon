package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"

	"github.com/altrace-dev-role/rashomon/pgraph"
)

// The regression tests of the Wave IX audit of this command, one per finding,
// each named by the finding's id.

// TestW9C_C1_WhatItPrintsMovesNoCursorAndTurnsNoLine: the white space that is
// also a control rune went through printable as white space, and a format rune
// was no control rune at all, so a path could still return to the start of
// its line or turn the rest of it around; and compact printed its error with
// no line breaking to take the white space out. Break: keep every rune
// unicode.IsSpace takes, or test IsControl alone, and this fails.
func TestW9C_C1_WhatItPrintsMovesNoCursorAndTurnsNoLine(t *testing.T) {
	got := printable("a\rb\vc\fd\u0085e\u2028f\u2029g\u202eh\u2066i\u200bj\ufeffk\tl\nm\x1bn")
	if want := "a b c d e f g?h?i?j?k\tl\nm?n"; got != want {
		t.Errorf("printable = %q, want %q", got, want)
	}
	if got := printable("é 語 ok"); got != "é 語 ok" {
		t.Errorf("printable changed plain text to %q", got)
	}
	var out, errb bytes.Buffer
	missing := filepath.Join(t.TempDir(), "no\rsuch\u202edir\x1b[2J", strings.Repeat("deep ", 30))
	if code := run([]string{"compact", missing}, &out, &errb); code != 1 || out.Len() > 0 {
		t.Fatalf("compact of no directory: exit %d, stdout %q", code, out.String())
	}
	errs := errb.String()
	if !strings.HasPrefix(errs, "pgraph: compact: ") || strings.ContainsAny(errs, "\r\x1b\u202e") {
		t.Errorf("compact printed %q; want a pgraph: line with none of the path's control runes", errs)
	}
	fitsAndNamesNo(t, "compact's error", errs)
}

// TestW9C_C5_AFileWrittenSinceItWasReadIsNotReplaced: with no lock to take, a
// compaction and a link hold nothing between their read and their rename, so
// each reads its file again before the rename, and one that changed, came or
// went is another process's: errLocked, with the file left as it is. Break:
// drop the comparison, or read no file as an empty one, and this fails.
func TestW9C_C5_AFileWrittenSinceItWasReadIsNotReplaced(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	check := func(what string, was []byte, want error) {
		t.Helper()
		if err := unchanged(p, 16, was); !errors.Is(err, want) || (err == nil) != (want == nil) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
	}
	check("no file, as it was", nil, nil)
	check("a file that went", []byte("a"), errLocked)
	write(t, p, "")
	check("an empty file that came", nil, errLocked)
	check("an empty file, as it was", []byte{}, nil)
	write(t, p, "a")
	check("the same bytes", []byte("a"), nil)
	check("other bytes", []byte("b"), errLocked)
	write(t, p, strings.Repeat("a", 17))
	check("a file grown past its cap", []byte("a"), errOverCap)
}

// TestW9C_L1_AGitThatIsNoRepositoryIsNoRoot: rashomon keys a session's
// project by the nearest .git that is a directory or a gitdir: pointer
// (baseline.KeyOf), and the hook took any entry of the name, so after `touch
// a/.git` it wrote its graph in a while the Stop read the root's. Break: take
// any .git for a root, and the hook leaves a graph where nothing reads it.
func TestW9C_L1_AGitThatIsNoRepositoryIsNoRoot(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	root := repo(t, smallModule)
	git := filepath.Join(root, "a", ".git")
	start := filepath.Join(root, "a")
	for _, c := range []struct {
		name, body string
		marks      bool
	}{
		{"empty", "", false},
		{"other words", "hello\n", false},
		{"a pointer to nothing", "gitdir: \n", false},
		{"a worktree's pointer", "gitdir: ../../main/.git/worktrees/a\n", true},
		{"over the cap", "gitdir: x" + strings.Repeat(" ", maxGitFileBytes), false},
	} {
		write(t, git, c.body)
		want := root
		if c.marks {
			want = start
		}
		if got, ok, err := projectRoot(start); err != nil || !ok || got != want {
			t.Errorf("a .git file, %s: root %s (%v, %v), want %s", c.name, got, ok, err, want)
		}
	}
	write(t, git, "")
	if code, _, errs := hookRun(t, payload(start)); code != 0 || errs != "" {
		t.Fatalf("hook under an empty .git: exit %d, %q", code, errs)
	}
	if _, err := os.Stat(filepath.Join(root, ".pgraph", pgraph.LogFile)); err != nil {
		t.Errorf("the repository was not synced from under an empty .git: %v", err)
	}
	if err := os.Remove(git); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, ".git"), git); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	if got, ok, err := projectRoot(start); err != nil || !ok || got != start {
		t.Errorf("a link to a git directory: root %s (%v, %v), want %s", got, ok, err, start)
	}
}

// TestW9C_L2_ARefusedLinkCostsTheHookOneLoad: a Go file linked from outside
// the module fails the sync after its load. The refusal is the tree's, so the
// next call on the same tree loads nothing, and a file put in the link's
// place is synced. Break: refuse it as a plain error, and every call loads.
func TestW9C_L2_ARefusedLinkCostsTheHookOneLoad(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	root := repo(t, smallModule)
	const body = "package a\n\nfunc Linked() {}\n"
	outside := module(t, map[string]string{"x.go": body})
	hook := func(what string, wantLoads int) string {
		t.Helper()
		before := loads
		code, out, errs := hookRun(t, payload(root))
		if code != 0 || out != "" || loads-before != wantLoads {
			t.Errorf("%s: exit %d, stdout %q, %d loads; want 0, silence, %d", what, code, out, loads-before, wantLoads)
		}
		return errs
	}
	hook("first hook", 1)
	link := filepath.Join(root, "a", "x.go")
	if err := os.Symlink(filepath.Join(outside, "x.go"), link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	if errs := hook("a link out of the module", 1); !strings.HasPrefix(errs, "pgraph: not synced (") {
		t.Errorf("a link out of the module: stderr %q, want the refusal", errs)
	}
	hook("the same tree again", 0)
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	write(t, link, body)
	if errs := hook("the file itself in the link's place", 1); errs != "" {
		t.Errorf("the repaired tree: stderr %q", errs)
	}
}

// TestW9C_L2_ALinkedStateDirCostsNoLoadTwice: a .pgraph committed as a link out
// of the tree was refused only when the sync came to write, after its log was
// read and every module loaded, on every call. It is refused before either: the
// log behind it does not decode, and nothing says so. One that stays inside the
// tree is written through, so a refusal of the tree is remembered there as it
// is in a directory. Break: open the state directory at the write alone, or
// remember a refusal only where .pgraph is no link.
func TestW9C_L2_ALinkedStateDirCostsNoLoadTwice(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	hook := func(root, what string, wantLoads int, refused bool) {
		t.Helper()
		before := loads
		code, out, errs := hookRun(t, payload(root))
		if code != 0 || out != "" || loads-before != wantLoads || strings.HasPrefix(errs, "pgraph: not synced (") != refused {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, %d loads; want 0, silence, a refusal %v, %d", what, code, out, errs, loads-before, refused, wantLoads)
		}
	}
	link := func(root, target string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(root, pgraph.StateDir)); err != nil {
			t.Skipf("no symbolic links here: %v", err)
		}
	}

	root := repo(t, smallModule)
	outside := module(t, map[string]string{pgraph.LogFile: "not a log\n"})
	link(root, outside)
	hook(root, "a link out of the tree", 0, true)
	hook(root, "the same link again", 0, true)
	before := loads
	if code, _, errs := sync(root); code != 1 || loads != before || strings.Contains(errs, "decode") || strings.Contains(errs, outside) {
		t.Errorf("a person's sync: exit %d, %d loads, stderr %q; want 1 and none, with nothing of the log behind the link", code, loads-before, errs)
	}
	if ents, err := os.ReadDir(outside); err != nil || len(ents) != 1 || string(read(t, filepath.Join(outside, pgraph.LogFile))) != "not a log\n" {
		t.Errorf("the directory outside holds %v (%v), want its log alone, as it was", ents, err)
	}

	root = repo(t, smallModule)
	if err := os.Mkdir(filepath.Join(root, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	link(root, "state")
	broken := filepath.Join(root, "a", "x.go")
	write(t, broken, "package a\n\nvar x int = \"\"\n")
	hook(root, "a tree that does not compile", 1, true)
	hook(root, "the same tree again", 0, false)
	write(t, broken, "package a\n\nvar x int\n")
	hook(root, "the tree repaired", 1, false)
	if _, err := os.Stat(filepath.Join(root, "state", pgraph.LogFile)); err != nil {
		t.Errorf("the repaired tree was not synced through the link: %v", err)
	}
}

// TestW9C_L8_ARenameIsTriedAgainOnWindowsAlone: a reader that has the old
// file open fails the rename there for as long as it reads, and the sync was
// lost to it. Break: try once, or try again on any system or after any error,
// and the counts here move.
func TestW9C_L8_ARenameIsTriedAgainOnWindowsAlone(t *testing.T) {
	held := &os.LinkError{Op: "rename", Err: syscall.Errno(32)}
	denied := &os.LinkError{Op: "rename", Err: fs.ErrPermission}
	gone := &os.LinkError{Op: "rename", Err: fs.ErrNotExist}
	for _, c := range []struct {
		name, goos  string
		fails       []error
		calls       int
		wantSuccess bool
	}{
		{"nothing in the way", "windows", nil, 1, true},
		{"held twice", "windows", []error{held, denied}, 3, true},
		{"another failure", "windows", []error{gone, nil}, 1, false},
		{"held, on another system", "linux", []error{held, nil}, 1, false},
	} {
		calls := 0
		err := renamed(c.goos, func() error {
			calls++
			if calls <= len(c.fails) {
				return c.fails[calls-1]
			}
			return nil
		})
		if calls != c.calls || (err == nil) != c.wantSuccess {
			t.Errorf("%s: %d calls and %v; want %d calls, success %v", c.name, calls, err, c.calls, c.wantSuccess)
		}
	}
	calls := 0
	if err := renamed("windows", func() error { calls++; return held }); !errors.Is(err, held) || calls > 10 {
		t.Errorf("a file held for good: %v after %d calls; want the rename's own error after a few", err, calls)
	}
}

// TestW9C_L12_HelpIsNoError: the usage a person asks for is printed once, on
// stdout, with status 0; with -hook, whose stdout goes to the model, it is on
// stderr. A wrong flag still has it on stderr with status 2, once. Break:
// take flag.ErrHelp for a parse error, and the first rows exit 2.
func TestW9C_L12_HelpIsNoError(t *testing.T) {
	for _, c := range []struct {
		args []string
		code int
		out  bool
	}{
		{[]string{"help"}, 0, true}, {[]string{"-h"}, 0, true}, {[]string{"--help"}, 0, true}, {[]string{"-help"}, 0, true},
		{[]string{"sync", "-h"}, 0, true}, {[]string{"eval", "--help"}, 0, true},
		{[]string{"link", "-h"}, 0, true}, {[]string{"compact", "-help"}, 0, true},
		{[]string{"sync", "-h", "-hook"}, 0, false}, {[]string{"sync", "-hook", "-h"}, 0, false}, {[]string{"help", "-hook"}, 0, false},
		{[]string{"sync", "-bogus"}, 2, false}, {[]string{"compact", "-bogus"}, 2, false},
	} {
		var out, errb bytes.Buffer
		code := run(c.args, &out, &errb)
		has, not := errb.String(), out.String()
		if c.out {
			has, not = not, has
		}
		if code != c.code || strings.Count(has, "usage: pgraph sync") != 1 || not != "" {
			t.Errorf("%q: exit %d, stdout %q, stderr %q; want %d and the usage once, on stdout %v", c.args, code, out.String(), errb.String(), c.code, c.out)
		}
		fitsAndNamesNo(t, strings.Join(c.args, " "), has)
	}
}

// TestW9C_L13_ACompactionOfNoLogSaysSo: "compacted 0 records to 0 live facts"
// with status 0 read as a log compacted where there was none, a wrong root
// say; and a log that does not decode was refused without its name. Neither
// writes anything. Break: return no error for a missing log.
func TestW9C_L13_ACompactionOfNoLogSaysSo(t *testing.T) {
	root := module(t, smallModule)
	name := filepath.FromSlash(".pgraph/pgraph.log") // as the command spells it here
	run1 := func() (int, string, string) {
		var out, errb bytes.Buffer
		code := run([]string{"compact", root}, &out, &errb)
		return code, out.String(), errb.String()
	}
	code, out, errs := run1()
	if code != 1 || out != "" || !strings.HasPrefix(errs, "pgraph: compact: there is no "+name+" here") || !strings.Contains(errs, "pgraph sync <root>") {
		t.Errorf("no log: exit %d, stdout %q, stderr %q; want 1, naming the log and the command that writes it", code, out, errs)
	}
	if _, err := os.Lstat(filepath.Join(root, ".pgraph")); err == nil {
		t.Error("a compaction of no log made .pgraph")
	}
	log := filepath.Join(root, ".pgraph", pgraph.LogFile)
	write(t, log, "not a log\n")
	code, out, errs = run1()
	if code != 1 || out != "" || !strings.HasPrefix(errs, "pgraph: compact: "+name+" does not decode") || string(read(t, log)) != "not a log\n" {
		t.Errorf("a corrupt log: exit %d, stdout %q, stderr %q; want 1 naming it, and the log left", code, out, errs)
	}
	fitsAndNamesNo(t, "a corrupt log", errs, root)
}

// TestW9C_L14_ASyncWarnsOfAFileRashomonWillNotRead: a sync writes a log four
// times as long as rashomon's reader takes, and then every reading of the
// graph was unknown with no reason named. The warning names the file, the cap
// and the remedy, and there is none at the cap. The two caps are the
// reader's own, read here from its source. Break: warn at the writer's cap,
// or let the reader's move alone.
func TestW9C_L14_ASyncWarnsOfAFileRashomonWillNotRead(t *testing.T) {
	if got := sizeWarning(fileSizes{log: readerLogBytes, digests: readerDigestBytes}); got != "" {
		t.Errorf("files at the caps: %q, want no warning", got)
	}
	for _, c := range []struct {
		sizes fileSizes
		wants []string
	}{
		{fileSizes{log: 70 << 20}, []string{pgraph.LogFile, "70 MiB", "at most 64", "pgraph compact"}},
		{fileSizes{digests: 17 << 20}, []string{pgraph.DigestsFile, "17 MiB", "at most 16"}},
	} {
		got := sizeWarning(c.sizes)
		flat := strings.Join(strings.Fields(got), " ")
		for _, want := range c.wants {
			if !strings.Contains(flat, want) {
				t.Errorf("%+v: the warning %q does not say %q", c.sizes, got, want)
			}
		}
		fitsAndNamesNo(t, "the warning", got)
	}

	src := filepath.Join("..", "..", "..", "internal", "platform")
	if _, err := os.Stat(src); err != nil {
		t.Skip("pgraph is not nested in the rashomon module")
	}
	for _, c := range []struct{ file, name, shift string }{{"decode.go", "MaxLogBytes", "64"}, {"digests.go", "MaxDigestsBytes", "16"}} {
		if !regexp.MustCompile(`\b` + c.name + `\s*=\s*` + c.shift + ` << 20\b`).Match(read(t, filepath.Join(src, c.file))) {
			t.Errorf("internal/platform/%s does not set %s to %s << 20, the cap this command warns by", c.file, c.name, c.shift)
		}
	}
}
