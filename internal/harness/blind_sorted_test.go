package harness

import (
	"slices"
	"testing"
)

// TestW8A4_BlindIsSortedByName: Identity.Blind is documented as sorted, and
// the capability table's own order is not the names' order, so a harness
// blind to every capability -- Cursor, which has no adapter -- held them in
// the table's order. Break: return the names as the table lists them.
func TestW8A4_BlindIsSortedByName(t *testing.T) {
	got := Detect(intake(t, `{"session_id":"s","hook_event_name":"preToolUse","cursor_version":"1.0"}`), Env{})
	if got.ID != Cursor || len(got.Blind) != len(allCapabilities) {
		t.Fatalf("premise: Detect = %s blind to %d, want cursor blind to all %d", got.ID, len(got.Blind), len(allCapabilities))
	}
	if !slices.IsSorted(got.Blind) {
		t.Errorf("Blind = %v, want it sorted by name", got.Blind)
	}
	for _, c := range allCapabilities {
		if !slices.Contains(got.Blind, string(c)) {
			t.Errorf("Blind = %v, want %s in it: sorting drops none", got.Blind, c)
		}
	}
}
