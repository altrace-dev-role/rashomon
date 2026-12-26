package acceptance

import (
	"os"
	"path/filepath"
	"testing"
)

// TestPluginMCP_StartsTheRecorderAlone: plugin/.mcp.json starts one server,
// `rashomon mcp` through the plugin's own launcher, and nothing else. Claude
// Code runs what this file names once the plugin is enabled, so the whole
// file is pinned: another server, argument or environment entry is a decision
// made here. Break: name a program on PATH, or add a server.
func TestPluginMCP_StartsTheRecorderAlone(t *testing.T) {
	const want = `{"mcpServers":{"rashomon":{"command":"${CLAUDE_PLUGIN_ROOT}/bin/rashomon","args":["mcp"]}}}` + "\n"
	got, err := os.ReadFile(filepath.Join(moduleRoot, "plugin", ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("plugin/.mcp.json is\n%swant\n%s", got, want)
	}
}
