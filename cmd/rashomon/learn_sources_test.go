package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/learn"
)

// TestLearnSources_PrintsWhatTheFilesGive: the verb reads the files placed
// under sources/<project> and prints the counts, the episodes, the wiki rows
// and where a review finding is raised again; it writes nothing and takes no
// argument.
func TestLearnSources_PrintsWhatTheFilesGive(t *testing.T) {
	st, _, dir := bodiesHere(t)
	put := func(rel, body string) {
		p := filepath.Join(st.Root(), learn.DirSources, dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rv := func(id, commit string) string {
		return `{"v":1,"source":"review","id":"` + id + `","at":"2026-10-02T11:04:00Z","paths":["svc/a/x.py"],` +
			`"commit":"` + commit + `","text":"Missing null check before dereferencing session","author_role":"reviewer"}`
	}
	put("review/1.json", rv("pr-1#a", "9f2c1d4e5a6b"))
	put("review/2.json", rv("pr-2#a", "1a2b3c4d5e6f"))
	put("wiki/1.json", `{"v":1,"source":"wiki","id":"w1","at":"2026-10-02T11:04:00Z","text":"Decision: cache sessions","paths":["svc/a"]}`)
	put("wiki/bad.json", `{`)
	code, out, errOut := learnRun(t, "sources")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{
		"3 source records read, 1 files left out",
		`review pr-1#a: review_finding in "svc/a", raised again on 1 other pull requests`,
		"wiki w1: decision for 1 paths: cache sessions",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if code, _, _ := learnRun(t, "sources", "x"); code == 0 {
		t.Error("sources took an argument")
	}
}
