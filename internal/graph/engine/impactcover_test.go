package engine

import (
	"reflect"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
)

// TestCallGaps_EveryFileOfALanguageRefused: with every file of a language
// refused, no node says which ending is the language's. Its reader does, so
// the files are a gap by their cause, counted and named, and a refused file of
// another language is not among them. With none refused, nothing of the
// language was read, a gap of no file. Break: learn the endings from the
// files read alone.
func TestCallGaps_EveryFileOfALanguageRefused(t *testing.T) {
	b := newImpactGraph(t)
	b.file("app/core/f.x", "types", "f")
	uses := append(impactUses(), lang.Uses{Extractor: "whole", Lang: "z", Suffixes: []string{".d.z", ".zz"}, Carried: graph.Carried{graph.Calls}})
	ids := []graph.ID{graph.SymID("z", "web", "func", "load")}

	if got, want := CallGaps(b.s, b.h, b.rev, ids, uses), []Gap{{Pred: graph.Calls, Why: Unread}}; !reflect.DeepEqual(got, want) {
		t.Errorf("with no file refused: Gaps = %+v, want %+v", got, want)
	}

	b.h.RefusedFiles = []graph.Refusal{{Path: "web/b.zz", Reason: "too large"}, {Path: "app/core/g.x", Reason: "no"}, {Path: "web/a.z", Reason: "no"}}
	b.h.Refused = len(b.h.RefusedFiles)
	want := []Gap{{Pred: graph.Calls, Why: Refused, Files: 2, Named: []string{"web/a.z", "web/b.zz"}}}
	if got := CallGaps(b.s, b.h, b.rev, ids, uses); !reflect.DeepEqual(got, want) {
		t.Errorf("with every file refused: Gaps = %+v, want %+v", got, want)
	}
}

// TestCallGaps_AFileThatNamesNoLanguage: the node of a file an older reader
// wrote has no language of its own. The symbols it declares give it, so what
// the reader states of that language holds of the file, and not what it
// states of another. Break: look the statement up by the node's attribute
// alone.
func TestCallGaps_AFileThatNamesNoLanguage(t *testing.T) {
	b := newImpactGraph(t)
	f := b.file("app/core/f.x", "older", "f")
	n, ok := b.s.Node(graph.FileID("app/core/f.x"), b.rev)
	if _, has := n.Attrs["lang"]; !ok || has {
		t.Fatalf("premise: the file's node is %+v, want one with no language", n)
	}
	g := b.file("web/g.y", "older")
	if g != "" {
		t.Fatalf("premise: web/g.y declares %s, want nothing yet", g)
	}
	other := b.sym("web/g.y", "y", "func", "g")
	uses := []lang.Uses{
		{Extractor: "older", Lang: "x", Suffixes: []string{".x"}, Carried: graph.Carried{graph.Calls}},
		{Extractor: "older", Lang: "y", Suffixes: []string{".y"}, Carried: graph.Carried{graph.Reads}},
	}
	if got := CallGaps(b.s, b.h, b.rev, []graph.ID{f}, uses); len(got) != 0 {
		t.Errorf("Gaps of a language whose calls are read = %+v, want none", got)
	}
	want := []Gap{{Pred: graph.Calls, Why: Unread, Files: 1, Named: []string{"web/g.y"}}}
	if got := CallGaps(b.s, b.h, b.rev, []graph.ID{other}, uses); !reflect.DeepEqual(got, want) {
		t.Errorf("Gaps of one whose calls are not = %+v, want %+v", got, want)
	}
}
