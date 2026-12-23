package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	hlPrint    = "CLAUDE_CODE_ENTRYPOINT=sdk-cli"
	hlConfigOn = `{"steer_headless":true}`
	// hlVar once stood for the config key. A repository's committed settings
	// can set a variable, so nothing reads it.
	hlVar     = "RASHOMON_STEER_HEADLESS=1"
	hlProgram = "CLAUDE_AGENT_SDK_VERSION=0.3.316"
	// hlNotice is the one line a claude -p session prints today in place of
	// its first note.
	hlNotice = "rashomon: a note was built and not sent to the agent (Claude Code 2.1.280, PostToolUse; " +
		"delivery verified from 2.1.280): claude -p and SDK sessions receive no notes by design. Shown once per session."
)

// hlCase is one session nobody watches: its environment, the config.json it
// reads ("" for none), and whether its notes reach the agent.
type hlCase struct {
	name   string
	env    []string
	config string
	sent   bool
}

func hlCases() []hlCase {
	return []hlCase{
		{"claude -p", []string{hlPrint}, "", false},
		{"claude -p, the config", []string{hlPrint}, hlConfigOn, true},
		{"claude -p, the variable alone", []string{hlPrint, hlVar}, "", false},
		{"claude -p, the config says false, the variable 1", []string{hlPrint, hlVar}, `{"steer_headless":false}`, false},
		{"claude -p under CI, the config", []string{hlPrint, "CI=true"}, hlConfigOn, true},
		{"claude -p, the config, steer off", []string{hlPrint}, `{"steer_headless":true,"steer_user":"off"}`, false},
	}
}

func (e *env) hlConfig(body string) {
	e.t.Helper()
	if body == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(e.home, "config.json"), []byte(body), 0o600); err != nil {
		e.t.Fatal(err)
	}
}

// hlMasked lands an edit and call 3060's line, and returns what the line's
// post printed.
func (e *env) hlMasked(env ...string) string {
	e.t.Helper()
	if res := e.stCall("toolu_e", "Edit", stEdit, 0, env...); res.stdout != "" {
		e.t.Fatalf("premise: the edit's post printed %q", res.stdout)
	}
	return e.maBash("toolu_v", maCall3060(e.t, "/tmp/project"), "vet is not allowed directly", env...)
}

// TestHeadless_ThePromptsNoteFollowsTheOptIn: a claude -p prompt carries the
// note to the agent only where the person opted in, and its steer line says
// unattended either way. Break: open the mirror and leave ED-9's clamp.
func TestHeadless_ThePromptsNoteFollowsTheOptIn(t *testing.T) {
	for _, c := range hlCases() {
		t.Run(c.name, func(t *testing.T) {
			e := newSteerEnv(t)
			e.ruleProject()
			e.hlConfig(c.config)
			_, out := e.prompt(e.cwd, "fix the nil check in "+pf1bPath, "prompt-2", c.env...)
			if got := out.HookSpecificOutput.AdditionalContext; (got != "") != c.sent {
				t.Errorf("the agent was told %q, want a note: %v", got, c.sent)
			}
			lines := e.steerLines()
			if len(lines) != 1 || lines[0].str("attendance") != "unattended" {
				t.Fatalf("steer lines %v, want one, unattended", lines)
			}
			if got := lines[0].str("suppressed_by") == ""; got != c.sent {
				t.Errorf("suppressed_by %q, want none: %v", lines[0].str("suppressed_by"), c.sent)
			}
		})
	}
}

// TestHeadless_ThePostsNoteFollowsTheOptIn: the same for the note after a
// call. With no opt-in the post prints today's one line for the person, byte
// for byte, and nothing for the agent. Break: read the opt-in on the prompt
// path alone.
func TestHeadless_ThePostsNoteFollowsTheOptIn(t *testing.T) {
	for _, c := range hlCases() {
		t.Run(c.name, func(t *testing.T) {
			e := newSteerEnv(t)
			e.hlConfig(c.config)
			stdout := e.hlMasked(c.env...)
			if got := strings.Contains(stdout, `"additionalContext"`); got != c.sent {
				t.Errorf("the post printed %q, want a note for the agent: %v", stdout, c.sent)
			}
			if c.sent && !strings.Contains(maText(t, stdout), maMaskedVet) {
				t.Errorf("the post printed %q, want %q", stdout, maMaskedVet)
			}
			if c.config == "" && !c.sent && !printsOnly(stdout, hlNotice) {
				t.Errorf("the post printed %q, want today's line alone: %q", stdout, hlNotice)
			}
		})
	}
	t.Run("CI at a prompt", func(t *testing.T) {
		if out := newSteerEnv(t).hlMasked("CI=true"); out != "" {
			t.Errorf("no opt-in: the post printed %q, want nothing", out)
		}
		if out := newSteerEnv(t).hlMasked("CI=true", hlVar); out != "" {
			t.Errorf("the variable alone: the post printed %q, want nothing", out)
		}
		e := newSteerEnv(t)
		e.hlConfig(hlConfigOn)
		if out := e.hlMasked("CI=true"); !strings.Contains(out, `"additionalContext"`) {
			t.Errorf("the opt-in: the post printed %q, want a note for the agent", out)
		}
	})
}

// TestHeadless_TheOptInRecordsNoProgramThePersonDeclined: an Agent SDK program
// is recorded only on a y to the consent screen's second question, and the
// opt-in is not that y: the program's call prints and writes nothing. Break:
// read the opt-in before the consent answer.
func TestHeadless_TheOptInRecordsNoProgramThePersonDeclined(t *testing.T) {
	e := newSteerEnv(t)
	e.hlConfig(hlConfigOn)
	if out := e.hlMasked(hlPrint, hlProgram); out != "" {
		t.Errorf("the program's post printed %q, want nothing", out)
	}
	for _, r := range e.read(testSession, "records.ndjson") {
		if id := r.str("tool_use_id"); id == "toolu_e" || id == "toolu_v" {
			t.Errorf("the program's call was recorded: %s", r.raw)
		}
	}
}
