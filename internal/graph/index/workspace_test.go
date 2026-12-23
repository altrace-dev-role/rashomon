package index

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// atRoot is a fresh directory whose workspace file holds text.
func atRoot(t *testing.T, text string) string {
	t.Helper()
	dir := t.TempDir()
	put(t, filepath.Join(dir, filepath.FromSlash(WorkspaceFile)), text)
	return dir
}

// TestReadWorkspace_Refuses: a workspace file that could join the wrong
// ends is an error that names the file and the fault, never a join left
// out in silence.
func TestReadWorkspace_Refuses(t *testing.T) {
	const listed = `{"schema": 1, "repos": [{"rid": "r1", "path": "one"}, {"rid": "r2", "path": "two"}], "service_map": `
	for _, c := range []struct{ name, text, want string }{
		{"not JSON", `{`, "unexpected end of JSON input"},
		{"another schema", `{"schema": 2}`, "schema 2, want 1"},
		{"no id", `{"schema": 1, "repos": [{"path": "one"}]}`, `repo "one" has no rid and no origin`},
		{"one id twice", `{"schema": 1, "repos": [{"rid": "r1", "path": "one"}, {"rid": "r1", "path": "two"}]}`, `repo r1 is listed twice`},
		{"two levels up", `{"schema": 1, "repos": [{"rid": "r1", "path": "../../one"}]}`, `repo r1: path "../../one"`},
		{"rooted path", `{"schema": 1, "repos": [{"rid": "r1", "path": "/one"}]}`, `repo r1: path "/one"`},
		{"unknown scope kind", listed + `{"cache:x": {"in": [{"repo": "r1"}]}}}`, `"cache:x" is not comp:NAME, db:NAME or broker:NAME`},
		{"scope of three parts", listed + `{"comp:x:y": {"in": [{"repo": "r1"}]}}}`, `"comp:x:y" is not comp:NAME`},
		{"scope with no name", listed + `{"db:": {"in": [{"repo": "r1"}]}}}`, `"db:" is not comp:NAME`},
		{"component in two repos", listed + `{"comp:x": {"in": [{"repo": "r1"}, {"repo": "r2"}]}}}`, "comp:x is in 2 places, want 1"},
		{"repo not listed", listed + `{"db:x": {"in": [{"repo": "r9"}]}}}`, "db:x is in r9, which repos does not list"},
		{"two databases, one repo", listed + `{"db:x": {"in": [{"repo": "r1"}]}, "db:y": {"in": [{"repo": "r1"}]}}}`, "db:x and db:y are both in r1"},
		{"two components, one base", listed + `{"comp:x": {"in": [{"repo": "r1"}], "bases": ["URL"]}, "comp:y": {"in": [{"repo": "r2"}], "bases": ["URL"]}}}`,
			"comp:x and comp:y both have the base URL"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := ReadWorkspace(atRoot(t, c.text))
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), WorkspaceFile) {
				t.Errorf("err = %v; want one naming %s and %q", err, WorkspaceFile, c.want)
			}
		})
	}
}

// TestReadWorkspace_OverSize: a file over MaxConfigBytes is refused by
// name, as the configuration is.
func TestReadWorkspace_OverSize(t *testing.T) {
	_, _, err := ReadWorkspace(atRoot(t, `{"schema": 1}`+strings.Repeat(" ", MaxConfigBytes)))
	if err == nil || !strings.Contains(err.Error(), "over 65536 bytes") {
		t.Errorf("err = %v; want the size refused", err)
	}
}

// TestReadWorkspace_Found: the file is found at the root or in a directory
// above it within graph.MaxIndexDepth, the closest first, and no file is no
// error. An entry with an origin and no id takes the id the origin has.
func TestReadWorkspace_Found(t *testing.T) {
	base := atRoot(t, `{"schema": 1, "repos": [{"origin": "git@Host.Example:org/one.git", "path": "one"}]}`)
	four := filepath.Join(base, "l1", "l2", "l3", "l4")
	five := filepath.Join(four, "l5")
	if err := os.MkdirAll(five, 0o755); err != nil {
		t.Fatal(err)
	}
	w, dir, err := ReadWorkspace(four)
	if err != nil || dir != base || len(w.Repos) != 1 || w.Repos[0].RID != "host.example/org/one" {
		t.Errorf("from %d levels under it: %+v at %q, %v; want host.example/org/one at %q", graph.MaxIndexDepth, w, dir, err, base)
	}
	if _, dir, err := ReadWorkspace(five); err != nil || dir != "" {
		t.Errorf("from one level more: %q, %v; want none", dir, err)
	}
	put(t, filepath.Join(four, filepath.FromSlash(WorkspaceFile)), `{"schema": 1}`)
	if _, dir, err := ReadWorkspace(four); err != nil || dir != four {
		t.Errorf("the closest = %q, %v; want %q", dir, err, four)
	}
}
