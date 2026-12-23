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
// call is its name and input alone. A web search has no answer and no id.
func TestCodexTrace_ReadsCallsAndAnswers(t *testing.T) {
	quoted, _ := json.Marshal(patch)
	file := rollout(meta,
		item(`"type":"function_call","name":"exec_command","arguments":"{\"cmd\":\"make\"}","call_id":"c1"`),
		item(`"type":"function_call_output","call_id":"c1","output":"Chunk ID: 1\nWall time: 1 seconds\nProcess exited with code 2\nOriginal token count: 3\nOutput:\nmake: no rule\n"`),
		item(`"type":"custom_tool_call","name":"apply_patch","input":`+string(quoted)+`,"call_id":"c2","status":"completed"`),
		item(`"type":"custom_tool_call_output","call_id":"c2","output":"{\"output\":\"Success. Updated\",\"metadata\":{\"exit_code\":0,\"duration_seconds\":0.1}}"`),
		item(`"type":"function_call_output","call_id":"c9","output":[{"type":"input_text","text":"Exit code: 1\nWall time: 0 seconds\nOutput:\nbad\n"}]`),
		item(`"type":"web_search_call","status":"completed","action":{"type":"search","query":"q"}`),
		item(`"type":"reasoning","summary":[]`),
	)
	for _, content := range []bool{false, true} {
		all := steps(t, content, file)
		calls, results := only(all, trace.Call), only(all, trace.Result)
		if len(calls) != 3 || len(results) != 3 {
			t.Fatalf("content %v: %d calls, %d results; want 3 and 3", content, len(calls), len(results))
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
		"write_stdin failed: Unknown process id 3":                                                          {Failed: true},
	} {
		if got := Judge(text); !reflect.DeepEqual(got, want) {
			t.Errorf("Judge(%q) = %+v, want %+v", text, got, want)
		}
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
	said := only(steps(t, false, file), trace.Said)
	if len(said) != 1 || said[0].Session != "s1" || said[0].Text != "go" || said[0].Origin != trace.OriginPerson {
		t.Errorf("said = %+v; want the one prompt, of session s1", said)
	}
}
