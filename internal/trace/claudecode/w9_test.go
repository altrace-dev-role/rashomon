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

// TestWaveXC_ADriftedMessageIsCounted (Wave X-C M6): a turn whose message or
// content is a shape this reader does not know says nothing, and a caller has to
// be able to tell that it is missing, once for each record. A flag that is no
// boolean leaves the words and the results, and takes the words from the person.
// Break: return without counting, or decode the flag to false.
func TestWaveXC_ADriftedMessageIsCounted(t *testing.T) {
	const words = `"message":{"content":"the words"}`
	for name, c := range map[string]struct {
		line   string
		lost   int
		said   int
		origin trace.Origin
	}{
		"the agent's content is an object":  {`{"type":"assistant","message":{"content":{"text":"x"}}}`, 1, 0, 0},
		"the agent's message is a string":   {`{"type":"assistant","message":"x"}`, 1, 0, 0},
		"the person's content is an object": {`{"type":"user","message":{"content":{"text":"x"}}}`, 1, 0, 0},
		"the person's message is a string":  {`{"type":"user","message":"x"}`, 1, 0, 0},
		"a queued prompt is an object":      {`{"type":"attachment","attachment":{"type":"queued_command","prompt":{"text":"x"}}}`, 1, 0, 0},
		"both of one record":                {`{"type":"user","isSidechain":1,"message":"x"}`, 1, 0, 0},
		"isMeta":                            {`{"type":"user","isMeta":"true","origin":{"kind":"human"},` + words + `}`, 1, 1, trace.OriginMachine},
		"isSidechain":                       {`{"type":"user","isSidechain":"false","origin":{"kind":"human"},` + words + `}`, 1, 1, trace.OriginMachine},
		"isCompactSummary":                  {`{"type":"user","isCompactSummary":{},"origin":{"kind":"human"},` + words + `}`, 1, 1, trace.OriginMachine},
		"a queued prompt's isMeta": {`{"type":"attachment","attachment":{"type":"queued_command","isMeta":0,"humanTurn":true,"prompt":"the words"}}`,
			1, 1, trace.OriginMachine},
		"another attachment's isMeta": {`{"type":"attachment","attachment":{"type":"other","isMeta":0,"prompt":"\"queued_command\""}}`, 0, 0, 0},
		"flags that read":             {`{"type":"user","isMeta":false,"isSidechain":null,"origin":{"kind":"human"},` + words + `}`, 0, 1, trace.OriginPerson},
		"a true isMeta":               {`{"type":"user","isMeta":true,` + words + `}`, 0, 0, 0},
	} {
		n := 0
		lost, err := Read(strings.NewReader(c.line+"\n"), func(s trace.Step) {
			if s.Kind != trace.Said {
				return
			}
			if n++; s.Text != "the words" || s.Origin != c.origin {
				t.Errorf("%s: said %q by %v, want origin %v", name, s.Text, s.Origin, c.origin)
			}
		})
		if err != nil || lost != c.lost || n != c.said {
			t.Errorf("%s: %d lost, said %d times, %v; want %d and %d", name, lost, n, err, c.lost, c.said)
		}
	}
	const result = `{"type":"user","isMeta":"no","message":{"content":[{"type":"tool_result","tool_use_id":"c1","content":"ok"}]}}`
	if got := contentSteps(t, result); got[len(got)-1].Kind != trace.Result {
		t.Errorf("a result beside a flag that does not read: %+v", got)
	}
}
