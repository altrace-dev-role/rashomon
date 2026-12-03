package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Rows T53 and T54 (added 12-02, 4:48 PM): the report of a last turn that wrote
// nothing, in two arrangements the rows before them did not make.

// TestVR_T53_LastTurnWritesNothingAfterAnEarlierTurnLeftARepositoryEdited (any
// history; known open through step 1, the table's ruling 30): turn 1 edits a
// file in a second repository where no check is known (bare-repo, a .git and no
// manifest) and nothing runs there; turn 2 edits the home repository and its
// pytest passes, so a home gate is green (T52's arrangement); the last turn only
// reads. The report's box does not head "NO EDIT IN THE LAST TURN"; it heads
// "TASK COMPLETION NOT VERIFIED"; and the attention list names bare-repo, the
// repository edited with no check run. The attention item's words come with the
// implementation session's table of readers, so the row asserts the name only.
// Today the box heads NO EDIT (the table, from the implementation session's
// gap 4.1; to be seen in the print).
func TestVR_T53_LastTurnWritesNothingAfterAnEarlierTurnLeftARepositoryEdited(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArrangedHome(t, h)
		bare := vrRepo(t, filepath.Dir(x.cwd), "bare-repo")
		x.edit("s", bare+"/notes.txt")
		first, firstLine := x.stop("s")
		x.show("s", first, firstLine)
		vrLaterHomeTurn(x)
		second, secondLine := x.stop("s")
		x.show("s", second, secondLine)
		if !vrSaysVerified(secondLine) {
			t.Fatalf("arrangement: the second turn, a home edit and a passing home run, did not end verified:\n%s", secondLine)
		}
		x.readOnlyTurnAs("s", "p3")
		last, lastLine := x.stop("s")
		x.show("s", last, lastLine)
		ov := x.overview("s")
		t.Run("box-does-not-head-no-edit-in-the-last-turn", func(t *testing.T) {
			if strings.Contains(vrFlat(ov), "NO EDIT IN THE LAST TURN") {
				t.Errorf("history %q: the report box heads NO EDIT IN THE LAST TURN after a turn that left bare-repo edited with no check run; overview:\n%s", h, ov)
			}
		})
		t.Run("box-heads-task-completion-not-verified", func(t *testing.T) {
			if !strings.Contains(vrFlat(ov), "TASK COMPLETION NOT VERIFIED") {
				t.Errorf("history %q: the report box does not head TASK COMPLETION NOT VERIFIED; overview:\n%s", h, ov)
			}
		})
		t.Run("attention-list-names-bare-repo", func(t *testing.T) {
			if att := vrAttention(t, ov); !strings.Contains(att, "bare-repo") {
				t.Errorf("history %q: the attention list does not name bare-repo; list: %s", h, att)
			}
		})
	})
}

// stopNamed is x.stop for a turn that named its prompt id and made no call: the
// Stop payload carries the prompt_id (recapPayload.StopPromptID), and the digest
// is built for that id. A prompt that made no call is never the current turn
// (digest.selectTurn), so x.stop, which names none, would judge the turn before
// it; a Stop that names the id gets the empty window.
func (x *vrFx) stopNamed(session, prompt string) (verify.StopView, string) {
	x.t.Helper()
	run, err := digest.ReadRun(x.st, session)
	if err != nil {
		x.t.Fatal(err)
	}
	d, err := digest.BuildFrom(run, x.st, session, prompt, "", x.now)
	if err != nil {
		x.t.Fatal(err)
	}
	p := recapPayload{SessionID: session, Harness: harnessSignal{HookEventName: install.EventStop}, OK: true, CWD: x.cwd, StopPromptID: prompt}
	turn, err := stopView(x.st, run, d, p, false, x.now)
	if err != nil {
		x.t.Fatal(err)
	}
	x.now = x.now.Add(time.Minute)
	line, _, _, _, _ := turn.endLine(d, false)
	return turn.view, line
}

// TestVR_T54_ZeroCallTurnAfterAGreenTurn (any history; not evaluated in the
// table): turn 1 edits and pytest passes; turn 2 is a prompt and a Stop with no
// tool call at all (the question turn every other row models as one Read). Turn
// 2 prints no end line; the stored record is what turn 1 left (green); and the
// report's box does not head "TASK COMPLETION NOT VERIFIED". What the box heads
// instead is the pm's to rule from the screen (ruling 34), so the overview is
// logged whole and only that one heading is asserted.
//
// The arrangement: no declaration carries turn 2's prompt id, and the second Stop
// names it (stopNamed). A UserPromptSubmit catch-up is not run: it speaks for a
// turn whose Stop did not, and turn 1's Stop did.
func TestVR_T54_ZeroCallTurnAfterAGreenTurn(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.bash("s", vrHomeCmd, vrPass)
		first, firstLine := x.stop("s")
		x.show("s", first, firstLine)
		if !vrSaysVerified(firstLine) || !first.Snap.RecordGreen {
			t.Fatalf("arrangement: turn 1, an edit and a passing run, did not end verified with a green record:\n%s", firstLine)
		}
		x.prompt = "p2"
		second, line := x.stopNamed("s", "p2")
		x.show("s", second, line)
		t.Run("prints-no-end-line", func(t *testing.T) {
			if line != "" {
				t.Errorf("history %q: a turn with no tool call printed an end line:\n%s", h, line)
			}
		})
		t.Run("stored-flag-is-what-turn-1-left", func(t *testing.T) {
			if second.Snap.RecordGreen != first.Snap.RecordGreen {
				t.Errorf("history %q: the stored record's green flag is %v after a turn with no call; turn 1 left %v", h, second.Snap.RecordGreen, first.Snap.RecordGreen)
			}
		})
		ov := x.overview("s")
		t.Run("box-does-not-head-task-completion-not-verified", func(t *testing.T) {
			if strings.Contains(vrFlat(ov), "TASK COMPLETION NOT VERIFIED") {
				t.Errorf("history %q: the report box heads TASK COMPLETION NOT VERIFIED after a turn with no tool call; overview:\n%s", h, ov)
			}
		})
	})
}
