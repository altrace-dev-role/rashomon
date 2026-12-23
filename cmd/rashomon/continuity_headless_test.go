package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// hdlPrompt is the user record claude -p writes for a prompt its caller gave
// it: promptSource "sdk" and no origin key, on this record or any other.
func hdlPrompt(uuid, parent, text string) string {
	return `{"type":"user","uuid":"` + uuid + `","parentUuid":` + cmpParent(parent) +
		`,"isSidechain":false,"promptSource":"sdk","message":{"role":"user","content":"` + text + `"},"entrypoint":"sdk-cli"}`
}

// hdlSession is a started session of the entrypoint given on a Claude Code
// whose compact row is open, with config.json's steer_headless set when
// optIn, and the path its transcript will be written at.
func hdlSession(t *testing.T, name, entrypoint string, optIn bool) (e *lessonEnv, session, transcript string) {
	t.Helper()
	e = newLessonEnv(t)
	t.Setenv("AI_AGENT", "claude-code_2-1-354_harness")
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", entrypoint)
	if optIn {
		if err := os.WriteFile(filepath.Join(e.root, store.FileConfig), []byte(`{"steer_headless":true}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	session = "sess-headless-" + name
	e.start(session)
	return e, session, filepath.Join(t.TempDir(), session+".jsonl")
}

// TestHEADLESS2_ACompactStartBriefsAClaudePSessionUnderTheOptIn: claude -p
// writes no origin key, so the default pass refuses its transcript and a
// compaction there restored nothing. Under steer_headless the start reads
// the caller's prompts and prints the briefing, both instructions, the later
// first, logged delivered under the last record, and the default pass is
// never called. Without the opt-in the same session and transcript are read
// by the default pass, once, and nothing is printed or logged, as before.
// Break: read a claude -p transcript by the default pass under the opt-in,
// or by its caller's prompts without it, and this fails.
func TestHEADLESS2_ACompactStartBriefsAClaudePSessionUnderTheOptIn(t *testing.T) {
	lines := []string{hdlPrompt("u1", "", cmpFirst), cmpAsst("a1", "u1"), hdlPrompt("u2", "a1", cmpSecond), cmpAsst("a2", "u2")}
	t.Run("opted in", func(t *testing.T) {
		e, session, tr := hdlSession(t, "on", "sdk-cli", true)
		calls := countRead(t)
		cmpWrite(t, tr, lines...)
		cmpWantBoth(t, "a claude -p compaction's start", cmpContext(t, e.compactStart(session, tr)))
		got := e.briefingLines(session)
		if len(got) != 1 || got[0].Key != "a2" || got[0].Event != "SessionStart" || got[0].State != "delivered" || *calls != 0 {
			t.Errorf("briefing lines = %+v, the default pass called %d times; want one delivered at SessionStart under a2 and no call", got, *calls)
		}
	})
	t.Run("not opted in", func(t *testing.T) {
		e, session, tr := hdlSession(t, "off", "sdk-cli", false)
		calls := countRead(t)
		cmpWrite(t, tr, lines...)
		out := e.compactStart(session, tr)
		if len(out) != 0 || len(e.briefingLines(session)) != 0 || *calls != 1 {
			t.Errorf("without the opt-in the start printed %q, logged %+v and called the default pass %d times; want nothing, none and 1", out, e.briefingLines(session), *calls)
		}
	})
}

// TestHEADLESS2_ASessionAtAPromptIsNotReadByACallersPrompts: the opt-in is
// to sessions nobody watches. A session at a prompt whose store holds it is
// read by the default pass all the same, so a transcript with no origin key
// is still refused there and the person is told so (P8 c), never the agent.
// Break: choose the reader by config.json alone, and this fails.
func TestHEADLESS2_ASessionAtAPromptIsNotReadByACallersPrompts(t *testing.T) {
	e, session, tr := hdlSession(t, "cli", "cli", true)
	cmpWrite(t, tr, hdlPrompt("u1", "", cmpFirst), cmpAsst("a1", "u1"))
	out := string(e.compactStart(session, tr))
	if !strings.Contains(out, "this session's transcript has no records in the form it reads.") || strings.Contains(out, "additionalContext") || cmpSaid(out) {
		t.Errorf("a session at a prompt printed %q; want the line that says nothing was restored, and no briefing", out)
	}
}

// TestHEADLESS2_AResumedClaudePSessionIsBriefedAtItsFirstPrompt: a resume
// arms on the last compact_boundary alone, and the armed prompt's full pass
// is the session's too: under the opt-in the first prompt after the resume
// gives the briefing a compaction's start never gave, under the row's uuid.
// Break: read the armed prompt's transcript by the default pass whatever the
// session, and this fails.
func TestHEADLESS2_AResumedClaudePSessionIsBriefedAtItsFirstPrompt(t *testing.T) {
	e, session, tr := hdlSession(t, "resume", "sdk-cli", true)
	cmpWrite(t, tr, hdlPrompt("u1", "", cmpFirst), cmpAsst("a1", "u1"), cmpRow("b1"), cmpSummary("s1", "b1"))
	if e.startAt(session, tr, "resume"); !e.armed(session) {
		t.Fatal("the resume left no marker for a briefing never given")
	}
	p := e.promptAt(session, "p1", "carry on", tr)
	got := e.briefingLines(session)
	if !strings.Contains(p.context, "'"+cmpFirst+"'") || len(got) != 1 || got[0].Key != "b1" || got[0].Event != "UserPromptSubmit" || got[0].State != "delivered" {
		t.Errorf("the first prompt printed %q and logged %+v; want the briefing, delivered at the prompt under b1", p.stdout, got)
	}
}
