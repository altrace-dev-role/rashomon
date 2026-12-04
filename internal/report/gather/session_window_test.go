package gather

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// stretchHour is an instant on a fixed day, so a session's runs read in hours.
func stretchHour(h, m int) time.Time {
	return time.Date(2026, 11, 2, h, m, 0, 0, time.UTC)
}

// stretchedSession builds a store holding one session's coverage records, one
// per phase/instant pair in the order given, and a sandbox trail holding one
// allowed network event per host/instant pair. It returns the rendered report
// and its sandbox section.
func stretchedSession(t *testing.T, coverage []store.Coverage, events map[string]time.Time) (report.Nono, string) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const id = "resumed-session"
	for _, c := range coverage {
		c.Type, c.SchemaVersion, c.SessionID = "coverage", 2, id
		if err := st.AppendCoverage(c); err != nil {
			t.Fatal(err)
		}
	}
	var lines []string
	for h, at := range events {
		lines = append(lines, fmt.Sprintf(`{"sequence":0,"event":{"type":"network","event":{`+
			`"timestamp_unix_ms":%d,"mode":"connect","decision":"allow","target":%q,"port":443}}}`,
			at.UnixMilli(), h))
	}
	trail := filepath.Join(t.TempDir(), "audit-events.ndjson")
	if err := os.WriteFile(trail, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rep, err := Build(st, id, stretchHour(23, 0), WithNonoTrail(trail))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	if err := report.Text(&b, rep); err != nil {
		t.Fatal(err)
	}
	return rep.Sessions[0].Nono, b.String()
}

func coverageRecord(phase string, at time.Time) store.Coverage {
	return store.Coverage{Phase: phase, RecordedAtMS: at.UnixMilli()}
}

// TestNono_AResumedSessionWithNoLaterEndKeepsItsWindowOpen: start 01:00,
// end 02:00, start 10:00 is a session resumed under the same id and still
// running (or killed with no end). The window closed at 02:00, so the
// sandbox line left out every event of the resumed run and printed its count
// with no open-window caveat.
func TestNono_AResumedSessionWithNoLaterEndKeepsItsWindowOpen(t *testing.T) {
	n, out := stretchedSession(t, []store.Coverage{
		coverageRecord(store.PhaseStart, stretchHour(1, 0)),
		coverageRecord(store.PhaseEnd, stretchHour(2, 0)),
		coverageRecord(store.PhaseStart, stretchHour(10, 0)),
	}, map[string]time.Time{
		"first-run.example":   stretchHour(1, 30),
		"resumed-run.example": stretchHour(11, 0),
	})
	if !n.WindowOpen {
		t.Error("window_open = false for a session whose last start has no end after it")
	}
	if strings.Join(n.Allowed, ",") != "first-run.example,resumed-run.example" {
		t.Errorf("allowed = %v, want both runs' hosts", n.Allowed)
	}
	want := "  sandbox (nono): 2 allowed, 0 denied in this session's window" + openWindowCaveat + "\n"
	if !strings.Contains(out, want) {
		t.Errorf("want %q in:\n%s", want, out)
	}
}

// TestNono_TheGapBetweenTwoRunsIsNotTheSessions: start, end, start, end
// read as one window from the first start to the last end, so on a shared
// sandbox trail another session's traffic between the two runs was counted
// as this one's.
func TestNono_TheGapBetweenTwoRunsIsNotTheSessions(t *testing.T) {
	n, out := stretchedSession(t, []store.Coverage{
		coverageRecord(store.PhaseStart, stretchHour(1, 0)),
		coverageRecord(store.PhaseEnd, stretchHour(2, 0)),
		coverageRecord(store.PhaseStart, stretchHour(10, 0)),
		coverageRecord(store.PhaseEnd, stretchHour(12, 0)),
	}, map[string]time.Time{
		"first-run.example":     stretchHour(1, 30),
		"at-first-end.example":  stretchHour(2, 0),
		"other-session.example": stretchHour(5, 0),
		"at-resume.example":     stretchHour(10, 0),
		"second-run.example":    stretchHour(11, 0),
		"after.example":         stretchHour(13, 0),
	})
	if n.WindowOpen {
		t.Error("window_open = true for a session whose last start has an end after it")
	}
	if got := strings.Join(n.Allowed, ","); got != "at-first-end.example,at-resume.example,first-run.example,second-run.example" {
		t.Errorf("allowed = %s, want each run's hosts and neither the gap's nor the later one", got)
	}
	if n.Inherited != 2 {
		t.Errorf("inherited = %d, want 2 (the gap's event and the later one)", n.Inherited)
	}
	want := "  sandbox (nono): 4 allowed, 0 denied in this session's window\n"
	if !strings.Contains(out, want) {
		t.Errorf("want %q in:\n%s", want, out)
	}
}

// TestNono_ASingleRunKeepsItsWindow: one start and one end bound the window
// at both ends; one start and no end leave it open, and say so.
func TestNono_ASingleRunKeepsItsWindow(t *testing.T) {
	events := map[string]time.Time{
		"before.example": stretchHour(0, 30),
		"inside.example": stretchHour(1, 30),
		"after.example":  stretchHour(3, 0),
	}
	n, out := stretchedSession(t, []store.Coverage{
		coverageRecord(store.PhaseStart, stretchHour(1, 0)),
		coverageRecord(store.PhaseEnd, stretchHour(2, 0)),
	}, events)
	if n.WindowOpen || strings.Join(n.Allowed, ",") != "inside.example" || n.Inherited != 2 {
		t.Errorf("start and end: open=%v allowed=%v inherited=%d, want false, [inside.example], 2",
			n.WindowOpen, n.Allowed, n.Inherited)
	}
	if strings.Contains(out, openWindowCaveat) {
		t.Errorf("a closed window carries the open-window caveat:\n%s", out)
	}

	n, out = stretchedSession(t, []store.Coverage{
		coverageRecord(store.PhaseStart, stretchHour(1, 0)),
	}, events)
	if !n.WindowOpen || strings.Join(n.Allowed, ",") != "after.example,inside.example" || n.Inherited != 1 {
		t.Errorf("start only: open=%v allowed=%v inherited=%d, want true, [after.example inside.example], 1",
			n.WindowOpen, n.Allowed, n.Inherited)
	}
	if !strings.Contains(out, openWindowCaveat) {
		t.Errorf("an open window does not carry the open-window caveat:\n%s", out)
	}
}
