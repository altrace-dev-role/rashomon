package gateout

import (
	"bytes"
	"testing"
	"time"
)

func TestW6_ClassifyWithinHonorsDeadlineOnLargeUnmatchedLog(t *testing.T) {
	// 1 MiB of non-matching lines scanned under Wrapper (every row checks).
	line := []byte("compiling something unrelated to any runner summary line\n")
	text := bytes.Repeat(line, (1<<20)/len(line))

	start := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	deadline := start.Add(10 * time.Millisecond)
	calls := 0
	now := func() time.Time {
		calls++
		if calls >= 3 {
			return deadline.Add(time.Millisecond)
		}
		return start
	}

	out := ClassifyWithin("test", Wrapper, text, deadline, now)
	if out.Kind != "unread" || out.Reason == nil || *out.Reason != ReasonBudget {
		t.Fatalf("got Kind=%q Reason=%v, want unread/%q", out.Kind, out.Reason, ReasonBudget)
	}
	if calls > 10 {
		t.Fatalf("clock called %d times, expected early budget stop", calls)
	}
}
