package shape

import (
	"encoding/json"
	"math"
	"testing"
)

// TestRunnerLimit pins what RunnerLimit reads and, row by row, each rule that
// keeps it from reading a limit that is not the hidden runner's: a mutant that
// drops one turns its row's want around. The refusal the post hook builds on
// it is only as sure as these rows are.
func TestRunnerLimit(t *testing.T) {
	for _, tc := range []struct {
		name, cmd string
		ms        int64
		ok        bool
	}{
		{"seconds", `timeout 60 go test ./... | tail -20`, 60000, true},
		{"the unit s", `timeout 90s go test ./... | tail`, 90000, true},
		{"a fraction of a second", `timeout 0.2 go test ./... | tail -20`, 200, true},
		{"minutes", `timeout 1m go test ./... | tail`, 60000, true},
		{"hours", `timeout 1h go test ./... | tail`, 3600000, true},
		{"days", `timeout 1d go test ./... | tail`, 86400000, true},
		{"a fraction of a minute", `timeout 1.5m go test ./... | tail`, 90000, true},
		{"cargo", `timeout 30 cargo test | tail`, 30000, true},
		{"a runner that is not per-unit is read as well", `timeout 1 pytest -q | tail -5`, 1000, true},
		{"a leading assignment", `CI=1 timeout 9 go test ./... | tail`, 9000, true},
		{"time after timeout", `timeout 30 time go test ./... | tail`, 30000, true},
		{"after a cd", `cd app && timeout 60 go test ./... | tail`, 60000, true},
		{"the smallest of two runs, the small one last", `timeout 600 go test ./... | tail -5; timeout 5 go test ./... | tail -5`, 5000, true},
		{"the smallest of two runs, the small one first", `timeout 5 go test ./... | tail -5; timeout 600 go test ./... | tail -5`, 5000, true},
		{"a run with no limit beside a limited one", `go test ./... | tail -5; timeout 7 go test ./... | tail -5`, 7000, true},
		// A delegate is a runner group like any other: the limit stands before
		// the program the walk names, whatever kind the target is.
		{"npm test, a delegate", `timeout 60 npm test 2>&1 | tail`, 60000, true},
		{"make test, a delegate", `timeout 30 make test 2>&1 | tail -5`, 30000, true},
		{"make check, a build target", `timeout 60 make check 2>&1 | tail`, 60000, true},

		{"no limit on the line", `go test ./... | tail -20`, 0, false},
		// runnerPrefix reads past timeout and then time, in that order, and
		// nothing before them: these name no runner, so no limit is read.
		{"env before timeout names no runner", `env timeout 60 go test ./... | tail`, 0, false},
		{"time before timeout names no runner", `time timeout 60 go test ./... | tail`, 0, false},
		{"zero is no limit", `timeout 0 go test ./... | tail`, 0, false},
		{"0s is no limit", `timeout 0s go test ./... | tail`, 0, false},
		{"0.0 is no limit", `timeout 0.0 go test ./... | tail`, 0, false},
		{"0d is no limit", `timeout 0d go test ./... | tail`, 0, false},
		{"a status the line does not hide", `timeout 60 go test ./...`, 0, false},
		{"an option before the duration", `timeout -k 5 60 go test ./... | tail`, 0, false},
		{"a negative duration", `timeout -5 go test ./... | tail`, 0, false},
		{"two hidden runners name no one runner", `timeout 5 go test ./a | tail; timeout 5 go test ./b | tail`, 0, false},
		{"no command", ``, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ms, ok := RunnerLimit("Bash", bashInput(t, tc.cmd))
			if ms != tc.ms || ok != tc.ok {
				t.Errorf("RunnerLimit(%q) = %d, %v, want %d, %v", tc.cmd, ms, ok, tc.ms, tc.ok)
			}
		})
	}
	// Not a shell tool: its "command" is not a line.
	if _, ok := RunnerLimit("mcp__x__run", json.RawMessage(`{"command":"timeout 60 go test ./... | tail"}`)); ok {
		t.Error("a non-shell tool's command field was read as a line")
	}
	// No object, no command.
	if _, ok := RunnerLimit("Bash", json.RawMessage(`[]`)); ok {
		t.Error("a tool input that is no object was read as a line")
	}
}

// TestDurationMS pins the reading of a timeout(1) DURATION word: the units, the
// fraction, zero as no limit, and the top of int64 as a value that saturates
// and so never reads as a limit that fired.
func TestDurationMS(t *testing.T) {
	for _, tc := range []struct {
		w  string
		ms int64
		ok bool
	}{
		{"60", 60000, true},
		{"1s", 1000, true},
		{"2m", 120000, true},
		{"2h", 7200000, true},
		{"2d", 172800000, true},
		{"0.2", 200, true},
		{"1.5m", 90000, true},
		{"0.5d", 43200000, true},
		{"0.0005", 1, true},
		{"0.0015", 2, true},
		{"0.0000000001", 1, true},
		{"9223372036854775", 9223372036854775000, true},
		{"9223372036854776", math.MaxInt64, true},
		{"99999999999999999999", math.MaxInt64, true},
		{"9223372036854775807d", math.MaxInt64, true},

		{"0", 0, false},
		{"00", 0, false},
		{"0s", 0, false},
		{"0.0", 0, false},
		{"0.00m", 0, false},
		{"", 0, false},
		{"-5", 0, false},
		{"5x", 0, false},
		{"5ss", 0, false},
		{"1e3", 0, false},
		{".5", 0, false},
		{"5.", 0, false},
	} {
		t.Run(tc.w, func(t *testing.T) {
			ms, ok := durationMS(tc.w)
			if ms != tc.ms || ok != tc.ok {
				t.Errorf("durationMS(%q) = %d, %v, want %d, %v", tc.w, ms, ok, tc.ms, tc.ok)
			}
		})
	}
}
