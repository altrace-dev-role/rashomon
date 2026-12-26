package main

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/altrace-ai/rashomon/internal/events"
	"github.com/altrace-ai/rashomon/internal/events/payload"
	"github.com/altrace-ai/rashomon/internal/hookio/codex"
	"github.com/altrace-ai/rashomon/internal/hookio/cursor"
	"github.com/altrace-ai/rashomon/internal/hookio/gemini"
	"github.com/altrace-ai/rashomon/internal/install"
	"github.com/altrace-ai/rashomon/internal/install/hookset"
)

// agentClaude and agentAll are the two words --agent takes beside the names of
// the agents below: the agent watch installs for by default, and every agent
// this machine has.
const (
	agentClaude = "claude"
	agentAll    = "all"
)

// agent is one coding agent whose hooks are answered and whose sessions are not
// recorded: its adapter's functions, and where its settings are.
type agent struct {
	// name is the word --agent takes; shown is what a person calls it.
	name, shown string
	// signs are the folders the agent makes, as patterns: one is there where the
	// agent is.
	signs []string
	// file is its hook file, and mcpFile the file it lists its MCP servers in.
	file, mcpFile string
	// approve is what the person still has to do for its hooks to run.
	approve string

	installed func() []string
	decode    func(event string, raw []byte) (events.Event, bool, error)
	render    func(event string, r payload.Reply) ([]byte, error)
	apply     func(data []byte, spec install.Spec) ([]byte, bool, error)
	missing   func(data []byte, spec install.Spec) ([]string, error)
	remove    func(data []byte, spec install.Spec, force bool) ([]byte, int, error)

	// The same three for the server entry that has the agent start rashomon
	// mcp (hookset.MCPApply says whose an entry is).
	mcpApply   func(data []byte, program string) ([]byte, bool, error)
	mcpMissing func(data []byte, program string) (bool, error)
	mcpRemove  func(data []byte) ([]byte, bool, error)
}

// agentNames are the agents beside Claude Code, in the order they are listed.
func agentNames() []string { return []string{codex.Name, cursor.Name, gemini.Name} }

// agentNamed is one of them, with its files under the home directory home and,
// for the one that has a variable for it, where the environment says.
func agentNamed(name, home string) (agent, bool) {
	switch name {
	case codex.Name:
		file := codex.UserPath(home, os.Getenv("CODEX_HOME"))
		return agent{name: name, shown: "Codex", signs: []string{filepath.Dir(file)}, file: file,
			approve:   "Codex runs a hook only once you approve it: open codex and type /hooks",
			installed: codex.Installed, decode: codex.Decode, render: codex.Render,
			apply: codex.Apply, missing: codex.Missing, remove: codex.Remove,
			mcpFile:  filepath.Join(filepath.Dir(file), "config.toml"),
			mcpApply: hookset.MCPApplyTOML, mcpMissing: hookset.MCPMissingTOML, mcpRemove: hookset.MCPRemoveTOML}, true
	case cursor.Name:
		file := cursor.UserPath(home)
		return agent{name: name, shown: "Cursor", signs: []string{filepath.Dir(file)}, file: file,
			installed: cursor.Installed, decode: cursor.Decode, render: cursor.Render,
			apply: cursor.Apply, missing: cursor.Missing, remove: cursor.Remove,
			mcpFile:  filepath.Join(filepath.Dir(file), "mcp.json"),
			mcpApply: hookset.MCPApply, mcpMissing: hookset.MCPMissing, mcpRemove: hookset.MCPRemove}, true
	case gemini.Name:
		// Another tool of the same maker keeps its settings one folder up and
		// reads no hook here, so that folder says nothing.
		file := gemini.UserPath(home)
		up := filepath.Dir(filepath.Dir(file))
		a := agent{name: name, shown: "Antigravity", signs: []string{filepath.Join(up, "antigravity*"), filepath.Dir(file)}, file: file,
			installed: gemini.Installed, decode: gemini.Decode, render: gemini.Render,
			apply: gemini.Apply, missing: gemini.Missing, remove: gemini.Remove,
			mcpFile:  filepath.Join(up, "antigravity", "mcp_config.json"),
			mcpApply: hookset.MCPApply, mcpMissing: hookset.MCPMissing, mcpRemove: hookset.MCPRemove}
		if !found(a.signs[0]) {
			// Only the shared folder is here: the servers are listed where the
			// other tool lists its own.
			a.mcpFile = filepath.Join(up, "settings.json")
		}
		return a, true
	}
	return agent{}, false
}

// here reports whether the agent is on this machine.
func (a agent) here() bool {
	return slices.ContainsFunc(a.signs, found)
}

// found reports whether anything is at a path matching pattern.
func found(pattern string) bool {
	at, err := filepath.Glob(pattern)
	return err == nil && len(at) > 0
}
