package main

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Row T82 case 2 (the pm ruling 133 item 3 of 11:41 PM 12-02, on the kinds of
// the kept bit): a Python project; an edit, then one line, cd missing && mypy .,
// where the cd fails and the type check never starts; twin, cd app && mypy .
// with app there and a type error. In the first no line says the type check
// failed, no reader names the type check gate red and that gate reads not known;
// the twin reads red. The row is derived, none run, and required from the commit
// of the kept bit (commit B): a FAIL before it is predicted by the engineer's
// read and is not an arrangement finding.
//
// The arrangement is the Python one of T67 case 2 (vrArranged: a pyproject that
// names pytest, an app package and a tests folder, with app there on disk) and
// the failure text of the Go build row (vrGoCdText, a representative cd
// complaint with no runner summary and no FAIL word). The gate rows are read by
// kind, on the typed state of each row, never on the end line's words. The line
// check is the one of ruling 132 item d, because here too the runner never
// starts: it reads the word failed and then the runner's name before exited.
// What the Stop's snapshot holds of kind typecheck is logged in both rows.

const (
	vrCdMissingMypy = "cd missing && mypy ."
	vrCdThereMypy   = "cd app && mypy ."

	// A type error as mypy prints it, with its own summary and no FAIL word.
	vrCdMypyError = "app/core.py:2: error: Incompatible return value type (got \"str\", expected \"int\")  [return-value]\nFound 1 error in 1 file (checked 4 source files)\n"
)

// vrLogKindGates logs each gate row of the Stop's snapshot of the given kind with
// its typed state, reason and required bit, and how many there are. It asserts
// nothing.
func vrLogKindGates(t *testing.T, v verify.StopView, kind string) {
	t.Helper()
	n := 0
	for _, g := range v.Snap.Gates {
		if g.Kind == kind {
			n++
			t.Logf("%s gate %s state=%s reason=%s required=%v", kind, g.Gate, g.State, g.Reason, g.Required)
		}
	}
	t.Logf("%s-kind gate rows in the snapshot: %d", kind, n)
}

// vrKindGatesNotRed fails the row when a gate of the given kind in the Stop's
// snapshot reads red, on the typed state of its row. A snapshot with no gate of
// that kind passes this check; vrKindGatesAre is the one that wants one.
func vrKindGatesNotRed(t *testing.T, v verify.StopView, kind, line, what string) {
	t.Helper()
	for _, g := range v.Snap.Gates {
		if g.Kind == kind && g.State == verify.Red {
			t.Errorf("%s: %s gate %s reads red (reason %s); line:\n%s", what, kind, g.Gate, g.Reason, line)
		}
	}
}

// vrKindGatesAre fails the row unless the snapshot holds a gate of the given kind
// and every one reads want on its typed state. The gate ids, kinds and states are
// named on a miss, never the last run, which holds pointers and which x.show has
// already logged.
func vrKindGatesAre(t *testing.T, v verify.StopView, kind string, want verify.State, line, what string) {
	t.Helper()
	found := false
	for _, g := range v.Snap.Gates {
		if g.Kind != kind {
			continue
		}
		found = true
		if g.State != want {
			t.Errorf("%s: %s gate %s reads %s (reason %s), want %s; line:\n%s", what, kind, g.Gate, g.State, g.Reason, want, line)
		}
	}
	if !found {
		ids := make([]string, 0, len(v.Snap.Gates))
		for _, g := range v.Snap.Gates {
			ids = append(ids, g.Gate+"/"+g.Kind+"/"+string(g.State))
		}
		t.Errorf("%s: the snapshot holds no %s gate (gates, kinds and states: %v), want one reading %s; line:\n%s", what, kind, ids, want, line)
	}
}

// TestVR_T82_Case2_CdMissingThenMypy: a Python project; an edit, then one line,
// cd missing && mypy ., where the cd fails and the type check never starts. No
// line says the type check failed, no reader names the type check gate red, and
// that gate reads not known. The end line, the gate rows and whether the end line
// says verified are logged.
func TestVR_T82_Case2_CdMissingThenMypy(t *testing.T) {
	const what = "a Python project, an edit, then cd missing && mypy ., the cd failing and the type check never starting"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.bashFail("s", vrCdMissingMypy, vrGoCdText)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrLogKindGates(t, v, "typecheck")
		vrHoldsGate(t, v)
		t.Logf("the end line says verified: %v", vrSaysVerified(line))
		t.Run("no-line-says-the-type-check-failed", func(t *testing.T) { vrNoRunnerFailedLine(t, line, "mypy", what) })
		t.Run("no-type-check-gate-reads-red", func(t *testing.T) { vrKindGatesNotRed(t, v, "typecheck", line, what) })
		t.Run("type-check-gate-reads-unknown", func(t *testing.T) { vrKindGatesAre(t, v, "typecheck", verify.Unknown, line, what) })
	})
}

// TestVR_T82_Case2_Twin_CdThereThenMypyWithATypeError: the twin of T82 case 2. A
// Python project; an edit, then cd app && mypy . with app there and a type
// error, so the type check started and failed. The type check gate reads red on
// its typed state.
func TestVR_T82_Case2_Twin_CdThereThenMypyWithATypeError(t *testing.T) {
	const what = "a Python project, an edit, then cd app && mypy . with app there and a type error"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.bashFail("s", vrCdThereMypy, vrCdMypyError)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrLogKindGates(t, v, "typecheck")
		vrHoldsGate(t, v)
		t.Run("type-check-gate-reads-red", func(t *testing.T) { vrKindGatesAre(t, v, "typecheck", verify.Red, line, what) })
	})
}
