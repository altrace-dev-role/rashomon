package recap

import (
	"encoding/json"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// versioned is a delivered steer line from finding, stamped with the
// renderer version that built its text, as a line on disk carries it.
func versioned(t *testing.T, version int, id, model string) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(finding(t, id, "stale-evidence", "go", 10, model), &m); err != nil {
		t.Fatal(err)
	}
	m["renderer_version"] = version
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestD3_AnOldLineIsReadAndCountedBesideANewOne: a note stored before the
// renderer's words changed (version 2, "gate") stays as it was written. It is
// read with the text it was sent with, counted with the notes of the session,
// and sits beside a line stored after (version 3, "check"): no reader builds
// the words again from the line's slots, so the two never mix in one line.
func TestD3_AnOldLineIsReadAndCountedBesideANewOne(t *testing.T) {
	const (
		old = "rashomon record: gate 'go' exited 0 earlier in this session (4 min ago); this call then wrote a.go. No later run of the gate is recorded."
		now = "rashomon record: the check 'go' exited 0 earlier in this session (2 min ago); this call then wrote b.go. No later run of the check is recorded."
	)
	lines := [][]byte{versioned(t, 2, "n1", old), versioned(t, 3, "n2", now)}
	notes := DeliveredNotes(lines, "p1")
	if len(notes) != 2 || string(notes[0].ModelText) != old || string(notes[1].ModelText) != now {
		t.Fatalf("DeliveredNotes = %+v, want the old text and the new, each as it was stored", notes)
	}
	im := ImpactOf(viewOf(verify.RowVerified, wrote), lines, nil)
	if len(im.Delivered) != 2 || im.Delivered[0].ID != "n1" || im.Delivered[1].ID != "n2" {
		t.Errorf("Delivered = %+v, want both lines, the old first", im.Delivered)
	}
	if len(im.Findings) != 2 {
		t.Errorf("Findings = %+v, want both lines read as findings of their pattern", im.Findings)
	}
}
