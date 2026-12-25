package claudecode

import (
	"runtime"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// allocated is what fn allocates.
func allocated(fn func()) uint64 {
	var was, is runtime.MemStats
	runtime.ReadMemStats(&was)
	fn()
	runtime.ReadMemStats(&is)
	return is.TotalAlloc - was.TotalAlloc
}

// TestW9_AListInsideARecordIsReadInItsOwnSize: a summary's blocks and a
// MultiEdit's edits are read as every list of a record is, one at a time and
// at most trace.MaxList, so a line of a megabyte of empty ones costs a few
// times its size. Decoded whole they held many times it, gigabytes from the
// longest line read. Break: decode either into a slice.
func TestW9_AListInsideARecordIsReadInItsOwnSize(t *testing.T) {
	empty := strings.Repeat(",{}", 400_000)
	summary := `{"type":"user","isCompactSummary":true,"message":{"content":[{"text":"kept"}` + empty + `]}}`
	var cuts []trace.Compaction
	n := allocated(func() { cuts, _ = Compactions(strings.NewReader(summary)) })
	if len(cuts) != 1 || cuts[0].Text != "kept"+strings.Repeat("\n", trace.MaxList) {
		t.Fatalf("%d summaries, want one of %d blocks", len(cuts), trace.MaxList)
	}
	if n > 16*uint64(len(summary)) {
		t.Errorf("a summary of %d bytes allocated %d", len(summary), n)
	}
	edits := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"MultiEdit","input":{"file_path":"a","edits":[{"old_string":"o"}` + empty + `]}}]}}`
	var call *trace.CallStep
	n = allocated(func() { call = lastCall(contentSteps(t, edits)) })
	if len(call.Changes) != trace.MaxList || call.Changes[0] != (trace.Change{Path: "a", Old: "o"}) {
		t.Fatalf("%d changes, want the first %d", len(call.Changes), trace.MaxList)
	}
	if n > 16*uint64(len(edits)) {
		t.Errorf("an edit of %d bytes allocated %d", len(edits), n)
	}
}

// TestW9_EditsThatAreNoListLeaveTheCallEmpty: an input whose edits are no list
// does not parse, as before, and a null or none is no edit. Break: read the
// edits without asking whether they are a list.
func TestW9_EditsThatAreNoListLeaveTheCallEmpty(t *testing.T) {
	for edits, named := range map[string]int{`"x"`: 0, `{}`: 0, `3`: 0, `null`: 1, `[]`: 1} {
		c := trace.CallStep{Tool: "MultiEdit", Input: []byte(`{"file_path":"a","edits":` + edits + `}`)}
		if fill(&c); len(c.Paths) != named || c.Changes != nil {
			t.Errorf("edits %s: paths %q and changes %+v, want %d paths and no change", edits, c.Paths, c.Changes, named)
		}
	}
}
