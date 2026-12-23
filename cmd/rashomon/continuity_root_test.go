package main

import (
	"strings"
	"testing"
)

// The ROOT1 tests' typed lines: what the person first asks for, and a later
// ask. Neither holds a standing phrase, so the clause pass finds no directive
// in the session.
const (
	rootAsk   = "fix the login test"
	rootLater = "now add one for logout"
)

// TestROOT1_ACompactStartSaysWhatThePersonFirstAskedFor: in a session where
// the person stated no lasting instruction, a compact start still briefs:
// the briefing quotes the opening of the first line the person typed, read by
// the real pass, and no later ask. Its steer line holds the quote's length
// and keyed digest, and no file under the store root holds the words (D160).
// Break: brief only where a directive stands, quote a later line, or record
// the words, and this fails.
func TestROOT1_ACompactStartSaysWhatThePersonFirstAskedFor(t *testing.T) {
	e, session, tr := cmp1Session(t, "root")
	calls := countRead(t)
	cmpWrite(t, tr, cmpUser("u1", "", rootAsk), cmpAsst("a1", "u1"), cmpUser("u2", "a1", rootLater), cmpAsst("a2", "u2"))

	ctx := cmpContext(t, e.compactStart(session, tr))
	if !strings.HasPrefix(ctx, "rashomon record: the person's words") || !strings.HasSuffix(ctx, "\n'"+rootAsk+"'") || strings.Contains(ctx, rootLater) {
		t.Fatalf("additionalContext = %q; want the briefing whose one quote is %q", ctx, rootAsk)
	}
	if *calls != 1 {
		t.Errorf("the transcript was read %d times, want 1", *calls)
	}
	lines := e.briefingLines(session)
	if len(lines) != 1 || lines[0].Key != "a2" || lines[0].State != "delivered" ||
		!strings.HasSuffix(lines[0].ModelText, "\na quote of 18 bytes") || len(lines[0].Slots["said1"]) == 0 {
		t.Fatalf("briefing lines = %+v; want one delivered under a2 that holds a quote of 18 bytes", lines)
	}
	if hits := storeHolding(t, e.root, rootAsk, rootLater); len(hits) > 0 {
		t.Errorf("the store holds the person's words: %v", hits)
	}
	if again := e.compactStart(session, tr); len(again) != 0 {
		t.Errorf("a second start at the same compaction printed %q; want nothing", again)
	}
}

// TestROOT1_AResumePromptSaysWhatThePersonFirstAskedFor: where the compact
// start could not give the briefing (a Claude Code whose compact row is
// closed), the resumed session's first prompt gives it, and with no lasting
// instruction in the session it still quotes what the person first asked for.
// Break: let the armed prompt brief only where a directive stands, and this
// fails.
func TestROOT1_AResumePromptSaysWhatThePersonFirstAskedFor(t *testing.T) {
	e, session, tr := cmp1Session(t, "root-resume")
	t.Setenv("AI_AGENT", "claude-code_2-1-279_harness")
	cmpWrite(t, tr, cmpUser("u1", "", rootAsk), cmpAsst("a1", "u1"))
	if out := e.compactStart(session, tr); strings.Contains(string(out), "additionalContext") {
		t.Fatalf("premise: the closed compact row printed %s", out)
	}
	cmpWrite(t, tr, cmpRow("b1"), cmpSummary("s1", "b1"))
	t.Setenv("AI_AGENT", "claude-code_2-1-316_harness")
	if e.startAt(session, tr, "resume"); !e.armed(session) {
		t.Fatal("the resume left no marker for a briefing never given")
	}
	p := e.promptAt(session, "p1", "carry on", tr)
	if !strings.HasSuffix(p.context, "\n'"+rootAsk+"'") || !strings.Contains(p.system, rootAsk) {
		t.Errorf("the first prompt printed %q; want the briefing that quotes %q to the model, and its mirror", p.stdout, rootAsk)
	}
}
