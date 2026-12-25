package xray

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// drawn is a project with a graph to draw, so that a run writes both pages.
func drawn(t *testing.T) string {
	t.Helper()
	return project(t, map[string]string{
		"go.mod":     "module sample\n\ngo 1.22\n",
		"api/api.go": "package api\n\nfunc Get() {}\n",
		"web/web.go": "package web\n\nimport \"sample/api\"\n\nfunc Show() { api.Get() }\n",
	})
}

// pages runs `xray` for root with no session to read, and args after.
func pages(t *testing.T, root string, args ...string) error {
	t.Helper()
	return Run(append([]string{"--root", root, "--transcripts", t.TempDir()}, args...), io.Discard, io.Discard)
}

// names is what stands in dir.
func names(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

// A link standing where a page is to be written is replaced by the page. It
// is not written through: what it pointed at holds what it held. Each page is
// the person's alone to read, and no temporary file is left beside it.
func TestAPageReplacesALinkAndIsNotWrittenThroughIt(t *testing.T) {
	dir, theirs := t.TempDir(), filepath.Join(t.TempDir(), "theirs.txt")
	if err := os.WriteFile(theirs, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, graph := filepath.Join(dir, "x.html"), filepath.Join(dir, "g.html")
	for _, link := range []string{out, graph} {
		if err := os.Symlink(theirs, link); err != nil {
			t.Skipf("no links here: %v", err)
		}
	}
	if err := pages(t, drawn(t), "--out", out, "--explorer", "g.html"); err != nil {
		t.Fatalf("xray: %v", err)
	}
	if b, err := os.ReadFile(theirs); err != nil || string(b) != "mine\n" {
		t.Errorf("the file the links pointed at holds %q (%v), want it as it was", b, err)
	}
	for _, p := range []string{out, graph} {
		fi, err := os.Lstat(p)
		if err != nil {
			t.Fatal(err)
		}
		if !fi.Mode().IsRegular() || fi.Mode().Perm() != 0o600 {
			t.Errorf("%s is %v, want a regular file of mode 0600", filepath.Base(p), fi.Mode())
		}
		if b, err := os.ReadFile(p); err != nil || !bytes.HasPrefix(b, []byte("<!doctype html>")) {
			t.Errorf("%s does not hold a page (%v)", filepath.Base(p), err)
		}
	}
	if got := names(t, dir); len(got) != 2 {
		t.Errorf("the directory holds %v, want the two pages and nothing else", got)
	}
}

// A --out that names no file and a --explorer that is no name of a file of
// its own are refused by name, before anything is read or written.
func TestOutAndExplorerAreRefusedBeforeAnythingIsWritten(t *testing.T) {
	root := drawn(t)
	for name, c := range map[string]struct {
		out, explorer, want string
	}{
		"an empty --out":                          {"", "g.html", "--out"},
		"a --out that is a directory":             {".", "g.html", "--out"},
		"a --out that ends in a separator":        {"new/", "g.html", "--out"},
		"a --out in a directory that is not made": {"absent/x.html", "g.html", "is in a directory that is not there"},
		"an --explorer that is the directory":     {"x.html", ".", "--explorer"},
		"an --explorer that is the one above":     {"x.html", "..", "--explorer"},
		"an --explorer with a line break":         {"x.html", "g\n.html", "--explorer"},
		"an --explorer with a control":            {"x.html", "g\x1b[2J.html", "--explorer"},
		"an --explorer with a delete":             {"x.html", "g\x7f.html", "--explorer"},
		"an --explorer that is a path":            {"x.html", "sub/g.html", "--explorer"},
		"an --explorer that is --out":             {"x.html", "x.html", "would overwrite --out"},
		"an --explorer that is --out in capitals": {"x.html", "X.HTML", "would overwrite --out"},
	} {
		dir := t.TempDir()
		out := c.out
		if out != "" {
			out = filepath.Join(dir, c.out)
			if strings.HasSuffix(c.out, "/") {
				out += string(filepath.Separator)
			}
		}
		err := pages(t, root, "--out", out, "--explorer", c.explorer)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want it refused by a line that says %q", name, err, c.want)
		}
		if got := names(t, dir); len(got) != 0 {
			t.Errorf("%s: wrote %v, want nothing", name, got)
		}
	}

	// A name that already reaches the file --out names is --out's own,
	// however it is spelled.
	dir := t.TempDir()
	out, other := filepath.Join(dir, "x.html"), filepath.Join(dir, "other.html")
	if err := os.WriteFile(out, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(out, other); err != nil {
		t.Skipf("no hard links here: %v", err)
	}
	if err := pages(t, root, "--out", out, "--explorer", "other.html"); err == nil || !strings.Contains(err.Error(), "would overwrite --out") {
		t.Errorf("an --explorer that is another name of --out: %v, want it refused", err)
	}
	if b, _ := os.ReadFile(out); string(b) != "old\n" {
		t.Errorf("the refused run changed --out to %q", b)
	}
}

// A graph page alone is checked the same way: `graph view --out` of a
// directory is refused, and writes nothing.
func TestTheGraphPageAloneIsNotWrittenOverADirectory(t *testing.T) {
	dir := t.TempDir()
	if err := View(drawn(t), dir, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "--out") {
		t.Errorf("graph view --out of a directory: %v, want it refused", err)
	}
	if got := names(t, dir); len(got) != 0 {
		t.Errorf("wrote %v, want nothing", got)
	}
}

// A run whose graph page cannot be written fails, and leaves no X-Ray page of
// its own that links to a graph page that is not there. An X-Ray page that
// stood there before the run is the person's, and is not taken away.
func TestAGraphPageThatFailsLeavesNoXRayPageBehind(t *testing.T) {
	root := drawn(t)
	blocked := func(t *testing.T) (dir, out string) {
		t.Helper()
		dir = t.TempDir()
		// A directory that holds something cannot be renamed over.
		if err := os.MkdirAll(filepath.Join(dir, "g.html", "kept"), 0o700); err != nil {
			t.Fatal(err)
		}
		return dir, filepath.Join(dir, "x.html")
	}

	dir, out := blocked(t)
	if err := pages(t, root, "--out", out, "--explorer", "g.html"); err == nil {
		t.Fatal("xray wrote a graph page over a directory")
	}
	if got := names(t, dir); len(got) != 1 || got[0] != "g.html" {
		t.Errorf("the failed run left %v, want only what stood there before", got)
	}

	dir, out = blocked(t)
	if err := os.WriteFile(out, []byte("an earlier page\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := pages(t, root, "--out", out, "--explorer", "g.html"); err == nil {
		t.Fatal("xray wrote a graph page over a directory")
	}
	if _, err := os.Stat(out); err != nil {
		t.Errorf("the failed run took away a page that stood there before it: %v", err)
	}
	if got := names(t, dir); len(got) != 2 {
		t.Errorf("the failed run left %v, want the directory and the page", got)
	}
}
