package hookset

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/altrace-ai/rashomon/internal/settings"
)

// An agent that serves its model tools from a Model Context Protocol server
// lists the servers in a file of its own. This file puts this program's server
// in that list beside the person's, in the two layouts the agents use: a JSON
// object of servers (here) and a table of a TOML file (mcp_toml.go).
//
// The entry carries no install id, since a client gives a server's arguments to
// the server, so whose it is is read from its form: an absolute program and the
// one argument an install writes, and nothing else. An entry under our name in
// any other form is the person's: it is not changed, not taken out, and not
// reported missing.

// MCPName is the key the server is listed under.
const MCPName = "rashomon"

// mcpServers is the key of the JSON object of servers.
const mcpServers = "mcpServers"

// mcpArg is the server's one argument.
const mcpArg = "mcp"

// ErrMCPProgram reports a server entry asked for with no absolute program: a
// client starts it from a folder of its own choosing.
var ErrMCPProgram = errors.New("hookset: an MCP server entry needs the program's full path")

// mcpEntry is a server's entry as an install writes it.
type mcpEntry struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

// ours reports whether an entry of these words is one an install wrote.
func (e mcpEntry) ours() bool {
	return filepath.IsAbs(e.Command) && slices.Equal(e.Args, []string{mcpArg})
}

// readMCP is the servers object of data and our entry in it, each nil where it
// is not there, and the program the entry runs where it is one of ours.
func readMCP(data []byte) (servers, entry json.RawMessage, program string, err error) {
	servers, _, err = Member(data, mcpServers)
	if err != nil || servers == nil {
		return nil, nil, "", err
	}
	if entry, _, err = Member(servers, MCPName); err != nil {
		return nil, nil, "", fmt.Errorf("%s: %w", mcpServers, err)
	}
	if entry == nil {
		return servers, nil, "", nil
	}
	var e mcpEntry
	dec := json.NewDecoder(bytes.NewReader(entry))
	dec.DisallowUnknownFields()
	if dec.Decode(&e) == nil && e.ours() {
		program = e.Command
	}
	return servers, entry, program, nil
}

// empty reports whether data is an object with no member.
func empty(data []byte) bool {
	ms, _, _, err := spans(data)
	return err == nil && len(ms) == 0
}

// MCPApply is data, a JSON file of MCP servers, with ours running program, and
// whether that changed it. Every other byte is kept. Data that does not read
// is an error.
func MCPApply(data []byte, program string) ([]byte, bool, error) {
	if !filepath.IsAbs(program) {
		return nil, false, ErrMCPProgram
	}
	servers, entry, was, err := readMCP(data)
	if err != nil {
		return nil, false, err
	}
	if entry != nil && (was == "" || was == program) {
		return data, false, nil
	}
	want, err := json.MarshalIndent(mcpEntry{program, []string{mcpArg}}, "    ", "  ")
	if err != nil {
		return nil, false, err
	}
	if servers == nil || empty(servers) {
		servers = slices.Concat([]byte("{\n    \""+MCPName+"\": "), want, []byte("\n  }"))
	} else if servers, err = SetMember(servers, MCPName, want); err != nil {
		return nil, false, err
	}
	out, err := SetMember(data, mcpServers, servers)
	return out, err == nil, err
}

// MCPMissing reports whether data has no server of ours, or one that runs
// another program than program; "" is any program.
func MCPMissing(data []byte, program string) (bool, error) {
	_, entry, was, err := readMCP(data)
	return entry == nil || was != "" && program != "" && was != program, err
}

// MCPRemove is data without our server, and whether it had it. The servers
// object goes with its last server, and a file that then holds nothing is no
// bytes at all, which RemoveMCP takes away.
func MCPRemove(data []byte) ([]byte, bool, error) {
	servers, _, program, err := readMCP(data)
	if err != nil || program == "" {
		return data, false, err
	}
	if servers, err = RemoveMember(servers, MCPName); err != nil {
		return nil, false, err
	}
	var out []byte
	if empty(servers) {
		out, err = RemoveMember(data, mcpServers)
	} else {
		out, err = SetMember(data, mcpServers, servers)
	}
	if err != nil {
		return nil, false, err
	}
	if empty(out) {
		return nil, true, nil
	}
	return out, true, nil
}

// InstallMCP edits the file of servers at path and returns how to take the edit
// back: the bytes there were, or no file, and none of the folders the edit made.
func InstallMCP(path string, apply func(data []byte) ([]byte, bool, error)) (undo func() error, err error) {
	made := absentDirs(filepath.Dir(path))
	var before, after []byte
	wrote, err := Update(path, func(data []byte) ([]byte, bool, error) {
		out, changed, err := apply(bytes.Clone(data))
		before, after = data, out
		return out, changed, err
	})
	if err != nil {
		removeEmpty(made)
		return nil, err
	}
	return func() error {
		switch {
		case !wrote:
			return nil
		case before != nil:
			return settings.Write(path, after, before)
		}
		if err := settings.Remove(path, after); err != nil {
			return err
		}
		removeEmpty(made)
		return nil
	}, nil
}

// RemoveMCP takes our server out of the file at path, and the file with it when
// it then holds nothing, and reports whether it had one.
func RemoveMCP(path string, remove func(data []byte) ([]byte, bool, error)) (bool, error) {
	var left []byte
	wrote, err := Update(path, func(data []byte) ([]byte, bool, error) {
		out, had, err := remove(data)
		left = out
		return out, had, err
	})
	if err != nil || !wrote || len(left) > 0 {
		return wrote, err
	}
	return true, settings.Remove(path, left)
}

// absentDirs are the folders of dir's path that are not there, deepest first.
func absentDirs(dir string) (out []string) {
	for ; ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) || filepath.Dir(dir) == dir {
			return out
		}
		out = append(out, dir)
	}
}

// removeEmpty removes dirs in order, stopping at one that holds anything.
func removeEmpty(dirs []string) {
	for _, d := range dirs {
		if os.Remove(d) != nil {
			return
		}
	}
}
