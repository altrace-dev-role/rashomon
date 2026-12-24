package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/pgraph"
)

// timingsLine is the line -timings adds: its groups are the cha field and
// the packages cached of all.
var timingsLine = regexp.MustCompile(`(?m)^pgraph: timings load \S+, proven \S+, cha (\S+), cached (\d+/\d+) pkgs$`)

// timingsOf is timingsLine's two groups in out, which must hold one.
func timingsOf(t *testing.T, out string) (cha, cached string) {
	t.Helper()
	found := timingsLine.FindAllStringSubmatch(out, -1)
	if len(found) != 1 {
		t.Fatalf("%d timings lines in %q, want one", len(found), out)
	}
	return found[0][1], found[0][2]
}

// onlyTheFiveFiles fails where root's .pgraph holds anything but what a sync
// has always written there.
func onlyTheFiveFiles(t *testing.T, step, root string) {
	t.Helper()
	ents, err := os.ReadDir(filepath.Join(root, ".pgraph"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	if got := strings.Join(names, " "); got != ".gitignore pgraph.digests pgraph.log pgraph.symbols pgraph.walk" {
		t.Errorf("%s: .pgraph holds %s", step, got)
	}
}

// liveView is the live facts of root's log.
func liveView(t *testing.T, root string) string {
	t.Helper()
	l, err := pgraph.DecodeLog(read(t, filepath.Join(root, ".pgraph", "pgraph.log")))
	if err != nil {
		t.Fatal(err)
	}
	return string(l.View())
}

// logWritten sets root's log to have been written d ago, and returns when.
func logWritten(t *testing.T, root string, d time.Duration) time.Time {
	t.Helper()
	at := time.Now().Add(-d).Truncate(time.Second)
	if err := os.Chtimes(filepath.Join(root, ".pgraph", "pgraph.log"), at, at); err != nil {
		t.Fatal(err)
	}
	return at
}

// newTarget is b.go with a second type behind a.Call's interface call: mayV
// is the dispatch fact it makes, provenV a PROVEN one.
const (
	newTarget = "package b\n\nimport \"example.com/m/a\"\n\ntype V struct{}\n\nfunc (V) M() {}\n\nfunc G() { a.Call(V{}) }\n"
	mayV      = "func:example.com/m/a.Call\tmay-call\tmethod:example.com/m/b.V.M\t"
	provenV   = "pkg:example.com/m/b\tdeclares\ttype:example.com/m/b.V\t"
)

// TestPL6_ASyncCachesWhatTheLastOneProves (PF-PL6): -timings adds one line,
// which counts the packages taken from the log: none on a first sync, all on
// an unchanged tree, those an edit does not reach after one, and none where
// go.mod changed, the digests are not the ones the walk file names, or there
// is no walk file. Without the flag the output is two lines. After every step
// the live facts are those of a sync from nothing. Break: skip the check of
// go.mod, or of the walk file, and a count here is wrong.
func TestPL6_ASyncCachesWhatTheLastOneProves(t *testing.T) {
	files := map[string]string{}
	for name, body := range smallModule {
		files[name] = body
	}
	root := module(t, files)
	state := filepath.Join(root, ".pgraph")
	edit := func(name, body string) func() {
		return func() {
			files[name] = body
			write(t, filepath.Join(root, filepath.FromSlash(name)), body)
		}
	}
	nothing := func() {}
	for _, step := range []struct {
		name   string
		change func()
		cached string
	}{
		{"first sync", nothing, "0/2"},
		{"unchanged tree", nothing, "2/2"},
		{"edit of b, which nothing imports", edit("b/b.go", newTarget), "1/2"},
		{"edit of a, which b imports", edit("a/a.go", smallModule["a/a.go"]+"\nfunc Added() {}\n"), "0/2"},
		{"unchanged after the edits", nothing, "2/2"},
		{"edit of go.mod", edit("go.mod", smallModule["go.mod"]+"\n// comment\n"), "0/2"},
		{"digests that do not decode", func() { write(t, filepath.Join(state, "pgraph.digests"), "not digests\n") }, "0/2"},
		{"digests the walk file does not name", func() {
			p := filepath.Join(state, "pgraph.digests")
			write(t, p, string(read(t, p))+"x\tx.go\t"+strings.Repeat("0", 64)+"\n")
		}, "0/2"},
		{"no walk file", func() {
			if err := os.Remove(filepath.Join(state, "pgraph.walk")); err != nil {
				t.Fatal(err)
			}
		}, "0/2"},
		{"unchanged at the end", nothing, "2/2"},
	} {
		step.change()
		code, out, errs := sync(root, "-timings")
		if code != 0 || errs != "" || strings.Count(out, "\n") != 3 {
			t.Fatalf("%s: exit %d, %q %q; want 0 and three lines", step.name, code, out, errs)
		}
		if cha, cached := timingsOf(t, out); cached != step.cached || cha == "kept" {
			t.Errorf("%s: cha %s, cached %s; want a time and %s", step.name, cha, cached, step.cached)
		}
		onlyTheFiveFiles(t, step.name, root)
		fresh := module(t, files)
		if code, _, errs := sync(fresh); code != 0 {
			t.Fatalf("%s: a sync from nothing: exit %d: %s", step.name, code, errs)
		}
		if liveView(t, root) != liveView(t, fresh) {
			t.Errorf("%s: the live facts are not those of a sync from nothing", step.name)
		}
	}
	if _, out, _ := sync(root); strings.Count(out, "\n") != 2 || strings.Contains(out, "timings") {
		t.Errorf("without -timings: %q, want two lines", out)
	}
}

// TestPL6_ASyncKeepsDispatchWithinTheDebounce (PF-PL6): where the log is
// newer than -cha-debounce, a sync updates the PROVEN facts, keeps the
// ALGORITHMIC ones and prints that it did; if no fact changed it does not
// write the log, whose time is the clock. With no log, an older log or no
// flag, CHA runs. Break: write the log on every sync, and its time changes.
func TestPL6_ASyncKeepsDispatchWithinTheDebounce(t *testing.T) {
	root := module(t, smallModule)
	bGo := filepath.Join(root, "b", "b.go")
	check := func(name, dispatch string, flags ...string) {
		t.Helper()
		code, out, errs := sync(root, append(flags, "-timings")...)
		if code != 0 || errs != "" {
			t.Fatalf("%s: exit %d, %q", name, code, errs)
		}
		got := "run"
		if cha, _ := timingsOf(t, out); cha == "kept" && strings.Contains(out, ", ALGORITHMIC kept (-cha-debounce)\n") {
			got = "kept"
		}
		if got != dispatch {
			t.Errorf("%s: dispatch %s, want %s: %q", name, got, dispatch, out)
		}
		onlyTheFiveFiles(t, name, root)
	}
	check("no log", "run", "-cha-debounce", "1h")
	write(t, bGo, newTarget)
	check("new log", "kept", "-cha-debounce", "1h")
	if v := liveView(t, root); !strings.Contains(v, provenV) || strings.Contains(v, mayV) {
		t.Errorf("want b.V declared and no may-call to it yet in\n%s", v)
	}

	past := logWritten(t, root, time.Hour/2)
	write(t, bGo, newTarget+"\n// comment\n")
	check("no fact changed", "kept", "-cha-debounce", "1h")
	if !writtenWithin(filepath.Join(root, ".pgraph", "pgraph.log"), time.Hour) || writtenWithin(filepath.Join(root, ".pgraph", "pgraph.log"), time.Since(past)/2) {
		t.Error("the log was written again although no fact changed")
	}

	logWritten(t, root, 2*time.Hour)
	check("older log", "run", "-cha-debounce", "1h")
	if v := liveView(t, root); !strings.Contains(v, mayV) {
		t.Errorf("no may-call to b.V in\n%s", v)
	}
	check("no flag", "run")
}

// TestPL6_AHookRunsTheDispatchItKept (PF-PL6): after a hook that kept the
// dispatch facts, later hooks do not load the tree again within the debounce,
// and do load it once past, though no file changed; then it is current. The
// timings go to stderr. Break: write the tree's own walk after a kept sync,
// and the dispatch facts stay behind until the next edit.
func TestPL6_AHookRunsTheDispatchItKept(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	root := repo(t, smallModule)
	hook := func(name string, wantLoads int, extra ...string) string {
		t.Helper()
		before := loads
		code, out, errs := hookRun(t, payload(root), extra...)
		if code != 0 || out != "" {
			t.Fatalf("%s: exit %d, stdout %q", name, code, out)
		}
		if got := loads - before; got != wantLoads {
			t.Errorf("%s: %d loads, want %d", name, got, wantLoads)
		}
		return errs
	}
	hook("first hook", 1, "-cha-debounce", "1h")
	hook("unchanged tree", 0, "-cha-debounce", "1h")
	write(t, filepath.Join(root, "b", "b.go"), newTarget)
	if cha, cached := timingsOf(t, hook("edit", 1, "-cha-debounce", "1h", "-timings")); cha != "kept" || cached != "1/2" {
		t.Errorf("edit: cha %s, cached %s; want kept and 1/2", cha, cached)
	}
	if errs := hook("within the debounce", 0, "-cha-debounce", "1h", "-timings"); errs != "" {
		t.Errorf("a hook that loaded nothing printed %q", errs)
	}
	logWritten(t, root, 2*time.Hour)
	if cha, cached := timingsOf(t, hook("past the debounce", 1, "-cha-debounce", "1h", "-timings")); cha == "kept" || cached != "2/2" {
		t.Errorf("past the debounce: cha %s, cached %s; want a time and 2/2", cha, cached)
	}
	if v := liveView(t, root); !strings.Contains(v, mayV) {
		t.Errorf("past the debounce: no may-call to b.V in\n%s", v)
	}
	hook("current", 0, "-cha-debounce", "1h")
	hook("current with no debounce", 0)
}
