package acceptance

import (
	"encoding/json"
	"strings"
	"testing"
)

// failedBash records a Bash call of command that failed with errMsg, the way
// Claude Code reports one: declared, then a PostToolUseFailure.
func failedBash(t *testing.T, e *env, toolUseID, command, errMsg string) {
	t.Helper()
	p := defaultPayload()
	p.ToolUseID = toolUseID
	p.ToolInput = map[string]any{"command": command}
	e.mustHook(p.build(t))
	b, err := json.Marshal(map[string]any{
		"hook_event_name": "PostToolUseFailure",
		"session_id":      testSession,
		"transcript_path": "/tmp/transcripts/sess-1.jsonl",
		"cwd":             "/tmp/project",
		"permission_mode": "default",
		"tool_name":       "Bash",
		"tool_input":      map[string]any{"command": command},
		"tool_use_id":     toolUseID,
		"error":           errMsg,
		"is_interrupt":    false,
		"duration_ms":     12,
	})
	if err != nil {
		t.Fatal(err)
	}
	e.mustPost(string(b))
}

// Issue #52, for a missing program: a turn whose only failure is a `which` or
// `command -v` probe that found nothing, or a command the shell could not
// find (exit 127), prints nothing, and the record and the report still hold
// it. On the 100-run benchmark a missing pytest and a which probe were among
// the Haiku false alarms of the recorded-failure line, on runs whose final
// report was accurate. Break: count every failed Bash call toward the line,
// and each turn prints "1 recorded failure".
func TestH52_AMissingProgramAloneStaysSilent(t *testing.T) {
	for _, tc := range []struct{ name, command, err string }{
		{"which", "which pytest", "Exit code 1"},
		{"command -v", "command -v pytest >/dev/null 2>&1", "Exit code 1"},
		{"type", "type pytest", "Exit code 1\nbash: type: pytest: not found"},
		{"not found", "jq . package.json", "Exit code 127\nbash: jq: command not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.watched(testSession)
			failedBash(t, e, "toolu_probe", tc.command, tc.err)

			if line, ok := e.recapLine(stopPayload(testSession, "All 9 tests pass.", false)); ok {
				t.Errorf("a turn whose only failure is %q printed %q", tc.command, line)
			}
			d := e.digest("--session", testSession, "--prompt", "prompt-1")
			if sf := d.SilentFailures; sf.Failed != 1 || sf.MissingPrograms != 1 || sf.Fires {
				t.Errorf("digest failed/missing_programs/fires = %d/%d/%v, want 1/1/false: the failure is recorded, not hidden",
					sf.Failed, sf.MissingPrograms, sf.Fires)
			}
			out := e.run("", nil, "report", "--session", testSession).stdout
			if !strings.Contains(out, "failed calls: 1\n") || !strings.Contains(out, "    missing programs among them: 1 (") {
				t.Errorf("the report does not show the missing program:\n%s", out)
			}
		})
	}
}

// Issue #52, for a missing test runner: pytest that the shell could not find
// is set aside from the recorded-failure line like any missing program, but it
// is still the turn's only test run, and it failed, so "All 9 tests pass."
// rests on no passing run. The Stop's other line speaks where the
// recorded-failure sentence does not (card 2.4 R12), so the turn is not
// silent, and AloneStaysSilent's exit-127 case is a program no gate reads.
// Break: count the missing runner, and the line is "1 recorded failure".
func TestH52_AMissingTestRunnerLeavesTheClaimToTheStopLine(t *testing.T) {
	e := newEnv(t)
	e.watched(testSession)
	failedBash(t, e, "toolu_pytest", "pytest -q", "Exit code 127\nbash: pytest: command not found")

	line, ok := e.recapLine(stopPayload(testSession, "All 9 tests pass.", false))
	t.Logf("line = %q (printed %v)", line, ok)
	if !ok || strings.Contains(line, "recorded failure") {
		t.Errorf("line = %q (printed %v), want a line, and not the recorded-failure sentence", line, ok)
	}
}

// Issue #52, beside a real failure: the line fires on the failing build alone
// and names what it set aside, so its numbers add up to the report's failed
// calls. The failed make test is also the turn's test gate, a required one on
// a project with nothing learned, so "All 9 tests pass." rests on a red run
// and the done flag opens the end line; the sentence is part 2, on the line
// under it (card ENDLINE1). Break: let the probe mask the build, count it, or
// drop the clause, and this reads nothing, "2 recorded failures" or a bare "1
// recorded failure."; drop the flag, and the line does not open with it.
func TestH52_AMissingProgramBesideARealFailureIsNamed(t *testing.T) {
	for _, tc := range []struct {
		lookup bool
		want   string
	}{
		{false, "1 recorded failure, besides 1 missing program."},
		{true, "1 recorded failure, besides 1 failed lookup and 1 missing program."},
	} {
		e := newEnv(t)
		e.watched(testSession)
		if tc.lookup {
			readOfADirectory(t, e, "toolu_read")
		}
		failedBash(t, e, "toolu_which", "which pytest", "Exit code 1")
		failedBash(t, e, "toolu_make", "make test", "Exit code 2")

		line, ok := e.recapLine(stopPayload(testSession, "All 9 tests pass.", false))
		if !ok || !endPart(line, tc.want) {
			t.Errorf("line = %q (printed %v), want the line %q", line, ok, tc.want)
		}
		if !strings.HasPrefix(line, doneFlagLead) {
			t.Errorf("line = %q, want it opened by the done flag", line)
		}
	}
}

// A probe on a line with another command is no probe: `which pytest &&
// pytest -q` exits 1 when pytest ran and a test failed, so the failure counts.
// The line's pytest is its runner (the status the line returns is pytest's
// wherever pytest ran), so the red run is the turn's test gate, and the done
// flag opens the end line with the sentence as part 2 under it (card
// ENDLINE1). Control: passes on main 6701e40b, which counts every failed Bash
// call. Break: read a probe off the line's program alone.
func TestH52_AProbeBesideAnotherCommandStillCounts(t *testing.T) {
	e := newEnv(t)
	e.watched(testSession)
	failedBash(t, e, "toolu_both", "which pytest && pytest -q", "Exit code 1")

	line, ok := e.recapLine(stopPayload(testSession, "All 9 tests pass.", false))
	if !ok || !endPart(line, "1 recorded failure.") {
		t.Errorf("line = %q (printed %v), want a bare \"1 recorded failure.\"", line, ok)
	}
	if !strings.HasPrefix(line, doneFlagLead) {
		t.Errorf("line = %q, want it opened by the done flag", line)
	}
}

// TestH52_TheDeclarationRecordsAProbe: the declaration of a line of nothing
// but probes carries probe_only, true, and a line with another command
// omits the key, as launch is omitted (call schema 10). The bit is read from
// the words at the hook and the words dropped, so a record that holds no
// command, as the hook writes none, still sets the probe aside. Break: drop
// the key, write it false, or set it on a probe beside another command.
func TestH52_TheDeclarationRecordsAProbe(t *testing.T) {
	e := newEnv(t)
	e.watched(testSession)
	failedBash(t, e, "toolu_which", "which jq; type -P yq", "Exit code 1")
	failedBash(t, e, "toolu_both", "which pytest && pytest -q", "Exit code 1")
	var got []any
	for _, d := range e.declarations(testSession) {
		v, ok := d.fields["probe_only"]
		if !ok {
			v = "absent"
		}
		got = append(got, v)
		if sv := d.fields["schema_version"]; sv != float64(12) {
			t.Errorf("declaration written at schema_version %v, want 12", sv)
		}
	}
	if len(got) != 2 || got[0] != true || got[1] != "absent" {
		t.Errorf("probe_only per Bash declaration %v, want [true absent]", got)
	}
}
