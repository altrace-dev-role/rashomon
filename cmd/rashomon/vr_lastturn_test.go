package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Part 8 rows T41 to T43: the edge of RC-7 (a last turn that wrote nothing,
// after a turn that left a gate failed, stale or green) and one pinned reading
// of the tree comparison (bind skips a write at or after the run's call).
//
// A question turn is modelled as T23 models it: a new prompt id and one Read,
// which is neither an edit nor a run. A real question turn may record no tool
// call at all, and the fixture lands turns only through the tool hooks, so the
// zero-call turn is a different arrangement that this file does not make.

// readOnlyTurn starts the second turn of session and lands one Read in it.
func (x *vrFx) readOnlyTurn(session string) {
	x.t.Helper()
	x.readOnlyTurnAs(session, "p2")
}

// readOnlyTurnAs starts the turn named prompt and lands one Read in it: the
// turn's own id for a row whose read-only turn is not the second (T53's is the
// third, and a turn that shared its predecessor's id would be that turn).
func (x *vrFx) readOnlyTurnAs(session, prompt string) {
	x.t.Helper()
	x.prompt = prompt
	x.run(session, vrCall{tool: "Read", input: map[string]any{"file_path": x.cwd + "/app/core.py"}})
}

// vrAttention is the text of the report's NEEDS ATTENTION section, flattened:
// from its heading to the next heading, PROJECT KNOWLEDGE & LEARNING. A screen
// without either is the arrangement failing, not the row.
func vrAttention(t *testing.T, overview string) string {
	t.Helper()
	_, after, ok := strings.Cut(vrFlat(overview), "NEEDS ATTENTION")
	if !ok {
		t.Fatalf("arrangement: the overview has no NEEDS ATTENTION section; overview:\n%s", overview)
	}
	section, _, ok := strings.Cut(after, "PROJECT KNOWLEDGE & LEARNING")
	if !ok {
		t.Fatalf("arrangement: no PROJECT KNOWLEDGE & LEARNING heading follows NEEDS ATTENTION; overview:\n%s", overview)
	}
	return strings.TrimSpace(section)
}

// TestVR_T41_QuestionTurnAfterAnUnverifiedTurn (any history; not evaluated in
// the table): the first turn edits and either its test fails or no test is run
// after the edit, and the last turn only reads. The report's box heads "TASK
// COMPLETION NOT VERIFIED" and the attention list holds an item naming the gate
// that is not green; it never reads "None". Two predicates, each its own
// failure: the heading, then the list.
func TestVR_T41_QuestionTurnAfterAnUnverifiedTurn(t *testing.T) {
	cases := []struct {
		name  string
		first func(x *vrFx)
	}{
		{"first-turn-test-fails", func(x *vrFx) {
			x.edit("s", x.cwd+"/tests/test_core.py")
			x.bashFail("s", vrHomeCmd, vrFail)
		}},
		{"first-turn-no-run-after-the-edit", func(x *vrFx) {
			x.edit("s", x.cwd+"/app/core.py")
		}},
	}
	vrHistories(t, func(t *testing.T, h vrHistory) {
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				x := vrArranged(t, h)
				c.first(x)
				v, line := x.stop("s")
				x.show("s", v, line)
				if line == "" || vrSaysVerified(line) {
					t.Fatalf("arrangement: the first turn should end on an unverified line, got:\n%s", line)
				}
				x.readOnlyTurn("s")
				v, line = x.stop("s")
				x.show("s", v, line)
				ov := x.overview("s")
				t.Run("box-heads-not-verified", func(t *testing.T) {
					if !strings.Contains(vrFlat(ov), "TASK COMPLETION NOT VERIFIED") {
						t.Errorf("history %q: the report box does not head TASK COMPLETION NOT VERIFIED after a turn that left the work unverified; overview:\n%s", h, ov)
					}
				})
				t.Run("attention-list-names-the-gate", func(t *testing.T) {
					att := vrAttention(t, ov)
					switch {
					case strings.HasPrefix(att, "None"):
						t.Errorf("history %q: the attention list reads None beside a gate that is not green; list: %s", h, att)
					case !strings.Contains(att, "pytest"):
						t.Errorf("history %q: the attention list does not name the gate (pytest); list: %s", h, att)
					}
				})
			})
		}
	})
}

// TestVR_T42_LastTurnWroteNothingAfterAGreenTurn (any history; FAILS today on
// the heading, which is new words): the first turn edits and pytest passes, the
// last turn only reads, and nothing is carried. The box heads "NO EDIT IN THE
// LAST TURN" and the attention list reads None. The arrangement asserts that the
// first turn ended verified, so the last turn has nothing owed to carry.
func TestVR_T42_LastTurnWroteNothingAfterAGreenTurn(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.bash("s", vrHomeCmd, vrPass)
		v, line := x.stop("s")
		x.show("s", v, line)
		if !vrSaysVerified(line) {
			t.Fatalf("arrangement: the first turn, an edit and a passing run, did not end verified:\n%s", line)
		}
		x.readOnlyTurn("s")
		v, line = x.stop("s")
		x.show("s", v, line)
		ov := x.overview("s")
		t.Run("box-heads-no-edit-in-the-last-turn", func(t *testing.T) {
			if !strings.Contains(vrFlat(ov), "NO EDIT IN THE LAST TURN") {
				t.Errorf("history %q: the report box does not head NO EDIT IN THE LAST TURN after a last turn that wrote nothing; overview:\n%s", h, ov)
			}
		})
		t.Run("attention-list-reads-none", func(t *testing.T) {
			if att := vrAttention(t, ov); !strings.HasPrefix(att, "None") {
				t.Errorf("history %q: the attention list does not read None; list: %s", h, att)
			}
		})
	})
}

// TestVR_T43_FileChangesAfterTheCallThatWroteAndRan pins what prints today (T43,
// any history; reported to the pm), in two cases. One call writes a file and runs
// pytest, which passes, and afterwards that file changes outside any recorded
// call.
//
// Case 1, a file git does not ignore: the reading from the code (bind skips a
// write at or after the run's call, tree.go:263) was that the file is not
// compared with the tree at the Stop, so the line would still say verified. Run
// 5 at ede0f6e7 showed otherwise: the gate reads stale (reason tree_changed) and
// the line says "1 file changed after that: tests/test_new.py". The pin is that
// the line does not say verified and names the changed file, and no more, so RC-1
// (which removes the false "not run" line) does not turn it red.
//
// Case 2, a print with one assert (the pm's ruling 8 of 4:47:45 PM 12-02): the
// file is git-ignored, so its change decides nothing (tree.go:145-150), and the
// line names the file. Only the naming is asserted. The arrangement is real: the
// hook's own walk is asked, before the call and after the change, whether it sets
// that file aside (vrGitIgnored).
func TestVR_T43_FileChangesAfterTheCallThatWroteAndRan(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		t.Run("the-file-is-not-git-ignored", func(t *testing.T) {
			x := vrArranged(t, h)
			x.sameCall("s", vrSelfRun, "tests/test_new.py", vrSelfRunBody, vrPass, "")
			changed := filepath.Join(x.cwd, "tests", "test_new.py")
			if err := os.WriteFile(changed, []byte("def test_new():\n    assert False\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			v, line := x.stop("s")
			x.show("s", v, line)
			if vrSaysVerified(line) {
				t.Errorf("history %q: pinned as printed today, a file that changed after the call that ran its test keeps the line from saying verified; it says verified:\n%s", h, line)
			}
			if !strings.Contains(line, "tests/test_new.py") {
				t.Errorf("history %q: pinned as printed today, the line names the file that changed after the run (tests/test_new.py); it does not:\n%s", h, line)
			}
		})
		t.Run("the-file-is-git-ignored", func(t *testing.T) {
			x := vrArranged(t, h)
			x.vrGitIgnored(vrIgnoredFile)
			x.sameCall("s", "echo 'X = 2' > "+vrIgnoredFile+" && pytest", vrIgnoredFile, "X = 2\n", vrPass, "")
			if err := os.WriteFile(filepath.Join(x.cwd, filepath.FromSlash(vrIgnoredFile)), []byte("X = 3\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			x.vrAsideHolds(vrIgnoredFile)
			v, line := x.stop("s")
			x.show("s", v, line)
			if !strings.Contains(line, vrIgnoredBase) {
				t.Errorf("history %q: a git-ignored file changed after the call that ran its test, and the line does not name it (%s); line:\n%s", h, vrIgnoredBase, line)
			}
		})
	})
}
