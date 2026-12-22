package shape

import (
	"encoding/json"
	"testing"
)

// TestLL1_LaunchLimit pins what LaunchLimit reads, row by row: the smallest
// `timeout DURATION` that stands right before a script or a shell the line
// launches, and whether the line's exit status is that launch's own (owns). A
// mutant that drops one of the rules turns its row's want around. The refusal
// the post hook builds on it (launchLimitFired) is only as sure as these rows:
// owns true is the one answer that lets a pass stand, so each row that says
// true is a line where a limit that fired would have ended the call 124, and
// each row that says false is a line where something else sets the status.
func TestLL1_LaunchLimit(t *testing.T) {
	for _, tc := range []struct {
		name, cmd string
		ms        int64
		owns, ok  bool
	}{
		// The line ends with the launch: its status is the line's.
		{"the launch is the whole line", `timeout 60 ./run-tests.sh`, 60000, true, true},
		{"after another command", `sleep 2; timeout 1 ./run-tests.sh`, 1000, true, true},
		{"after an and, a setup step", `./setup.sh && timeout 600 ./run-tests.sh`, 600000, true, true},
		{"after an and, a build", `make build && timeout 60 ./run-tests.sh`, 60000, true, true},
		{"after an echo", `echo start; timeout 60 ./t.sh`, 60000, true, true},
		{"the last stage of a pipe, fed by another command", `cat log | timeout 60 ./t.sh`, 60000, true, true},
		{"time after timeout, the whole line", `timeout 60 time ./t.sh`, 60000, true, true},
		{"a shell and its script, the whole line", `timeout 600 bash scripts/test.sh`, 600000, true, true},

		// Another command sets the status: timeout's 124 is lost, and the
		// limit is still the launch's.
		{"a pipe's tail", `timeout 60 ./run-tests.sh | tail -5`, 60000, false, true},
		{"an and, whose last item is another command", `timeout 60 ./run-tests.sh && ./deploy.sh`, 60000, false, true},
		{"an or, whose right side is an echo", `timeout 60 ./t.sh || echo failed`, 60000, false, true},
		{"a list, whose last item is an echo", `timeout 60 ./t.sh; echo done`, 60000, false, true},
		{"in the background", `timeout 60 ./t.sh &`, 60000, false, true},
		{"in a subshell", `(timeout 60 ./t.sh)`, 60000, false, true},
		{"time after timeout, behind a pipe", `timeout 60 time ./t.sh | tail`, 60000, false, true},
		{"time -p after timeout, behind a pipe", `timeout 60 time -p ./t.sh | tail`, 60000, false, true},
		{"a shell and its script, behind a pipe", `timeout 600 bash scripts/test.sh | tail`, 600000, false, true},
		{"pipefail does not make a pipe's status the launch's", `set -o pipefail; timeout 60 ./t.sh | tail`, 60000, false, true},
		// A quoted duration is a word the shell takes as written: the launch
		// is read (Command.word), which runnerPrefix's tokens do not.
		{"a quoted duration", `timeout "60" ./t.sh | tail`, 60000, false, true},

		// More than one launch behind a limit: the smallest limit, and no
		// status that is one launch's.
		{"two limits, the small one last", `timeout 60 ./a.sh; timeout 30 ./b.sh`, 30000, false, true},
		{"two limits, the small one first", `timeout 30 ./a.sh; timeout 60 ./b.sh`, 30000, false, true},
		{"a launch with no limit beside a limited one", `./t.sh | tail; timeout 7 ./u.sh | tail`, 7000, false, true},
		// The one in the background has a status of its own, and the last
		// item's run is not the only one the line holds.
		{"a launch in the background and one in the foreground", `timeout 60 ./a.sh & timeout 30 ./b.sh`, 30000, false, true},
		// The limit stands before the launch itself, not before another
		// command of the line.
		{"a limit on a runner is not a launch's", `timeout 5 go test ./... | tail; timeout 60 ./t.sh | tail`, 60000, false, true},

		// The unit and the fraction of a duration.
		{"the unit s", `timeout 90s ./t.sh | tail`, 90000, false, true},
		{"minutes", `timeout 2m ./t.sh | tail`, 120000, false, true},
		{"a fraction of a minute", `timeout 1.5m ./t.sh | tail`, 90000, false, true},
		{"a fraction of a second", `timeout 0.2 ./t.sh | tail`, 200, false, true},

		// No limit stands before a launch.
		{"zero is no limit", `timeout 0 ./t.sh`, 0, false, false},
		{"0s is no limit", `timeout 0s ./t.sh | tail`, 0, false, false},
		{"no limit on the line", `./t.sh | tail`, 0, false, false},
		{"a script asked for its help is no launch", `timeout 60 ./t.sh --help | tail`, 0, false, false},
		{"an option before the duration", `timeout -k 5 60 ./t.sh | tail`, 0, false, false},
		{"env before timeout", `env timeout 60 ./t.sh | tail`, 0, false, false},
		{"nohup before timeout", `nohup timeout 60 ./t.sh | tail`, 0, false, false},
		{"the word timeout as an argument", `echo timeout 60 ./t.sh`, 0, false, false},
		{"a script's own number is no duration", `echo timeout; ./t.sh 30 | tail`, 0, false, false},
		{"a runner is RunnerLimit's, not a launch", `timeout 60 go test ./... | tail`, 0, false, false},
		{"a limit on a runner and a launch with none", `timeout 60 go test ./... | tail; ./t.sh`, 0, false, false},
		{"a control byte in the line", "timeout 60 ./t.sh | tail\x07", 0, false, false},
		{"no command", ``, 0, false, false},

		// A line this does not read is never read as a line with no limit. The
		// parser refuses a select, and the words of its body still say the
		// limit: no status is the launch's. A walk that stops at a stage it
		// cannot name hides the limit that may stand past it: a limit of 0, which
		// no call is shorter than, and no launch owns.
		{"a line the parser refuses", `select x in a b; do timeout 60 ./t.sh; done`, 60000, false, true},
		{"a stage the walk cannot name, before a launch", `./a.sh; $X; timeout 60 ./b.sh | tail`, 0, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ms, owns, ok := LaunchLimit("Bash", bashInput(t, tc.cmd))
			if ms != tc.ms || owns != tc.owns || ok != tc.ok {
				t.Errorf("LaunchLimit(%q) = %d, %v, %v, want %d, %v, %v", tc.cmd, ms, owns, ok, tc.ms, tc.owns, tc.ok)
			}
		})
	}
}

// TestLL1_OnlyAShellToolsLineIsRead pins the two inputs that are no line: a
// tool that is not a shell, and an input that holds no command.
func TestLL1_OnlyAShellToolsLineIsRead(t *testing.T) {
	line := `{"command":"timeout 60 ./t.sh | tail"}`
	for _, tool := range []string{"Write", "Read", "mcp__x__run"} {
		if ms, owns, ok := LaunchLimit(tool, json.RawMessage(line)); ms != 0 || owns || ok {
			t.Errorf("LaunchLimit(%q, a command field) = %d, %v, %v, want 0, false, false", tool, ms, owns, ok)
		}
	}
	for _, raw := range []string{`[]`, `{}`, `{"command":7}`, `null`} {
		if ms, owns, ok := LaunchLimit("Bash", json.RawMessage(raw)); ms != 0 || owns || ok {
			t.Errorf("LaunchLimit(Bash, %s) = %d, %v, %v, want 0, false, false", raw, ms, owns, ok)
		}
	}
}

// TestLL1_TheDurationReadsAsTheRunnersDoes holds the two limit readers to one
// reading of a DURATION word: RunnerLimit (the limit on a hidden runner) and
// LaunchLimit (the limit on a launch) each read it through durationMS, so a
// duration that one reads and the other refuses is a drift between them. The
// quoted duration is the one named difference, pinned in TestLL1_LaunchLimit:
// LaunchLimit reads the words of a command, RunnerLimit its tokens.
func TestLL1_TheDurationReadsAsTheRunnersDoes(t *testing.T) {
	for _, tc := range []struct {
		d  string
		ms int64
		ok bool
	}{
		{"60", 60000, true},
		{"90s", 90000, true},
		{"1.5m", 90000, true},
		{"2h", 7200000, true},
		{"1d", 86400000, true},
		{"0.2", 200, true},
		{"0", 0, false},
		{"0s", 0, false},
		{"0.0", 0, false},
		{"0d", 0, false},
	} {
		t.Run(tc.d, func(t *testing.T) {
			runner, rok := RunnerLimit("Bash", bashInput(t, "timeout "+tc.d+" go test ./... | tail"))
			launcher, _, lok := LaunchLimit("Bash", bashInput(t, "timeout "+tc.d+" ./t.sh | tail"))
			if runner != tc.ms || rok != tc.ok {
				t.Errorf("RunnerLimit(timeout %s) = %d, %v, want %d, %v", tc.d, runner, rok, tc.ms, tc.ok)
			}
			if launcher != tc.ms || lok != tc.ok {
				t.Errorf("LaunchLimit(timeout %s) = %d, %v, want %d, %v", tc.d, launcher, lok, tc.ms, tc.ok)
			}
		})
	}
}
