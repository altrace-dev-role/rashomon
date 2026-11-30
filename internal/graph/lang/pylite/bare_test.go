package pylite

import (
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
)

var _ lang.BareRoot = Resolver{}

// TestBRIEFBARE_BareAnswersAsBareDoes: Bare, given the names of the files at
// the root alone, answers as bare does given every file of the repository,
// on each kind of root row 4 decides: no manifest, a Makefile alone, a
// manifest below the root only, a Python manifest or fallback at the root, a
// build manifest of a language the index does not read at the root, and a
// manifest of another language the index reads at the root or below it. So
// the session brief and the index read one rule (BRIEF-BARE).
func TestBRIEFBARE_BareAnswersAsBareDoes(t *testing.T) {
	for _, c := range []struct {
		name   string
		files  []string
		others []string
		want   bool
	}{
		{"no manifest", []string{"app.py", "pkg/mod.py"}, nil, true},
		{"a Makefile alone", []string{"Makefile", "app.py"}, nil, true},
		{"a manifest below the root only", []string{"app.py", "sub/pyproject.toml", "sub/x.py"}, nil, true},
		{"pyproject.toml at the root", []string{"pyproject.toml", "app.py"}, nil, false},
		{"setup.cfg at the root", []string{"setup.cfg", "app.py"}, nil, false},
		{"a fallback at the root", []string{"requirements.txt", "app.py"}, nil, false},
		{"package.json at the root", []string{"package.json", "app.py"}, nil, false},
		{"pubspec.yaml at the root", []string{"pubspec.yaml", "app.py"}, nil, false},
		{"another read language's manifest at the root", []string{"go.mod", "app.py"}, []string{"."}, false},
		{"another read language's manifest below", []string{"app.py", "svc/go.mod"}, []string{"svc"}, true},
	} {
		var names []string
		for _, f := range c.files {
			if !strings.Contains(f, "/") {
				names = append(names, f)
			}
		}
		r := Resolver{}
		if got := r.bare(c.files, c.others); got != c.want {
			t.Errorf("%s: bare %v, want %v", c.name, got, c.want)
		}
		if got := r.Bare(names, slices.Contains(c.others, ".")); got != c.want {
			t.Errorf("%s: Bare %v, want %v, as bare answers", c.name, got, c.want)
		}
	}
}
