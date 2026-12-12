package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// Part 9 rows T44, T51 and T52: what an earlier turn left open, seen from a
// later turn that did something else. The rows pin the three readings the pm
// ruled at 4:29:51 PM 12-02 (S5, card F2): the later line reads as its own turn
// reads, except for a failed run or a check that counts in another repository
// and has not run since an earlier turn's edit there; the stored record is
// never greener than the session.
//
// Each row runs once and reports before anything is built on it (the pm's
// order). The table's words for the session readers (the "last session" row,
// the report) are not written yet, so no row asserts them.

// TestVR_T44_EarlierTurnHomeEditsThenASiblingPass: turn 1 has three home edits
// and no run. Turn 2 is a sibling edit and the sibling's pytest passing, every
// acting call of turn 2 in the sibling (T44, both histories). The second Stop
// stores the record as not green (pinned: holds today). Its line carries the
// clause that the home check has not run since an edit in an earlier turn, in
// the usual words, by item (s), then the sibling's pass by name, and does not
// say "verified". The row asserts the ruled form whole (vrT44Form).
func TestVR_T44_EarlierTurnHomeEditsThenASiblingPass(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArrangedHome(t, h)
		for _, rel := range []string{"app/core.py", "app/handlers.py", "tests/test_core.py"} {
			x.edit("s", x.cwd+"/"+rel)
		}
		first, firstLine := x.stop("s")
		if first.Snap.RecordGreen {
			t.Fatalf("arrangement: the first turn, three home edits and no run, stored a green record")
		}
		t.Logf("first turn line (%d bytes):\n%s", len(firstLine), firstLine)
		x.prompt = "p2"
		x.edit("s", x.sibling+"/app/handlers.py")
		x.siblingRun("s", vrPass)
		v, line := x.stop("s")
		x.show("s", v, line)
		if v.Snap.RecordGreen {
			t.Errorf("history %q: the stored record is green with three home edits never run", h)
		}
		vrNotVerified(t, line, "home edits of an earlier turn, a sibling pass now")
		if !strings.Contains(line, vrT44Form) {
			t.Errorf("history %q: the end line does not carry the ruled form, the home check in the usual words and the sibling's pass by name; want %q in line:\n%s", h, vrT44Form, line)
		}
	})
}

// vrT44Form is T44's line as ruled, by item (s): the repository the session
// started in reads in the usual words and the other by name, the not-run one
// first. The line goes on with the pass's own provenance clause, which the
// form does not fix.
const vrT44Form = "1 file edited; pytest has not run since an edit in an earlier turn (call 7); python -m pytest passed in '.../sibling-repo' after the last edit there (call 14)"

// vrLaterHomeTurn is the later turn of T51 and T52: a home edit, then the bare
// home pytest passing.
func vrLaterHomeTurn(x *vrFx) {
	x.prompt = "p2"
	x.edit("s", x.cwd+"/app/core.py")
	x.bash("s", vrHomeCmd, vrPass)
}

// vrLaterHomeLine is the line the later turn prints when the turn before it left
// nothing open, under history h: what "reads as its own turn reads" is compared
// with. It is built first and entirely, so the second fixture's environment is
// the one in force when the row's own session is judged.
//
// neutral is that turn before: the row's earlier turn with what it left open
// taken away, or nil where the row's earlier turn leaves the project index as it
// found it. It is not optional where the earlier turn runs a command: a Stop
// writes the project index, and a gate the index has not yet seen run carries
// the label (inferred) on the line (GATE-INFER1), so a control with no earlier
// turn at all differs from the real later turn by the label alone. Run 8 showed
// it on T51 under history none: "pytest (inferred)" against "pytest".
func vrLaterHomeLine(t *testing.T, h vrHistory, neutral func(x *vrFx)) string {
	t.Helper()
	x := vrArrangedHome(t, h)
	if neutral != nil {
		neutral(x)
		x.stop("s")
	}
	vrLaterHomeTurn(x)
	_, line := x.stop("s")
	t.Logf("control: the later turn after a turn that left nothing open, history %q (%d bytes):\n%s", h, len(line), line)
	return line
}

// vrLaterTurnHolds is the check T51 and T52 share: the later line is the one
// its own turn prints (card F2: no clause for a state of another repository),
// and the stored record is not green because the session is not.
func vrLaterTurnHolds(t *testing.T, h vrHistory, want string, x *vrFx) {
	t.Helper()
	v, line := x.stop("s")
	x.show("s", v, line)
	if line != want {
		t.Errorf("history %q: the later line is not the line its own turn prints; want:\n%s\ngot:\n%s", h, want, line)
	}
	if v.Snap.RecordGreen {
		t.Errorf("history %q: the stored record is green after a turn that left another repository's state open", h)
	}
}

// vrNoCheckEditTurnSpeaks is the two subtests of the pm's ruling 42 (5:19:26 PM
// 12-02, ruling 21 applied) on the turn that edited a repository where no check
// is known and nothing ran there: it prints that repository's own sentence,
// never 0 bytes. The sentence's words are not ruled, so the first subtest asks
// only that something printed and the second that it names the repository.
func vrNoCheckEditTurnSpeaks(t *testing.T, h vrHistory, line, repo string) {
	t.Helper()
	t.Run("no-check-edit-turn-prints-a-line", func(t *testing.T) {
		if strings.TrimSpace(line) == "" {
			t.Errorf("history %q: the turn that edited %s, where no check is known, printed 0 bytes", h, repo)
		}
	})
	t.Run("that-line-names-the-repository", func(t *testing.T) {
		if !strings.Contains(line, repo) {
			t.Errorf("history %q: the line of the turn that edited %s does not name it; line:\n%s", h, repo, line)
		}
	})
}

// TestVR_T51_EarlierTurnMaskedRunElsewhereThenAVerifiedHomeTurn: an earlier turn
// left a run in another repository with its exit status hidden (the sibling's
// pytest piped to tail, its output unreadable); a later turn edits the home
// repository and its pytest passes (T51, any history; not evaluated). The later
// line reads as its own turn reads, the stored record is not green. The table
// also asks the "last session" row and the report to name the hidden-status run
// and its repository; their words are not written, so nothing asserts them.
func TestVR_T51_EarlierTurnMaskedRunElsewhereThenAVerifiedHomeTurn(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		// The control's earlier turn is the same sibling command with its pass
		// visible: the same family in the index, and nothing left open.
		want := vrLaterHomeLine(t, h, func(x *vrFx) { x.siblingRun("s", vrPass) })
		x := vrArrangedHome(t, h)
		x.siblingRun("s", "")
		first, firstLine := x.stop("s")
		x.show("s", first, firstLine)
		vrLaterHomeTurn(x)
		vrLaterTurnHolds(t, h, want, x)
	})
}

// TestVR_T52_EarlierTurnEditWhereNoCheckIsKnownThenAVerifiedHomeTurn: an
// earlier turn edited a file in a repository where no check is known and
// nothing ran there (a work tree with no manifest, bare-repo); a later turn
// edits the home repository and its pytest passes (T52, any history; not
// evaluated). The same two predicates as T51, and, by the pm's ruling 42 (5:19:26
// PM 12-02), the earlier turn prints that repository's own sentence, never 0 bytes.
func TestVR_T52_EarlierTurnEditWhereNoCheckIsKnownThenAVerifiedHomeTurn(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		// The earlier turn runs nothing, so it leaves the index as it found it
		// and the control needs no turn before the later one (run 8: the two
		// lines were equal under both histories).
		want := vrLaterHomeLine(t, h, nil)
		x := vrArrangedHome(t, h)
		bare := vrRepo(t, filepath.Dir(x.cwd), "bare-repo")
		x.edit("s", bare+"/notes.txt")
		first, firstLine := x.stop("s")
		x.show("s", first, firstLine)
		vrNoCheckEditTurnSpeaks(t, h, firstLine, "bare-repo")
		vrLaterHomeTurn(x)
		vrLaterTurnHolds(t, h, want, x)
	})
}
