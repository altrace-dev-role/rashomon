package recap

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestT85u_RedLeadsByKindAndNamesTheOtherFailedChecks: the red row leads with
// the red turn gate of the best kind, tests first, never the id that sorts
// first, and names the other failed checks of the turn's projects after it,
// each by its exit and its call (rulings 137, 146 and 149, row T85). In each
// view the build's id sorts before the test's, so the first red by id would
// lead with the build. The list takes the fit loop's k: named where there are
// at most k others, else counted; a line still past the room prints whole
// (D86). Break: lead with the first red by id (t.first), or drop the list.
func TestT85u_RedLeadsByKindAndNamesTheOtherFailedChecks(t *testing.T) {
	goRed := gateAt("go:test", "test", verify.Red, verify.FailedExit, 7, exitCode(1))
	cargoRed := gateAt("cargo:build", "build", verify.Red, verify.FailedExit, 8, exitCode(101))
	ruffRed := gateAt("ruff:check", "lint", verify.Red, verify.FailedExit, 9, exitCode(1))
	notRequired := cargoRed
	notRequired.Required = false
	earlier := gateAt("cargo:build", "build", verify.Red, verify.FailedExit, 3, exitCode(101))
	cargoStale := gateAt("cargo:build", "build", verify.Stale, verify.WritesAfterGreen, 3, nil)
	pytestOutput := fromOutputRun(gateAt("pytest:test", "test", verify.Red, verify.FailedOutput, 8, nil))

	for _, c := range []struct {
		name string
		v    verify.StopView
		want string
	}{
		{"the test leads, the build follows, the line past the room prints whole",
			viewOf(verify.RowRed, wrote, cargoRed, goRed),
			"2 files edited; go exited 1 after the last edit (call 7); also cargo exited 101 (call 8)"},
		{"a failed check that is not required is named",
			viewOf(verify.RowRed, wrote, notRequired, goRed),
			"2 files edited; go exited 1 after the last edit (call 7); also cargo exited 101 (call 8)"},
		{"a failed check before the last edit is named by its call alone",
			viewOf(verify.RowRed, wrote, earlier, goRed),
			"2 files edited; go exited 1 after the last edit (call 7); also cargo exited 101 (call 3)"},
		{"one other inside the room, named",
			viewOf(verify.RowRed, noWrite, cargoRed, goRed),
			"go exited 1 in this turn (call 7); also cargo exited 101 (call 8)"},
		{"two others past the room at k 2, counted at k 1",
			viewOf(verify.RowRed, noWrite, cargoRed, goRed, ruffRed),
			"go exited 1 in this turn (call 7); also 2 more failed checks"},
		{"an other read from its output failed",
			viewOf(verify.RowRed, wrote, goRed, pytestOutput),
			"2 files edited; go exited 1 after the last edit (call 7); also pytest failed (call 8)"},
		{"control: a stale build is not a failed check",
			viewOf(verify.RowRed, wrote, cargoStale, goRed),
			"2 files edited; go exited 1 after the last edit (call 7)"},
		{"control: one failed check alone",
			viewOf(verify.RowRed, wrote, goRed),
			"2 files edited; go exited 1 after the last edit (call 7)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := fitted(c.v, prefix); got != c.want {
				t.Errorf("fitted = %q\nwant     %q", got, c.want)
			}
		})
	}

	t.Run("two others named at k 3", func(t *testing.T) {
		const want = "go exited 1 in this turn (call 7); also cargo exited 101 (call 8) and ruff exited 1 (call 9)"
		if got := sentence(viewOf(verify.RowRed, noWrite, cargoRed, goRed, ruffRed), maxGateNames, false); got != want {
			t.Errorf("sentence = %q\nwant       %q", got, want)
		}
	})

	t.Run("the owed blocks put the same lead first", func(t *testing.T) {
		if got := leadGate(viewOf(verify.RowRed, wrote, cargoRed, goRed)); got != "go:test" {
			t.Errorf("leadGate = %q, want go:test", got)
		}
	})

	t.Run("a failed check the owed lines name is not named twice", func(t *testing.T) {
		v := viewOf(verify.RowRed, wrote, cargoRed, goRed)
		v.Snap.ProjectRoot = "/work/a"
		v.Owed = []verify.OwedGate{{Gate: "cargo:build", Root: "/work/b", Files: []string{"/work/b/main.rs"}}}
		if !owedPrints(v) {
			t.Fatalf("arrangement: the owed lines do not print for %+v", v.Owed)
		}
		const want = "2 files edited; go exited 1 after the last edit (call 7)"
		if got := fitted(v, prefix); got != want {
			t.Errorf("fitted = %q\nwant     %q", got, want)
		}
	})
}

// TestT85u_CountFormPrintsWholePastTheRoom: ruling 146's example shape, a
// failed type check after the last edit with a failed make target, lint and
// scan after it, prints the count form whole on the value line (ruling 149
// item 2): naming the three is 153 columns with the prefix, the count form 97,
// and the short form changes no word of the list. Break: name the others past
// k, or drop the line to a form that names no other failed check.
func TestT85u_CountFormPrintsWholePastTheRoom(t *testing.T) {
	turn := verify.TurnCounts{Writes: 1, PathsWritten: 1, GateRuns: 4, LastWriteSeq: 1}
	v := viewOf(verify.RowRed, turn,
		gateAt("make:deploy", "build", verify.Red, verify.FailedExit, 6, exitCode(2)),
		gateAt("mypy:check", "typecheck", verify.Red, verify.FailedExit, 3, exitCode(1)),
		gateAt("ruff:check", "lint", verify.Red, verify.FailedExit, 2, exitCode(1)),
		gateAt("semgrep:scan", "scan", verify.Red, verify.FailedExit, 4, exitCode(1)))

	t.Run("named at k 3", func(t *testing.T) {
		const want = "1 file edited; mypy exited 1 after the last edit (call 3); also make exited 2 (call 6), ruff exited 1 (call 2) and semgrep exited 1 (call 4)"
		if got := sentence(v, maxGateNames, false); got != want {
			t.Errorf("sentence = %q\nwant       %q", got, want)
		}
	})
	t.Run("the value line prints the count form", func(t *testing.T) {
		want := prefix + "1 file edited; mypy exited 1 after the last edit (call 3); also 3 more failed checks.\n"
		if got := ValueLine(v, Impact{}, "s", false); !strings.HasPrefix(got, want) {
			t.Errorf("ValueLine = %q\nwant a first line %q", got, want)
		}
	})
}
