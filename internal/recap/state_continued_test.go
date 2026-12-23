package recap

import (
	"testing"
	"time"
)

// TestStopContinue_TheSecondStopOfAContinuedTurnMaySpeak: a turn the Stop
// continued prints a line at that Stop and may print one more at the Stop
// that ends it, over what the turn then did, and none after that. A Stop
// replayed with no continue before it stays silent (H-101). Break: hold the
// second Stop as a replay, or let the mark stand after it is used.
func TestStopContinue_TheSecondStopOfAContinuedTurnMaySpeak(t *testing.T) {
	now := time.Now()
	stop := func(t *testing.T, root, prompt string, want bool) bool {
		t.Helper()
		speak, err := ClaimStop(root, "s1", prompt, now, want, "", Owed{}, DoneMarks{}, true)
		if err != nil {
			t.Fatal(err)
		}
		return speak
	}
	cont := func(t *testing.T, root, prompt string) {
		t.Helper()
		if err := ClaimContinue(root, "s1", prompt, now, Owed{}, true); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name string
		run  func(t *testing.T, root string) []bool
		want []bool
	}{
		{"then a line, then a replay", func(t *testing.T, root string) []bool {
			cont(t, root, "p1")
			return []bool{stop(t, root, "p1", true), stop(t, root, "p1", true)}
		}, []bool{true, false}},
		{"then nothing to say, then a replay", func(t *testing.T, root string) []bool {
			cont(t, root, "p1")
			return []bool{stop(t, root, "p1", false), stop(t, root, "p1", true)}
		}, []bool{false, false}},
		{"no continue: a replay is silent", func(t *testing.T, root string) []bool {
			return []bool{stop(t, root, "p1", true), stop(t, root, "p1", true)}
		}, []bool{true, false}},
		{"a later prompt drops the mark", func(t *testing.T, root string) []bool {
			cont(t, root, "p1")
			return []bool{stop(t, root, "p2", true), stop(t, root, "p2", true)}
		}, []bool{true, false}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			markInstalled(t, root)
			got := c.run(t, root)
			for i := range c.want {
				if got[i] != c.want[i] {
					t.Errorf("Stop %d after: speak = %v, want %v", i+1, got[i], c.want[i])
				}
			}
			if s, err := readState(statePath(root)); err != nil || len(s.Continued) != 0 {
				t.Errorf("continued = %v (err %v); want the mark used", s.Continued, err)
			}
		})
	}
}

// TestStopContinue_AContinueLeavesTheNextPromptNothingOfItsClaim: the agent
// has been told at the Stop, so the continued Stop flags nothing for the next
// prompt's done note; the Stop that ends the turn does, if its claim still
// stands. The turn counts as reached, so the next prompt catches up on none.
func TestStopContinue_AContinueLeavesTheNextPromptNothingOfItsClaim(t *testing.T) {
	root := t.TempDir()
	markInstalled(t, root)
	if err := ClaimContinue(root, "s1", "p1", time.Now(), Owed{Seq: 4, Gate: "go test"}, true); err != nil {
		t.Fatal(err)
	}
	pending, owed, flagged := Turn(root, "s1", "p1")
	if pending || flagged || owed.Seq != 4 {
		t.Errorf("after a continue: pending %v, flagged %v, owed %+v; want reached, none flagged, and what the turn owes kept", pending, flagged, owed)
	}
}

// TestStopContinue_WithNoStoreNothingIsWritten: as for every other claim.
func TestStopContinue_WithNoStoreNothingIsWritten(t *testing.T) {
	root := t.TempDir()
	if err := ClaimContinue(root, "s1", "p1", time.Now(), Owed{}, true); err != nil {
		t.Fatal(err)
	}
	if s, err := readState(statePath(root)); err != nil || s.LastEvaluatedAtUnixMS != 0 {
		t.Errorf("state %+v (err %v) with no store", s, err)
	}
}
