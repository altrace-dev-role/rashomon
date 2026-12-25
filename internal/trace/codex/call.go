package codex

import (
	"encoding/json"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// webSearch is the name a web search call is given: its record has none.
const webSearch = "web_search"

// ActClass is the class of a call by Codex's tool name, as a rollout spells it
// and as a hook does (Bash). A switch, not a map: a package-level map is built
// in every hook process (RES-2).
func ActClass(name string) trace.ActClass {
	if strings.HasPrefix(name, "mcp__") {
		return trace.ActExternal
	}
	switch name {
	case "Bash", "exec_command", "shell_command", "shell":
		return trace.ActExec
	case "write_stdin":
		return trace.ActExecControl
	case "apply_patch":
		return trace.ActEdit
	case "view_image", "read_file":
		return trace.ActRead
	case "grep_files", "list_dir":
		return trace.ActSearch
	case webSearch:
		return trace.ActFetch
	case "spawn_agent":
		return trace.ActDelegate
	case "request_user_input":
		return trace.ActAsk
	}
	return trace.ActOther
}

// input is the part of a Codex tool's input the content fields read. Command is
// a string, or the argument list older versions send.
type input struct {
	Cmd      string          `json:"cmd"`
	Command  json.RawMessage `json:"command"`
	Path     string          `json:"path"`
	FilePath string          `json:"file_path"`
	DirPath  string          `json:"dir_path"`
}

// Fill sets a call's Command, Paths and Changes from its input; an input that
// does not parse leaves them empty, and a field of another type is left out and
// the rest read (trace.Lenient). An external tool's input is that tool's own
// and is not read.
func Fill(c *trace.CallStep) {
	if c.Class == trace.ActExternal {
		return
	}
	if c.Tool == "apply_patch" {
		c.Paths, c.Changes = patched(patchText(c.Input))
		return
	}
	var in input
	if !trace.Lenient(c.Input, &in) {
		return
	}
	if c.Class == trace.ActExec {
		c.Command = in.Cmd
		if c.Command == "" {
			c.Command = commandLine(in.Command)
		}
	}
	for _, p := range []string{in.Path, in.FilePath, in.DirPath} {
		if p != "" {
			c.Paths = append(c.Paths, p)
		}
	}
}

// commandLine is a command as one line: the string it is, the script a shell is
// given, or the argument list joined, each argument with a blank or a quote in
// it quoted. The arguments are read one at a time and no more than trace.MaxList
// of them, as every list of a record is.
func commandLine(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	list, _ := trace.List[string](raw)
	var args []string
	var arg string
	for list.Next(&arg) {
		args = append(args, arg)
	}
	if len(args) == 3 && (args[1] == "-lc" || args[1] == "-c") {
		return args[2]
	}
	for i, a := range args {
		if a == "" || strings.ContainsAny(a, " \t\n'\"") {
			args[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
	}
	return strings.Join(args, " ")
}

// patchText is the patch in an apply_patch input: the text itself, as a rollout
// keeps it, or under "command", as a hook sends it.
func patchText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var in struct {
		Command string `json:"command"`
	}
	if json.Unmarshal(raw, &in) != nil {
		return ""
	}
	return in.Command
}

// patched reads the files a patch names and what it changes in each. A renamed
// file is named by both its names, and its changes are the new one's. A deleted
// file has no change: the patch does not say what was in it.
func patched(patch string) (paths []string, changes []trace.Change) {
	// The names already listed, as a set: a patch can name many thousands of
	// files, and a search of the list for each would grow as their square.
	listed := map[string]struct{}{}
	name := func(p string) string {
		p = strings.TrimSpace(p)
		if _, dup := listed[p]; p != "" && !dup {
			listed[p] = struct{}{}
			paths = append(paths, p)
		}
		return p
	}
	var file string
	// The hunk being read: whether there is one, and its two sides. A string
	// grown by += is copied for every line, so a patch of a few megabytes, all
	// one hunk, would hold the hook for minutes.
	var hunk bool
	var before, after strings.Builder
	flush := func() {
		if hunk && before.Len()+after.Len() > 0 {
			changes = append(changes, trace.Change{Path: file, Old: before.String(), New: after.String()})
		}
		hunk = false
		before.Reset()
		after.Reset()
	}
	for line := range strings.Lines(patch) {
		body := strings.TrimRight(line, "\r\n")
		if directive, ok := strings.CutPrefix(body, "*** "); ok {
			flush()
			verb, arg, _ := strings.Cut(directive, ": ")
			switch verb {
			case "Add File", "Update File", "Move to":
				file = name(arg)
				hunk = true
			case "Delete File":
				name(arg)
				file = ""
			case "End Patch":
				file = ""
			}
			continue
		}
		if file == "" {
			continue
		}
		if strings.HasPrefix(body, "@@") || !hunk {
			flush()
			hunk = true
			if strings.HasPrefix(body, "@@") {
				continue
			}
		}
		// A line's first byte is its mark: added, taken out or kept. One with
		// none of the marks, a line kept that lost its blank, is text from its
		// first byte: without that byte a tab-indented line was another line,
		// and one that opens with a letter of several bytes was no text at all.
		text := body
		if text != "" && strings.IndexByte("+- ", text[0]) >= 0 {
			text = text[1:]
		}
		if !strings.HasPrefix(body, "+") {
			before.WriteString(text)
			before.WriteByte('\n')
		}
		if !strings.HasPrefix(body, "-") {
			after.WriteString(text)
			after.WriteByte('\n')
		}
	}
	flush()
	return paths, changes
}
