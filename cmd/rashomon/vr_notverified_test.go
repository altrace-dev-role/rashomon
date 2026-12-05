package main

import (
	"strings"
	"testing"
)

// Row T90 (ruling 197 item 6), commit 2b: the line and the report's box after
// a turn whose own check is not run after its edit, beside an earlier turn's
// S5 row in another repository. It uses no symbol commit 2b adds, so it
// compiles at the tree before 2b and its box subtests read red there.

// TestVR_T90_TheTurnsOwnNotRunRowBesideAnEarlierTurnsS5Row (any history; row
// T90, ruling 197 item 6): turn 1 runs the sibling's tests, which pass, then
// edits a sibling file, so the sibling's check counts there and has not run
// since that edit (an S5 row); turn 2 edits a home file and runs nothing. The
// line names the turn's own not-run row only, which notRun puts before the
// earlier turn's S5 row; the stored flag is false; the report's box heads TASK
// COMPLETION NOT VERIFIED and its attention list names sibling-repo in S6's
// own sentence. The line and the box are logged side by side.
func TestVR_T90_TheTurnsOwnNotRunRowBesideAnEarlierTurnsS5Row(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.siblingRun("s", vrPass)
		x.edit("s", x.sibling+"/app/handlers.py")
		first, firstLine := x.stop("s")
		x.show("s", first, firstLine)
		if vrSaysVerified(firstLine) || first.Snap.RecordGreen {
			t.Fatalf("arrangement: turn 1, a sibling pass and then a sibling edit, ended verified or green:\n%s", firstLine)
		}
		x.prompt = "p2"
		x.edit("s", x.cwd+"/app/core.py")
		last, line := x.stop("s")
		x.show("s", last, line)
		ov := x.overview("s")
		att := vrAttention(t, ov)
		t.Logf("T90 side by side, history %q:\nend line: %s\nattention: %s", h, line, att)
		t.Run("line-names-the-turns-own-not-run-row", func(t *testing.T) {
			if !strings.Contains(line, "not run after the last edit") {
				t.Errorf("history %q: the end line does not name the turn's own not-run row; line:\n%s", h, line)
			}
			vrNotVerified(t, line, "T90")
		})
		t.Run("line-names-the-turns-own-row-only", func(t *testing.T) {
			for _, other := range []string{"sibling-repo", "earlier turn"} {
				if strings.Contains(line, other) {
					t.Errorf("history %q: the end line speaks of the earlier turn's row (%q); line:\n%s", h, other, line)
				}
			}
		})
		t.Run("stored-flag-is-false", func(t *testing.T) {
			if last.Snap.RecordGreen {
				t.Errorf("history %q: the stored flag is green after a home edit with no run", h)
			}
		})
		t.Run("box-heads-task-completion-not-verified", func(t *testing.T) {
			if !strings.Contains(vrFlat(ov), "TASK COMPLETION NOT VERIFIED") {
				t.Errorf("history %q: the report box does not head TASK COMPLETION NOT VERIFIED; overview:\n%s", h, ov)
			}
		})
		t.Run("attention-list-names-sibling-repo", func(t *testing.T) {
			if !strings.Contains(att, "not verified at the last Stop") || !strings.Contains(att, "sibling-repo: edited at call") {
				t.Errorf("history %q: the attention list does not name sibling-repo in its not-verified item; list: %s", h, att)
			}
		})
	})
}
