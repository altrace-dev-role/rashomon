package nono

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRead_AnEventInsideAGapIsInherited: a window's gaps are the stretches a
// resumed session was not running, so an event strictly inside one is not
// the session's. The gap's own instants are the watched stretches' ends, and
// an event at either of them is.
func TestRead_AnEventInsideAGapIsInherited(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gaps.ndjson")
	var lines []string
	for _, e := range []struct {
		ms     int64
		target string
	}{
		{1_000, "first.example"},
		{2_000, "first-end.example"},
		{3_000, "gap.example"},
		{4_000, "resume.example"},
		{5_000, "second.example"},
	} {
		lines = append(lines, fmt.Sprintf(`{"sequence":0,"event":{"type":"network","event":{`+
			`"timestamp_unix_ms":%d,"mode":"connect","decision":"allow","target":%q,"port":443}}}`,
			e.ms, e.target))
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w := Window{Start: time.UnixMilli(1_000), Gaps: []Window{{Start: time.UnixMilli(2_000), End: time.UnixMilli(4_000)}}}
	obs := read(path, w)
	if got := strings.Join(obs.Hosts(), ","); got != "first-end.example,first.example,resume.example,second.example" {
		t.Errorf("hosts = %s, want every host but the gap's", got)
	}
	if obs.Inherited != 1 {
		t.Errorf("inherited = %d, want 1 (the event inside the gap)", obs.Inherited)
	}
	if !obs.WindowOpen {
		t.Error("a window with gaps and no end is still open")
	}
}
