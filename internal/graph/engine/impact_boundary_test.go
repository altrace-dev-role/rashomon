package engine

import (
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/figure"
	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// bounded asserts a file read whole by "types" that carries the call boundary
// kind and declares funcs of the language "x", as file does.
func (b *impactGraph) bounded(path, kind string, funcs ...string) {
	b.s.AssertNode(graph.Node{ID: graph.FileID(path), Kind: "file", Tier: graph.Algorithmic, Conf: 1, Rev: b.rev,
		Prov: graph.Prov{Extractor: "types"}, Attrs: map[string]string{"boundary": kind}})
	for _, f := range funcs {
		b.sym(path, "x", "func", f)
	}
}

// causesOf is the causes of gaps, sorted, each of which must be a gap in the
// calls of one file.
func causesOf(t *testing.T, gaps []Gap) []Cause {
	t.Helper()
	var out []Cause
	for _, g := range gaps {
		if g.Pred != graph.Calls || g.Files != 1 || len(g.Named) != 1 {
			t.Errorf("gap %+v, want one file, named, in the calls", g)
		}
		out = append(out, g.Why)
	}
	slices.Sort(out)
	return out
}

// TestPL11_ImpactMarksReflectAndCgoUnknown (PF-PL11): a file of the language
// that was read whole and calls through reflect, or stands for a package that
// imports "C", may hold a call nobody recorded. So a function with no caller
// has an unknown count and never a zero, one with a caller has at least one,
// and each boundary is a gap that names the file; what the file's own
// functions call is unknown the same way. A kind this package does not name,
// and a file of another language, change nothing. Break: ask only whether the
// file was read, and "used by nothing" is read off a graph that could not say.
func TestPL11_ImpactMarksReflectAndCgoUnknown(t *testing.T) {
	for _, c := range []struct {
		name, kind  string
		zero, found figure.Figure
		causes      []Cause
	}{
		{"reflect", "reflect", figure.Figure{}, atLeast(1, 1), []Cause{Reflect}},
		{"cgo", "cgo", figure.Figure{}, atLeast(1, 1), []Cause{Cgo}},
		{"both", "reflect,cgo", figure.Figure{}, atLeast(1, 1), []Cause{Cgo, Reflect}},
		{"a kind not named here", "plugin", exact(0, 0), exact(1, 1), nil},
		{"none", "", exact(0, 0), exact(1, 1), nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newImpactGraph(t)
			f := b.file("app/core/f.x", "types", "f", "lonely")
			b.edge(b.file("app/core/a.x", "types", "a"), graph.Calls, f, graph.Proven)
			b.bounded("app/core/z.x", c.kind, "z")
			zero, found, inside := b.impact("lonely"), b.impact("f"), b.impact("z")
			wantFigure(t, "FanIn of a function with no caller", zero.FanIn, c.zero)
			wantFigure(t, "Reach of it", zero.Reach, c.zero)
			wantFigure(t, "FanOut of it, in a file with no boundary", zero.FanOut, exact(0, 0))
			wantFigure(t, "FanIn of one with a caller", found.FanIn, c.found)
			wantFigure(t, "FanOut of a function in the file", inside.FanOut, c.zero)
			if got := causesOf(t, zero.Gaps); !slices.Equal(got, c.causes) {
				t.Errorf("causes %q, want %q", got, c.causes)
			}
		})
	}

	b := newImpactGraph(t)
	b.file("app/core/f.x", "types", "lonely")
	b.bounded("web/z.y", "reflect")
	b.sym("web/z.y", "y", "func", "z")
	if got := b.impact("lonely"); got.FanIn != exact(0, 0) || len(got.Gaps) != 0 {
		t.Errorf("a boundary in another language: %+v with gaps %+v, want a known zero and none", got.FanIn, got.Gaps)
	}
}
