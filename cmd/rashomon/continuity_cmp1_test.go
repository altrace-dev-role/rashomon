package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/directive"
)

// The two lasting instructions the CMP1 tests type. They share no content
// word, so neither can replace the other in the clause pass, and a briefing
// holds both, the later typed first.
const (
	cmpFirst  = "always run vet before merges"
	cmpSecond = "never push to main"
)

// cmpParent is a record's parentUuid value: null for a root, else the uuid.
func cmpParent(parent string) string {
	if parent == "" {
		return "null"
	}
	return `"` + parent + `"`
}

// cmpUser is a line the person typed, in the form the real pass reads.
func cmpUser(uuid, parent, text string) string {
	return `{"type":"user","uuid":"` + uuid + `","parentUuid":` + cmpParent(parent) +
		`,"origin":{"kind":"human"},"message":{"role":"user","content":"` + text + `"}}`
}

// cmpAsst is an assistant record.
func cmpAsst(uuid, parent string) string {
	return `{"type":"assistant","uuid":"` + uuid + `","parentUuid":` + cmpParent(parent) +
		`,"message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`
}

// cmpRow is the compact_boundary row of a compaction.
func cmpRow(uuid string) string {
	return `{"type":"system","subtype":"compact_boundary","uuid":"` + uuid + `","parentUuid":null,"content":"Conversation compacted"}`
}

// cmpSummary is the summary record Claude Code writes after the row.
func cmpSummary(uuid, parent string) string {
	return `{"type":"user","uuid":"` + uuid + `","parentUuid":` + cmpParent(parent) +
		`,"isCompactSummary":true,"message":{"role":"user","content":"a summary"}}`
}

// cmpAttach is an attachment record, one a hook leaves behind.
func cmpAttach(uuid, parent string) string {
	return `{"type":"attachment","uuid":"` + uuid + `","parentUuid":` + cmpParent(parent) + `,"attachment":{"type":"hook_success"}}`
}

// cmpWrite appends lines to the transcript at path, one to a line, as Claude
// Code grows the file between its hooks.
func cmpWrite(t *testing.T, path string, lines ...string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(strings.Join(lines, "\n") + "\n"); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// countRead reads through the real pass and counts its calls, until the test
// ends. The CMP1 tests never stand a Reading in: the cut and the window they
// pin are the real pass's.
func countRead(t *testing.T) *int {
	t.Helper()
	calls := 0
	was := readAt
	readAt = func(transcript string, capBytes int64) (directive.Reading, error) {
		calls++
		return directive.ReadAt(transcript, capBytes)
	}
	t.Cleanup(func() { readAt = was })
	return &calls
}

// cmp1Session is a started session on a Claude Code whose compact row is open
// (2.1.316), and the path its transcript will be written at.
func cmp1Session(t *testing.T, name string) (e *lessonEnv, session, transcript string) {
	t.Helper()
	e = newLessonEnv(t)
	t.Setenv("AI_AGENT", "claude-code_2-1-316_harness")
	session = "sess-cmp1-" + name
	e.start(session)
	return e, session, filepath.Join(t.TempDir(), session+".jsonl")
}

// cmpContext is what a start printed to the agent, or "" when it printed no
// briefing.
func cmpContext(t *testing.T, out []byte) string {
	t.Helper()
	if len(out) == 0 {
		return ""
	}
	var o startOutput
	if err := json.Unmarshal(out, &o); err != nil {
		t.Fatalf("stdout %q: %v", out, err)
	}
	return o.HookSpecificOutput.AdditionalContext
}

// cmpWantBoth fails the test unless ctx is the briefing that holds both
// instructions, the later typed first.
func cmpWantBoth(t *testing.T, what, ctx string) {
	t.Helper()
	first, second := strings.Index(ctx, "'"+cmpFirst+"'"), strings.Index(ctx, "'"+cmpSecond+"'")
	if !strings.HasPrefix(ctx, "rashomon record: the person's words") || first < 0 || second < 0 || second > first {
		t.Errorf("%s: additionalContext = %q; want the briefing with %q, then %q", what, ctx, cmpSecond, cmpFirst)
	}
}

// cmpSaid reports whether text holds either instruction.
func cmpSaid(text string) bool {
	return strings.Contains(text, cmpFirst) || strings.Contains(text, cmpSecond)
}

// TestCMP1_AFirstCompactionBriefsBeforeItsRowExists: Claude Code writes a
// compaction's compact_boundary row only after its SessionStart hooks have
// run, so at a session's first compaction the transcript the start reads
// holds no row at all. The start prints the briefing all the same, both
// instructions, the later first, and logs one delivered line at SessionStart
// keyed by the uuid of the last record in the file (CMP1). Break: need a
// compact_boundary at the start, key the line by anything else, or quote
// fewer than the file holds, and this fails.
func TestCMP1_AFirstCompactionBriefsBeforeItsRowExists(t *testing.T) {
	e, session, tr := cmp1Session(t, "first")
	cmpWrite(t, tr, cmpUser("u1", "", cmpFirst), cmpAsst("a1", "u1"), cmpUser("u2", "a1", cmpSecond), cmpAsst("a2", "u2"))
	cmpWantBoth(t, "the first compaction's start", cmpContext(t, e.compactStart(session, tr)))
	lines := e.briefingLines(session)
	if len(lines) != 1 || lines[0].Key != "a2" || lines[0].Event != "SessionStart" || lines[0].State != "delivered" {
		t.Errorf("briefing lines = %+v; want one delivered at SessionStart under a2, the last record", lines)
	}
}

// TestCMP1_ACompactionWithNoRowIsBriefedOnce: a second start at the same end
// of the file prints nothing and adds no line, as one at the same row does
// (D-b). Break: drop the dedupe for a cut that is not a row, or key it so a
// repeat is a new compaction, and this fails.
func TestCMP1_ACompactionWithNoRowIsBriefedOnce(t *testing.T) {
	e, session, tr := cmp1Session(t, "once")
	cmpWrite(t, tr, cmpUser("u1", "", cmpFirst), cmpAsst("a1", "u1"), cmpUser("u2", "a1", cmpSecond), cmpAsst("a2", "u2"))
	cmpWantBoth(t, "the first start", cmpContext(t, e.compactStart(session, tr)))
	if out := e.compactStart(session, tr); len(out) != 0 {
		t.Errorf("the second start at the same end of the file printed %s; want nothing", out)
	}
	if n := len(e.briefingLines(session)); n != 1 {
		t.Errorf("%d briefing lines; want the one", n)
	}
}

// TestCMP1_ARowWrittenAfterTheStartIsNotABriefingOwed: after a compact start
// briefed under the last record, Claude Code writes the row, the summary and
// an attachment. The resume start arms on the row alone, as the light pass
// reads nothing else, and the first prompt's one full pass finds the briefed
// record among those the compaction removed (the window): it prints no quote,
// spends the arm and adds no line. Break: judge the row by its own uuid alone,
// or read the window as empty, and this fails.
func TestCMP1_ARowWrittenAfterTheStartIsNotABriefingOwed(t *testing.T) {
	e, session, tr := cmp1Session(t, "row-after")
	calls := countRead(t)
	cmpWrite(t, tr, cmpUser("u1", "", cmpFirst), cmpAsst("a1", "u1"), cmpUser("u2", "a1", cmpSecond), cmpAsst("a2", "u2"))
	cmpWantBoth(t, "the compact start", cmpContext(t, e.compactStart(session, tr)))
	cmpWrite(t, tr, cmpRow("b1"), cmpSummary("s1", "b1"), cmpAttach("t1", "s1"))
	was := *calls
	e.startAt(session, tr, "resume")
	p := e.promptAt(session, "p1", "carry on", tr)
	if got := *calls - was; got != 1 {
		t.Errorf("the resume and its first prompt called the full pass %d times; want 1, the prompt's", got)
	}
	if cmpSaid(p.stdout) {
		t.Errorf("the first prompt printed %q; want no briefing, the compaction was briefed at its start", p.stdout)
	}
	if e.armed(session) {
		t.Error("the first prompt left the marker")
	}
	if n := len(e.briefingLines(session)); n != 1 {
		t.Errorf("%d briefing lines; want the compact start's one", n)
	}
}

// TestCMP1_ALateRecordBeforeTheRowIsStillInTheWindow: a record can land
// between the start and the row, so the record just before the row is not the
// one the start keyed. The window is every record the compaction removed, not
// the last, and the briefed record is among them. Break: key the given check
// by the record before the row, and this fails.
func TestCMP1_ALateRecordBeforeTheRowIsStillInTheWindow(t *testing.T) {
	e, session, tr := cmp1Session(t, "late")
	calls := countRead(t)
	cmpWrite(t, tr, cmpUser("u1", "", cmpFirst), cmpAsst("a1", "u1"), cmpUser("u2", "a1", cmpSecond), cmpAsst("a2", "u2"))
	cmpWantBoth(t, "the compact start", cmpContext(t, e.compactStart(session, tr)))
	cmpWrite(t, tr, cmpAsst("a3", "a2"), cmpRow("b1"), cmpSummary("s1", "b1"), cmpAttach("t1", "s1"))
	was := *calls
	e.startAt(session, tr, "resume")
	p := e.promptAt(session, "p1", "carry on", tr)
	if got := *calls - was; got != 1 {
		t.Errorf("the resume and its first prompt called the full pass %d times; want 1, the prompt's", got)
	}
	if cmpSaid(p.stdout) {
		t.Errorf("the first prompt printed %q; want no briefing, a2 is in the window", p.stdout)
	}
	if n := len(e.briefingLines(session)); n != 1 {
		t.Errorf("%d briefing lines; want the compact start's one", n)
	}
}

// TestCMP1_ALaterCompactionIsNotCutAtTheRowBeforeIt: at a later compaction the
// file holds the row of the compaction before, which was written after that
// compaction's own start, and not this compaction's row. Everything in the
// file is before this compaction, so the briefing holds the instruction typed
// after that row as well as the one before it, under the last record's uuid.
// Cut at the row, it dropped everything typed since. Break: cut at the last
// row in the file, and this fails.
func TestCMP1_ALaterCompactionIsNotCutAtTheRowBeforeIt(t *testing.T) {
	e, session, tr := cmp1Session(t, "later")
	cmpWrite(t, tr, cmpUser("u1", "", cmpFirst), cmpAsst("a1", "u1"), cmpRow("b1"), cmpSummary("s1", "b1"),
		cmpUser("u2", "s1", cmpSecond), cmpAsst("a2", "u2"))
	cmpWantBoth(t, "the later compaction's start", cmpContext(t, e.compactStart(session, tr)))
	if lines := e.briefingLines(session); len(lines) != 1 || lines[0].Key != "a2" || lines[0].State != "delivered" {
		t.Errorf("briefing lines = %+v; want one delivered under a2", lines)
	}
}

// TestCMP1_ASecondCompactionIsNotBriefedAsTheFirstWas: the first compaction was
// briefed at its start, under a1, the record before its row. When the second
// compaction's start reads the file it holds that row, and the window of that
// row holds a1. The second compaction is still briefed, whole, under the last
// record's uuid: the briefing of the compaction before is not its own. Break:
// read the window at a compact start, and this fails.
func TestCMP1_ASecondCompactionIsNotBriefedAsTheFirstWas(t *testing.T) {
	e, session, tr := cmp1Session(t, "second")
	cmpWrite(t, tr, cmpUser("u1", "", cmpFirst), cmpAsst("a1", "u1"))
	first := cmpContext(t, e.compactStart(session, tr))
	if !strings.Contains(first, "'"+cmpFirst+"'") || strings.Contains(first, cmpSecond) {
		t.Fatalf("premise: the first compaction's briefing is %q; want the one instruction typed so far", first)
	}
	cmpWrite(t, tr, cmpRow("b1"), cmpSummary("s1", "b1"), cmpUser("u2", "s1", cmpSecond), cmpAsst("a2", "u2"))
	cmpWantBoth(t, "the second compaction's start", cmpContext(t, e.compactStart(session, tr)))
	lines := e.briefingLines(session)
	if len(lines) != 2 || lines[0].Key != "a1" || lines[1].Key != "a2" || lines[1].State != "delivered" {
		t.Errorf("briefing lines = %+v; want a1, then a2 delivered", lines)
	}
}

// TestCMP1_ARowWrittenFirstKeepsItsKeyAndIsNotBriefedTwice: a client that
// writes the row before its start hooks, and an older store, key the briefing
// by the row's own uuid, and the row stays the cut while nothing was said or
// answered after it. The conversation then goes on: the resume does not arm,
// no prompt briefs and no full pass runs. Break: key every cut by the last
// record, so the briefing is under a record the resume's light pass cannot
// see, and this fails.
func TestCMP1_ARowWrittenFirstKeepsItsKeyAndIsNotBriefedTwice(t *testing.T) {
	e, session, tr := cmp1Session(t, "row-first")
	calls := countRead(t)
	cmpWrite(t, tr, cmpUser("u1", "", cmpFirst), cmpAsst("a1", "u1"), cmpRow("b1"))
	if ctx := cmpContext(t, e.compactStart(session, tr)); !strings.Contains(ctx, "'"+cmpFirst+"'") {
		t.Fatalf("premise: the compact start printed %q; want the briefing", ctx)
	}
	if lines := e.briefingLines(session); len(lines) != 1 || lines[0].Key != "b1" || lines[0].State != "delivered" {
		t.Fatalf("briefing lines = %+v; want one delivered under b1, the row", lines)
	}
	cmpWrite(t, tr, cmpSummary("s1", "b1"), cmpAsst("a2", "s1"), cmpUser("u2", "a2", cmpSecond))
	was := *calls
	e.startAt(session, tr, "resume")
	if e.armed(session) {
		t.Error("a resume at a row already briefed under its own uuid armed the marker")
	}
	if p := e.promptAt(session, "p1", "carry on", tr); cmpSaid(p.stdout) || *calls != was {
		t.Errorf("the prompt printed %q and ran the full pass %d times; want no briefing and no pass", p.stdout, *calls-was)
	}
	if n := len(e.briefingLines(session)); n != 1 {
		t.Errorf("%d briefing lines; want the one", n)
	}
}

// TestCMP1_ARowWithOnlyItsSummaryAfterIsTheCut: a file that ends at a row and
// its summary has had nothing said or answered since the row, so the row is
// this compaction's own: the briefing prints once under its uuid, a second
// start prints nothing and the resume arms nothing. Break: cut at the last
// record when only a summary follows the row, and the line is keyed s1, the
// row's briefing is owed at the resume and this fails.
func TestCMP1_ARowWithOnlyItsSummaryAfterIsTheCut(t *testing.T) {
	e, session, tr := cmp1Session(t, "marker-last")
	cmpWrite(t, tr, cmpUser("u1", "", cmpFirst), cmpAsst("a1", "u1"), cmpRow("b1"), cmpSummary("s1", "b1"))
	if ctx := cmpContext(t, e.compactStart(session, tr)); !strings.Contains(ctx, "'"+cmpFirst+"'") {
		t.Fatalf("premise: the compact start printed %q; want the briefing", ctx)
	}
	if out := e.compactStart(session, tr); len(out) != 0 {
		t.Errorf("a second start printed %s; want nothing", out)
	}
	if e.startAt(session, tr, "resume"); e.armed(session) {
		t.Error("the resume armed the marker for a compaction briefed under its row")
	}
	if lines := e.briefingLines(session); len(lines) != 1 || lines[0].Key != "b1" || lines[0].State != "delivered" {
		t.Errorf("briefing lines = %+v; want one delivered under b1", lines)
	}
}

// TestCMP1_AWithheldStartBriefsAtTheResumePrompt: a start on a Claude Code
// whose compact row is closed (2.1.279) logs its briefing suppressed under the
// last record, which is no briefing given. The row follows, the session is
// resumed on one whose prompt channel is open, and the first prompt gives the
// briefing under the row's uuid, after the suppressed line. Break: count a
// suppressed line as given, or fail to find the row's briefing owed through
// the window, and this fails.
func TestCMP1_AWithheldStartBriefsAtTheResumePrompt(t *testing.T) {
	e, session, tr := cmp1Session(t, "closed")
	t.Setenv("AI_AGENT", "claude-code_2-1-279_harness")
	cmpWrite(t, tr, cmpUser("u1", "", cmpFirst), cmpAsst("a1", "u1"))
	if out := e.compactStart(session, tr); strings.Contains(string(out), "additionalContext") {
		t.Fatalf("premise: the closed compact row printed %s", out)
	}
	lines := e.briefingLines(session)
	if len(lines) != 1 || lines[0].Key != "a1" || lines[0].State != "suppressed" || lines[0].SuppressedBy == nil || *lines[0].SuppressedBy != "unverified_channel" {
		t.Fatalf("briefing lines = %+v; want one suppressed unverified_channel under a1", lines)
	}
	cmpWrite(t, tr, cmpRow("b1"), cmpSummary("s1", "b1"))
	t.Setenv("AI_AGENT", "claude-code_2-1-316_harness")
	if e.startAt(session, tr, "resume"); !e.armed(session) {
		t.Fatal("the resume left no marker for a briefing never given")
	}
	p := e.promptAt(session, "p1", "carry on", tr)
	if !strings.Contains(p.context, "'"+cmpFirst+"'") || !strings.Contains(p.system, cmpFirst) {
		t.Errorf("the first prompt printed %q; want the briefing to the model and its mirror", p.stdout)
	}
	lines = e.briefingLines(session)
	if len(lines) != 2 || lines[1].Key != "b1" || lines[1].Event != "UserPromptSubmit" || lines[1].State != "delivered" {
		t.Errorf("briefing lines = %+v; want the suppressed a1, then one delivered at the prompt under b1", lines)
	}
}
