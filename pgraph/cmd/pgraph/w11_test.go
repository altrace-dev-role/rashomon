package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The regression tests of the Wave XI audit of this command, one per finding,
// each named by the finding's id.

// besideRepo is a repository at app whose package a imports lib, a module in
// the directory a replace names, which holds body.
func besideRepo(t *testing.T, replace, dir, body string) (parent, app string) {
	t.Helper()
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	consented(t)
	parent = module(t, map[string]string{
		"app/go.mod":    "module example.com/m\n\ngo 1.25.0\n\nrequire example.com/lib v0.0.0\n\nreplace example.com/lib => " + replace + "\n",
		"app/a/a.go":    "package a\n\nimport \"example.com/lib\"\n\ntype T struct{ lib.T }\n\nfunc F() { T{}.M() }\n\ntype I interface{ N() }\n\ntype U struct{}\n\nfunc (U) N() {}\n\nfunc G(i I) { i.N() }\n",
		dir + "/go.mod": "module example.com/lib\n\ngo 1.25.0\n",
		dir + "/lib.go": body,
	})
	app = filepath.Join(parent, "app")
	if err := os.Mkdir(filepath.Join(app, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return parent, app
}

const (
	libBody  = "package lib\n\ntype T struct{}\n\nfunc (T) M() {}\n"
	libMoved = "package lib\n\ntype B struct{}\n\nfunc (B) M() {}\n\ntype T struct{ B }\n"
	callsTM  = "func:example.com/m/a.F\tcalls\tmethod:example.com/lib.T.M\t"
	callsBM  = "func:example.com/m/a.F\tcalls\tmethod:example.com/lib.B.M\t"
)

// hookLoads runs the hook in root and holds it to the loads it makes.
func hookLoads(t *testing.T, step, root string, want int, extra ...string) string {
	t.Helper()
	before := loads
	code, out, errs := hookRun(t, payload(root), extra...)
	if code != 0 || out != "" {
		t.Fatalf("%s: exit %d, stdout %q", step, code, out)
	}
	if got := loads - before; got != want {
		t.Errorf("%s: %d loads, want %d", step, got, want)
	}
	return errs
}

// TestW11_M5_AnEditOutsideTheWalkIsSynced: a module a replace names in ../lib
// is read by every load and counted by no walk, so an edit of it left the tree
// looking unchanged and the graph behind for good. A tree that reads one is
// synced on every call, within the debounce too, and reuses no fact; the same
// module inside the root is walked, and an unchanged tree of that shape is
// loaded once. Break: write the tree's own walk line for the first.
func TestW11_M5_AnEditOutsideTheWalkIsSynced(t *testing.T) {
	parent, app := besideRepo(t, "../lib", "lib", libBody)
	hookLoads(t, "the first call", app, 1)
	if v := liveView(t, app); !strings.Contains(v, callsTM) {
		t.Fatalf("premise: no %q in\n%s", callsTM, v)
	}
	write(t, filepath.Join(parent, "lib", "lib.go"), libMoved)
	errs := hookLoads(t, "an edit of ../lib", app, 1, "-cha-debounce", "1h", "-timings")
	if cha, cached := timingsOf(t, errs); cha != "kept" || cached != "0/1" {
		t.Errorf("an edit of ../lib: cha %s, cached %s; want the dispatch kept and nothing reused", cha, cached)
	}
	if v := liveView(t, app); !strings.Contains(v, callsBM) || strings.Contains(v, callsTM) {
		t.Errorf("after the edit of ../lib the graph holds\n%s", v)
	}
	hookLoads(t, "nothing changed", app, 1)

	_, inside := besideRepo(t, "./lib", "app/lib", libBody)
	hookLoads(t, "a module under the root, first", inside, 1)
	hookLoads(t, "a module under the root, unchanged", inside, 0)
	write(t, filepath.Join(inside, "lib", "lib.go"), libMoved)
	hookLoads(t, "a module under the root, edited", inside, 1)
}

// TestW11_M5_ARefusalOutsideTheWalkIsNotRemembered: a tree refused for code in
// ../lib that does not compile was remembered as refused, and the repair, which
// the walk does not see either, left the hook off the tree. The same refusal
// for a module under the root is remembered. Break: remember both.
func TestW11_M5_ARefusalOutsideTheWalkIsNotRemembered(t *testing.T) {
	parent, app := besideRepo(t, "../lib", "lib", libBody)
	hookLoads(t, "the first call", app, 1)
	write(t, filepath.Join(parent, "lib", "lib.go"), libBody+"\nfunc (T) N() { undefined() }\n")
	if errs := hookLoads(t, "../lib broken", app, 1); !strings.Contains(errs, "sync failed") {
		t.Fatalf("premise: a broken ../lib printed %q", errs)
	}
	write(t, filepath.Join(parent, "lib", "lib.go"), libMoved)
	if errs := hookLoads(t, "../lib repaired", app, 1); errs != "" {
		t.Errorf("the repaired tree: %q", errs)
	}
	if v := liveView(t, app); !strings.Contains(v, callsBM) {
		t.Errorf("the repaired tree was not synced:\n%s", v)
	}

	_, inside := besideRepo(t, "./lib", "app/lib", libBody)
	hookLoads(t, "a module under the root, first", inside, 1)
	write(t, filepath.Join(inside, "lib", "lib.go"), libBody+"\nfunc (T) N() { undefined() }\n")
	hookLoads(t, "a module under the root, broken", inside, 1)
	hookLoads(t, "a module under the root, still broken", inside, 0)
}
