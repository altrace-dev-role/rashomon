package codex

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// TestCodexCompactions_OneRecordIsOneCompaction: Codex reports a compaction by a
// record and by an event; the record is the compaction. One whose summary the
// file does not hold is still one. Break: read the event as another.
func TestCodexCompactions_OneRecordIsOneCompaction(t *testing.T) {
	in := strings.Join([]string{
		`{"timestamp":"2026-12-22T10:00:00Z","type":"session_meta","payload":{"id":"s","cwd":"/w"}}`,
		`{"timestamp":"2026-12-22T10:01:00Z","type":"compacted","payload":{"message":"what happened so far"}}`,
		`{"timestamp":"2026-12-22T10:01:00Z","type":"event_msg","payload":{"type":"context_compacted"}}`,
		`{"timestamp":"2026-12-22T10:01:30Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"text":"is it \"compacted\"?"}]}}`,
		`{"timestamp":"2026-12-22T10:02:00Z","type":"compacted","payload":{"message":"","replacement_history":[]}}`,
	}, "\n") + "\n"
	got, err := Compactions(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	want := []trace.Compaction{
		{Line: 2, At: time.Date(2026, 12, 22, 10, 1, 0, 0, time.UTC), Text: "what happened so far"},
		{Line: 5, At: time.Date(2026, 12, 22, 10, 2, 0, 0, time.UTC)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("compactions = %+v\nwant          %+v", got, want)
	}
}
