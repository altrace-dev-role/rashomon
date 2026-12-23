package claudecode

import (
	"strings"
	"testing"
	"time"
)

// The line number is the file's, counted from 1, so it compares with the line
// another reader gives a prompt. Only a record that carries the mark as true
// is a summary: its name quoted inside someone's words is not, and the boundary
// record written before it is the same compaction, not another.
func TestCompactionsReadsEachSummaryWithItsLine(t *testing.T) {
	in := strings.Join([]string{
		`{"type":"user","message":{"content":"keep the \"isCompactSummary\":true flag"}}`,
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-12-01T10:00:00Z"}`,
		`{"type":"user","isCompactSummary":true,"timestamp":"2026-12-01T10:00:00Z","message":{"content":"first summary"}}`,
		`not json`,
		`{"type":"user","isCompactSummary":false,"message":{"content":"a prompt"}}`,
		`{"type":"user","isCompactSummary":true,"message":{"content":[{"type":"text","text":"second"},{"type":"text","text":"summary"}]}}`,
	}, "\n") + "\n"
	got, err := Compactions(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("read %d summaries, want 2: %+v", len(got), got)
	}
	if got[0].Line != 3 || got[0].Text != "first summary" || !got[0].At.Equal(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("first summary %+v", got[0])
	}
	if got[1].Line != 6 || got[1].Text != "second\nsummary\n" || !got[1].At.IsZero() {
		t.Errorf("second summary %+v", got[1])
	}
}
