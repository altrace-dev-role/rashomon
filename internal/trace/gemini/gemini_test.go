package gemini

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// log joins records into a transcript, each with its step index and stamp.
func log(records ...string) string {
	var b strings.Builder
	for i, r := range records {
		fmt.Fprintf(&b, "{\"step_index\":%d,\"created_at\":\"2026-12-22T10:00:%02dZ\",%s}\n", i, i, r)
	}
	return b.String()
}

const planner = `"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE"`

func answer(status, content, more string) string {
	b, _ := json.Marshal("Created At: 2026-12-22T10:00:00Z\nCompleted At: 2026-12-22T10:00:01Z\n" + content)
	return `"source":"MODEL","type":"GENERIC","status":"` + status + `","content":` + string(b) + more
}

func steps(t *testing.T, content bool, file string) []trace.Step {
	t.Helper()
	read := Read
	if content {
		read = ReadContent
	}
	var out []trace.Step
	if skipped, err := read(strings.NewReader(file), func(s trace.Step) { out = append(out, s) }); err != nil || skipped != 0 {
		t.Fatalf("read: skipped %d, %v", skipped, err)
	}
	return out
}

// TestGeminiTrace_ReadsASession: the person's request is what stands inside its
// mark, the client's own messages and a compaction's summary are the client's,
// and each record is an Entry with its stamp.
func TestGeminiTrace_ReadsASession(t *testing.T) {
	file := log(
		`"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>\nfix it\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\nThe time is now.\n</ADDITIONAL_METADATA>"`,
		`"source":"SYSTEM","type":"SYSTEM_MESSAGE","status":"DONE","content":"note"`,
		`"source":"SYSTEM","type":"CONVERSATION_HISTORY","status":"DONE"`,
		planner+`,"content":"on it","thinking":"hm"`,
		`"source":"SYSTEM","type":"CHECKPOINT","status":"DONE","content":"# Resuming"`,
		`"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","content":"bare"`,
	) + "not json\n"
	var got []string
	for _, s := range steps(t, false, file) {
		got = append(got, fmt.Sprintf("%d %02d %d %s", s.Kind, s.At.Second(), s.Origin, s.Text))
	}
	step := func(k trace.Kind, sec int, o trace.Origin, text string) string {
		return fmt.Sprintf("%d %02d %d %s", k, sec, o, text)
	}
	want := []string{
		step(trace.Entry, 0, 0, ""), step(trace.Said, 0, trace.OriginPerson, "fix it"),
		step(trace.Entry, 1, 0, ""), step(trace.Said, 1, trace.OriginMachine, "note"),
		step(trace.Entry, 3, 0, ""), step(trace.Message, 3, 0, ""), step(trace.Text, 3, 0, "on it"),
		step(trace.Entry, 4, 0, ""), step(trace.Said, 4, trace.OriginMachine, "# Resuming"),
		step(trace.Entry, 5, 0, ""), step(trace.Said, 5, trace.OriginPerson, "bare"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("steps = %q\nwant    %q", got, want)
	}
}

// TestGeminiTrace_PairsAnswersInOrder: calls have no id in the file, so an
// answer is of the oldest call of the last response still waiting. A call that
// got no answer does not shift the next response's, and an answer with no call
// waiting names none.
func TestGeminiTrace_PairsAnswersInOrder(t *testing.T) {
	calls := func(names ...string) string {
		var c []string
		for _, n := range names {
			c = append(c, `{"name":"run_command","args":{"CommandLine":"`+n+`"}}`)
		}
		return planner + `,"tool_calls":[` + strings.Join(c, ",") + `]`
	}
	all := steps(t, true, log(calls("a", "b"), answer("DONE", "A", ""), answer("DONE", "B", ""), answer("DONE", "extra", ""),
		calls("lost", "x"), answer("DONE", "L", ""), calls("c"), answer("DONE", "C", "")))
	byID, got := map[string]string{}, []string{}
	for _, s := range all {
		switch s.Kind {
		case trace.Call:
			if _, twice := byID[s.Call.ID]; twice || s.Call.ID == "" {
				t.Errorf("call id %q is empty or taken", s.Call.ID)
			}
			byID[s.Call.ID] = s.Call.Command
		case trace.Result:
			got = append(got, byID[s.Result.CallID]+"="+s.Result.Output)
			if s.Result.Output == "extra" && s.Result.CallID != "" {
				t.Errorf("an answer no call waits for is given to %q", s.Result.CallID)
			}
		}
	}
	if want := []string{"a=A", "b=B", "=extra", "lost=L", "c=C"}; !reflect.DeepEqual(got, want) {
		t.Errorf("pairs = %q, want %q", got, want)
	}
}

// TestGeminiTrace_JudgesAnAnswer: a failure is an error status, a nonzero exit
// status or a command that never started; a refusal says so; a command left
// running and an answer that says nothing of the kind are not failures.
func TestGeminiTrace_JudgesAnAnswer(t *testing.T) {
	for _, c := range []struct {
		record string
		want   trace.ResultStep
	}{
		{answer("DONE", "ok", `,"exit_code":0`), trace.ResultStep{Output: "ok"}},
		{answer("DONE", "bad", `,"exit_code":2`), trace.ResultStep{Failed: true, Text: "bad", Output: "bad"}},
		{answer("RUNNING", "", ""), trace.ResultStep{}},
		{answer("ERROR", "Encountered error in step execution: boom", ""), trace.ResultStep{Failed: true,
			Text: "Encountered error in step execution: boom", Output: "Encountered error in step execution: boom"}},
		{answer("ERROR", "Encountered error in step execution: Permission denied for read_file(/x)", ""), trace.ResultStep{Failed: true,
			Denied: trace.DeniedOther, Text: "Encountered error in step execution: Permission denied for read_file(/x)",
			Output: "Encountered error in step execution: Permission denied for read_file(/x)"}},
		{answer("DONE", "Command failed to run: no shell", ""), trace.ResultStep{Failed: true,
			Text: "Command failed to run: no shell", Output: "Command failed to run: no shell"}},
		{answer("DONE", "Permission denied for you", `,"exit_code":0`), trace.ResultStep{Output: "Permission denied for you"}},
	} {
		for _, content := range []bool{false, true} {
			all := steps(t, content, log(c.record))
			want := c.want
			if !content {
				want.Output = ""
			}
			if len(all) != 2 || all[1].Kind != trace.Result || !reflect.DeepEqual(*all[1].Result, want) {
				t.Errorf("content %v: %s\n got %+v\nwant %+v", content, c.record, all, want)
			}
		}
	}
}

// TestGeminiTrace_CallsAndTheirContent: the current tools and the older ones,
// whose every argument is a string that holds the value's JSON.
func TestGeminiTrace_CallsAndTheirContent(t *testing.T) {
	p := []string{"/w/a"}
	for _, c := range []struct {
		name, input string
		want        trace.CallStep
	}{
		{"run_command", `{"CommandLine":"make","WaitMsBeforeAsync":500}`, trace.CallStep{Class: trace.ActExec, Command: "make"}},
		{"run_command", `{"CommandLine":"\"find . -name \\\"a\\\"\"","WaitMsBeforeAsync":"2000"}`, trace.CallStep{Class: trace.ActExec, Command: `find . -name "a"`}},
		{"run_command", `{"CommandLine":"\"quoted\"","toolSummary":"a run"}`, trace.CallStep{Class: trace.ActExec, Command: `"quoted"`}},
		{"manage_task", `{"Action":"status"}`, trace.CallStep{Class: trace.ActExecControl}},
		{"read_file", `{"Path":"/w/a","StartLine":1}`, trace.CallStep{Class: trace.ActRead, Paths: p}},
		{"view_file", `{"AbsolutePath":"\"/w/a\""}`, trace.CallStep{Class: trace.ActRead, Paths: p}},
		{"list_dir", `{"DirectoryPath":"\"/w/a\""}`, trace.CallStep{Class: trace.ActSearch, Paths: p}},
		{"write_file", `{"Path":"/w/a","Content":"x","Overwrite":true}`, trace.CallStep{Class: trace.ActWrite, Paths: p, Changes: []trace.Change{{Path: "/w/a", New: "x"}}}},
		{"edit_file", `{"Path":"/w/a","Target":"o","Replacement":"n"}`, trace.CallStep{Class: trace.ActEdit, Paths: p, Changes: []trace.Change{{Path: "/w/a", Old: "o", New: "n"}}}},
		{"replace_file_content", `{"TargetFile":"\"/w/a\""}`, trace.CallStep{Class: trace.ActEdit, Paths: p}},
		{"search_web", `{"query":"q"}`, trace.CallStep{Class: trace.ActFetch}},
		{"ask_question", `{"questions":[]}`, trace.CallStep{Class: trace.ActAsk}},
		{"mcp_fs_read", `{"Path":"/w/a"}`, trace.CallStep{Class: trace.ActExternal}},
		{"call_mcp_tool", `{"ServerName":"fs","ToolName":"read"}`, trace.CallStep{Class: trace.ActExternal}},
		{"update_focus", `{"focus":"x"}`, trace.CallStep{Class: trace.ActOther}}, {"run_command", `7`, trace.CallStep{Class: trace.ActExec}},
	} {
		got := trace.CallStep{Tool: c.name, Class: ActClass(c.name), Input: json.RawMessage(c.input)}
		Fill(&got)
		c.want.Tool, c.want.Input = c.name, json.RawMessage(c.input)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %s = %+v\nwant %+v", c.name, c.input, got, c.want)
		}
	}
}
