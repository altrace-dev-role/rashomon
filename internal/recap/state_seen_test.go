package recap

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// claimedAt claims a turn that printed a line for each id, the first at start
// and each next one a second later, and returns the time after the last.
func claimedAt(t *testing.T, root string, start time.Time, ids ...string) time.Time {
	t.Helper()
	for _, id := range ids {
		if _, err := Claim(root, id, "p", start, true); err != nil {
			t.Fatal(err)
		}
		start = start.Add(time.Second)
	}
	return start
}

// TestW7A2b_H1_TheCapDropsTheSessionSeenLongestAgo: recap.json keeps 64
// sessions, and the cap dropped them in the order of their ids, so a session
// still at work whose id sorted first lost its claim to 64 others, and its
// next Stop printed a line again. The cap drops the session seen longest ago:
// the one at work stays whatever its id, in every map.
// Break: order capSessions by id alone, or stamp Seen on no claim.
func TestW7A2b_H1_TheCapDropsTheSessionSeenLongestAgo(t *testing.T) {
	root := t.TempDir()
	markInstalled(t, root)
	const live = "aaaa-live" // sorts before every other id
	ids := []string{live}
	for i := 1; i < maxTrackedSessions; i++ {
		ids = append(ids, fmt.Sprintf("sess-%03d", i))
	}
	at := claimedAt(t, root, time.UnixMilli(1_700_000_000_000), ids...)
	// The session at work ends another turn, then a 65th session claims.
	if speak, err := Claim(root, live, "p2", at, true); err != nil || !speak {
		t.Fatalf("the live session's second turn: speak %v, %v", speak, err)
	}
	claimedAt(t, root, at.Add(time.Second), "zzzz-new")

	s, err := readState(statePath(root))
	if err != nil {
		t.Fatal(err)
	}
	if s.Spoken[live] != "p2" || s.Checked[live] != "p2" || s.Seen[live] == 0 {
		t.Errorf("the session seen last but one was dropped for its id: spoken %q, checked %q, seen %d",
			s.Spoken[live], s.Checked[live], s.Seen[live])
	}
	const oldest = "sess-001"
	if _, ok := s.Spoken[oldest]; ok {
		t.Errorf("%s, seen longest ago, is still tracked", oldest)
	}
	if _, ok := s.Seen[oldest]; ok {
		t.Errorf("%s keeps a seen time with no claim beside it", oldest)
	}
	if len(s.Spoken) != maxTrackedSessions || len(s.Checked) != maxTrackedSessions || len(s.Seen) != maxTrackedSessions {
		t.Errorf("tracking %d spoken, %d checked and %d seen, want %d of each",
			len(s.Spoken), len(s.Checked), len(s.Seen), maxTrackedSessions)
	}
	// The claim the cap kept still stops the replayed Stop.
	if speak, err := Claim(root, live, "p2", at.Add(time.Minute), true); err != nil || speak {
		t.Errorf("a replayed Stop of the live session spoke again (speak %v, %v)", speak, err)
	}
}

// TestW7A2b_H1_SessionsSeenAtOneTimeDropByID: with no time to tell two
// sessions apart the cap falls back to the order of their ids, so it stays
// the same on every run, and it never drops the session it writes for.
// Break: drop the id from oldestFirst's order, and the survivor follows the
// map's order.
func TestW7A2b_H1_SessionsSeenAtOneTimeDropByID(t *testing.T) {
	for trial := 0; trial < 5; trial++ {
		s := newState()
		s.Seen = map[string]int64{}
		for i := 0; i <= maxTrackedSessions; i++ {
			id := fmt.Sprintf("sess-%03d", i)
			s.Spoken[id], s.Seen[id] = "p", 7
		}
		capSessions(s.Spoken, "sess-000", s.Seen)
		if _, ok := s.Spoken["sess-000"]; !ok {
			t.Fatal("the cap dropped the session it writes for")
		}
		if _, ok := s.Spoken["sess-001"]; ok || len(s.Spoken) != maxTrackedSessions {
			t.Fatalf("trial %d: %d kept, sess-001 kept %v; want %d with sess-001, the first id that is not current, dropped",
				trial, len(s.Spoken), ok, maxTrackedSessions)
		}
	}
}

// TestW7A2b_H1_AFileWrittenBeforeSeenStillReads: a recap.json of a build
// before Seen holds no times. It reads as it did, its sessions go before any
// session seen since, in the order of their ids, and the next claim writes
// the one time it knows.
// Break: make readState refuse a file with no seen key, or order a session
// with no time after one that has it.
func TestW7A2b_H1_AFileWrittenBeforeSeenStillReads(t *testing.T) {
	root := t.TempDir()
	markInstalled(t, root)
	old := newState()
	old.Healthy, old.LastEvaluatedAtUnixMS = true, 1
	for i := 0; i < maxTrackedSessions; i++ {
		id := fmt.Sprintf("sess-%03d", i)
		old.Spoken[id], old.Checked[id] = "p", "p"
	}
	b, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"seen_at_unix_ms"`) {
		t.Fatalf("premise: a state with no time writes a seen key: %s", b)
	}
	if err := os.WriteFile(statePath(root), b, 0o600); err != nil {
		t.Fatal(err)
	}
	if speak, err := Claim(root, "sess-005", "p", time.Now(), true); err != nil || speak {
		t.Fatalf("the old file's claim does not stop a replayed Stop: speak %v, %v", speak, err)
	}
	// Two sessions more than the file holds room for: the two never seen
	// with the first ids go, and sess-005, seen since, stays.
	claimedAt(t, root, time.Now(), "aaaa-new", "bbbb-new")
	s, err := readState(statePath(root))
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]bool{"sess-000": false, "sess-001": false, "sess-002": true, "sess-005": true, "aaaa-new": true, "bbbb-new": true} {
		if _, ok := s.Spoken[id]; ok != want {
			t.Errorf("%s tracked = %v, want %v", id, ok, want)
		}
	}
	if len(s.Seen) != 3 {
		t.Errorf("seen holds %d sessions, want the 3 claimed since: %v", len(s.Seen), s.Seen)
	}
}

// TestW7A2b_H1_APromptsReadTakesNoSeen: the read every prompt makes (Turn,
// StopShown) writes nothing back, so it passes over Seen: it answers as
// readState does, and a file full of times costs it no allocation more than
// the same file with none (the BenchmarkRecapPending rows are exact).
// Break: decode into state in peekState.
func TestW7A2b_H1_APromptsReadTakesNoSeen(t *testing.T) {
	bare, full := t.TempDir(), t.TempDir()
	for _, root := range []string{bare, full} {
		markInstalled(t, root)
		s := newState()
		s.Spoken["s"], s.Checked["s"], s.Shown["s"] = "p", "p", "d1f0r0c0/0u0"
		s.Owed = map[string]Owed{"s": {Seq: 4, Gate: "go test", From: "go.mod"}}
		if root == full {
			s.Seen = map[string]int64{}
			for i := 0; i < maxTrackedSessions; i++ {
				s.Seen[fmt.Sprintf("sess-%03d", i)] = int64(1_700_000_000_000 + i)
			}
		}
		if err := writeState(statePath(root), s, "s"); err != nil {
			t.Fatal(err)
		}
	}
	got, err := peekState(statePath(full))
	if err != nil || got.Seen != nil || got.Spoken["s"] != "p" || got.Owed["s"].Seq != 4 {
		t.Fatalf("peekState = %+v, %v; want the claim and what is owed, and no seen", got, err)
	}
	if kept, err := readState(statePath(full)); err != nil || len(kept.Seen) != maxTrackedSessions {
		t.Fatalf("readState keeps %d seen times (%v), want %d: a write would lose them", len(kept.Seen), err, maxTrackedSessions)
	}
	if pending, owed, _ := Turn(full, "s", "p2"); !pending || owed.Seq != 4 {
		t.Errorf("Turn over a file with seen = pending %v, owed %+v", pending, owed)
	}
	if impact, _ := StopShown(full, "s"); impact != "d1f0r0c0/0u0" {
		t.Errorf("StopShown over a file with seen = %q", impact)
	}
	allocs := func(root string) float64 {
		return testing.AllocsPerRun(50, func() {
			if _, err := peekState(statePath(root)); err != nil {
				t.Error(err)
			}
		})
	}
	if with, without := allocs(full), allocs(bare); with > without+4 {
		t.Errorf("a prompt's read of a file with %d seen times makes %.0f allocations, %.0f with none",
			maxTrackedSessions, with, without)
	}
}

// TestW7A2b_L1_AStateFileOverItsCapIsNoStatus: status reads recap.json under
// the cap every other read of it has, and a file over it is an error, never
// read whole.
// Break: read with os.ReadFile in Status.
func TestW7A2b_L1_AStateFileOverItsCapIsNoStatus(t *testing.T) {
	root := t.TempDir()
	stateOfSize(t, statePath(root), maxStateBytes)
	if _, _, _, err := Status(root); err != nil {
		t.Errorf("Status of a file at its cap: %v", err)
	}
	stateOfSize(t, statePath(root), maxStateBytes+1)
	if evaluated, _, _, err := Status(root); err == nil || evaluated {
		t.Errorf("Status read a state over its cap: evaluated %v, err %v", evaluated, err)
	}
}
