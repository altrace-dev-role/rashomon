package acceptance

// A session whose start rashomon did not see, on a machine with no agreement
// to notes on file, prints nothing of why every note to the agent is held.
// The plugin records the agreement at its SessionStart, so a plugin turned on
// inside a running session never reached it: its calls are recorded, and no
// note reaches the agent. The prompt now says so once per session, on the
// user channel alone, and only at a prompt that prints nothing else.
//
// Each row that prints nothing is followed by a control: the same state with
// the one blocker taken away, after which the line prints. Silence alone is
// what a broken feature also shows.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// nsLine is what the person is told, as it prints: two lines of one
// systemMessage, joined by a newline.
const nsLine = "rashomon: it did not see this session start, so notes to the agent are off.\n" +
	"If you just turned the plugin on, start claude again. Shown once per session."

// nsPrompt is the plugin's prompt entry for session at promptID, with args
// after `recap pending`, and what it printed: "" for nothing, else the
// systemMessage of an object that holds that key alone. A prompt's printed
// object may carry nothing for the model, so any other key fails the test.
func (e *env) nsPrompt(fx *pluginFixture, session, promptID string, args ...string) string {
	e.t.Helper()
	return e.nsPromptEnv(fx, session, promptID, nil, args...)
}

// nsPromptEnv is nsPrompt with extraEnv after the plugin run's own variables.
func (e *env) nsPromptEnv(fx *pluginFixture, session, promptID string, extraEnv []string, args ...string) string {
	e.t.Helper()
	payload := fmt.Sprintf(`{"session_id":%q,"hook_event_name":"UserPromptSubmit","transcript_path":"/tmp/transcripts/%s.jsonl",`+
		`"cwd":"/tmp/project","permission_mode":"default","prompt":"thanks","prompt_id":%q}`, session, session, promptID)
	cmd := exec.Command(fx.bin, append([]string{"recap", "pending"}, args...)...)
	cmd.Stdin = strings.NewReader(payload)
	cmd.Env = e.environ(append([]string{"CI=", stNow304}, extraEnv...)...)
	cmd.Dir = e.cwd
	res := e.wait(cmd)
	if res.exitCode != 0 {
		e.t.Fatalf("recap pending via the plugin binary: exit %d, stderr %q", res.exitCode, res.stderr)
	}
	if res.stdout == "" {
		return ""
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(res.stdout), &out); err != nil {
		e.t.Fatalf("recap pending printed %q, not the hook's JSON: %v", res.stdout, err)
	}
	msg, _ := out["systemMessage"].(string)
	if len(out) != 1 || msg == "" {
		e.t.Fatalf("recap pending printed %q; want a systemMessage alone, 0 B to the model", res.stdout)
	}
	return msg
}

// nsCall is one clean tool call of testSession through the plugin's binary,
// the session's first record. It writes no fired-SessionStart marker: the
// session's start is the thing that never ran.
func (e *env) nsCall(fx *pluginFixture) {
	e.t.Helper()
	e.pcCall(fx, "toolu_ns1", "Bash", map[string]any{"command": "git status --short"}, 0)
}

// nsMarked is whether session holds the line's marker.
func (e *env) nsMarked(session string) bool {
	e.t.Helper()
	_, err := os.Stat(filepath.Join(e.home, "runs", session, store.FileNoticeNoStart))
	if err != nil && !os.IsNotExist(err) {
		e.t.Fatal(err)
	}
	return err == nil
}

// nsSilent fails the test unless the prompt printed nothing and the session
// holds no marker for the line.
func (e *env) nsSilent(what, printed string) {
	e.t.Helper()
	if printed != "" {
		e.t.Errorf("%s: printed %q, want nothing", what, printed)
	}
	if e.nsMarked(testSession) {
		e.t.Errorf("%s: the session holds the line's marker, want none taken", what)
	}
}

// TestNoStart_SaysSoOnTheFirstQuietPromptOfASessionWithNoStart: the plugin is
// on, no agreement is on file, the session recorded a call and no start. The
// prompt prints the two lines, user channel only, and the session holds the
// marker. Break: print nothing, or take no marker.
func TestNoStart_SaysSoOnTheFirstQuietPromptOfASessionWithNoStart(t *testing.T) {
	e, fx := pcEnv(t)
	e.nsCall(fx)
	if e.nsMarked(testSession) {
		t.Fatal("premise: the session holds the line's marker before any prompt")
	}
	if got := e.nsPrompt(fx, testSession, "p1"); got != nsLine {
		t.Errorf("the prompt printed %q, want %q", got, nsLine)
	}
	if !e.nsMarked(testSession) {
		t.Error("the line printed and the session holds no marker for it")
	}
}

// TestNoStart_SaysItOncePerSession: the line printed at one prompt, and the
// next prompts of the session print nothing. Break: take no marker, or print
// the line at every prompt.
func TestNoStart_SaysItOncePerSession(t *testing.T) {
	e, fx := pcEnv(t)
	e.nsCall(fx)
	if got := e.nsPrompt(fx, testSession, "p1"); got != nsLine {
		t.Fatalf("premise: the first prompt printed %q, want the line", got)
	}
	for i := 2; i <= 3; i++ {
		if got := e.nsPrompt(fx, testSession, "p1"); got != "" {
			t.Errorf("prompt %d of the session printed %q, want the line said once", i, got)
		}
	}
}

// TestNoStart_SaysSoAtANewTurnWhoseCatchUpHasNothingToSay: a prompt that opens
// a new turn after a clean call reaches the catch-up, which has nothing to
// say with the summary off and no problem to name, so the line prints there
// too. This is the prompt that the catch-up's own decision, and not the
// mid-turn exit, leaves quiet. Break: ask for the print only where a joined
// notice is due.
func TestNoStart_SaysSoAtANewTurnWhoseCatchUpHasNothingToSay(t *testing.T) {
	e, fx := pcEnv(t)
	e.nsCall(fx)
	if res := e.run("", nil, "summary", "off"); res.exitCode != 0 {
		t.Fatalf("summary off: exit %d, stderr %q", res.exitCode, res.stderr)
	}
	if got := e.nsPrompt(fx, testSession, "p2"); got != nsLine {
		t.Errorf("the next turn's prompt printed %q, want %q (if the catch-up spoke, its line is shown here)", got, nsLine)
	}
}

// TestNoStart_WaitsForAPromptTheCatchUpDoesNotSpeakOn: a call that began and
// never ended gives the next turn's prompt a line of its own, and the no-start
// line does not join it: it prints nothing, leaves its marker, and prints at
// the prompt after. Break: join the line to another line, or take its marker
// where it does not print.
func TestNoStart_WaitsForAPromptTheCatchUpDoesNotSpeakOn(t *testing.T) {
	e, fx := pcEnv(t)
	pre := stPayload(t, "PreToolUse", "toolu_ns2", "Bash", map[string]any{"command": "git status --short"}, nil)
	if res := e.pcRun(fx, pre, "hook"); res.exitCode != 0 {
		t.Fatalf("hook: exit %d, stderr %q", res.exitCode, res.stderr)
	}
	got := e.nsPrompt(fx, testSession, "p2")
	if got == "" {
		t.Fatal("premise: the catch-up for a call that never ended printed nothing")
	}
	if strings.Contains(got, "did not see this session start") {
		t.Errorf("the catch-up line carries the no-start line: %q", got)
	}
	if e.nsMarked(testSession) {
		t.Error("the prompt whose catch-up spoke took the no-start marker, so the line is lost")
	}
	if got := e.nsPrompt(fx, testSession, "p3"); got != nsLine {
		t.Errorf("the prompt after printed %q, want %q", got, nsLine)
	}
}

// TestNoStart_ASessionOnAMachineThatAgreedHasNoLineToSay: another session's
// start recorded the agreement, so notes reach the agent and there is nothing
// to say about them. Control: with the agreement taken away, the same prompt
// prints the line. Break: drop the agreement check.
func TestNoStart_ASessionOnAMachineThatAgreedHasNoLineToSay(t *testing.T) {
	e, fx := pcEnv(t)
	e.pcStart(fx, "sess-0")
	e.nsCall(fx)
	e.nsSilent("a machine with the agreement on file", e.nsPrompt(fx, testSession, "p1"))
	e.steerMarker("")
	if got := e.nsPrompt(fx, testSession, "p1"); got != nsLine {
		t.Fatalf("control: with no agreement on file the prompt printed %q, want %q", got, nsLine)
	}
}

// TestNoStart_ASessionWhoseStartWasSeenHasNoLineToSay: the session's
// SessionStart ran, whatever it recorded, and the line says it did not. A
// start that ran leaves its fired marker. Control: with the marker gone, the
// same prompt prints the line. Break: drop the start check.
func TestNoStart_ASessionWhoseStartWasSeenHasNoLineToSay(t *testing.T) {
	e, fx := pcEnv(t)
	e.nsCall(fx)
	started := filepath.Join(e.home, "runs", testSession, store.FileFiredPrefix+install.EventSessionStart)
	if err := os.WriteFile(started, []byte("1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.nsSilent("a session whose start ran", e.nsPrompt(fx, testSession, "p1"))
	if err := os.Remove(started); err != nil {
		t.Fatal(err)
	}
	if got := e.nsPrompt(fx, testSession, "p1"); got != nsLine {
		t.Fatalf("control: with no start marker the prompt printed %q, want %q", got, nsLine)
	}
}

// TestNoStart_ASettingsEntryHasNoLineToSay: the line is the plugin's: only
// its start records the agreement. A settings entry carries --install and
// its person agreed at the consent screen, so a gap there is another matter.
// Control: the same prompt without the marker prints the line. Break: drop
// the plugin-entry check.
func TestNoStart_ASettingsEntryHasNoLineToSay(t *testing.T) {
	e, fx := pcEnv(t)
	e.nsCall(fx)
	e.nsSilent("a settings entry's prompt", e.nsPrompt(fx, testSession, "p1", "--install", e.installID()))
	if got := e.nsPrompt(fx, testSession, "p1"); got != nsLine {
		t.Fatalf("control: the plugin's own prompt printed %q, want %q", got, nsLine)
	}
}

// TestNoStart_APromptWithNoSessionIdHasNoLineToSay: a payload that names no
// session has no run to hold the marker, and prints nothing of it. Control:
// the same state with the session named prints the line.
func TestNoStart_APromptWithNoSessionIdHasNoLineToSay(t *testing.T) {
	e, fx := pcEnv(t)
	e.nsCall(fx)
	e.nsSilent("a prompt with no session id", e.nsPrompt(fx, "", "p1"))
	if got := e.nsPrompt(fx, testSession, "p1"); got != nsLine {
		t.Fatalf("control: the named session's prompt printed %q, want %q", got, nsLine)
	}
}

// TestNoStart_TheOffArmPrintsNothingAndTakesNoMarker: the operator's off arm
// withholds every hook print, this line too, and the session keeps its marker
// for the arm's return. Control: with the variable unset, the same prompt
// prints the line. Break: drop the arm check.
func TestNoStart_TheOffArmPrintsNothingAndTakesNoMarker(t *testing.T) {
	e, fx := pcEnv(t)
	e.nsCall(fx)
	// The variable names an arm only on a lab store.
	if err := store.WriteLab(e.home); err != nil {
		t.Fatal(err)
	}
	off := []string{hook.EnvSteerArm + "=off"}
	e.nsSilent("the off arm", e.nsPromptEnv(fx, testSession, "p1", off))
	if got := e.nsPrompt(fx, testSession, "p1"); got != nsLine {
		t.Fatalf("control: with the arm unset the prompt printed %q, want %q", got, nsLine)
	}
}
