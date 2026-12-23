package cursor

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

func line(role string, blocks ...string) string {
	return `{"role":"` + role + `","message":{"content":[` + strings.Join(blocks, ",") + `]}}` + "\n"
}

func text(s string) string {
	b, _ := json.Marshal(s)
	return `{"type":"text","text":` + string(b) + `}`
}

func use(name, input string) string {
	return `{"type":"tool_use","name":"` + name + `","input":` + input + `}`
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

// TestCursorTrace_ReadsASession: a record of either side is an Entry and its
// steps in order; the turn's end mark and a line that does not parse are none.
// Cursor stamps the person's prompts and nothing else, and names no session.
func TestCursorTrace_ReadsASession(t *testing.T) {
	file := line("user", text("<timestamp>Monday, Aug 24, 2026, 3:01 PM (UTC-5)</timestamp>\n<user_query>\nfix it\n</user_query>")) +
		line("assistant", text("on it"), use("Shell", `{"command":"make","working_directory":"/w"}`)) +
		"not json\n" + `{"type":"turn_ended","status":"success"}` + "\n"
	at := time.Date(2026, 8, 24, 20, 1, 0, 0, time.UTC)
	for _, content := range []bool{false, true} {
		all := steps(t, content, file)
		for i := range all {
			all[i].At = all[i].At.UTC()
		}
		call := &trace.CallStep{Tool: "Shell", Class: trace.ActExec, Input: json.RawMessage(`{"command":"make","working_directory":"/w"}`)}
		if content {
			call.Command = "make"
		}
		want := []trace.Step{
			{Kind: trace.Entry, At: at}, {Kind: trace.Said, At: at, Text: "fix it", Origin: trace.OriginPerson},
			{Kind: trace.Entry}, {Kind: trace.Message}, {Kind: trace.Text, Text: "on it"}, {Kind: trace.Call, Call: call},
		}
		if !reflect.DeepEqual(all, want) {
			t.Errorf("content %v: steps = %+v\nwant %+v", content, all, want)
		}
	}
}

// TestCursorTrace_WhoSaidIt: what Cursor marks as the person's query is theirs,
// without the mark; a block of its own context is the client's; text with no
// mark is unknown.
func TestCursorTrace_WhoSaidIt(t *testing.T) {
	file := line("user", text("<user_query>\n<b>bold</b> it\n</user_query>")) +
		line("user", text("<open_files>\na.txt\n</open_files>\n<user_query>\nand this\n</user_query>")) +
		line("user", text("<system_reminder>x</system_reminder>")) + line("user", text("plain")) +
		line("user", text("<timestamp>no such day</timestamp>\n<user_query>q</user_query>"))
	var got []string
	for _, s := range steps(t, false, file) {
		if s.Kind == trace.Said {
			got = append(got, fmt.Sprintf("%s|%d|%v|%v", s.Text, s.Origin, s.Markup, s.At.IsZero()))
		}
	}
	want := []string{
		fmt.Sprintf("<b>bold</b> it|%d|true|true", trace.OriginPerson), fmt.Sprintf("and this|%d|false|true", trace.OriginPerson),
		fmt.Sprintf("<system_reminder>x</system_reminder>|%d|true|true", trace.OriginMachine),
		fmt.Sprintf("plain|%d|false|true", trace.OriginUnknown), fmt.Sprintf("q|%d|false|true", trace.OriginPerson),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("said = %q\nwant   %q", got, want)
	}
}

// TestCursorTrace_Stamps: the offset can be whole hours, hours and minutes, or
// none at all.
func TestCursorTrace_Stamps(t *testing.T) {
	for zone, want := range map[string]time.Time{
		"UTC-5":    time.Date(2026, 8, 24, 20, 1, 0, 0, time.UTC),
		"UTC+5:30": time.Date(2026, 8, 24, 9, 31, 0, 0, time.UTC),
		"UTC":      time.Date(2026, 8, 24, 15, 1, 0, 0, time.UTC),
		"PST":      {},
	} {
		s := steps(t, false, line("user", text("<timestamp>Monday, Aug 24, 2026, 3:01 PM ("+zone+")</timestamp>\n<user_query>q</user_query>")))
		if len(s) != 2 || !s[1].At.Equal(want) {
			t.Errorf("%s: steps = %+v, want the prompt at %v", zone, s, want)
		}
	}
}

// TestCursorTrace_CallsAndTheirContent: each tool has a class and, with
// content, its command, paths and changes, by the names a transcript uses for
// them and by those a hook does.
func TestCursorTrace_CallsAndTheirContent(t *testing.T) {
	p := []string{"/w/a"}
	for _, c := range []struct {
		name, input string
		want        trace.CallStep
	}{
		{"Shell", `{"command":"make"}`, trace.CallStep{Class: trace.ActExec, Command: "make"}},
		{"Write", `{"path":"/w/a","contents":"x"}`, trace.CallStep{Class: trace.ActWrite, Paths: p, Changes: []trace.Change{{Path: "/w/a", New: "x"}}}},
		{"Write", `{"file_path":"/w/a","content":"x"}`, trace.CallStep{Class: trace.ActWrite, Paths: p, Changes: []trace.Change{{Path: "/w/a", New: "x"}}}},
		{"StrReplace", `{"path":"/w/a","old_string":"o","new_string":"n"}`, trace.CallStep{Class: trace.ActEdit, Paths: p, Changes: []trace.Change{{Path: "/w/a", Old: "o", New: "n"}}}},
		{"Read", `{"path":"/w/a"}`, trace.CallStep{Class: trace.ActRead, Paths: p}},
		{"Glob", `{"glob_pattern":"*","target_directory":"/w/a"}`, trace.CallStep{Class: trace.ActSearch, Paths: p}},
		{"Grep", `{"pattern":"x","path":"/w/a"}`, trace.CallStep{Class: trace.ActSearch, Paths: p}},
		{"Delete", `{"path":"/w/a"}`, trace.CallStep{Class: trace.ActEdit, Paths: p}},
		{"Task", `{"prompt":"x"}`, trace.CallStep{Class: trace.ActDelegate}},
		{"MCP:read", `{"path":"/w/a"}`, trace.CallStep{Class: trace.ActExternal}},
		{"Mystery", `{}`, trace.CallStep{Class: trace.ActOther}}, {"Shell", `7`, trace.CallStep{Class: trace.ActExec}},
	} {
		got := trace.CallStep{Tool: c.name, Class: ActClass(c.name), Input: json.RawMessage(c.input)}
		Fill(&got)
		c.want.Tool, c.want.Input = c.name, json.RawMessage(c.input)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %s = %+v\nwant %+v", c.name, c.input, got, c.want)
		}
	}
}
