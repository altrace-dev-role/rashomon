package index

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/figure"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/gopg"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/pylite"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/treesit"
)

// impactOf is engine.Impact within its default bound, over what uses say.
func impactOf(t *testing.T, s *graph.Store, h graph.Header, rev graph.Rev, name string, uses []lang.Uses) engine.Blast {
	t.Helper()
	b, err := engine.Impact(s, h, rev, name, engine.ImpactOptions{Uses: uses,
		Bound: engine.Bound{Depth: engine.ReachDepth, Nodes: engine.ReachNodes}})
	if err != nil {
		t.Fatalf("Impact(%q): %v", name, err)
	}
	return b
}

// TestImpact_OverWhatTheWiredReadersWrite (PF-PL7, PF-PL11): over an index
// Build wrote, a count is known where the language's reader states it reads
// that kind of use, and unknown where it states none: a Go function's
// callers are known in both counts, a Go type's uses are not, and a Python
// function's callers are known and never proven. An edit of the one
// caller's file leaves the count unknown.
func TestImpact_OverWhatTheWiredReadersWrite(t *testing.T) {
	root := shapes(t)
	r, err := Build(root, "c1", Config{Units: []Unit{{Path: ".", Lang: gopg.Lang}, {Path: "py", ModRoot: "py", Modules: []string{"app"}, Lang: pylite.Lang}}})
	if err != nil {
		t.Fatal(err)
	}
	rev, uses := graph.RevCommit("c1"), Wire().Uses()
	both := func(proven, inclusive int) figure.Figure {
		return figure.Figure{Proven: proven, Inclusive: inclusive, ProvenKnown: true, InclusiveKnown: true}
	}
	named := both(1, 1)
	named.Truncated = true
	for _, c := range []struct {
		name                 string
		fanIn, fanOut, reach figure.Figure
	}{
		{"shape.Sum", both(1, 1), both(1, 2), both(1, 1)},
		{"Square.Area", both(0, 1), both(0, 0), both(0, 2)},
		{"app.Run", both(0, 0), both(1, 1), both(0, 0)},
		{"Holder", figure.Figure{}, both(0, 0), figure.Figure{}},
		{"shape.Shape", named, both(0, 0), named},
		{"app.run", figure.Figure{InclusiveKnown: true}, figure.Figure{InclusiveKnown: true}, figure.Figure{InclusiveKnown: true}},
	} {
		b := impactOf(t, r.Store, r.Header, rev, c.name, uses)
		if b.FanIn != c.fanIn || b.FanOut != c.fanOut || b.Reach != c.reach {
			t.Errorf("%s: FanIn %+v FanOut %+v Reach %+v\nwant  FanIn %+v FanOut %+v Reach %+v", c.name, b.FanIn, b.FanOut, b.Reach, c.fanIn, c.fanOut, c.reach)
		}
	}

	src, err := os.ReadFile(filepath.Join(root, "app", "app.go"))
	if err != nil {
		t.Fatal(err)
	}
	recs, err := gopg.Resolver{}.Overlay("app/app.go", append(src, "\nfunc Late() {}\n"...), rev, 1)
	if err != nil {
		t.Fatal(err)
	}
	edited := graph.RevOverlay("c1", 1)
	r.Store.ApplyOverlay("file:app/app.go", src, recs, edited, gopg.Resolver{}.OverlayCarried())
	b := impactOf(t, r.Store, r.Header, edited, "shape.Sum", uses)
	if b.FanIn != (figure.Figure{}) || len(b.Direct) != 1 || !b.Direct[0].Stale ||
		len(b.Gaps) != 2 || b.Gaps[0].Pred != graph.Calls || b.Gaps[1].Pred != graph.MayCall || b.Gaps[0].Why != engine.Edited || b.Gaps[1].Why != engine.Edited {
		t.Errorf("with the caller's file edited: FanIn %+v Direct %+v Gaps %+v", b.FanIn, b.Direct, b.Gaps)
	}
	// Sum is in a file no edit touched: its one proven call stands, and
	// what it may call rests on every Go file (PF-PL6).
	if want := (figure.Figure{Proven: 1, ProvenKnown: true}); b.FanOut != want {
		t.Errorf("with another file edited: FanOut %+v, want %+v", b.FanOut, want)
	}
}

// TestImpact_EveryReaderStatesItsUses: each extractor a wired reader writes
// a file's node under at the index is one the registry states the uses of,
// or every count of its language would read unknown and none would say why;
// and each statement names its language and the endings its resolver claims.
func TestImpact_EveryReaderStatesItsUses(t *testing.T) {
	r, err := Build(shapes(t), "c1", Config{Units: []Unit{{Path: ".", Lang: gopg.Lang}, {Path: "py", ModRoot: "py", Lang: pylite.Lang}}})
	if err != nil {
		t.Fatal(err)
	}
	stated := map[string]bool{}
	reg := Wire()
	for _, u := range reg.Uses() {
		stated[u.Extractor] = true
		if u.Lang == "" || len(u.Suffixes) == 0 {
			t.Errorf("%q states language %q and endings %q; want both, or a language whose every file is refused has no gap", u.Extractor, u.Lang, u.Suffixes)
		}
		for _, s := range u.Suffixes {
			if by, ok := reg.For("", "x"+s); !ok || by.Lang() != u.Lang {
				t.Errorf("%q states %q as an ending of %q, whose resolver does not claim it", u.Extractor, s, u.Lang)
			}
		}
		if u.Carried.Has(graph.MayCall) && !u.Whole.Has(graph.MayCall) {
			t.Errorf("%q writes possible calls and does not say they rest on every file", u.Extractor)
		}
	}
	seen := map[string]bool{}
	for _, n := range r.Store.Nodes(graph.RevCommit("c1")) {
		if n.Kind == "file" {
			seen[n.Prov.Extractor] = true
			if !stated[n.Prov.Extractor] {
				t.Errorf("%s is read by %q, which states no uses", n.ID, n.Prov.Extractor)
			}
		}
	}
	if len(seen) != 2 {
		t.Errorf("the premise: two readers wrote files, got %v", seen)
	}
}

// TestImpact_AcrossTheWorkspace (AC-M6.3, PF-PL7): the callers a route has
// in another repository are among what a change to it reaches, under that
// repository's name; where that repository's index is not read, their
// number is not known. A reader of names alone counts a function's own
// callers and proves none of them.
func TestImpact_AcrossTheWorkspace(t *testing.T) {
	uses := treesit.Resolver{Of: "ts"}.Uses()
	const route = "POST:/v1/login"
	rev := graph.RevCommit("a1")
	for _, c := range []struct {
		name  string
		save  bool
		fanIn figure.Figure
		repos []string
		gaps  []engine.Gap
	}{
		{"the caller's index is read", true, figure.Figure{Inclusive: 2, InclusiveKnown: true}, []string{webRID}, nil},
		{"it is not", false, figure.Figure{Inclusive: 1, InclusiveKnown: true, Truncated: true}, nil,
			[]engine.Gap{{Pred: graph.Consumes, Why: engine.Apart, Files: 1, Named: []string{"../web"}}}},
	} {
		dir := twoRepos(t, declaring(compAPI))
		api := readTS(t, dir, "api", "a1", "svc/routes.ts", apiTS)
		if c.save {
			saved(t, dir, "web", webRID, webCommit, readTS(t, dir, "web", webCommit, "app/client.ts", webTS))
		}
		left, err := joinWorkspace(api, filepath.Join(dir, "api"), apiRID, rev)
		if err != nil {
			t.Fatal(err)
		}
		h := graph.Header{LeftOut: len(left), LeftOutDirs: left}
		b := impactOf(t, api, h, rev, route, uses)
		if b.FanIn != c.fanIn || !slices.Equal(b.Repos, c.repos) {
			t.Errorf("%s: FanIn %+v in %v, want %+v in %v", c.name, b.FanIn, b.Repos, c.fanIn, c.repos)
		}
		if !slices.EqualFunc(b.Gaps, c.gaps, func(a, b engine.Gap) bool {
			return a.Pred == b.Pred && a.Why == b.Why && a.Files == b.Files && slices.Equal(a.Named, b.Named)
		}) {
			t.Errorf("%s: Gaps %+v, want %+v", c.name, b.Gaps, c.gaps)
		}
		if b := impactOf(t, api, h, rev, "routes.login", uses); b.FanIn != (figure.Figure{InclusiveKnown: true}) {
			t.Errorf("%s: FanIn of the handler %+v, want no call read and none proven", c.name, b.FanIn)
		}
	}
}
