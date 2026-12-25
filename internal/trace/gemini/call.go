package gemini

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// ActClass is the class of a call by the agent's tool name, the current ones and
// those of older versions. A switch, not a map: a package-level map is built in
// every hook process (RES-2).
func ActClass(name string) trace.ActClass {
	if strings.HasPrefix(name, "mcp_") {
		return trace.ActExternal
	}
	switch name {
	case "run_command":
		return trace.ActExec
	case "manage_task", "command_status", "send_command_input":
		return trace.ActExecControl
	case "edit_file", "replace_file_content", "multi_replace_file_content":
		return trace.ActEdit
	case "write_file", "write_to_file":
		return trace.ActWrite
	case "read_file", "view_file":
		return trace.ActRead
	case "list_dir", "grep_search", "find_by_name":
		return trace.ActSearch
	case "search_web", "read_url_content":
		return trace.ActFetch
	case "ask_question":
		return trace.ActAsk
	case "call_mcp_tool":
		return trace.ActExternal
	}
	return trace.ActOther
}

// Fill sets a call's Command, Paths and Changes from its input; an input that is
// not an object leaves them empty. An external tool's input is that tool's own
// and is not read.
func Fill(c *trace.CallStep) {
	if c.Class == trace.ActExternal {
		return
	}
	in := arguments(c.Input)
	if c.Class == trace.ActExec {
		c.Command = in("CommandLine")
		return
	}
	var path string
	for _, name := range []string{"Path", "TargetFile", "AbsolutePath", "DirectoryPath", "SearchPath", "SearchDirectory"} {
		if path == "" {
			path = in(name)
		}
	}
	if path == "" {
		return
	}
	c.Paths = []string{path}
	ch := trace.Change{Path: path, Old: in("Target"), New: in("Replacement")}
	if c.Class == trace.ActWrite {
		ch.New = in("Content")
	}
	if ch.Old != "" || ch.New != "" {
		c.Changes = []trace.Change{ch}
	}
}

// Dir is the directory a command names to run in, "" when it names none.
func Dir(input json.RawMessage) string { return arguments(input)("Cwd") }

// argument reports whether name is one of the arguments this package reads. No
// other is kept: a call can name any number of them, and a map of all of them
// holds many times the bytes of a line of short ones. A switch and no list, as
// ActClass is.
func argument(name string) bool {
	switch name {
	case "CommandLine", "Cwd", "Path", "TargetFile", "AbsolutePath", "DirectoryPath", "SearchPath", "SearchDirectory",
		"Target", "Replacement", "Content":
		return true
	}
	return false
}

// arguments reads a call's string arguments by name; one that is missing or not
// a string is "", and so is one argument does not name. Older versions write
// every value as a string that holds its JSON. Only a call whose every argument
// is one is read that way, so a value that is itself in quotes keeps them. The
// arguments are read one at a time, and all of them, so none is hidden behind a
// number of others.
func arguments(raw json.RawMessage) func(name string) string {
	in, encoded, ok := named(raw)
	if !ok {
		return func(string) string { return "" }
	}
	return func(name string) string {
		var s string
		if json.Unmarshal(in[name], &s) != nil {
			return ""
		}
		var inner string
		if encoded && json.Unmarshal([]byte(s), &inner) == nil {
			return inner
		}
		return s
	}
}

// named is the arguments of raw that argument names, and whether every one of
// raw's is a string that holds JSON. ok is false when raw is no object.
func named(raw json.RawMessage) (in map[string]json.RawMessage, encoded, ok bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if open, err := dec.Token(); err != nil || open != json.Delim('{') {
		return nil, false, false
	}
	in, encoded = map[string]json.RawMessage{}, true
	var v json.RawMessage
	for dec.More() {
		key, err := dec.Token()
		if err != nil || dec.Decode(&v) != nil {
			return nil, false, false
		}
		if encoded {
			var s string
			encoded = json.Unmarshal(v, &s) == nil && json.Valid([]byte(s))
		}
		if name, _ := key.(string); argument(name) {
			in[name] = bytes.Clone(v)
		}
	}
	if _, err := dec.Token(); err != nil {
		return nil, false, false // cut short
	}
	return in, encoded, true
}
