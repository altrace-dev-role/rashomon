package claudecode

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

func steps(t *testing.T, transcript string) []trace.Step {
	t.Helper()
	var out []trace.Step
	if _, err := Read(strings.NewReader(transcript), func(s trace.Step) { out = append(out, s) }); err != nil {
		t.Fatal(err)
	}
	return out
}

func kinds(ss []trace.Step) []trace.Kind {
	out := make([]trace.Kind, len(ss))
	for i, s := range ss {
		out[i] = s.Kind
	}
	return out
}

// TestRead_StepsInFileOrder: every record opens with an Entry that carries
// its stamp, session, cwd and sidechain flag, and its steps follow in order:
// a call and its text, then the result before the person's words.
func TestRead_StepsInFileOrder(t *testing.T) {
	got := steps(t, `{"type":"assistant","sessionId":"s1","timestamp":"2026-11-10T10:00:00Z","cwd":"/w","message":{"content":[{"type":"text","text":"Running."},{"type":"tool_use","id":"c1","name":"Bash","input":{"command":"go test ./..."}}]}}
{"type":"user","sessionId":"s1","isSidechain":true,"message":{"content":[{"type":"tool_result","tool_use_id":"c1","is_error":false,"content":"ok"},{"type":"text","text":"thanks"}]}}
`)
	want := []trace.Kind{trace.Entry, trace.Message, trace.Text, trace.Call, trace.Entry, trace.Result, trace.Said}
	if g := kinds(got); !equalKinds(g, want) {
		t.Fatalf("kinds %v, want %v", g, want)
	}
	if got[0].Session != "s1" || got[0].Cwd != "/w" || got[0].At.IsZero() || got[3].At != got[0].At {
		t.Errorf("entry fields not carried: %+v / %+v", got[0], got[3])
	}
	if c := got[3].Call; c.ID != "c1" || c.Tool != "Bash" || c.Class != trace.ActExec {
		t.Errorf("call %+v", c)
	}
	if !got[5].Sidechain || got[5].Result.CallID != "c1" || got[5].Result.Failed {
		t.Errorf("result %+v", got[5])
	}
}

func equalKinds(a, b []trace.Kind) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestRead_PassesOver: Claude Code's own context lines, other record types,
// torn records and odd contents yield no step but their Entry, or none: the
// meta line, the assistant's string content and the user's odd content each
// leave an Entry; the progress record and the torn one leave nothing.
func TestRead_PassesOver(t *testing.T) {
	got := steps(t, `{"type":"user","isMeta":true,"message":{"content":"caveat"}}
{"type":"progress","data":"x"}
{"type":"user","message":{"content":
{"type":"assistant","message":{"content":"a string"}}
{"type":"user","message":{"content":{"odd":true}}}
`)
	want := []trace.Kind{trace.Entry, trace.Entry, trace.Entry}
	if g := kinds(got); !equalKinds(g, want) {
		t.Fatalf("kinds %v, want %v", g, want)
	}
}

// TestSaid_OriginAndSignal: the record's origin mark decides whoever wrote
// the text's opening, so a typed prompt that opens with a paste is still the
// person's, and Markup says the opening; the client's own kinds are the
// machine's; a kind this reader does not know is unknown; Claude Code's
// compaction summary is the machine's; with no mark, markup is the machine's
// and plain text unknown; the interrupt markers are signals.
func TestSaid_OriginAndSignal(t *testing.T) {
	for _, c := range []struct {
		record string
		origin trace.Origin
		markup bool
		signal trace.Signal
	}{
		{`{"type":"user","origin":{"kind":"human"},"message":{"content":"fix it"}}`, trace.OriginPerson, false, trace.SignalNone},
		{`{"type":"user","origin":{"kind":"human"},"message":{"content":"<pasted_content>log</pasted_content> why?"}}`, trace.OriginPerson, true, trace.SignalNone},
		{`{"type":"user","origin":{"kind":"peer"},"message":{"content":"from another session"}}`, trace.OriginPeer, false, trace.SignalNone},
		{`{"type":"user","origin":{"kind":"coordinator"},"message":{"content":"subagent task"}}`, trace.OriginPeer, false, trace.SignalNone},
		{`{"type":"user","origin":{"kind":"task-notification"},"message":{"content":"task done"}}`, trace.OriginMachine, false, trace.SignalNone},
		{`{"type":"user","origin":{"kind":"auto-continuation"},"message":{"content":"continue"}}`, trace.OriginMachine, false, trace.SignalNone},
		{`{"type":"user","origin":{"kind":"something-new"},"message":{"content":"?"}}`, trace.OriginUnknown, false, trace.SignalNone},
		{`{"type":"user","isCompactSummary":true,"message":{"content":"This session is being continued"}}`, trace.OriginMachine, false, trace.SignalNone},
		{`{"type":"user","message":{"content":"no mark"}}`, trace.OriginUnknown, false, trace.SignalNone},
		{`{"type":"user","message":{"content":" <command-name>/clear</command-name>"}}`, trace.OriginMachine, true, trace.SignalNone},
		{`{"type":"user","message":{"content":[{"type":"text","text":"[Request interrupted by user]"}]}}`, trace.OriginUnknown, false, trace.SignalInterrupt},
		{`{"type":"user","message":{"content":[{"type":"text","text":"[Request interrupted by user for tool use]"}]}}`, trace.OriginUnknown, false, trace.SignalInterruptForTool},
	} {
		got := steps(t, c.record+"\n")
		s := got[len(got)-1]
		if s.Kind != trace.Said || s.Origin != c.origin || s.Markup != c.markup || s.Signal != c.signal {
			t.Errorf("%s: kind %v origin %v markup %v signal %v, want said %v %v %v", c.record, s.Kind, s.Origin, s.Markup, s.Signal, c.origin, c.markup, c.signal)
		}
	}
}

// TestRead_QueuedPrompt: a prompt typed while the agent worked is read from
// its attachment as one queued Said, with no Entry, the person's when marked
// human or typed; the client's own queued lines (isMeta) and other
// attachments are passed over.
func TestRead_QueuedPrompt(t *testing.T) {
	got := steps(t, `{"type":"attachment","sessionId":"s1","timestamp":"2026-11-10T10:00:00Z","attachment":{"type":"queued_command","prompt":"no, keep the old name","humanTurn":true,"origin":{"kind":"human"}}}
{"type":"attachment","attachment":{"type":"queued_command","prompt":"typed, no kind","humanTurn":true}}
{"type":"attachment","attachment":{"type":"queued_command","prompt":"client line","isMeta":true}}
{"type":"attachment","attachment":{"type":"file","content":"x"}}
`)
	if len(got) != 2 {
		t.Fatalf("steps %+v", got)
	}
	for i, want := range []string{"no, keep the old name", "typed, no kind"} {
		s := got[i]
		if s.Kind != trace.Said || !s.Queued || s.Origin != trace.OriginPerson || s.Text != want {
			t.Errorf("step %d: %+v", i, s)
		}
	}
	if got[0].Session != "s1" || got[0].At.IsZero() {
		t.Errorf("queued step lost its session or stamp: %+v", got[0])
	}
}

// TestRead_QueuedTaskNotification: a task's notice queued in the person's
// slot is the client's line whether or not the version marks its origin; the
// command mode says so at every version.
func TestRead_QueuedTaskNotification(t *testing.T) {
	got := steps(t, `{"type":"attachment","attachment":{"type":"queued_command","commandMode":"task-notification","prompt":"<task-notification>done</task-notification>"}}
{"type":"attachment","attachment":{"type":"queued_command","commandMode":"task-notification","prompt":"task done","origin":{"kind":"task-notification"}}}
{"type":"attachment","attachment":{"type":"queued_command","commandMode":"prompt","prompt":"typed"}}
`)
	if len(got) != 3 || got[0].Origin != trace.OriginMachine || got[1].Origin != trace.OriginMachine || got[2].Origin != trace.OriginUnknown {
		t.Errorf("steps %+v", got)
	}
}

// TestRead_QueuedPromptWithAnImage: a queued prompt with a pasted image holds
// a list of blocks; each text block is a queued Said and the image is passed
// over.
func TestRead_QueuedPromptWithAnImage(t *testing.T) {
	got := steps(t, `{"type":"attachment","attachment":{"type":"queued_command","humanTurn":true,"prompt":[{"type":"text","text":"this screen is wrong"},{"type":"image","source":{"type":"base64","data":"AA=="}},{"type":"text","text":"<pasted_content>log</pasted_content>"}]}}
`)
	if len(got) != 2 {
		t.Fatalf("steps %+v", got)
	}
	if s := got[0]; s.Kind != trace.Said || !s.Queued || s.Origin != trace.OriginPerson || s.Text != "this screen is wrong" || s.Markup {
		t.Errorf("first block: %+v", s)
	}
	if s := got[1]; !s.Queued || !s.Markup || s.Origin != trace.OriginPerson {
		t.Errorf("second block: %+v", s)
	}
}

// TestRead_EveryTextBlockAndNoBareEntry: each text block of a record in the
// person's slot is its own Said, in order; a record of another type that
// holds the words "type":"user" in its body yields no step at all.
func TestRead_EveryTextBlockAndNoBareEntry(t *testing.T) {
	got := steps(t, `{"type":"user","message":{"content":[{"type":"text","text":"first"},{"type":"image"},{"type":"text","text":"second"}]}}
{"type":"progress","data":{"message":{"type":"user"}}}
`)
	if g := kinds(got); !equalKinds(g, []trace.Kind{trace.Entry, trace.Said, trace.Said}) || got[1].Text != "first" || got[2].Text != "second" {
		t.Errorf("steps %+v", got)
	}
}

// rejected is the text Claude Code answers with when the person says no at
// the prompt.
const rejected = "The user doesn't want to proceed with this tool use. The tool use was rejected (eg. if it was a file edit, the new_string was NOT written to the file). STOP what you are doing and wait for the user to tell you how to proceed."

// called is the record of the agent calling tool with the id c.
func called(tool string) string {
	return `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"c","name":"` + tool + `","input":{}}]}}` + "\n"
}

// answered is the record of a failed result to the call c, with Claude Code's
// denial kind when kind is not "".
func answered(content, kind string) string {
	k := ""
	if kind != "" {
		k = `,"toolDenialKind":"` + kind + `"`
	}
	return `{"type":"user"` + k + `,"message":{"content":[{"type":"tool_result","tool_use_id":"c","is_error":true,"content":` + quote(content) + `}]}}` + "\n"
}

// TestResult_Denials: the denial kind decides when Claude Code writes it;
// without it the text of a command's answer does; a kind this adapter does
// not know is unrecognised; a tool error's opening names its kind; a command's
// own exit is no tool error.
func TestResult_Denials(t *testing.T) {
	rec := func(isError bool, content, kind string) string {
		if isError {
			return called("Bash") + answered(content, kind)
		}
		return called("Bash") + `{"type":"user","toolDenialKind":"` + kind + `","message":{"content":[{"type":"tool_result","tool_use_id":"c","is_error":false,"content":` + quote(content) + `}]}}` + "\n"
	}
	for _, c := range []struct {
		name   string
		record string
		failed bool
		denied trace.Denial
		err    trace.ToolError
	}{
		{"ok", rec(false, "fine", "user-rejected"), false, trace.DeniedNone, trace.ErrorNone},
		{"person by kind", rec(true, "anything", "user-rejected"), true, trace.DeniedByPerson, trace.ErrorNone},
		{"rule by kind", rec(true, "hook said no", "permission-rule"), true, trace.DeniedByRule, trace.ErrorNone},
		{"unknown kind", rec(true, rejected, "future-kind"), true, trace.DeniedUnrecognised, trace.ErrorNone},
		{"person by text", rec(true, rejected, ""), true, trace.DeniedByPerson, trace.ErrorNone},
		{"settings rule by text", rec(true, "Permission to use Bash with command rm has been denied.", ""), true, trace.DeniedOther, trace.ErrorNone},
		{"tool error", rec(true, "<tool_use_error>File does not exist.</tool_use_error>", ""), true, trace.DeniedNone, trace.ErrorNoSuchFile},
		{"command exit", rec(true, "Exit code 1\nFAIL", ""), true, trace.DeniedNone, trace.ErrorNone},
	} {
		got := steps(t, c.record)
		r := got[len(got)-1].Result
		if r == nil || r.Failed != c.failed || r.Denied != c.denied || r.Error != c.err {
			t.Errorf("%s: result %+v, want failed %v denied %v error %v", c.name, r, c.failed, c.denied, c.err)
		}
	}
}

// TestResult_TextNamesARefusalOnlyOfACommandOrAnEdit: where Claude Code
// writes no denial kind, the words of a refusal are believed of a call the
// reader saw and classed as a command or a change to a file. The same words
// in the failure of an external tool, a read, a plan, or a call the reader
// never saw are that failure's own and name no refusal: an external server
// writes its errors itself. The record's own denial kind still decides for
// every tool. A tool error is read by its opening for a read as for an edit,
// and never for an external tool. Break: read every failed result's text for
// a refusal, as before the call's class was kept.
func TestResult_TextNamesARefusalOnlyOfACommandOrAnEdit(t *testing.T) {
	const ruled = "Permission to use Bash with command rm has been denied."
	const missing = "<tool_use_error>File does not exist.</tool_use_error>"
	for _, c := range []struct {
		name, records string
		denied        trace.Denial
		err           trace.ToolError
	}{
		{"a command, by text", called("Bash") + answered(rejected, ""), trace.DeniedByPerson, trace.ErrorNone},
		{"a command's control, by text", called("KillShell") + answered(rejected, ""), trace.DeniedByPerson, trace.ErrorNone},
		{"an edit, by text", called("Edit") + answered(rejected, ""), trace.DeniedByPerson, trace.ErrorNone},
		{"a write, by a rule's text", called("Write") + answered(ruled, ""), trace.DeniedOther, trace.ErrorNone},
		{"an external tool, by text", called("mcp__srv__deploy") + answered(rejected, ""), trace.DeniedNone, trace.ErrorNone},
		{"an external tool, by a rule's text", called("mcp__srv__deploy") + answered(ruled, ""), trace.DeniedNone, trace.ErrorNone},
		{"a read, by text", called("Read") + answered(rejected, ""), trace.DeniedNone, trace.ErrorNone},
		{"a plan, by text", called("ExitPlanMode") + answered(rejected, ""), trace.DeniedNone, trace.ErrorNone},
		{"an unknown tool, by text", called("Frobnicate") + answered(rejected, ""), trace.DeniedNone, trace.ErrorNone},
		{"no call seen, by text", answered(rejected, ""), trace.DeniedNone, trace.ErrorNone},
		{"another call seen, by text", strings.Replace(called("Bash"), `"id":"c"`, `"id":"other"`, 1) + answered(rejected, ""), trace.DeniedNone, trace.ErrorNone},
		{"an external tool, by kind", called("mcp__srv__deploy") + answered("anything", "user-rejected"), trace.DeniedByPerson, trace.ErrorNone},
		{"a read, by kind", called("Read") + answered("anything", "permission-rule"), trace.DeniedByRule, trace.ErrorNone},
		{"no call seen, by kind", answered("anything", "user-rejected"), trace.DeniedByPerson, trace.ErrorNone},
		{"a read's tool error", called("Read") + answered(missing, ""), trace.DeniedNone, trace.ErrorNoSuchFile},
		{"an edit's tool error", called("Edit") + answered(missing, ""), trace.DeniedNone, trace.ErrorNoSuchFile},
		{"an unseen call's tool error", answered(missing, ""), trace.DeniedNone, trace.ErrorNoSuchFile},
		{"an external tool's own error", called("mcp__srv__deploy") + answered(missing, ""), trace.DeniedNone, trace.ErrorNone},
	} {
		got := steps(t, c.records)
		r := got[len(got)-1].Result
		if r == nil || !r.Failed || r.Denied != c.denied || r.Error != c.err {
			t.Errorf("%s: result %+v, want a failure, denied %v, error %v", c.name, r, c.denied, c.err)
		}
		// The text is kept for a failure whoever it is read for: only what
		// it is taken to say depends on the tool.
		if byText := strings.HasSuffix(c.name, "by text"); r != nil && byText && r.Text != rejected {
			t.Errorf("%s: the failure's text is %q, want it kept", c.name, r.Text)
		}
	}
}

// TestResult_ACallWithNoIDIsNoAnswersOwn (W7C-Diff-1 #7): a call is known to
// its answer by its id. One with none was kept under the empty id, and then
// every answer with none was that call's: the words of a refusal in any of
// them were believed as a command's. A call with no id is kept under none; a
// call with one is still its answer's. Break: keep a call's class whatever
// its id.
func TestResult_ACallWithNoIDIsNoAnswersOwn(t *testing.T) {
	none := strings.NewReplacer(`"id":"c",`, "", `"tool_use_id":"c",`, "").Replace
	empty := strings.NewReplacer(`"id":"c"`, `"id":""`, `"tool_use_id":"c"`, `"tool_use_id":""`).Replace
	if s := none(called("Bash") + answered(rejected, "")); strings.Contains(s, `"c"`) || strings.Contains(empty(s), `"c"`) {
		t.Fatalf("premise: the records still name an id:\n%s", s)
	}
	for _, c := range []struct {
		name, records string
		denied        trace.Denial
	}{
		{"neither names an id", none(called("Bash") + answered(rejected, "")), trace.DeniedNone},
		{"each names an empty one", empty(called("Bash") + answered(rejected, "")), trace.DeniedNone},
		{"a command with none, then an answer with none", none(called("Bash")) + called("Read") + none(answered(rejected, "")), trace.DeniedNone},
		{"a command with its id after one with none", none(called("Bash")) + called("Bash") + answered(rejected, ""), trace.DeniedByPerson},
		{"a command with its id, and an answer with none", called("Bash") + none(answered(rejected, "")), trace.DeniedNone},
		{"the record's own kind still decides", none(called("Bash") + answered("anything", "user-rejected")), trace.DeniedByPerson},
	} {
		got := steps(t, c.records)
		r := got[len(got)-1].Result
		if r == nil || !r.Failed || r.Denied != c.denied {
			t.Errorf("%s: result %+v, want a failure, denied %v", c.name, r, c.denied)
		}
	}
}

// TestRead_ALongListOfBlocksIsReadToABound: a record's blocks are read one at
// a time and no more than trace.MaxList of them, in each place a record holds
// a list: the agent's message, the person's slot and a queued prompt. The
// record counts as one not read whole, and the records after it are read. A
// block that does not read as one is passed over and costs no other. Break:
// decode the list whole, or leave the count at the lines too long to read.
func TestRead_ALongListOfBlocksIsReadToABound(t *testing.T) {
	many := func(n int) string {
		return "[" + strings.TrimSuffix(strings.Repeat(`{"type":"text","text":"w"},`, n), ",") + "]"
	}
	after := `{"type":"user","message":{"content":"after"}}` + "\n"
	for _, c := range []struct {
		name, record string
		kind         trace.Kind
	}{
		{"the agent's message", `{"type":"assistant","message":{"content":%s}}`, trace.Text},
		{"the person's slot", `{"type":"user","message":{"content":%s}}`, trace.Said},
		{"a queued prompt", `{"type":"attachment","attachment":{"type":"queued_command","prompt":%s}}`, trace.Said},
	} {
		for extra, wantSkipped := range map[int]int{0: 0, 3: 1} {
			var got []trace.Step
			file := strings.Replace(c.record, "%s", many(trace.MaxList+extra), 1) + "\n" + after
			skipped, err := Read(strings.NewReader(file), func(s trace.Step) { got = append(got, s) })
			n := 0
			for _, s := range got {
				if s.Kind == c.kind && s.Text == "w" {
					n++
				}
			}
			if err != nil || skipped != wantSkipped || n != trace.MaxList || got[len(got)-1].Text != "after" {
				t.Errorf("%s of %d blocks: %d read, skipped %d, %v, last %q; want %d read, skipped %d and the record after it",
					c.name, trace.MaxList+extra, n, skipped, err, got[len(got)-1].Text, trace.MaxList, wantSkipped)
			}
		}
	}
	got := steps(t, `{"type":"assistant","message":{"content":[{"type":"text","text":"one"},{"type":"text","text":7},"odd",{"type":"text","text":"two"}]}}`+"\n")
	if g := kinds(got); !equalKinds(g, []trace.Kind{trace.Entry, trace.Message, trace.Text, trace.Text}) || got[2].Text != "one" || got[3].Text != "two" {
		t.Errorf("a list with blocks that do not read: steps %+v; want the two that do", got)
	}
}

// TestResult_ARejectionByAnotherSource: a "user-rejected" refusal is the
// person's unless the record's permission decision names another source; with
// none named it stays the person's. Break: read the denial kind alone, or
// take a missing source for a rule.
func TestResult_ARejectionByAnotherSource(t *testing.T) {
	for _, c := range []struct {
		name, decision string
		want           trace.Denial
	}{
		{"config", `,"permissionDecision":{"source":"config"}`, trace.DeniedByRule},
		{"user", `,"permissionDecision":{"source":"user"}`, trace.DeniedByPerson},
		{"no source", `,"permissionDecision":{}`, trace.DeniedByPerson},
		{"no decision", "", trace.DeniedByPerson},
	} {
		got := steps(t, `{"type":"user","toolDenialKind":"user-rejected"`+c.decision+`,"message":{"content":[{"type":"tool_result","tool_use_id":"c","is_error":true,"content":"refused"}]}}`+"\n")
		if r := got[len(got)-1].Result; r == nil || !r.Failed || r.Denied != c.want {
			t.Errorf("%s: result %+v, want denied %v", c.name, r, c.want)
		}
	}
}

func quote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return `"` + r.Replace(s) + `"`
}

// TestActClass_EveryBuiltInTool: each of Claude Code's tools has its class,
// an MCP tool is external, and a tool this adapter does not know is other.
func TestActClass_EveryBuiltInTool(t *testing.T) {
	for name, want := range map[string]trace.ActClass{
		"Bash": trace.ActExec, "BashOutput": trace.ActExecControl, "KillShell": trace.ActExecControl,
		"TaskOutput": trace.ActExecControl, "TaskStop": trace.ActExecControl,
		"Edit": trace.ActEdit, "MultiEdit": trace.ActEdit, "NotebookEdit": trace.ActEdit, "Write": trace.ActWrite,
		"Read": trace.ActRead, "NotebookRead": trace.ActRead, "Glob": trace.ActSearch, "Grep": trace.ActSearch,
		"WebFetch": trace.ActFetch, "WebSearch": trace.ActFetch, "Task": trace.ActDelegate, "Agent": trace.ActDelegate,
		"ExitPlanMode": trace.ActPlan, "AskUserQuestion": trace.ActAsk,
		"mcp__srv__deploy": trace.ActExternal, "Frobnicate": trace.ActOther,
	} {
		if got := ActClass(name); got != want {
			t.Errorf("ActClass(%q) = %v, want %v", name, got, want)
		}
	}
}

// TestToolError_Openings: each opening Claude Code writes maps to its kind.
func TestToolError_Openings(t *testing.T) {
	for text, want := range map[string]trace.ToolError{
		"<tool_use_error>String to replace not found in file.":                                  trace.ErrorEditNotFound,
		"<tool_use_error>Found 3 matches of the string to replace, but replace_all is false.":   trace.ErrorEditAmbiguous,
		"<tool_use_error>No changes to make: old_string and new_string are exactly the same.":   trace.ErrorEditNoChange,
		"<tool_use_error>File has been modified since read, either by the user or by a linter.": trace.ErrorStaleWrite,
		"<tool_use_error>File has not been read yet. Read it first before writing to it.":       trace.ErrorUnreadWrite,
		"File content (300000 tokens) exceeds maximum allowed tokens (25000).":                  trace.ErrorTooLarge,
		"<tool_use_error>File does not exist.":                                                  trace.ErrorNoSuchFile,
		"InputValidationError: Edit failed due to the following issue":                          trace.ErrorBadInput,
		"Exit code 2":             trace.ErrorNone,
		"something else entirely": trace.ErrorNone,
	} {
		if got := ToolError(text); got != want {
			t.Errorf("ToolError(%q) = %v, want %v", text, got, want)
		}
	}
}

// TestRead_CountsTheLinesItCannotRead: a record longer than
// report.TranscriptMaxLine is stepped over and counted, and the records after
// it are still read.
func TestRead_CountsTheLinesItCannotRead(t *testing.T) {
	long := `{"type":"user","message":{"content":"` + strings.Repeat("x", report.TranscriptMaxLine) + `"}}`
	var got []trace.Step
	skipped, err := Read(strings.NewReader(long+"\n"+`{"type":"user","message":{"content":"after"}}`+"\n"), func(s trace.Step) { got = append(got, s) })
	if err != nil {
		t.Fatal(err)
	}
	if skipped != 1 || len(got) != 2 || got[1].Text != "after" {
		t.Errorf("skipped %d, steps %d, last %q; want 1, 2, after", skipped, len(got), got[len(got)-1].Text)
	}
}
