package recap

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// stoppedGate is an unknown go gate whose last run, call 7, verify read as
// stopped (ResultStopped): its call ended as outcome says, with exit (nil:
// no code), and its output read as kind ("" for none).
func stoppedGate(outcome string, exit *int, kind string) verify.GateState {
	g := gateAt("go:test", "test", verify.Unknown, verify.OutcomeUnknown, 7, exit)
	g.LastRun.Outcome = outcome
	g.LastRun.Questioned = verify.ResultStopped
	if kind != "" {
		g.LastRun.GateOutput = &store.GateOutput{Kind: kind, Parser: "go"}
	}
	return g
}

// TestSTOP1_AStoppedRunsLineNeverSaysFailed: the end line of a gate whose
// last run something other than the program ended (rows T83 and T86). A call
// with no exit status says so; a code the record holds, a timeout's 124, is
// given; an interrupt with a code takes the row's own sentence; a pass in the
// runner's own words is said beside the stop (ruling 146 (c)); a printed pass
// under a call with no exit status says the status was not the call's own
// (ruling 147 item 8), and under a code it reads as ResultPassWord's line
// does (ruling 152 (c)). No line says a run failed, and none gives an exit
// code the record does not hold (ruling 146 (d)).
func TestSTOP1_AStoppedRunsLineNeverSaysFailed(t *testing.T) {
	for _, c := range []struct {
		name string
		g    verify.GateState
		want string
	}{
		{"no exit status, no summary (row T83)", stoppedGate(store.ExecFailed, nil, ""),
			"go unknown: call 7 ended with no exit status and its output names no run"},
		{"interrupted with a code (row T83)", stoppedGate(store.ExecInterrupted, exitCode(130), ""),
			"go ran after the last edit (call 7); its result is not in the record"},
		{"timeout's 124, no summary (row T86 case 1)", stoppedGate(store.ExecFailed, exitCode(124), ""),
			"go unknown: call 7 exited 124 and its output names no run"},
		{"a passing summary under 124 (ruling 146 (c))", stoppedGate(store.ExecFailed, exitCode(124), "summary_pass"),
			"go unknown: its summary says passed and call 7 exited 124"},
		{"a passing summary under no exit status (ruling 146 (c))", stoppedGate(store.ExecFailed, nil, "summary_pass"),
			"go unknown: its summary says passed and call 7 ended with no exit status"},
		{"a printed pass under no exit status (ruling 147 item 8)", stoppedGate(store.ExecFailed, nil, gateout.KindPrintedPass),
			"go unknown: call 7 printed a passing exit status but ended with no exit status of its own"},
		{"a printed pass under 124 (ruling 152 (c))", stoppedGate(store.ExecFailed, exitCode(124), gateout.KindPrintedPass),
			"go unknown: call 7 printed a passing exit status and exited 124"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := ValueLine(viewOf(verify.RowUnknown, wrote, c.g), Impact{}, "sess-1", false)
			if want := lineOf(c.want, ""); got != want {
				t.Errorf("\n got %q\nwant %q", got, want)
			}
			if strings.Contains(got, "failed") {
				t.Errorf("the line says a run failed: %q", got)
			}
		})
	}
}

// wrappedRead is g's last run as a wrapper's call carried it, its runner's
// read of the output kept (verify.WrapRead).
func wrappedRead(g verify.GateState) verify.GateState {
	g.LastRun.Wrapped = verify.WrapRead
	return g
}

// TestSTOP1_AStoppedWrappedRunsLineNeverSaysFailed (ruling 225): the stopped
// run of rows T83 and T86 read through a wrapper's call (a tox or nox, a make
// or npm whose runner's summary said passed) is worded as the plain stopped
// run is. A call with no exit status says so, and a code the record holds is
// given; neither says a run failed (rulings 146 (c) and (d)), and the line
// names no code the record does not hold.
func TestSTOP1_AStoppedWrappedRunsLineNeverSaysFailed(t *testing.T) {
	for _, c := range []struct {
		name string
		g    verify.GateState
		want string
	}{
		{"a passing summary, no exit status (rulings 146 (c), 225)", wrappedRead(stoppedGate(store.ExecFailed, nil, "summary_pass")),
			"go unknown: its summary says passed and call 7 ended with no exit status"},
		{"an interrupted call, no exit status (row T83, ruling 225)", wrappedRead(stoppedGate(store.ExecInterrupted, nil, "summary_pass")),
			"go unknown: its summary says passed and call 7 ended with no exit status"},
		{"a passing summary under 124 keeps the code", wrappedRead(stoppedGate(store.ExecFailed, exitCode(124), "summary_pass")),
			"go unknown: its summary says passed and call 7 exited 124"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := ValueLine(viewOf(verify.RowUnknown, wrote, c.g), Impact{}, "sess-1", false)
			if want := lineOf(c.want, ""); got != want {
				t.Errorf("\n got %q\nwant %q", got, want)
			}
			if strings.Contains(got, "failed") {
				t.Errorf("the line says a run failed: %q", got)
			}
		})
	}
}
