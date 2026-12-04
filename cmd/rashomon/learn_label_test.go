package main

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/intent"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestLW1_WrittenPathsKeepsEachPathsLastWriteSeq: the writes learn label
// judges carry each path's last write seq, under the path and its keyed
// digest, so a path written before a record was given and again after it
// confirms, and one written only before it counts for nothing.
func TestLW1_WrittenPathsKeepsEachPathsLastWriteSeq(t *testing.T) {
	key := []byte("k")
	cwd := "/repo"
	write := func(seq int64, path string) store.Declaration {
		return store.Declaration{Seq: seq, ToolName: "Write", Shape: shape.Shape{VerbClass: shape.VerbWrite},
			DeclarationV5: store.DeclarationV5{FilePath: &path, CWD: &cwd}}
	}
	w := writtenPaths(key, []store.Declaration{write(3, "jobs/purge.py"), write(4, "/repo/other.py"), write(12, "jobs/purge.py")})
	if w.Keys["jobs/purge.py"] != 12 || w.Keys[intent.PathDigest(key, "jobs/purge.py")] != 12 || w.Keys["other.py"] != 4 ||
		w.Paths["jobs/purge.py"] != 12 || w.Paths["other.py"] != 4 || len(w.Paths) != 2 {
		t.Fatalf("written = %+v", w)
	}
	g := learn.Given{ID: "les:inc-212", Paths: []string{"jobs/purge.py"}, AfterSeq: 10}
	if label, basis := learn.Judge(g, w); label != "confirmed" {
		t.Errorf("a write after the record was given: %s (%s)", label, basis)
	}
	g.Paths = []string{"other.py"}
	if label, basis := learn.Judge(g, w); label != "refuted" {
		t.Errorf("the named path written only before the record was given: %s (%s)", label, basis)
	}
}
