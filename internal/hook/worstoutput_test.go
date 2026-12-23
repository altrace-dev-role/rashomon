package hook

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gateout"
)

// TestVS3b_TheWorseStreamIsTheRunsWord: a call prints on two streams, and a
// failure on either is the run's: a pass on stdout does not outrank a FAILED
// block on stderr, nor the other way round. A pass stands over an empty run,
// and a stream that says nothing changes neither. A stderr past the read's cap
// may hold a failure, so the pass before it is unread. Break: read stderr only
// where stdout gives no summary, or keep the last stream's words.
func TestVS3b_TheWorseStreamIsTheRunsWord(t *testing.T) {
	const (
		pass  = "test result: ok. 3 passed; 0 failed; 0 ignored\n"
		none  = "test result: ok. 0 passed; 0 failed; 0 ignored\n"
		fail  = "test result: FAILED. 1 passed; 1 failed; 0 ignored\n"
		noise = "   Compiling m v0.1.0\n"
	)
	for _, tc := range []struct{ name, stdout, stderr, kind string }{
		{"pass, then fail", pass, fail, "summary_fail"},
		{"fail, then pass", fail, pass, "summary_fail"},
		{"empty, then pass", none, pass, "summary_pass"},
		{"pass, then empty", pass, none, "summary_pass"},
		{"empty, then fail", none, fail, "summary_fail"},
		{"pass, then noise", pass, noise, "summary_pass"},
		{"noise, then pass", noise, pass, "summary_pass"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantGateOutput(t, go1Post(t, "PostToolUse", "cargo test", streams(tc.stdout, tc.stderr)), tc.kind, "cargo", "")
		})
	}
	long := strings.Repeat("warning: unused\n", gateout.MaxScanBytes/16+1)
	x := go1Post(t, "PostToolUse", "cargo test", streams(pass, long))
	if x.GateOutput == nil || x.GateOutput.Kind != "unread" {
		t.Errorf("a pass beside a stderr past the cap: %+v, want unread", x.GateOutput)
	}
}
