package hookset

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// The TOML layout of a list of servers, each a table [mcp_servers.NAME]. The
// file is the agent's whole configuration, written by hand, so an edit adds or
// takes out lines and renders nothing: it is read statement by statement
// (toml.go) only to find the table and to refuse a file the agent could not
// read either.

// ErrMCPClosed reports a file whose mcp_servers is a value, which no table can
// be added to.
var ErrMCPClosed = errors.New("hookset: mcp_servers is written as a value here, which a table cannot be added to; add the server there by hand")

// mcpTable is the table the servers are under.
const mcpTable = "mcp_servers"

// tomlServer is what a file says of our server: the statements under its name,
// and the program it runs where they are the three an install writes.
type tomlServer struct {
	stmts   []stmt
	program string
	command stmt
}

func readTOML(data []byte) (tomlServer, error) {
	var s tomlServer
	all, err := statements(data)
	if err != nil {
		return s, err
	}
	name := []string{mcpTable, MCPName}
	for _, st := range all {
		if len(st.path) >= 2 && slices.Equal(st.path[:2], name) {
			s.stmts = append(s.stmts, st)
		} else if len(st.path) == 1 && st.path[0] == mcpTable && (!st.head || st.list) {
			return s, ErrMCPClosed
		}
	}
	if len(s.stmts) != 3 || !s.stmts[0].head || s.stmts[0].list || len(s.stmts[0].path) != 2 {
		return s, nil
	}
	var e mcpEntry
	for _, st := range s.stmts[1:] {
		if st.head || len(st.path) != 3 {
			return s, nil
		}
		switch raw := data[st.value:st.valueEnd]; st.path[2] {
		case "command":
			e.Command, s.command = stringValue(raw), st
		case "args":
			if a := strings.Join(strings.Fields(string(raw)), ""); a == `["`+mcpArg+`"]` || a == `['`+mcpArg+`']` {
				e.Args = []string{mcpArg}
			}
		}
	}
	if e.ours() {
		s.program = e.Command
	}
	return s, nil
}

// tomlString is s as a TOML basic string.
func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// MCPApplyTOML is MCPApply for a TOML file: our table goes after everything
// that is there, one blank line below it.
func MCPApplyTOML(data []byte, program string) ([]byte, bool, error) {
	if !filepath.IsAbs(program) {
		return nil, false, ErrMCPProgram
	}
	s, err := readTOML(data)
	if err != nil {
		return nil, false, err
	}
	command := tomlString(program)
	switch {
	case s.program == program, s.program == "" && len(s.stmts) > 0:
		return data, false, nil
	case s.program != "":
		return slices.Concat(data[:s.command.value], []byte(command), data[s.command.valueEnd:]), true, nil
	}
	nl := "\n"
	if bytes.Contains(data, []byte("\r\n")) {
		nl = "\r\n"
	}
	above := ""
	if len(data) > 0 {
		if above = nl; data[len(data)-1] != '\n' {
			above += nl
		}
	}
	table := above + "[" + mcpTable + "." + MCPName + "]" + nl + "command = " + command + nl + `args = ["` + mcpArg + `"]` + nl
	return slices.Concat(data, []byte(table)), true, nil
}

// MCPMissingTOML is MCPMissing for a TOML file.
func MCPMissingTOML(data []byte, program string) (bool, error) {
	s, err := readTOML(data)
	return len(s.stmts) == 0 || s.program != "" && program != "" && s.program != program, err
}

// MCPRemoveTOML is MCPRemove for a TOML file: our three lines and the blank one
// above them. A comment someone put between them stays.
func MCPRemoveTOML(data []byte) ([]byte, bool, error) {
	s, err := readTOML(data)
	if err != nil || s.program == "" {
		return data, false, err
	}
	keep := data[:s.stmts[0].start]
	for _, br := range []string{"\r\n", "\n"} {
		if rest, ok := bytes.CutSuffix(keep, []byte(br)); ok && (len(rest) == 0 || rest[len(rest)-1] == '\n') {
			keep = rest
			break
		}
	}
	out := bytes.Clone(keep)
	for i, st := range s.stmts {
		next := len(data)
		if i+1 < len(s.stmts) {
			next = s.stmts[i+1].start
		}
		out = append(out, data[st.end:next]...)
	}
	if blank(out) {
		return nil, true, nil
	}
	return out, true, nil
}
