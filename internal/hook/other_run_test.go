package hook

import (
	"testing"
	"time"
)

// TestFR31_ACallInAnyWordsKeepsOnlyAFailingSummary: a Bash line that names no
// runner and launches nothing a list knows keeps gate_output only for a
// runner's failing summary, at either event, and its counts with it. A pass,
// an empty run, an output no runner signed, a line that only shows text, a
// background call, a log whose run is longer than the call, the trace of an
// interruption, a call past the budget and another tool keep nothing. Break:
// keep any other read, or read any of those.
func TestFR31_ACallInAnyWordsKeepsOnlyAFailingSummary(t *testing.T) {
	const (
		cmd    = "env CI=1 go test ./..."
		goPass = "ok  \tm\t0.004s\n"
		goFail = "--- FAIL: TestA (0.00s)\nFAIL\nFAIL\tm\t0.004s\nFAIL\n"
	)
	fail := func(text string, interrupt bool) map[string]any {
		return map[string]any{"error": "Exit code 1\n" + text, "is_interrupt": interrupt}
	}
	with := func(m map[string]any, key string, v any) map[string]any { m[key] = v; return m }

	wantGateOutput(t, go1Post(t, "PostToolUse", cmd, streams(goFail, "")), "summary_fail", "go", "")
	wantGateOutput(t, go1Post(t, FailureEvent, cmd, fail(goFail, false)), "summary_fail", "go", "")
	// cargo and jest print to stderr, which is read where stdout gives nothing.
	wantGateOutput(t, go1Post(t, "PostToolUse", "env CI=1 npx jest", streams("", "Tests:       1 failed, 3 total\n")), "summary_fail", "jest", "")
	wantGateOutput(t, go1Post(t, "PostToolUse", cmd, with(streams(goFail, ""), "duration_ms", 900)), "summary_fail", "go", "")
	// dotnet test's failing line holds Failed and neither FAIL nor fail.
	wantGateOutput(t, go1Post(t, "PostToolUse", "env CI=1 dotnet test", streams("Failed!  - Failed:     1, Passed:     1, Skipped:     0, Total:     2, Duration: 31 ms - Api.Tests.dll (net8.0)\n", "")), "summary_fail", "dotnet", "")
	// An interrupted call that printed a failing test's own line did fail.
	wantGateOutput(t, go1Post(t, FailureEvent, cmd, fail(goFail, true)), "summary_fail", "go", "")

	background := streams(goFail, "")
	background["tool_response"].(map[string]any)["backgroundTaskId"] = "b1"
	for _, c := range []struct {
		name, event, cmd string
		extra            map[string]any
	}{
		{"a pass", "PostToolUse", cmd, streams(goPass, "")},
		{"a run of no test", "PostToolUse", cmd, streams("?   \tm\t[no test files]\n", "")},
		{"a pass beside a line that says error", "PostToolUse", cmd, streams("error: retried\n"+goPass, "")},
		{"no runner's line", "PostToolUse", cmd, streams("FAIL: 3 checks failed\n", "")},
		{"a delegate's marker", "PostToolUse", "env CI=1 make check", streams("make: *** [check] Error 1\n", "")},
		{"an old log shown", "PostToolUse", "cat old.log", streams(goFail, "")},
		{"an old log shown, then the call failed", FailureEvent, "cat old.log; false", fail(goFail, false)},
		{"in the background", "PostToolUse", cmd, background},
		{"a log of a longer run", "PostToolUse", "env python-less show", with(streams("--- FAIL: TestA (9.00s)\nFAIL\tm\t9.004s\n", ""), "duration_ms", 20)},
		{"the trace of an interruption", FailureEvent, cmd, fail("FAIL\tm [build failed]\nFAIL\n", true)},
	} {
		if x := go1Post(t, c.event, c.cmd, c.extra); x.GateOutput != nil || x.GateCounts != nil {
			t.Errorf("%s: gate_output %+v, want none", c.name, x.GateOutput)
		}
	}
	late, calls := time.Now(), 0
	clock := func() time.Time { calls++; return late.Add(time.Duration(calls) * time.Second) }
	if x := go1PostAt(t, clock, "PostToolUse", cmd, streams(goFail, "")); x.GateOutput != nil {
		t.Errorf("past the budget: gate_output %+v, want none", x.GateOutput)
	}
}
