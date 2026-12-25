package cursor

import (
	"cmp"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// ExternalPrefix opens the name of a tool an external server provides.
const ExternalPrefix = "MCP:"

// ActClass is the class of a call by Cursor's tool name. A switch, not a map: a
// package-level map is built in every hook process (RES-2).
func ActClass(name string) trace.ActClass {
	if strings.HasPrefix(name, ExternalPrefix) {
		return trace.ActExternal
	}
	switch name {
	case "Shell":
		return trace.ActExec
	case "StrReplace", "EditNotebook", "Delete":
		return trace.ActEdit
	case "Write":
		return trace.ActWrite
	case "Read":
		return trace.ActRead
	case "Glob", "Grep", "SemanticSearch":
		return trace.ActSearch
	case "WebSearch", "WebFetch":
		return trace.ActFetch
	case "Task":
		return trace.ActDelegate
	case "AskQuestion":
		return trace.ActAsk
	case "CallMcpTool":
		return trace.ActExternal
	}
	return trace.ActOther
}

// input is the part of a Cursor tool's input the content fields read: a
// transcript calls a file path and its text contents, a hook file_path and
// content.
type input struct {
	Command   string `json:"command"`
	Path      string `json:"path"`
	FilePath  string `json:"file_path"`
	Directory string `json:"target_directory"`
	Contents  string `json:"contents"`
	Content   string `json:"content"`
	Old       string `json:"old_string"`
	New       string `json:"new_string"`
}

// Fill sets a call's Command, Paths and Changes from its input; an input that
// does not parse leaves them empty, and a field of another type is left out and
// the rest read (trace.Lenient). An external tool's input is that tool's own
// and is not read.
func Fill(c *trace.CallStep) {
	var in input
	if c.Class == trace.ActExternal || !trace.Lenient(c.Input, &in) {
		return
	}
	if c.Class == trace.ActExec {
		c.Command = in.Command
		return
	}
	var path string
	for _, p := range []string{in.Path, in.FilePath, in.Directory} {
		if path == "" {
			path = p
		}
	}
	if path == "" {
		return
	}
	c.Paths = []string{path}
	switch {
	case c.Class == trace.ActWrite && in.Old == "" && in.New == "":
		// One name or the other holds the text, by who sent the call; an
		// input with both holds it twice, not in two halves.
		c.Changes = []trace.Change{{Path: path, New: cmp.Or(in.Contents, in.Content)}}
	case in.Old != "" || in.New != "":
		c.Changes = []trace.Change{{Path: path, Old: in.Old, New: in.New}}
	}
}
