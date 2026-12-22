package brief

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// TestGI1b_TheTestsLineNamesTheInferredCommandAndItsFile: with no spec test
// gate and no index, the tests line quotes the command gateinfer read,
// names the file, the CI's before a manifest's, by its base name where the
// path leaves the command no room (CUTCMD1), and says the Stop requires it
// (REQLINE1), within the line's width, and its source is the file's whole
// path. The width check leaves out a fact's Next, which Render prints whole
// and which opens with this binary's path (withoutNext); the rendered brief
// holds the tests line itself, uncut. Controls: a spec's
// test gate at any trust wins, and a project with nothing to infer keeps
// today's line (BR1o holds the index's count, which prints only where
// nothing is inferred). Break: leave testsFact's fallback unwired.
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
		{"control: nothing to infer", map[string]string{"main.go": "package main\n"}, false, "no spec check; no test runner in the index yet", ""},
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
			lines := strings.Split(Render(withoutNext(b)), "\n")
			for _, l := range lines {
				if utf8.RuneCountInString(l) > Width {
					t.Errorf("line over %d columns: %q", Width, l)
				}
			}
			// A line cut at Width is exactly Width long and ends in "...", so
			// the check above cannot see a cut text line; this one does.
			if own := "  " + KindTests + ": " + f.Text; !slices.Contains(lines, own) {
				t.Errorf("the rendered brief does not hold the tests line whole: %q", own)
			}
		})
	}
}
