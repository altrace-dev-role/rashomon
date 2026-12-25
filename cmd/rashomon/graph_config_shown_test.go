package main

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph/index"
)

// TestGraphIndex_AKnowledgeIdIsQuoted: the config is the repository's, so an
// id in it that holds an escape or a line break is quoted on the terminal.
func TestGraphIndex_AKnowledgeIdIsQuoted(t *testing.T) {
	dir := t.TempDir()
	putFiles(t, dir, map[string]string{
		"a.py":           "x = 1\n",
		index.ConfigFile: `{"units": [{"path": ".", "lang": "py"}], "knowledge": [{"id": "les:K1\u001b[2J\nindexed", "kind": "decision"}]}`,
	})
	var out strings.Builder
	err := graphIndex([]string{dir}, &out)
	if strings.Contains(out.String(), "\x1b") || err != nil && strings.Contains(err.Error(), "\x1b") {
		t.Errorf("an escape of the config was printed: %q, %v", out.String(), err)
	}
	if !strings.Contains(out.String(), `"les:K1\x1b[2J\nindexed"`) {
		t.Errorf("printed %q (%v), want the id quoted", out.String(), err)
	}
}
