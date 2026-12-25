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
	return stepsShort(t, content, file, 0)
}

// stepsShort is steps of a file of which so many records are not read whole.
func stepsShort(t *testing.T, content bool, file string, short int) []trace.Step {
	t.Helper()
	read := Read
	if content {
		read = ReadContent
	}
	var out []trace.Step
	if skipped, err := read(strings.NewReader(file), func(s trace.Step) { out = append(out, s) }); err != nil || skipped != short {
		t.Fatalf("read: skipped %d, %v; want %d", skipped, err, short)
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
	for _, s := range stepsShort(t, false, file, 1) {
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

// at is a record written at a step the caller names, or at none for step -1.
func at(step int, record string) string {
	if step < 0 {
		return "{" + record + "}\n"
	}
	return fmt.Sprintf("{\"step_index\":%d,%s}\n", step, record)
}

// pairs reads a transcript and gives each answer as "command=output", the
// command being that of the call the answer names. It fails the test when two
// calls share an id.
func pairs(t *testing.T, file string) []string {
	t.Helper()
	byID, got := map[string]string{}, []string{}
	for _, s := range steps(t, true, file) {
		switch s.Kind {
		case trace.Call:
			if _, twice := byID[s.Call.ID]; twice || s.Call.ID == "" {
				t.Errorf("call id %q is empty or taken", s.Call.ID)
			}
			byID[s.Call.ID] = s.Call.Command
		case trace.Result:
			got = append(got, byID[s.Result.CallID]+"="+s.Result.Output)
		}
	}
	return got
}

// TestGeminiTrace_PairsAnswersByTheirStep: a response's answers are written at
// the steps after its own, one a call, so an answer is of the call its step
// says whatever order the answers come in, and a step written again, as the
// client does when a command that was running ends, is the same call's answer
// once more and takes no other call's. An answer past the response's calls
// names none. Break: give each answer to the oldest call still waiting.
func TestGeminiTrace_PairsAnswersByTheirStep(t *testing.T) {
	calls := func(names ...string) string {
		var c []string
		for _, n := range names {
			c = append(c, `{"name":"run_command","args":{"CommandLine":"`+n+`"}}`)
		}
		return planner + `,"tool_calls":[` + strings.Join(c, ",") + `]`
	}
	got := pairs(t, at(10, calls("a", "b", "c"))+
		at(12, answer("DONE", "B", ""))+at(11, answer("RUNNING", "A running", ""))+at(11, answer("DONE", "A", ""))+
		at(13, answer("DONE", "C", ""))+at(13, answer("DONE", "C again", ""))+at(14, answer("DONE", "extra", ""))+
		at(20, calls("d", "e"))+at(22, answer("DONE", "E", ""))+at(22, answer("DONE", "E again", ""))+at(21, answer("DONE", "D", "")))
	want := []string{"b=B", "a=A running", "a=A", "c=C", "c=C again", "=extra", "e=E", "e=E again", "d=D"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("pairs = %q\nwant    %q", got, want)
	}
}

// TestGeminiTrace_AnAnswerWithNoStepIsOfTheOldestCallWaiting (W7C-Diff-1 #8):
// answers come in any order, and one that names no step, or a step past the
// response's calls, is of the first call no answer was given to. The reader
// kept the place after the furthest answer instead, so an answer by its step
// to a later call left the earlier ones behind: the next answer with no step
// went to a call after them, or to none. A call answered by its step is not
// given a second answer that names none. Break: count the answers, and give
// the next one to the call at that place.
func TestGeminiTrace_AnAnswerWithNoStepIsOfTheOldestCallWaiting(t *testing.T) {
	calls := func(names ...string) string {
		var c []string
		for _, n := range names {
			c = append(c, `{"name":"run_command","args":{"CommandLine":"`+n+`"}}`)
		}
		return planner + `,"tool_calls":[` + strings.Join(c, ",") + `]`
	}
	ans := func(step int, out string) string { return at(step, answer("DONE", out, "")) }
	for name, c := range map[string]struct {
		file string
		want []string
	}{
		"the middle call answered first": {at(10, calls("a", "b", "c")) + ans(12, "B") + ans(-1, "first") + ans(-1, "second") + ans(-1, "extra"),
			[]string{"b=B", "a=first", "c=second", "=extra"}},
		"the last call answered first": {at(10, calls("a", "b", "c")) + ans(13, "C") + ans(-1, "first") + ans(-1, "second") + ans(-1, "extra"),
			[]string{"c=C", "a=first", "b=second", "=extra"}},
		"a step past the calls, after the last was answered": {at(10, calls("a", "b", "c")) + ans(13, "C") + ans(40, "first") + ans(11, "A") + ans(41, "second") + ans(42, "extra"),
			[]string{"c=C", "a=first", "a=A", "b=second", "=extra"}},
		"in order, as before": {at(10, calls("a", "b", "c")) + ans(-1, "A") + ans(-1, "B") + ans(-1, "C") + ans(-1, "extra"),
			[]string{"a=A", "b=B", "c=C", "=extra"}},
		"the next response starts again": {at(10, calls("a", "b")) + ans(12, "B") + at(20, calls("c", "d")) + ans(-1, "first") + ans(22, "D") + ans(-1, "extra"),
			[]string{"b=B", "c=first", "d=D", "=extra"}},
	} {
		if got := pairs(t, c.file); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: pairs = %q\nwant    %q", name, got, c.want)
		}
	}
}

// TestGeminiTrace_CallsHaveTheirOwnIDsWhateverTheStep: a call's id is the
// reader's own count, so the calls of two responses that name no step, or the
// same step, are different calls, and each one's answer is its own. Answers
// that name no step are given in order, and one that names the step of the
// answer before it is that answer again. Break: make a call's id of its
// record's step, which is 0 for every record that names none.
func TestGeminiTrace_CallsHaveTheirOwnIDsWhateverTheStep(t *testing.T) {
	call := func(name string) string {
		return planner + `,"tool_calls":[{"name":"run_command","args":{"CommandLine":"` + name + `"}}]`
	}
	for name, c := range map[string]struct {
		file string
		want []string
	}{
		"no step": {at(-1, call("a")) + at(-1, answer("DONE", "A", "")) + at(-1, call("b")) + at(-1, answer("DONE", "B", "")) + at(-1, answer("DONE", "extra", "")),
			[]string{"a=A", "b=B", "=extra"}},
		"one step twice": {at(4, call("a")) + at(5, answer("DONE", "A", "")) + at(4, call("b")) + at(5, answer("DONE", "B", "")),
			[]string{"a=A", "b=B"}},
		"answers with a step to a response with none": {at(-1, planner+`,"tool_calls":[{"name":"run_command","args":{"CommandLine":"a"}},{"name":"run_command","args":{"CommandLine":"b"}}]`) +
			at(7, answer("RUNNING", "A running", "")) + at(7, answer("DONE", "A", "")) + at(8, answer("DONE", "B", "")),
			[]string{"a=A running", "a=A", "b=B"}},
	} {
		if got := pairs(t, c.file); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: pairs = %q, want %q", name, got, c.want)
		}
	}
}

// TestGeminiTrace_ALineWithNoSourceIsNotTheClients: every record the client
// writes says whose it is. A line that reads as JSON with content and no
// source is another program's, and is no message of the client's to the
// model. Break: take any line with content for the client's own.
func TestGeminiTrace_ALineWithNoSourceIsNotTheClients(t *testing.T) {
	got := steps(t, false, `{"content":"a line of some other log"}`+"\n"+`{"source":"","type":"SYSTEM_MESSAGE","content":"nor this"}`+"\n"+
		`{"role":"user","content":"nor a line of another agent's"}`+"\n"+`{"source":"SYSTEM","type":"SYSTEM_MESSAGE","content":"note"}`+"\n")
	if len(got) != 2 || got[1].Kind != trace.Said || got[1].Text != "note" || got[1].Origin != trace.OriginMachine {
		t.Errorf("steps = %+v; want the one line that names its source", got)
	}
}

// TestGeminiTrace_ALongListOfCallsIsReadToABound: a response's calls are read
// one at a time and no more than trace.MaxList of them; the record counts as
// one not read whole and the records after it are read. So does a response
// whose calls are no list, and its words are read. Break: decode the list
// whole, or leave the count at the lines too long to read.
func TestGeminiTrace_ALongListOfCallsIsReadToABound(t *testing.T) {
	for extra, wantSkipped := range map[int]int{0: 0, 1: 1} {
		many := "[" + strings.TrimSuffix(strings.Repeat(`{"name":"run_command","args":{}},`, trace.MaxList+extra), ",") + "]"
		var calls, last []trace.Step
		skipped, err := Read(strings.NewReader(log(planner+`,"tool_calls":`+many, planner+`,"content":"after"`)), func(s trace.Step) {
			if s.Kind == trace.Call {
				calls = append(calls, s)
			}
			last = []trace.Step{s}
		})
		if err != nil || skipped != wantSkipped || len(calls) != trace.MaxList || last[0].Text != "after" {
			t.Errorf("a response of %d calls: %d read, skipped %d, %v; want %d read, skipped %d and the record after it",
				trace.MaxList+extra, len(calls), skipped, err, trace.MaxList, wantSkipped)
		}
	}
	got := stepsShort(t, false, log(planner+`,"content":"words","tool_calls":{"name":"run_command"}`), 1)
	if len(got) != 3 || got[2].Text != "words" {
		t.Errorf("a response whose calls are no list: steps %+v, want its words", got)
	}
}

// TestGeminiTrace_JudgesAnAnswer: a failure is an error status, a nonzero exit
// status or a command that never started; a refusal says so; a command left
// running is that and no failure, and nor is an answer that says nothing of the
// kind.
func TestGeminiTrace_JudgesAnAnswer(t *testing.T) {
	for _, c := range []struct {
		record string
		want   trace.ResultStep
	}{
		{answer("DONE", "ok", `,"exit_code":0`), trace.ResultStep{Output: "ok"}},
		{answer("DONE", "bad", `,"exit_code":2`), trace.ResultStep{Failed: true, Text: "bad", Output: "bad"}},
		{answer("RUNNING", "", ""), trace.ResultStep{Running: true}},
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

// TestGeminiTrace_ACommandCarriesItsDirectory (W11-A1-M7): the file names no
// directory of the session's, and a command names the one it runs in, which the
// words of its line are read against. A call that runs nothing carries none, and
// neither does one read without content. Break: leave the directory in the
// arguments, and a path in a command of a subfolder is read from the root.
func TestGeminiTrace_ACommandCarriesItsDirectory(t *testing.T) {
	file := log(planner + `,"tool_calls":[{"name":"run_command","args":{"CommandLine":"make","Cwd":"/w/sub"}},{"name":"run_command","args":{"CommandLine":"make"}},{"name":"view_file","args":{"AbsolutePath":"/w/a","Cwd":"/w/sub"}}]`)
	for content, want := range map[bool][]string{true: {"/w/sub", "", ""}, false: {"", "", ""}} {
		var got []string
		for _, s := range steps(t, content, file) {
			if s.Kind == trace.Call {
				got = append(got, s.Cwd)
			} else if s.Cwd != "" {
				t.Errorf("content %v: a step that is no call is in %q", content, s.Cwd)
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("content %v: directories %q, want %q", content, got, want)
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
