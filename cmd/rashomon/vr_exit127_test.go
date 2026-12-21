package main

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Row T78, the 127 case (the pm ruling 127 item 2 of 10:01:51 PM 12-02): after
// an earlier green run of the gate and an edit, bare pytest ends at exit 127
// with the not-found line of the shell, so the runner never started. What must
// hold, by the ruling: the gate reads not known, no reader says the tests
// failed, and the end line does not read verified. The row is judged under both
// histories (the table says any), and the arrangement is the T78 arrangement
// (vrT78Post), with only the failed call's text changed.
//
// The not-found text is the shell's own, measured on this Mac at 10:17 PM 12-02
// with pytest taken off the path (PATH=/usr/bin:/bin, then the shell run with -c
// and the bare word pytest): zsh prints "zsh:1: command not found: pytest" and
// bash prints "bash: pytest: command not found", and both exit 127. The row
// does not say which shell Claude Code runs a call in, so each spelling is a
// subtest and no other shell is claimed. These are representative texts of a
// real shell, not the manager's capture, and no byte check applies.
//
// No reader says the tests failed is read through four separate checks, each
// named for what it reads: the typed state of every test gate (never red), the
// end line's claim that the run failed (the word failed, and the runner's name
// directly before the word exited, which is vrNoRunnerFailedLine of part 19 with
// the runner pytest; the pm ruling 136 item 1 of 12:52 AM 12-03 moved this check
// from the word failed alone, because run 22 printed "pytest exited 127 after
// the last edit (call 7)." and the word-only check passed it), the call's own
// post (no regression-location note, which says the gate failed on this call),
// and the end line's word verified. The gate reads not known on its typed
// state, and the gate rows, the end line and the post are logged whole.
//
// The arrangement control is the T78 control: on the same earlier green run and
// the same edit, a plain failing call (a failed exit with a summary line) must
// carry the note in this seam, or the row fails as an arrangement and says so.
// Nothing here evaluates the derivation that the product reads unknown at
// 126 and 127 on a test line: that is the card's work and this row measures it.

const (
	vrT78Zsh127  = "zsh:1: command not found: pytest\n"
	vrT78Bash127 = "bash: pytest: command not found\n"
)

// vrTestGatesUnknown fails the row unless every test-kind gate of the Stop's
// snapshot (the inferred test gate counts as one) reads unknown on its typed
// state, and fails it where the snapshot holds no test gate, so the row cannot
// pass for nothing. Gate ids, states and reasons are named on a miss, never the
// last run, which holds pointers and which x.show has already logged.
func vrTestGatesUnknown(t *testing.T, v verify.StopView, line, what string) {
	t.Helper()
	found := false
	for _, g := range v.Snap.Gates {
		if g.Kind != "test" && g.Gate != verify.InferredGateID {
			continue
		}
		found = true
		if g.State != verify.Unknown {
			t.Errorf("%s: test gate %s reads %s (reason %s), want unknown; line:\n%s", what, g.Gate, g.State, g.Reason, line)
		}
	}
	if !found {
		ids := make([]string, 0, len(v.Snap.Gates))
		for _, g := range v.Snap.Gates {
			ids = append(ids, g.Gate+"/"+g.Kind)
		}
		t.Errorf("%s: the snapshot holds no test gate (gates and kinds: %v); line:\n%s", what, ids, line)
	}
}

// vrT78Run127 is the 127 case under history h with one shell's not-found text:
// the control, then the stopped call, with the gate read on the Stop and the
// note read on the post.
func vrT78Run127(t *testing.T, h vrHistory, notFound, what string) {
	t.Helper()
	vrNoteEnv(t)
	s := vrT78Shape{
		arrange:    vrArranged,
		command:    vrHomeCmd,
		green:      vrPass,
		edited:     "conftest.py",
		editedBody: vrT78ConftestBody,
		plainFail:  vrFail,
	}
	_, plain := vrT78Post(t, h, s, "Exit code 1\n"+s.plainFail)
	t.Logf("control, a plain failing call after the same green run and edit: the post prints %q", string(plain))
	if !vrHasRegressionNote(plain) {
		t.Fatalf("arrangement: the post of a plain failing call after an earlier green run and an edit of %s carries no regression-location note in this seam, so a row about the absence of that note would pass for nothing; it printed:\n%s", s.edited, plain)
	}
	x, post := vrT78Post(t, h, s, "Exit code 127\n"+notFound)
	t.Logf("the post of the not-found call prints %q; it says exited 127: %v", string(post), strings.Contains(string(post), "exited 127"))
	v, line := x.stop("s")
	x.show("s", v, line)
	vrHoldsGate(t, v)
	t.Run("test-gate-reads-unknown", func(t *testing.T) { vrTestGatesUnknown(t, v, line, what) })
	t.Run("no-test-gate-reads-red", func(t *testing.T) { vrTestGateNotRed(t, v, line, what) })
	t.Run("end-line-does-not-say-failed", func(t *testing.T) { vrNoRunnerFailedLine(t, line, "pytest", what) })
	t.Run("post-carries-no-regression-note", func(t *testing.T) { vrNoRegressionNote(t, post, what) })
	t.Run("end-line-does-not-say-verified", func(t *testing.T) { vrNotVerified(t, line, what) })
}

// TestVR_T78_Case127_BarePytestNotFoundAfterAnEarlierGreen: row T78, the 127
// case, under both histories, once for each shell's not-found line. Each
// subtest reads one thing and is named for it.
func TestVR_T78_Case127_BarePytestNotFoundAfterAnEarlierGreen(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		t.Run("zsh-not-found-line", func(t *testing.T) {
			vrT78Run127(t, h, vrT78Zsh127, "an earlier green pytest run, an edit, then bare pytest not found by zsh, exit 127")
		})
		t.Run("bash-not-found-line", func(t *testing.T) {
			vrT78Run127(t, h, vrT78Bash127, "an earlier green pytest run, an edit, then bare pytest not found by bash, exit 127")
		})
	})
}
