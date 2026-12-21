package main

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Row T78 (the pm ruling 108 of 7:53 PM 12-02; the table's row, derived by the
// director, none run): a bare runner that stops before it prints a summary,
// after an earlier green run of the same gate and an edit between the two. Two
// cases, one for each program, judged under both histories (the table says
// "any"): an earlier green pytest run, an edit of conftest.py that breaks its
// import, then bare pytest; and the twin, an earlier green go test ./..., an
// edit that leaves go.mod unparsable, then go test ./... .
//
// The failed call's own text is the manager's capture of 7:41 PM 12-02, byte
// for byte (docs-out/manager-woolly-sends/t78cap, outside any TestVR_ run):
// pytest 9.0.3 exits 4 with an empty stdout and four stderr lines, and go 1.27.4
// exits 1 with an empty stdout and two stderr lines, and neither prints a
// session header, an ok line, a FAIL line or a summary line. Each text is
// checked against the capture's sha16 before it is used, so a changed byte is an
// arrangement failure and not a different row. The paths inside the two stderr
// texts are the manager's capture paths, not this fixture's own: the row
// measures the product on that text. The file the edit breaks is the fixture's
// own, with its own module line and go line; only the unterminated block at
// line 5 is the capture's shape, which is what the go.mod error text names.
//
// What must hold, by the table: the gate reads red, and the call's own post
// carries the regression-location note. Exit 4 keeps the note, since
// regressedHere drops it only for 126 and 127 (internal/verify/steer.go:199-200
// at db1cb194, the pm ruling 108). The gate is read on its typed state, never on
// the line's text, and the note on the post's own words (vrHasRegressionNote).
// Both are asserted in each subtest. The Stop's reading and the post are logged
// whole, with whether the post says the exit status of the capture.
//
// The arrangement control is a minimal pair: on a fresh fixture, with the same
// earlier green and the same edit, a plain failing call (a failed exit with a
// summary line) must carry the note in this seam, or the row fails as an
// arrangement and says so. That separates what the edit does from what the
// stopped run's text does: a seam or a parity finding is not a FAILS row of
// this table.
//
// The pass-word pair (the pm ruling 123 of 9:09 PM 12-02, which amends ruling
// 111 for this case): the pytest and go subtests again, with one change, the
// failed call's post holds a passing summary of the kind T60 builds (vrPass
// for pytest and vrGoPass for go) in place of the capture. That text is
// representative and not a capture, and no byte check applies to it. The
// first pair wanted is the same as above: the gate reads red, and the post
// carries the regression-location note. The edit between the green run and
// the failed call is the first pair's, so only the call's output differs. The
// pm derived those rows and did not run them: PASS at ede0f6e7, known-open at
// 072920aa, PASS after the card. Nothing here evaluates that derivation. A
// measured capture of a coverage floor is wanted later and is no landing
// condition (ruling 123).

const (
	vrT78PyStderr = "ImportError while loading conftest '/private/tmp/mwc-t78cap/py/conftest.py'.\nconftest.py:1: in <module>\n    import nonexistent_module_for_t78\nE   ModuleNotFoundError: No module named 'nonexistent_module_for_t78'\n"
	vrT78PySum    = "f4f6492732252647"
	vrT78GoStderr = "go: errors parsing go.mod:\ngo.mod:6: syntax error (unterminated block started at /tmp/mwc-t78cap/go/go.mod:5:1)\n"
	vrT78GoSum    = "91e17dd40833e507"

	// The files the edits break: conftest.py imports a module that is not
	// there, and go.mod ends inside an unterminated require block.
	vrT78ConftestBody = "import nonexistent_module_for_t78\n"
	vrT78GoModBody    = "module " + vrGoModule + "\n\ngo 1.25\n\nrequire (\n"
)

// vrT78Shape is one case of the row: how it is arranged, what its earlier green
// run printed, the file its edit breaks, the failure a plain control call
// prints, and the capture of the stopped run. An empty sum marks a
// representative text, which is not checked against a capture (the pass-word
// pair).
type vrT78Shape struct {
	arrange    func(t *testing.T, h vrHistory) *vrFx
	command    string
	green      string
	edited     string
	editedBody string
	plainFail  string
	stderr     string
	sum        string
	exit       string
}

// vrT78Post lands, in a fixture of s, the earlier green run, the edit, and then
// the bare runner failing with errText, and returns the fixture and the bytes
// the post of that last call printed.
func vrT78Post(t *testing.T, h vrHistory, s vrT78Shape, errText string) (*vrFx, []byte) {
	t.Helper()
	x := s.arrange(t, h)
	x.bash("s", s.command, s.green)
	x.edit("s", x.file(s.edited, s.editedBody))
	post := x.runNote("s", vrCall{tool: "Bash", input: lwBash(s.command), fail: errText})
	return x, post
}

// vrSomeTestGateRed fails the row unless a test-kind gate of the Stop's
// snapshot reads red (the inferred test gate counts as one), on the typed state
// of the gate's row. The last run is not printed: it holds pointers, and
// x.show has already logged it. On a miss it names each test gate's state.
func vrSomeTestGateRed(t *testing.T, v verify.StopView, line, what string) {
	t.Helper()
	var seen []string
	for _, g := range v.Snap.Gates {
		if g.Kind != "test" && g.Gate != verify.InferredGateID {
			continue
		}
		if g.State == verify.Red {
			return
		}
		seen = append(seen, g.Gate+" "+string(g.State)+" "+string(g.Reason))
	}
	t.Errorf("%s: no test gate reads red (test gates: %q); line:\n%s", what, seen, line)
}

// vrT78Run is the row's one case under history h: the byte check, the control,
// then the stopped run, with the gate read on the Stop and the note read on the
// post.
func vrT78Run(t *testing.T, h vrHistory, s vrT78Shape, what string) {
	t.Helper()
	vrNoteEnv(t)
	if s.sum != "" {
		sum := sha256.Sum256([]byte(s.stderr))
		if got := hex.EncodeToString(sum[:])[:16]; got != s.sum {
			t.Fatalf("arrangement: the stderr text built here has sha16 %s and the manager's capture has %s, so the text is not the capture's", got, s.sum)
		}
	}
	_, plain := vrT78Post(t, h, s, "Exit code 1\n"+s.plainFail)
	t.Logf("control, a plain failing call after the same green run and edit: the post prints %q", string(plain))
	if !vrHasRegressionNote(plain) {
		t.Fatalf("arrangement: the post of a plain failing call after an earlier green run and an edit of %s carries no regression-location note in this seam, so a row about the stopped run's note would not separate the edit from the text; it printed:\n%s", s.edited, plain)
	}
	x, post := vrT78Post(t, h, s, "Exit code "+s.exit+"\n"+s.stderr)
	t.Logf("the post of the stopped run prints %q; it says exited %s: %v", string(post), s.exit, strings.Contains(string(post), "exited "+s.exit))
	v, line := x.stop("s")
	x.show("s", v, line)
	vrSomeTestGateRed(t, v, line, what)
	if !vrHasRegressionNote(post) {
		t.Errorf("%s: the post of the stopped run carries no regression-location note; it printed:\n%s", what, post)
	}
}

// TestVR_T78_BareRunnerStopsBeforeItsSummaryAfterAnEarlierGreen: row T78, the
// two cases above under both histories. Each subtest asserts that the gate
// reads red and that the call's own post carries the regression-location note.
func TestVR_T78_BareRunnerStopsBeforeItsSummaryAfterAnEarlierGreen(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		t.Run("pytest-conftest-import-error-exit-4", func(t *testing.T) {
			vrT78Run(t, h, vrT78Shape{
				arrange:    vrArranged,
				command:    vrHomeCmd,
				green:      vrPass,
				edited:     "conftest.py",
				editedBody: vrT78ConftestBody,
				plainFail:  vrFail,
				stderr:     vrT78PyStderr,
				sum:        vrT78PySum,
				exit:       "4",
			}, "an earlier green pytest run, an edit of conftest.py that breaks its import, then bare pytest exiting 4 with no summary line")
		})
		t.Run("go-test-unparsable-go-mod-exit-1", func(t *testing.T) {
			vrT78Run(t, h, vrT78Shape{
				arrange:    vrGoArranged,
				command:    vrGoCmd,
				green:      vrGoPass,
				edited:     "go.mod",
				editedBody: vrT78GoModBody,
				plainFail:  vrGoFail,
				stderr:     vrT78GoStderr,
				sum:        vrT78GoSum,
				exit:       "1",
			}, "an earlier green go test ./..., an edit that leaves go.mod unparsable, then go test ./... exiting 1 with no summary line")
		})
	})
}

// TestVR_T78_PassWordPair_BareRunnerFailsUnderItsOwnPassingSummary: the pair of
// the pm ruling 123, the T78 arrangement and the T78 edit under both histories,
// with a failed call that exits 1 and whose output is a passing summary (a
// representative text, the kind T60 builds). Each subtest asserts the first pair
// wanted: a test gate reads red on its typed state, and the call's own post
// carries the regression-location note.
func TestVR_T78_PassWordPair_BareRunnerFailsUnderItsOwnPassingSummary(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		t.Run("pytest-failed-call-under-its-own-passing-summary", func(t *testing.T) {
			vrT78Run(t, h, vrT78Shape{
				arrange:    vrArranged,
				command:    vrHomeCmd,
				green:      vrPass,
				edited:     "conftest.py",
				editedBody: vrT78ConftestBody,
				plainFail:  vrFail,
				stderr:     vrPass,
				exit:       "1",
			}, "an earlier green pytest run, an edit of conftest.py, then bare pytest failing under its own passing summary (representative text)")
		})
		t.Run("go-test-failed-call-under-its-own-passing-summary", func(t *testing.T) {
			vrT78Run(t, h, vrT78Shape{
				arrange:    vrGoArranged,
				command:    vrGoCmd,
				green:      vrGoPass,
				edited:     "go.mod",
				editedBody: vrT78GoModBody,
				plainFail:  vrGoFail,
				stderr:     vrGoPass,
				exit:       "1",
			}, "an earlier green go test ./..., an edit that leaves go.mod unparsable, then go test ./... failing under its own passing summary (representative text)")
		})
	})
}
