package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/hookio"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// Part 6 of the table: the other readers of one Stop (T25). A Stop has
// readers besides the line the person reads: the stored record's green flag,
// the "last session" row the next session starts with, the next prompt's
// note, and the report's box and attention list. The rule (item 6, restated
// at 4:30 PM, ruling 16) is that none says green or "None" while another says
// failed or not verified.
//
// Each record here is one session of one turn, so the end line (which speaks
// for the turn) and the session readers speak for the same span. Each also
// holds a failed run the fixture made: the output the run printed says one
// test failed. That failure is the truth the readers are set against, which
// the rule's own relation does not supply, so a reader that says green or
// "None" is wrong whichever other reader it is set beside. The end line is
// logged and not asserted here: T03, T11, T12 and T18 assert it, and a second
// assertion would count one defect twice. The next prompt's note is logged
// and not asserted: it carries an owed gate or owed packages and never says
// green or "None", so it cannot break the rule in the rule's own words.

// nextSessionRow starts session in the fixture's home repository as the
// SessionStart hook does at startup (briefText, the path printBrief takes)
// and returns the brief's "last session" line, which the project's checkpoint
// file and the one checkpoint it names feed (withLastSession). A brief with
// no such line is the arrangement failing: every record here has an earlier
// session, so the row is owed, and the brief is in the message.
func (x *vrFx) nextSessionRow(session string) string {
	x.t.Helper()
	raw, err := json.Marshal(map[string]string{
		"hook_event_name": "SessionStart",
		"session_id":      session,
		"cwd":             x.cwd,
		"source":          "startup",
	})
	if err != nil {
		x.t.Fatal(err)
	}
	p, err := hookio.IntakeBytes(raw)
	if err != nil {
		x.t.Fatal(err)
	}
	text := briefText([]string{store.PhaseStart, install.Marker, "vr"}, p, x.st)
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, "  last session:") {
			x.t.Logf("the next session's row: %q", l)
			return l
		}
	}
	x.t.Fatalf("arrangement: the next session's brief holds no 'last session:' line; brief:\n%s", text)
	return ""
}

// vrT25EditThenFail is T03's record: an edit, then pytest with its exit
// status visible fails.
func vrT25EditThenFail(x *vrFx) {
	x.edit("s", x.cwd+"/tests/test_core.py")
	x.bashFail("s", vrHomeCmd, vrFail)
}

// vrT25SiblingFails is the record of T11 and T12: a sibling file edited, then
// pytest in the sibling fails.
func vrT25SiblingFails(x *vrFx) {
	x.edit("s", x.sibling+"/app/handlers.py")
	x.siblingRun("s", vrFail)
}

// vrT25BothEditedSiblingFails is T18's record: both repositories edited, the
// home pytest passes after both edits and the sibling pytest fails.
func vrT25BothEditedSiblingFails(x *vrFx) {
	x.edit("s", x.cwd+"/app/core.py")
	x.edit("s", x.sibling+"/app/handlers.py")
	x.bash("s", vrHomeCmd, vrPass)
	x.siblingRun("s", vrFail)
}

// TestVR_T25_ReadersOfOneStopAgree: for each of T03 (both histories), T11
// (history none), T12 and T18 (home established), one Stop is read four ways
// after a failed run, and no reader may say green or "None" (T25; T12 and
// T11 FAIL in the table, observed in probes 6 and 2): the stored record's
// green flag is not true, the next session's "last session" row does not say
// "record green", the report's box does not head "GATES GREEN AFTER THE LAST
// EDIT", and the attention list does not read "None". A screen with no box
// heading of either kind, or no attention section, is the arrangement
// failing, not the row. Break: compute the stored green point before the
// turn's gates are marked and keep it (RC-6), or let the report's attention
// list read only findings, failed calls and rewritten inputs and not the
// run a pipe hid.
func TestVR_T25_ReadersOfOneStopAgree(t *testing.T) {
	cases := []struct {
		name    string
		history vrHistory
		arrange func(x *vrFx)
	}{
		{"T03-history-none", vrNone, vrT25EditThenFail},
		{"T03-history-home-established", vrHome, vrT25EditThenFail},
		{"T11-sibling-edit-fails-history-none", vrNone, vrT25SiblingFails},
		{"T12-sibling-edit-fails-home-established", vrHome, vrT25SiblingFails},
		{"T18-both-edited-sibling-fails-home-established", vrHome, vrT25BothEditedSiblingFails},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			x := vrArranged(t, c.history)
			c.arrange(x)
			v, line := x.stop("s")
			x.show("s", v, line)
			ov := x.overview("s")
			row := x.nextSessionRow("s-next")
			note := owedNote(v, nil)
			t.Logf("the end line, asserted by the rows of T03, T11, T12 and T18 and only logged here:\n%s", line)
			t.Logf("the next prompt's note owes gate %q and packages %v: logged, not asserted (it says neither green nor None)", note.Gate, note.Packages)

			t.Run("stored-flag-is-not-green", func(t *testing.T) {
				if v.Snap.RecordGreen {
					t.Errorf("%s: the stored record's green flag is true beside a failed run", c.name)
				}
			})
			t.Run("last-session-row-does-not-say-record-green", func(t *testing.T) {
				if strings.Contains(row, "record green") {
					t.Errorf("%s: the next session's row says record green beside a failed run: %q", c.name, row)
				}
			})
			t.Run("box-does-not-head-gates-green", func(t *testing.T) {
				flat := vrFlat(ov)
				switch {
				case strings.Contains(flat, "GATES GREEN AFTER THE LAST EDIT"):
					t.Errorf("%s: the report's box heads GATES GREEN AFTER THE LAST EDIT beside a failed run; overview:\n%s", c.name, ov)
				case !strings.Contains(flat, "TASK COMPLETION NOT VERIFIED"):
					t.Fatalf("arrangement: the box heads neither GATES GREEN AFTER THE LAST EDIT nor TASK COMPLETION NOT VERIFIED; overview:\n%s", ov)
				}
			})
			t.Run("attention-list-is-not-none", func(t *testing.T) {
				_, after, ok := strings.Cut(vrFlat(ov), "NEEDS ATTENTION")
				if !ok {
					t.Fatalf("arrangement: the overview has no NEEDS ATTENTION section; overview:\n%s", ov)
				}
				if strings.HasPrefix(strings.TrimSpace(after), "None") {
					t.Errorf("%s: the attention list reads None beside a failed run; overview:\n%s", c.name, ov)
				}
			})
		})
	}
}
