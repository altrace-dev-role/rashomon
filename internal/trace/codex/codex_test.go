package codex

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// rollout joins records into a rollout file, one a line, each stamped.
func rollout(records ...string) string {
	var b strings.Builder
	for i, r := range records {
		fmt.Fprintf(&b, "{\"timestamp\":\"2026-12-22T10:00:%02d.000Z\",%s}\n", i, r)
	}
	return b.String()
}

const (
	meta = `"type":"session_meta","payload":{"id":"s1","cwd":"/w","cli_version":"0.156.1","source":"cli"}`
	turn = `"type":"turn_context","payload":{"cwd":"/w/sub","model":"m"}`
)

func item(body string) string { return `"type":"response_item","payload":{` + body + `}` }

func userSaid(text string) string {
	b, _ := json.Marshal(text)
	return item(`"type":"message","role":"user","content":[{"type":"input_text","text":` + string(b) + `}]`)
}

func typed(text string) string {
	b, _ := json.Marshal(text)
	return `"type":"event_msg","payload":{"type":"user_message","message":` + string(b) + `}`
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

func only(all []trace.Step, k trace.Kind) []trace.Step {
	var out []trace.Step
	for _, s := range all {
		if s.Kind == k {
			out = append(out, s)
		}
	}
	return out
}

// TestCodexTrace_StepsCarryTheSessionAndPlace: every step names the session the
// file is of and the directory of the turn it is in, with an Entry before the
// steps of each record.
func TestCodexTrace_StepsCarryTheSessionAndPlace(t *testing.T) {
	all := steps(t, false, rollout(meta, userSaid("hi"), typed("hi"), turn,
		item(`"type":"message","role":"assistant","content":[{"type":"output_text","text":"done"}]`)))
	var got []string
	for _, s := range all {
		got = append(got, fmt.Sprintf("%d %s %s %s %02d", s.Kind, s.Session, s.Cwd, s.Text, s.At.Second()))
	}
	want := []string{
		fmt.Sprintf("%d s1 /w  01", trace.Entry), fmt.Sprintf("%d s1 /w hi 01", trace.Said),
		fmt.Sprintf("%d s1 /w/sub  04", trace.Entry), fmt.Sprintf("%d s1 /w/sub  04", trace.Message),
		fmt.Sprintf("%d s1 /w/sub done 04", trace.Text),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("steps = %q\nwant    %q", got, want)
	}
}

// TestCodexTrace_WhoSaidIt: a line is the person's only when Codex's own record
// of a typed prompt follows it with the same words; Codex's context blocks are
// the client's; anything else is unknown, never guessed to be the person's.
func TestCodexTrace_WhoSaidIt(t *testing.T) {
	all := steps(t, false, rollout(meta,
		userSaid("# AGENTS.md instructions for /w\nrules"),
		userSaid("<environment_context>\n</environment_context>"),
		userSaid("fix the bug"), typed("fix the bug"),
		userSaid("no record follows"), userSaid("another"), typed("other words"),
		userSaid("<pasted> typed by hand"), typed("<pasted> typed by hand"),
		`"type":"compacted","payload":{"message":"what happened so far","replacement_history":[]}`,
		userSaid("the last line"),
	))
	var got []string
	for _, s := range only(all, trace.Said) {
		got = append(got, fmt.Sprintf("%.12s %d %v", s.Text, s.Origin, s.Markup))
	}
	want := []string{
		fmt.Sprintf("# AGENTS.md  %d false", trace.OriginMachine), fmt.Sprintf("<environment %d true", trace.OriginMachine),
		fmt.Sprintf("fix the bug %d false", trace.OriginPerson), fmt.Sprintf("no record fo %d false", trace.OriginUnknown),
		fmt.Sprintf("another %d false", trace.OriginUnknown), fmt.Sprintf("<pasted> typ %d true", trace.OriginPerson),
		fmt.Sprintf("what happene %d false", trace.OriginMachine), fmt.Sprintf("the last lin %d false", trace.OriginUnknown),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("said = %q\nwant   %q", got, want)
	}
}

// TestCodexTrace_AnInterruptIsOneSignal: Codex writes an interrupt twice, as an
// event and as a line in the person's slot; one signal comes out, and a turn
// aborted for another reason gives none.
func TestCodexTrace_AnInterruptIsOneSignal(t *testing.T) {
	abort := func(why string) string {
		return `"type":"event_msg","payload":{"type":"turn_aborted","reason":"` + why + `"}`
	}
	all := steps(t, false, rollout(meta, userSaid("<turn_aborted>\nstopped\n</turn_aborted>"), abort("interrupted"), abort("replaced")))
	var signals []trace.Signal
	for _, s := range only(all, trace.Said) {
		if s.Signal != trace.SignalNone {
			signals = append(signals, s.Signal)
		}
	}
	if !reflect.DeepEqual(signals, []trace.Signal{trace.SignalInterrupt}) {
		t.Errorf("signals = %v, want one interrupt", signals)
	}
}

const patch = "*** Begin Patch\n*** Add File: new.txt\n+one\n+two\n*** Update File: src/a.go\n@@ func f\n keep\n-old\n+new\n@@\n-x\n*** Update File: from.txt\n*** Move to: to.txt\n@@\n-p\n+q\n*** Delete File: gone.txt\n*** End Patch\n"

// TestCodexTrace_CallsAndTheirContent: each of Codex's calls has a class, and
// with content its command, paths and changes, from the rollout's form and from
// a hook's alike.
func TestCodexTrace_CallsAndTheirContent(t *testing.T) {
	quoted, _ := json.Marshal(patch)
	changes := []trace.Change{
		{Path: "new.txt", New: "one\ntwo\n"},
		{Path: "src/a.go", Old: "keep\nold\n", New: "keep\nnew\n"}, {Path: "src/a.go", Old: "x\n"},
		{Path: "to.txt", Old: "p\n", New: "q\n"},
	}
	paths := []string{"new.txt", "src/a.go", "from.txt", "to.txt", "gone.txt"}
	for _, c := range []struct {
		name, input string
		want        trace.CallStep
	}{
		{"exec_command", `{"cmd":"go test ./x","workdir":"/w"}`, trace.CallStep{Class: trace.ActExec, Command: "go test ./x"}},
		{"shell_command", `{"command":"make","workdir":"/w"}`, trace.CallStep{Class: trace.ActExec, Command: "make"}},
		{"shell", `{"command":["bash","-lc","make all"]}`, trace.CallStep{Class: trace.ActExec, Command: "make all"}},
		{"shell", `{"command":["git","status"]}`, trace.CallStep{Class: trace.ActExec, Command: "git status"}},
		{"Bash", `{"command":"ls"}`, trace.CallStep{Class: trace.ActExec, Command: "ls"}},
		{"write_stdin", `{"session_id":4,"chars":""}`, trace.CallStep{Class: trace.ActExecControl}},
		{"apply_patch", string(quoted), trace.CallStep{Class: trace.ActEdit, Paths: paths, Changes: changes}},
		{"apply_patch", `{"command":` + string(quoted) + `}`, trace.CallStep{Class: trace.ActEdit, Paths: paths, Changes: changes}},
		{"view_image", `{"path":"/w/a.png"}`, trace.CallStep{Class: trace.ActRead, Paths: []string{"/w/a.png"}}},
		{"update_plan", `{"plan":[]}`, trace.CallStep{Class: trace.ActOther}},
		{"spawn_agent", `{"message":"x"}`, trace.CallStep{Class: trace.ActDelegate}},
		{"mcp__fs__read", `{"path":"/etc/hosts"}`, trace.CallStep{Class: trace.ActExternal}},
		{"exec_command", `not json`, trace.CallStep{Class: trace.ActExec}},
		// W11-A1-L5: a field of another type costs that field alone.
		{"exec_command", `{"path":7,"cmd":"make"}`, trace.CallStep{Class: trace.ActExec, Command: "make"}},
	} {
		got := trace.CallStep{Tool: c.name, Class: ActClass(c.name), Input: json.RawMessage(c.input)}
		Fill(&got)
		c.want.Tool, c.want.Input = c.name, json.RawMessage(c.input)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %.40s = %+v\nwant %+v", c.name, c.input, got, c.want)
		}
	}
}

// TestCodexTrace_ReadsCallsAndAnswers: the rollout's function and custom tool
// calls come out as calls with the id their answers carry; without content the
// call is its name and input alone. A web search has no answer and no id. An
// answer in blocks is its blocks joined, so a header that ends one block and
// the output that opens the next are one answer.
func TestCodexTrace_ReadsCallsAndAnswers(t *testing.T) {
	quoted, _ := json.Marshal(patch)
	file := rollout(meta,
		item(`"type":"function_call","name":"exec_command","arguments":"{\"cmd\":\"make\"}","call_id":"c1"`),
		item(`"type":"function_call_output","call_id":"c1","output":"Chunk ID: 1\nWall time: 1 seconds\nProcess exited with code 2\nOriginal token count: 3\nOutput:\nmake: no rule\n"`),
		item(`"type":"custom_tool_call","name":"apply_patch","input":`+string(quoted)+`,"call_id":"c2","status":"completed"`),
		item(`"type":"custom_tool_call_output","call_id":"c2","output":"{\"output\":\"Success. Updated\",\"metadata\":{\"exit_code\":0,\"duration_seconds\":0.1}}"`),
		item(`"type":"web_search_call","status":"completed","action":{"type":"search","query":"q"}`),
		item(`"type":"function_call","name":"shell","arguments":"{\"command\":[\"false\"]}","call_id":"c9"`),
		item(`"type":"function_call_output","call_id":"c9","output":[{"type":"input_text","text":"Exit code: 1\nWall time: 0 seconds\n"},{"type":"input_text","text":"Output:\nbad\n"}]`),
		item(`"type":"reasoning","summary":[]`),
	)
	for _, content := range []bool{false, true} {
		all := steps(t, content, file)
		calls, results := only(all, trace.Call), only(all, trace.Result)
		if len(calls) != 4 || len(results) != 3 {
			t.Fatalf("content %v: %d calls, %d results; want 4 and 3", content, len(calls), len(results))
		}
		if c := calls[0].Call; c.ID != "c1" || c.Tool != "exec_command" || string(c.Input) != `{"cmd":"make"}` || (c.Command == "make") != content {
			t.Errorf("content %v: first call = %+v", content, c)
		}
		if c := calls[1].Call; c.ID != "c2" || c.Class != trace.ActEdit || (len(c.Paths) == 5) != content {
			t.Errorf("content %v: patch call = %+v", content, c)
		}
		if c := calls[2].Call; c.ID != "" || c.Class != trace.ActFetch {
			t.Errorf("content %v: web search = %+v", content, c)
		}
		for i, want := range []struct {
			id     string
			failed bool
			has    string
		}{{"c1", true, "make: no rule"}, {"c2", false, "Success"}, {"c9", true, "bad"}} {
			r := results[i].Result
			if r.CallID != want.id || r.Failed != want.failed || (r.Text != "") != want.failed || strings.Contains(r.Output, want.has) != content {
				t.Errorf("content %v: result %d = %+v; want %+v", content, i, r, want)
			}
		}
	}
}

// TestCodexTrace_AnAnswerSaysItsCommandStillRuns (W11-A1-H3): the header's word
// that the command had not ended is on the result, which otherwise reads as one
// that went well. Break: leave it in the verdict.
func TestCodexTrace_AnAnswerSaysItsCommandStillRuns(t *testing.T) {
	call := item(`"type":"function_call","name":"exec_command","arguments":"{\"cmd\":\"make\"}","call_id":"c1"`)
	for state, want := range map[string]bool{"running with session ID 7": true, "exited with code 0": false} {
		all := only(steps(t, false, rollout(meta, call,
			item(`"type":"function_call_output","call_id":"c1","output":"Chunk ID: 1\nWall time: 1 seconds\nProcess `+state+`\nOutput:\n"`))), trace.Result)
		if len(all) != 1 || all[0].Result.Running != want || all[0].Result.Failed {
			t.Errorf("%s: %+v, want running %v and no failure", state, all, want)
		}
	}
}

// TestCodexTrace_JudgesAnAnswerByItsHeader: the exit status is read from the
// header Codex writes over a command's output and never from the output, so a
// command that prints another program's status is not judged by it. A command
// still running, and an answer with no header, give no verdict.
func TestCodexTrace_JudgesAnAnswerByItsHeader(t *testing.T) {
	n := func(i int) *int { return &i }
	for text, want := range map[string]Verdict{
		"Exit code: 0\nWall time: 1 seconds\nOutput:\nExit code: 1\n":                                 {Exit: n(0)},
		"Exit code: 101\nWall time: 1 seconds\nOutput:\n":                                             {Exit: n(101), Failed: true},
		"Chunk ID: a\nWall time: 1 seconds\nProcess exited with code 1\nOutput:\nok":                  {Exit: n(1), Failed: true},
		"Chunk ID: a\nWall time: 1 seconds\nProcess running with session ID 7\nOutput:\nExit code: 1": {Running: true},
		"Output:\nProcess exited with code 1\n":                                                       {},
		"Plan updated":                                                                                {}, "": {},
		"Exit code: x\nOutput:\n":                                                                           {},
		`{"output":"Success","metadata":{"exit_code":0}}`:                                                   {Exit: n(0)},
		`{"output":"bad","metadata":{"exit_code":1}}`:                                                       {Exit: n(1), Failed: true},
		`{"output":"no metadata"}`:                                                                          {},
		"apply_patch verification failed: Failed to find expected lines in /w/a.go:\nfoo":                   {Failed: true, Error: trace.ErrorEditNotFound},
		"apply_patch verification failed: Failed to read file to update /w/a.go: No such file":              {Failed: true, Error: trace.ErrorNoSuchFile},
		"apply_patch verification failed: invalid patch: the first line":                                    {Failed: true, Error: trace.ErrorBadInput},
		"exec_command failed: CreateProcess { message: \"x\" }":                                             {Failed: true},
		"exec_command failed: SandboxDenied { message: \"x\" }":                                             {Failed: true, Denied: trace.DeniedOther},
		"exec_command failed for `make`: CreateProcess { message: \"Rejected(\\\"rejected by user\\\")\" }": {Failed: true, Denied: trace.DeniedByPerson},
		"patch rejected: writing outside of the project; rejected by user approval settings":                {Failed: true, Denied: trace.DeniedByRule},
		// W10 M12: the command stands before the reason, and may hold any words
		// and any number of them.
		"exec_command failed for `grep \"rejected by user\" src`: CreateProcess { message: \"SandboxDenied\" }":        {Failed: true, Denied: trace.DeniedOther},
		"exec_command failed for `echo \"`x`: rejected by user\"`: CreateProcess { message: \"x\" }":                   {Failed: true},
		"exec_command failed for `" + strings.Repeat("x ", 600) + "`: CreateProcess { message: \"rejected by user\" }": {Failed: true, Denied: trace.DeniedByPerson},
		"exec_command failed for `make rejected by user":                                                               {Failed: true},
		"exec_command failed for `make`: " + strings.Repeat("x", refusalLen) + "rejected by user":                      {Failed: true},
		"write_stdin failed: Unknown process id 3":                                                                     {Failed: true},
	} {
		if got := Judge(text); !reflect.DeepEqual(got, want) {
			t.Errorf("Judge(%q) = %+v, want %+v", text, got, want)
		}
	}
}

// TestCodexTrace_AnAnswerIsJudgedOnlyOfACommandOrAPatch: the text of an answer
// says how its call ended only when the reader saw the call and it runs or
// drives a command or changes a file. A file read, an external tool's answer
// and an answer to a call the reader never saw can open with the header or the
// refusal Codex writes, and are then neither failures nor refusals; their text
// is kept as it is, and not unwrapped as a patch's answer is. Break: judge
// every answer by its text, as before the call's class was kept.
func TestCodexTrace_AnAnswerIsJudgedOnlyOfACommandOrAPatch(t *testing.T) {
	const failed = "Exit code: 1\nWall time: 0 seconds\nOutput:\nbad\n"
	const refused = "exec_command failed for `make`: CreateProcess { message: \"Rejected(\\\"rejected by user\\\")\" }"
	const wrappedFail = `{"output":"bad","metadata":{"exit_code":1}}`
	call := func(name string) string {
		return item(`"type":"function_call","name":"` + name + `","arguments":"{}","call_id":"c1"`)
	}
	out := func(text string) string {
		b, _ := json.Marshal(text)
		return item(`"type":"function_call_output","call_id":"c1","output":` + string(b))
	}
	for _, c := range []struct {
		name string
		file string
		want trace.ResultStep
	}{
		{"a command", rollout(meta, call("exec_command"), out(failed)), trace.ResultStep{Failed: true, Text: failed, Output: failed}},
		{"a command refused", rollout(meta, call("shell"), out(refused)), trace.ResultStep{Failed: true, Denied: trace.DeniedByPerson, Text: refused, Output: refused}},
		{"a command's input", rollout(meta, call("write_stdin"), out(failed)), trace.ResultStep{Failed: true, Text: failed, Output: failed}},
		{"a patch", rollout(meta, call("apply_patch"), out(wrappedFail)), trace.ResultStep{Failed: true, Text: "bad", Output: "bad"}},
		{"a file read", rollout(meta, call("read_file"), out(failed)), trace.ResultStep{Output: failed}},
		{"a file read that opens like a refusal", rollout(meta, call("read_file"), out(refused)), trace.ResultStep{Output: refused}},
		{"a file read that opens like a patch's answer", rollout(meta, call("read_file"), out(wrappedFail)), trace.ResultStep{Output: wrappedFail}},
		{"an external tool", rollout(meta, call("mcp__fs__read"), out(failed)), trace.ResultStep{Output: failed}},
		{"an external tool that opens like a refusal", rollout(meta, call("mcp__fs__read"), out(refused)), trace.ResultStep{Output: refused}},
		{"a tool the reader does not class", rollout(meta, call("update_plan"), out(failed)), trace.ResultStep{Output: failed}},
		{"no call seen", rollout(meta, out(failed)), trace.ResultStep{Output: failed}},
	} {
		results := only(steps(t, true, c.file), trace.Result)
		c.want.CallID = "c1"
		if len(results) != 1 || !reflect.DeepEqual(*results[0].Result, c.want) {
			t.Errorf("%s: results = %+v\nwant %+v", c.name, results, c.want)
		}
	}
}

// TestCodexTrace_ACallWithNoIDIsNoAnswersOwn (W7C-Diff-1 #7): a call is known
// to its answer by its id, and one with none, as every web search is, was kept
// under the empty id. One command with no id then made every answer with none
// a command's, read for a failure by words that may be a file's. A call with
// no id is kept under none; a call with one is still its answer's. Break: keep
// a call's class whatever its id.
func TestCodexTrace_ACallWithNoIDIsNoAnswersOwn(t *testing.T) {
	const failed = "Exit code: 1\nWall time: 0 seconds\nOutput:\nbad\n"
	call := func(id string) string {
		return item(`"type":"function_call","name":"exec_command","arguments":"{}"` + id)
	}
	out := func(id string) string {
		b, _ := json.Marshal(failed)
		return item(`"type":"function_call_output"` + id + `,"output":` + string(b))
	}
	search := item(`"type":"web_search_call","action":{"type":"search","query":"q"}`)
	const none, empty, c1 = ``, `,"call_id":""`, `,"call_id":"c1"`
	for _, c := range []struct {
		name string
		file string
		want trace.ResultStep
	}{
		{"neither names an id", rollout(meta, call(none), out(none)), trace.ResultStep{Output: failed}},
		{"each names an empty one", rollout(meta, call(empty), out(empty)), trace.ResultStep{Output: failed}},
		{"a command with none, then another tool's answer with none", rollout(meta, call(none), search, out(none)), trace.ResultStep{Output: failed}},
		{"a command with its id after one with none", rollout(meta, call(none), call(c1), out(c1)), trace.ResultStep{CallID: "c1", Failed: true, Text: failed, Output: failed}},
		{"a command with its id, and an answer with none", rollout(meta, call(c1), out(none)), trace.ResultStep{Output: failed}},
	} {
		results := only(steps(t, true, c.file), trace.Result)
		if len(results) != 1 || !reflect.DeepEqual(*results[0].Result, c.want) {
			t.Errorf("%s: results = %+v\nwant %+v", c.name, results, c.want)
		}
	}
}

// TestCodexTrace_TheFirstSessionRecordIsTheFilesOwn: the file's own session
// record is its first, also when that one names no session; the parent's,
// which a forked session's file repeats after it, does not take its place.
// Break: take the first record that names a session.
func TestCodexTrace_TheFirstSessionRecordIsTheFilesOwn(t *testing.T) {
	own := `"type":"session_meta","payload":{"cwd":"/own"}`
	said := only(steps(t, false, rollout(own, strings.Replace(meta, `"s1"`, `"parent"`, 1), userSaid("go"), typed("go"))), trace.Said)
	if len(said) != 1 || said[0].Session != "" || said[0].Cwd != "/own" {
		t.Errorf("said = %+v; want the one prompt, of no named session, in /own", said)
	}
}

// TestCodexTrace_ALongListOfBlocksIsReadToABound: the blocks of a message and
// of an answer are read one at a time and no more than trace.MaxList of them;
// the record counts as one not read whole and the records after it are read. A
// prompt in several blocks is still the person's when the event that follows
// repeats their words together. Break: decode the list whole, or join the
// blocks of a prompt with anything between them.
func TestCodexTrace_ALongListOfBlocksIsReadToABound(t *testing.T) {
	many := func(n int) string {
		return "[" + strings.TrimSuffix(strings.Repeat(`{"type":"output_text","text":"w"},`, n), ",") + "]"
	}
	for extra, wantSkipped := range map[int]int{0: 0, 2: 1} {
		for name, record := range map[string]string{
			"the agent's message": item(`"type":"message","role":"assistant","content":` + many(trace.MaxList+extra)),
			"the person's slot":   item(`"type":"message","role":"user","content":` + many(trace.MaxList+extra)),
		} {
			var got []trace.Step
			skipped, err := Read(strings.NewReader(rollout(meta, record, userSaid("after"))), func(s trace.Step) { got = append(got, s) })
			n := 0
			for _, s := range got {
				if s.Text == "w" {
					n++
				}
			}
			if err != nil || skipped != wantSkipped || n != trace.MaxList || got[len(got)-1].Text != "after" {
				t.Errorf("%s of %d blocks: %d read, skipped %d, %v; want %d read, skipped %d and the record after it",
					name, trace.MaxList+extra, n, skipped, err, trace.MaxList, wantSkipped)
			}
		}
		var out string
		record := item(`"type":"function_call_output","call_id":"c1","output":` + many(trace.MaxList+extra))
		skipped, err := ReadContent(strings.NewReader(rollout(meta, record)), func(s trace.Step) {
			if s.Kind == trace.Result {
				out = s.Result.Output
			}
		})
		if err != nil || skipped != wantSkipped || out != strings.Repeat("w", trace.MaxList) {
			t.Errorf("an answer of %d blocks: %d bytes, skipped %d, %v; want %d bytes and skipped %d", trace.MaxList+extra, len(out), skipped, err, trace.MaxList, wantSkipped)
		}
	}
	two := item(`"type":"message","role":"user","content":[{"type":"input_text","text":"fix "},{"type":"input_text","text":"the bug"}]`)
	said := only(steps(t, false, rollout(meta, two, typed("fix the bug"))), trace.Said)
	if len(said) != 2 || said[0].Origin != trace.OriginPerson || said[1].Origin != trace.OriginPerson {
		t.Errorf("a typed prompt in two blocks: said = %+v; want both the person's", said)
	}
}

// TestCodexTrace_APatchNamesEachFileOnce: a patch that names a file again, in
// a second section or as the name a file moves to, lists it once, in the order
// first named, and a patch of many files lists them all. Break: list a name
// each time it is read.
func TestCodexTrace_APatchNamesEachFileOnce(t *testing.T) {
	paths, _ := patched("*** Begin Patch\n*** Update File: a.txt\n@@\n-x\n+y\n*** Update File: b.txt\n*** Move to: a.txt\n@@\n-p\n+q\n" +
		"*** Update File: a.txt\n@@\n-y\n+z\n*** Delete File: b.txt\n*** Add File:  c.txt \n+one\n*** End Patch\n")
	if want := []string{"a.txt", "b.txt", "c.txt"}; !reflect.DeepEqual(paths, want) {
		t.Errorf("paths = %q, want %q", paths, want)
	}
	var b strings.Builder
	const files = 20000
	for i := range files {
		fmt.Fprintf(&b, "*** Add File: f%d.txt\n+x\n*** Update File: f%d.txt\n@@\n-x\n+y\n", i, i)
	}
	if paths, changes := patched(b.String()); len(paths) != files || len(changes) != 2*files || paths[files-1] != fmt.Sprintf("f%d.txt", files-1) {
		t.Errorf("a patch of %d files named twice: %d paths, %d changes; want %d and %d", files, len(paths), len(changes), files, 2*files)
	}
}

// TestCodexTrace_PassesOverWhatItCannotRead: a record that does not parse, one
// of an unknown type and a first record from another file's session leave the
// rest readable, and the session stays the file's own.
func TestCodexTrace_PassesOverWhatItCannotRead(t *testing.T) {
	file := "not json\n" + rollout(meta, strings.Replace(meta, `"s1"`, `"parent"`, 1),
		`"type":"new_kind","payload":{"type":"message"}`, `"type":"response_item","payload":7`,
		item(`"type":"message","role":"developer","content":[{"type":"input_text","text":"rules"}]`),
		userSaid("go"), typed("go"))
	said := only(stepsShort(t, false, file, 2), trace.Said) // the line that is no JSON and the payload that is no object
	if len(said) != 1 || said[0].Session != "s1" || said[0].Text != "go" || said[0].Origin != trace.OriginPerson {
		t.Errorf("said = %+v; want the one prompt, of session s1", said)
	}
}

// TestCodexTrace_AReasonThatHoldsTheSignIsReadWhole (Wave X-C L8): the command
// an answer quotes ends where the call's own command does, so neither a command
// nor a reason that holds "`: " moves the place the reason starts. Break: split
// on the last one.
func TestCodexTrace_AReasonThatHoldsTheSignIsReadWhole(t *testing.T) {
	for _, c := range []struct {
		name, tool, cmd, shows, reason string
		want                           trace.Denial
	}{
		{"a reason that holds the sign", "exec_command", "make", "make", "rejected by user: `make`: not now", trace.DeniedByPerson},
		{"both hold it", "exec_command", "echo '`x`: rejected by user'", "echo '`x`: rejected by user'", "SandboxDenied: `x`: no", trace.DeniedOther},
		{"with the shell around it", "exec_command", "make all", "/bin/zsh -lc 'make all'", "rejected by user: `make`: no", trace.DeniedByPerson},
		{"a command that says it", "exec_command", "echo '`x`: rejected by user'", "echo '`x`: rejected by user'", "CreateProcess { x }", trace.DeniedNone},
		{"not as it was sent", "exec_command", "a b", "a  b", "rejected by user", trace.DeniedByPerson},
	} {
		in, _ := json.Marshal(map[string]string{"cmd": c.cmd})
		args, _ := json.Marshal(string(in))
		out, _ := json.Marshal("exec_command failed for `" + c.shows + "`: " + c.reason)
		file := rollout(meta, item(`"type":"function_call","name":"`+c.tool+`","arguments":`+string(args)+`,"call_id":"c1"`),
			item(`"type":"function_call_output","call_id":"c1","output":`+string(out)))
		got := only(steps(t, false, file), trace.Result)
		if len(got) != 1 || !got[0].Result.Failed || got[0].Result.Denied != c.want {
			t.Errorf("%s: %+v, want denied %v", c.name, got, c.want)
		}
	}
}
