package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/selfguard"
)

// ignoreImport indexes the specimen in a fresh repository, lets edit change
// it, then imports a source holding body from the repository and returns
// the verb's output. The store is a fresh RASHOMON_HOME with no agent
// signal.
func ignoreImport(t *testing.T, body string, edit func(dir string)) string {
	t.Helper()
	t.Setenv("RASHOMON_HOME", t.TempDir())
	t.Setenv(selfguard.EnvClaudeCode, "")
	dir := t.TempDir()
	graphProject(t, dir)
	if edit != nil {
		edit(dir)
	}
	src := filepath.Join(t.TempDir(), "LEDGER.txt")
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	var out strings.Builder
	if err := cmdGraph([]string{"knowledge", "import", src}, &out); err != nil {
		t.Fatalf("graph knowledge import: %v\n%s", err, out.String())
	}
	return out.String()
}

// TestIGNc_TheImportSaysGitLeavesItsRowsOut (screen 20, ruling 53): where
// the import wrote rows and .rashomon/.gitignore holds the line knowledge/,
// its output says, right after the report and before the index's lines,
// that git add leaves the rows out and how to share them; where the person
// removed that line, or the import wrote no row, it says nothing of it.
// Break: print the note always, or after the trust lines.
func TestIGNc_TheImportSaysGitLeavesItsRowsOut(t *testing.T) {
	const ledger = "id | when | who | what | layer | evidence | catcher | today | gap\n" +
		"B1 | 11-01 | me | changed the session ttl without jobs/purge_sessions.py | purge / DETECT | run 3 | me | no | the nightly purge must change with session lifetime\n"
	t.Run("the default file", func(t *testing.T) {
		out := ignoreImport(t, ledger, nil)
		report := strings.Index(out, "LEDGER.txt: 1 row(s), ")
		note := strings.Index(out, knowIgnoreNote)
		indexed := strings.Index(out, "indexed ")
		if report < 0 || indexed < 0 {
			t.Fatalf("control: the output holds no report or no index line:\n%s", out)
		}
		if note < 0 || note < report || note > indexed {
			t.Errorf("the note %q is at %d, the report at %d, the index line at %d; want it between them:\n%s", knowIgnoreNote, note, report, indexed, out)
		}
		if strings.Count(out, knowIgnoreNote) != 1 {
			t.Errorf("the note prints %d times; want once:\n%s", strings.Count(out, knowIgnoreNote), out)
		}
	})
	t.Run("the knowledge line removed", func(t *testing.T) {
		out := ignoreImport(t, ledger, func(dir string) {
			p := filepath.Join(dir, filepath.FromSlash(graph.IgnoreFile))
			if got, err := os.ReadFile(p); err != nil || string(got) != graph.IgnoreLines {
				t.Fatalf("control: the index made %s holding %q (err %v); want %q", p, got, err, graph.IgnoreLines)
			}
			if err := os.WriteFile(p, []byte("graph.jsonl\n.*.tmp-*\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		})
		if !strings.Contains(out, "LEDGER.txt: 1 row(s), ") {
			t.Fatalf("control: no report of the row:\n%s", out)
		}
		if strings.Contains(out, "git ignores") {
			t.Errorf("the note prints with the knowledge/ line removed:\n%s", out)
		}
	})
	t.Run("no row written", func(t *testing.T) {
		out := ignoreImport(t, "nothing here\n", nil)
		if !strings.Contains(out, "LEDGER.txt: 0 row(s), ") {
			t.Fatalf("control: the source did not read as 0 rows:\n%s", out)
		}
		if strings.Contains(out, "git ignores") {
			t.Errorf("the note prints for an import of 0 rows:\n%s", out)
		}
	})
}

// TestIGNc_GraphConfigWritesTheIgnoreFileThroughNoLink: the run that infers
// and writes .rashomon/graph.json also writes .rashomon/.gitignore beside it,
// holding the three lines; where .rashomon is a link to another directory
// of the tree, the run fails (SETUP1 R4) and makes nothing in that
// directory, the ignore file included. Break: drop graphConfig's
// EnsureIgnore, or make it follow the link.
func TestIGNc_GraphConfigWritesTheIgnoreFileThroughNoLink(t *testing.T) {
	t.Run("no .rashomon", func(t *testing.T) {
		dir := setupTree(t, setupApp)
		if out, err := setupRun(dir); err != nil || !strings.Contains(out, "wrote ") {
			t.Fatalf("graph index = %v, printed:\n%s\nwant the configuration written", err, out)
		}
		p := filepath.Join(dir, filepath.FromSlash(graph.IgnoreFile))
		if got, err := os.ReadFile(p); err != nil || string(got) != graph.IgnoreLines {
			t.Errorf("%s holds %q (err %v); want %q", p, got, err, graph.IgnoreLines)
		}
		if got := strings.Join(setupList(t, filepath.Join(dir, ".rashomon")), " "); got != ".gitignore graph.json graph.jsonl" {
			t.Errorf(".rashomon holds %s; want .gitignore, graph.json and graph.jsonl", got)
		}
	})
	t.Run(".rashomon a link to another directory", func(t *testing.T) {
		dir := setupTree(t, setupApp)
		other := filepath.Join(dir, "other")
		if err := os.Mkdir(other, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("other", filepath.Join(dir, ".rashomon")); err != nil {
			t.Skipf("no symlink here: %v", err)
		}
		if out, err := setupRun(dir); err == nil || strings.Contains(out, "wrote ") {
			t.Errorf("graph index = %v, printed:\n%s\nwant a failure and no write", err, out)
		}
		for _, name := range []string{".gitignore", "graph.json"} {
			if _, err := os.Lstat(filepath.Join(other, name)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("Lstat other/%s = %v; want nothing made there", name, err)
			}
		}
	})
}
