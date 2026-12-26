package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-ai/rashomon/internal/graph"
	"github.com/altrace-ai/rashomon/internal/graph/index"
	"github.com/altrace-ai/rashomon/internal/platform"
)

var gitHead = map[string]string{".git/HEAD": firstRunHeadA}

// dayZero is what firstIndex prints for cwd.
func dayZero(cwd string, now bool) string {
	var out strings.Builder
	firstIndex(cwd, now, &out)
	return out.String()
}

// callOf is whether the index at root holds a call, and its header.
func callOf(t *testing.T, root string) (bool, graph.Header) {
	t.Helper()
	st, h, err := graph.LoadFile(root)
	if err != nil {
		t.Fatalf("no index at %s: %v", root, err)
	}
	return slices.ContainsFunc(st.Edges(graph.RevCommit(h.Rev.Commit)), func(e graph.Edge) bool { return e.Pred == graph.Calls }), h
}

// TestDAY0_WithoutTheFlagOneLineIsPrintedAndNothingWritten: after an install the
// person is told how to index the repository they are in, once, by the command
// that works there: a Go module no pgraph has synced by its source, else graph
// index alone, each naming the root where they are below it. It is not said
// where there is no repository, no project the index reads, or an index
// already. Nothing is written in any. Break: build the index unasked, and an
// install writes in a repository nobody named.
func TestDAY0_WithoutTheFlagOneLineIsPrintedAndNothingWritten(t *testing.T) {
	goTree := setupTree(t, notSyncedGoTree, gitHead)
	synced := setupTree(t, notSyncedGoTree, gitHead, map[string]string{".pgraph/x": ""})
	pyTree := setupTree(t, setupApp, gitHead)
	for _, c := range []struct{ name, cwd, root, want string }{
		{"Go", goTree, goTree, "rashomon: index this Go repo now: rashomon graph index --source  (or full SSA: pgraph sync . && rashomon graph index)\n"},
		{"Go, from a folder below", filepath.Join(goTree, "a"), goTree,
			"rashomon: index this Go repo now: rashomon graph index --source " + goTree + "  (or full SSA: pgraph sync " + goTree + " && rashomon graph index " + goTree + ")\n"},
		{"Go, synced", synced, synced, "rashomon: index this repo for Turn-1 blast-radius steering: rashomon graph index\n"},
		{"Python", pyTree, pyTree, "rashomon: index this repo for Turn-1 blast-radius steering: rashomon graph index\n"},
		{"no git repository", setupTree(t, setupApp), "", ""},
		{"no project", setupTree(t, gitHead), "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := setupList(t, c.cwd)
			if got := dayZero(c.cwd, false); got != c.want {
				t.Errorf("printed %q; want %q", got, c.want)
			}
			if now := setupList(t, c.cwd); !slices.Equal(now, before) {
				t.Errorf("the tree lists %v; want %v", now, before)
			}
			if c.root != "" {
				notSyncedNone(t, c.root)
			}
		})
	}
}

// TestDAY0_TheFlagIndexesTheRepositoryFromItsSource: with --index the root of
// the repository is indexed, a Go module with no pgraph from its source, its
// calls among the records and the way to proven ones said; then the repository
// has an index, so the hint is gone and a second --index says so and leaves the
// file. Outside a repository it says it indexed nothing.
func TestDAY0_TheFlagIndexesTheRepositoryFromItsSource(t *testing.T) {
	root := setupTree(t, gitHead)
	shapesCopy(t, root, false)
	got := dayZero(filepath.Join(root, "shape"), true)
	if !strings.Contains(got, "wrote "+index.ConfigFile) || !strings.Contains(got, "no call is proven; for full SSA: pgraph sync "+root+" && rashomon graph index "+root+"\n") {
		t.Errorf("--index printed:\n%s", got)
	}
	calls, h := callOf(t, root)
	if !calls || !index.FromSource(h) {
		t.Errorf("the index holds a call: %v, producers %v; want the source's calls", calls, h.Producers)
	}
	file := filepath.Join(root, filepath.FromSlash(graph.GraphFile))
	was, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if hint := dayZero(root, false); hint != "" {
		t.Errorf("an indexed repository is told %q", hint)
	}
	if again := dayZero(root, true); !strings.Contains(again, "is indexed already") {
		t.Errorf("a second --index printed %q", again)
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != string(was) {
		t.Errorf("a second --index changed the index (%v)", err)
	}
	if out := dayZero(t.TempDir(), true); !strings.Contains(out, "--index indexed nothing: ") {
		t.Errorf("outside a repository: %q", out)
	}
}

// TestDAY0_AFailedIndexIsALine: what graph index refuses is printed and the
// step returns, so an install stands whatever the repository holds.
func TestDAY0_AFailedIndexIsALine(t *testing.T) {
	root := setupTree(t, setupApp, gitHead, map[string]string{".rashomon/knowledge/bad.json": "{"})
	if got := dayZero(root, true); !strings.Contains(got, "rashomon: --index indexed nothing, and the install stands: ") || !strings.Contains(got, "bad.json") {
		t.Errorf("printed %q", got)
	}
}

// TestGraphIndexSource_IsAskedForAndIsKeptUp: graph index of a Go module with
// no sync is still the missing sync, and --source, before or after DIR, builds
// it. The index says it is the source's, so the sync hook at a new commit reads
// the source again and does not fail for want of pgraph; once a sync is there
// the same command reads that. Break: rebuild by graph index alone, and the
// index stays at the commit it was built at.
func TestGraphIndexSource_IsAskedForAndIsKeptUp(t *testing.T) {
	root := setupTree(t, gitHead)
	shapesCopy(t, root, false)
	if _, err := setupRun(root); !errors.Is(err, platform.ErrNotSynced) {
		t.Fatalf("graph index = %v; want the missing sync", err)
	}
	notSyncedNone(t, root)
	for _, args := range [][]string{{flagSource, root}, {root, flagSource}} {
		var out strings.Builder
		if err := graphIndex(args, &out); err != nil {
			t.Fatalf("graph index %v: %v", args, err)
		}
		if n := strings.Count(out.String(), "for full SSA: "); n != 1 {
			t.Errorf("graph index %v says how to do better %d times:\n%s", args, n, out.String())
		}
	}

	putFiles(t, root, map[string]string{".git/HEAD": firstRunHeadB})
	rec := graph.FirstRunRecord(t.TempDir(), root)
	if err := syncRoot(root, rec); err != nil {
		t.Fatalf("the hook at a new commit: %v", err)
	}
	if _, h := callOf(t, root); !strings.HasPrefix(firstRunHeadB, h.Rev.Commit) || h.Rev.Commit == "" || !index.FromSource(h) {
		t.Errorf("after the hook the index is of %s by %v; want the new commit, by the source", h.Rev.Commit, h.Producers)
	}

	shapesSync(t, root)
	var out strings.Builder
	if err := graphIndex([]string{flagSource, root}, &out); err != nil {
		t.Fatal(err)
	}
	if _, h := callOf(t, root); index.FromSource(h) || strings.Contains(out.String(), "full SSA") {
		t.Errorf("with a sync there --source reads %v and prints:\n%s", h.Producers, out.String())
	}
}

// TestWatchAgents_TheIndexStepFollowsAnInstallAlone: --index is no argument of
// the install's own; a screen shown writes nothing in the repository and prints
// no hint, and an argument watch refuses stops before both.
func TestWatchAgents_TheIndexStepFollowsAnInstallAlone(t *testing.T) {
	agentsHome(t)
	root := setupTree(t, setupApp, gitHead)
	t.Chdir(root)
	for _, args := range [][]string{{"--agent", "cursor", "--show", "--index"}, {"--index", "--nope"}} {
		out, _, _ := said(t, append([]string{"watch"}, args...)...)
		if strings.Contains(out, "graph index") && strings.Contains(out, "index this repo") {
			t.Errorf("watch %v printed the hint:\n%s", args, out)
		}
		if _, err := os.Lstat(filepath.Join(root, ".rashomon")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("watch %v wrote in the repository (%v)", args, err)
		}
	}
}
