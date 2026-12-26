package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-ai/rashomon/internal/graph/index"
)

// besides is a directory holding the repositories app and ui, app needing the
// package ui is, and the path of app.
func besides(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, manifest := range map[string]string{
		"app": `{"name": "app", "dependencies": {"@org/ui": "1"}}`,
		"ui":  `{"name": "@org/ui"}`,
	} {
		for p, text := range map[string]string{
			".git/config":  "[remote \"origin\"]\n\turl = https://host.example/org/" + name + ".git\n",
			"package.json": manifest,
		} {
			full := filepath.Join(dir, name, filepath.FromSlash(p))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return filepath.Join(dir, "app")
}

func workspaceFile(root string) string {
	return filepath.Join(root, filepath.FromSlash(index.WorkspaceFile))
}

// With no flag the verb lists and writes nothing.
func TestGraphWorkspace_ShowsAndWritesNothing(t *testing.T) {
	root := besides(t)
	out, errs, code := said(t, "graph", "workspace", root)
	if code != exitOK {
		t.Fatalf("exit %d: %s", code, errs)
	}
	has(t, out, "repository app (.): no index\n", "repository ui (../ui): no index\n",
		"package npm @org/ui: from ui, needed by app (not joined: a package needs no scope)\n",
		"nothing was written; `rashomon graph workspace --write` writes .rashomon/workspace.json\n")
	if _, err := os.Lstat(filepath.Dir(workspaceFile(root))); !os.IsNotExist(err) {
		t.Errorf("the preview made .rashomon: %v", err)
	}
}

// --write and init write a workspace the index reads, and neither replaces
// one: not the file itself, and not one above the directory, which a closer
// file would hide.
func TestGraphWorkspace_WritesOnceAndNeverReplaces(t *testing.T) {
	for _, args := range [][]string{{"--write"}, {"init"}} {
		root := besides(t)
		full := append(append([]string{"graph", "workspace"}, args...), root)
		if out, errs, code := said(t, full...); code != exitOK || !strings.Contains(out, "wrote .rashomon/workspace.json: 2 repositories, 0 scopes") {
			t.Fatalf("%v: exit %d, %s\n%s", args, code, errs, out)
		}
		w, dir, err := index.ReadWorkspace(root)
		if err != nil || dir != root || len(w.Repos) != 2 {
			t.Fatalf("%v: read back %+v at %q, %v", args, w, dir, err)
		}
		before, err := os.ReadFile(workspaceFile(root))
		if err != nil {
			t.Fatal(err)
		}
		if _, errs, code := said(t, full...); code == exitOK || !strings.Contains(errs, "is there already") {
			t.Errorf("%v again: exit %d, %q", args, code, errs)
		}
		if after, err := os.ReadFile(workspaceFile(root)); err != nil || string(after) != string(before) {
			t.Errorf("%v again changed the file: %v", args, err)
		}
	}
	root := besides(t)
	above := workspaceFile(filepath.Dir(root))
	if err := os.MkdirAll(filepath.Dir(above), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(above, []byte(`{"schema": 1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, errs, code := said(t, "graph", "workspace", "--write", root); code == exitOK || !strings.Contains(errs, "is there already") {
		t.Errorf("under a workspace: exit %d, %q", code, errs)
	}
	if _, err := os.Lstat(workspaceFile(root)); !os.IsNotExist(err) {
		t.Errorf("a second workspace was written under the first: %v", err)
	}
}

// Alone in its directory a repository has nothing to join, and --write says
// so and writes nothing.
func TestGraphWorkspace_AloneWritesNothing(t *testing.T) {
	root := filepath.Join(t.TempDir(), "only")
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, errs, code := said(t, "graph", "workspace", "--write", root)
	if code != exitOK || !strings.Contains(out, "nothing to join; nothing was written") {
		t.Errorf("exit %d, %q\n%s", code, errs, out)
	}
	if _, err := os.Lstat(workspaceFile(root)); !os.IsNotExist(err) {
		t.Errorf("a workspace of one was written: %v", err)
	}
}

func TestGraphWorkspace_RefusesWhatItDoesNotKnow(t *testing.T) {
	root := besides(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--wirte", root}, `unknown argument "--wirte"`},
		{[]string{root, root}, "at most one DIR"},
		{[]string{filepath.Dir(root)}, "not the root of a git repository"},
	} {
		if _, errs, code := said(t, append([]string{"graph", "workspace"}, c.args...)...); code == exitOK || !strings.Contains(errs, c.want) {
			t.Errorf("%v: exit %d, %q; want %q", c.args, code, errs, c.want)
		}
	}
}
