package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestSIBLINGS1_TheLinePastesBack: siblingLine prints nothing with no git
// repository beside root, the singular with one and the count with more,
// and names no repository. The command's directory is one shell word: a
// parent whose path holds a space is single-quoted there, so it pastes back
// whole, and named as it is in the sentence; one holding a tab is Go-quoted
// in both places, never printed raw (SIBLINGS1).
func TestSIBLINGS1_TheLinePastesBack(t *testing.T) {
	for _, c := range []struct {
		name, dir string
		others    int
	}{
		{"none", "none", 0},
		{"one", "one", 1},
		{"two", "two", 2},
		{"a space in the parent", "with space", 1},
		{"a tab in the parent", "with\ttab", 1},
	} {
		parent := filepath.Join(t.TempDir(), c.dir)
		if err := os.MkdirAll(filepath.Join(parent, "self", ".git"), 0o755); err != nil {
			if c.name == "a tab in the parent" {
				t.Logf("%s: skipped, this file system refuses the name: %v", c.name, err)
				continue
			}
			t.Fatal(err)
		}
		for i := range c.others {
			if err := os.MkdirAll(filepath.Join(parent, "neighbor"+strconv.Itoa(i), ".git"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		var out bytes.Buffer
		siblingLine(filepath.Join(parent, "self"), &out)
		said, word := parent, parent
		switch {
		case strings.Contains(parent, "\t"):
			said, word = strconv.Quote(parent), strconv.Quote(parent)
		case strings.Contains(parent, " "):
			word = "'" + parent + "'"
		}
		want := ""
		switch c.others {
		case 1:
			want = "graph: 1 other git repository sits beside this one in " + said + "; `rashomon graph index " + word + "` indexes them together in one graph.\n"
		case 2:
			want = "graph: 2 other git repositories sit beside this one in " + said + "; `rashomon graph index " + word + "` indexes them together in one graph.\n"
		}
		if got := out.String(); got != want {
			t.Errorf("%s: printed %q, want %q", c.name, got, want)
		}
		if strings.Contains(out.String(), "neighbor") {
			t.Errorf("%s: the line names a repository: %q", c.name, out.String())
		}
	}
}
