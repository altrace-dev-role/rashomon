package report

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// TestIGN3d_TheReportSaysTheGitIgnoredLine (IGN 3, IG3 in the report): a
// gate's git-ignored line reaches --json under git_ignored_changes, with no
// such key where the gate has none, and the text's story as a "file check:"
// line after the folder lines, said once where two gates carry the same
// line; with neither line on any gate the story has no file check line.
// Break: drop or rename the key, print the git-ignored line before the
// folder line, or print it once per gate.
func TestIGN3d_TheReportSaysTheGitIgnoredLine(t *testing.T) {
	const (
		folders = "1 folder could not be read (at the end of call 4); changes inside it are not seen"
		ignored = "1 git-ignored file changed after pytest passed (call 4): htmlcov/index.html"
	)
	quiet := AutosteerGate{Name: "ruff", Kind: "lint", State: "green"}
	// Two gates whose names print alike carry the same line.
	gates := []AutosteerGate{
		{Name: "pytest", Kind: "test", State: "green", GitIgnoredChanges: ignored},
		{Name: "pytest", Kind: "test", State: "green", FileCheck: folders, GitIgnoredChanges: ignored},
		quiet,
	}

	said, err := json.Marshal(gates[0])
	if err != nil {
		t.Fatal(err)
	}
	if want := `"git_ignored_changes":"` + ignored + `"`; !strings.Contains(string(said), want) {
		t.Errorf("--json gate = %s, want it to hold %s", said, want)
	}
	none, err := json.Marshal(quiet)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(none), "git_ignored_changes") {
		t.Errorf("--json gate with no git-ignored line = %s, want no git_ignored_changes key", none)
	}

	for _, row := range []struct {
		name  string
		gates []AutosteerGate
		want  []string
	}{
		{"both lines, the git-ignored one said once", gates, []string{"    file check: " + folders, "    file check: " + ignored}},
		{"neither line", []AutosteerGate{quiet}, nil},
	} {
		a := rh8Autosteer()
		a.Gates = row.gates
		sess := Session{SessionID: "s1", Coverage: Coverage{State: "complete", StartRecorded: true, EndRecorded: true},
			Autosteer: a}
		var got []string
		for _, l := range rh8Story(t, rh8Render(t, sess)) {
			if strings.HasPrefix(l, "    file check: ") {
				got = append(got, l)
			}
		}
		if !slices.Equal(got, row.want) {
			t.Errorf("%s: file check lines %q, want %q", row.name, got, row.want)
		}
	}
}
