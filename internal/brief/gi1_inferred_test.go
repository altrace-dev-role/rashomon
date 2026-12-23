package brief

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// TestGI1b_TheTestsLineReadsTheCallersRegistry: the rules that find a test
// command by the names of a project's files are those of the registry Build
// is given, so a registry with none infers nothing from a root whose only
// sign is a test file, and the wired one names its command. Break: have
// testsFact wire a registry of its own.
func TestGI1b_TheTestsLineReadsTheCallersRegistry(t *testing.T) {
	root := project(t, map[string]string{"test_app.py": "def test_x(): pass\n"})
	if f := fact(t, Build(root, "", Pointer{}, nil, index.Wire()), KindTests); !strings.HasPrefix(f.Text, `"python3 -m pytest"`) {
		t.Errorf("the premise: the wired registry's tests line is %q", f.Text)
	}
	if f := fact(t, Build(root, "", Pointer{}, nil, &lang.Registry{}), KindTests); f.Text != "no spec gate; no test runner in the index yet" {
		t.Errorf("an empty registry's tests line is %q", f.Text)
	}
}

// TestGI1b_TheTestsLineNamesTheInferredCommandAndItsFile: with no spec test
// gate and no index, the tests line quotes the command gateinfer read,
// names the file, the CI's before a manifest's, by its base name where the
// path leaves the command no room (CUTCMD1), and says the Stop requires it
// (REQLINE1), within the line's width, and its source is the file's whole
// path. Controls: a spec's test gate at any trust wins, and a project with
// nothing to infer keeps today's line (BR1o holds the index's count, which
// prints only where nothing is inferred). Break: leave testsFact's fallback
// unwired.
func TestGI1b_TheTestsLineNamesTheInferredCommandAndItsFile(t *testing.T) {
	const workflow = "jobs:\n  test:\n    steps:\n      - run: go test -race ./...\n"
	for _, c := range []struct {
		name    string
		files   map[string]string
		untrust bool
		want    string
		source  string
	}{
		{"go.mod alone", map[string]string{"go.mod": "module m\n"}, false, `"go test ./..." (inferred from go.mod; required)`, "go.mod"},
		{"CI first", map[string]string{"go.mod": "module m\n", ".github/workflows/ci.yml": workflow}, false,
			`"go test -race ./..." (inferred from ci.yml; required)`, ".github/workflows/ci.yml"},
		{"control: an untrusted spec gate wins", map[string]string{"go.mod": "module m\n"}, true, `"go test ./..." (spec, untrusted)`, ""},
		{"control: nothing to infer", map[string]string{"main.go": "package main\n"}, false, "no spec gate; no test runner in the index yet", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := project(t, c.files)
			var sp *spec.Compiled
			if c.untrust {
				sp = specAt(root, spec.Untrusted, "go", "test", "./...")
			}
			b := Build(root, "", Pointer{}, sp, index.Wire())
			f := fact(t, b, KindTests)
			if f.Text != c.want {
				t.Errorf("tests %q, want %q", f.Text, c.want)
			}
			if c.source != "" && f.Source != filepath.Join(root, filepath.FromSlash(c.source)) {
				t.Errorf("source %q, want the file it was read from", f.Source)
			}
			for _, l := range strings.Split(Render(b), "\n") {
				if utf8.RuneCountInString(l) > Width {
					t.Errorf("line over %d columns: %q", Width, l)
				}
			}
		})
	}
}
