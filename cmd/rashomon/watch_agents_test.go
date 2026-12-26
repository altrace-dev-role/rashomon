package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-ai/rashomon/internal/install"
	"github.com/altrace-ai/rashomon/internal/store"
)

// aProgram is an install's program in these tests: Executable refuses a test
// binary, which is gone once the test is.
func aProgram() (string, error) { return "/opt/rashomon", nil }

const theirCodex = "{\n  \"hooks\": {\n    \"PostToolUse\": [\n      {\"hooks\": [{\"type\": \"command\", \"command\": \"say done\"}]}\n    ]\n  }\n}\n"

// agentsHome is a person's home with Codex, whose hook file has a hook of theirs
// in it, Cursor and Antigravity, and no store. No agent runs the test.
func agentsHome(t *testing.T) (home string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDECODE", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("RASHOMON_HOME", filepath.Join(home, "store"))
	t.Setenv("RASHOMON_MANAGED_SETTINGS_PATH", filepath.Join(home, "absent"))
	for _, d := range []string{".cursor", ".gemini/antigravity"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	putFiles(t, home, map[string]string{".codex/hooks.json": theirCodex})
	return home
}

// watched installs for the agents of that name, as cmdWatchAgents does once the
// person has said yes, and returns the install id and what was said.
func watched(t *testing.T, name string) (id, said string) {
	t.Helper()
	var out bytes.Buffer
	p, err := planAgents(name, aProgram, &out)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.agents) == 0 {
		return "", out.String()
	}
	if id, err = p.apply(&answers{}); err != nil {
		t.Fatal(err)
	}
	return id, out.String()
}

// read is a file under home, "" where there is none.
func read(t *testing.T, home, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(home, name))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

const (
	codexFile  = ".codex/hooks.json"
	cursorFile = ".cursor/hooks.json"
	geminiFile = ".gemini/config/hooks.json"

	codexMCP  = ".codex/config.toml"
	cursorMCP = ".cursor/mcp.json"
	geminiMCP = ".gemini/antigravity/mcp_config.json"
)

const theirCodexConfig = "model = \"m\" # mine\n\n[mcp_servers.other]\ncommand = \"x\"\n"

// The same install lists the MCP server in each agent's own file beside the
// person's servers; an install from before servers were listed gains it; status
// says whether it is there; and detach gives back the file there was, or none.
func TestWatchAgents_TheMCPServerComesAndGoesWithTheHooks(t *testing.T) {
	home := agentsHome(t)
	const theirGemini = `{"mcpServers":{"a":{"command":"y","env":{"K":"v"}}}}`
	putFiles(t, home, map[string]string{codexMCP: theirCodexConfig, geminiMCP: theirGemini, ".claude/settings.json": "{}"})
	watched(t, agentAll)
	for file, want := range map[string]string{
		codexMCP:  theirCodexConfig + "\n[mcp_servers.rashomon]\ncommand = \"/opt/rashomon\"\nargs = [\"mcp\"]\n",
		geminiMCP: `{"mcpServers":{"a":{"command":"y","env":{"K":"v"}}, "rashomon": {"command":"/opt/rashomon","args":["mcp"]}}}`,
	} {
		if got := read(t, home, file); got != want {
			t.Errorf("%s:\n%s\nwant\n%s", file, got, want)
		}
	}
	has(t, read(t, home, cursorMCP), `"mcpServers"`, `"command": "/opt/rashomon"`)
	if got := read(t, home, ".claude/settings.json"); got != "{}" {
		t.Errorf("Claude Code's settings were edited: %s", got)
	}
	if again, said := watched(t, agentAll); again != "" {
		t.Errorf("a second install wrote: %q", said)
	}
	// go test's own binary names no program, so the entries are not compared
	// with one; a test binary built to be kept is another rashomon than theirs.
	listed := "  mcp: present in "
	if _, err := install.Executable(); err == nil {
		listed = "  mcp: missing from "
	}
	status, _, _ := said(t, "status")
	has(t, status, listed+filepath.Join(home, codexMCP), listed+filepath.Join(home, cursorMCP), listed+filepath.Join(home, geminiMCP))

	if err := os.Remove(filepath.Join(home, cursorMCP)); err != nil {
		t.Fatal(err)
	}
	status, _, _ = said(t, "status")
	has(t, status, "  mcp: missing from "+filepath.Join(home, cursorMCP), "rashomon watch --agent cursor puts it back")
	if id, out := watched(t, agentAll); id == "" || strings.Count(out, "already answering") != 2 || read(t, home, cursorMCP) == "" {
		t.Errorf("an install with its server missing changed nothing: %s", out)
	}

	out, errs, code := said(t, "detach")
	if code != exitOK || strings.Count(out, "took the MCP server rashomon out of ") != 3 {
		t.Errorf("detach: %d %s%s", code, out, errs)
	}
	if read(t, home, codexMCP) != theirCodexConfig || read(t, home, geminiMCP) != theirGemini || read(t, home, cursorMCP) != "" {
		t.Errorf("detach left\n%s\n%s\n%s", read(t, home, codexMCP), read(t, home, geminiMCP), read(t, home, cursorMCP))
	}
}

// Antigravity's servers are in its own folder's file, and in the shared
// settings only where no folder of its own is here.
func TestWatchAgents_AntigravitysServersAreInItsOwnFile(t *testing.T) {
	home := agentsHome(t)
	for _, c := range []struct{ dir, want string }{
		{"antigravity", geminiMCP}, {"antigravity-ide", geminiMCP}, {"config", ".gemini/settings.json"},
	} {
		if err := os.RemoveAll(filepath.Join(home, ".gemini")); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(home, ".gemini", c.dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if a, _ := agentNamed("gemini", home); a.mcpFile != filepath.Join(home, c.want) || !a.here() {
			t.Errorf("with %s: %s, here %v; want %s", c.dir, a.mcpFile, a.here(), c.want)
		}
	}
	codexHome := filepath.Join(home, "elsewhere")
	t.Setenv("CODEX_HOME", codexHome)
	if a, _ := agentNamed("codex", home); a.mcpFile != filepath.Join(codexHome, "config.toml") {
		t.Errorf("CODEX_HOME is not where the servers are: %s", a.mcpFile)
	}
}

// A list of servers that does not read is never written over: the agent is
// refused with nothing written, and one that breaks after the plan undoes the
// hooks of every agent before it.
func TestWatchAgents_AListThatDoesNotReadStopsTheInstall(t *testing.T) {
	home := agentsHome(t)
	const broken = "model = \"open\n"
	p, err := planAgents(agentAll, aProgram, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	putFiles(t, home, map[string]string{geminiMCP: "{ not JSON"})
	if _, err := p.apply(&answers{}); err == nil || !strings.Contains(err.Error(), "nothing was left written") || !strings.Contains(err.Error(), geminiMCP) {
		t.Fatalf("apply: %v", err)
	}
	for file, want := range map[string]string{codexFile: theirCodex, codexMCP: "", cursorFile: "", cursorMCP: "", geminiFile: "", geminiMCP: "{ not JSON", "store/install.json": ""} {
		if got := read(t, home, file); got != want {
			t.Errorf("%s after a failed install: %q, want %q", file, got, want)
		}
	}
	putFiles(t, home, map[string]string{codexMCP: broken})
	if _, err := planAgents("codex", aProgram, io.Discard); err == nil || !strings.Contains(err.Error(), codexMCP) || !strings.Contains(err.Error(), "nothing was written") {
		t.Errorf("a config that does not read: %v", err)
	}
	if read(t, home, codexMCP) != broken {
		t.Error("a config that does not read was written over")
	}
}

// The hooks and the server go together: another install's hooks keep the server,
// one that cannot be taken out keeps the hooks, and one a person wrote stays.
func TestDetachAgents_TheHooksAndTheServerGoTogether(t *testing.T) {
	home := agentsHome(t)
	id, _ := watched(t, "codex")
	a, _ := agentNamed("codex", home)
	other := strings.Repeat("b", 32)
	alone := read(t, home, codexFile)
	two, _, err := a.apply([]byte(alone), install.Spec{Executable: "/x/rashomon", InstallID: other})
	if err != nil {
		t.Fatal(err)
	}
	putFiles(t, home, map[string]string{codexFile: string(two)})
	if _, errs, code := said(t, "detach", "--install", id, "--agent", "codex"); code != exitOK || !strings.Contains(read(t, home, codexMCP), "/opt/rashomon") {
		t.Errorf("one install's detach took the other's server: %s", errs)
	}

	server := read(t, home, codexMCP)
	putFiles(t, home, map[string]string{codexFile: alone, codexMCP: server + "broken\n"})
	if _, errs, code := said(t, "detach", "--agent", "codex"); code != exitFail || !strings.Contains(errs, codexMCP) || read(t, home, codexFile) != alone {
		t.Errorf("a server that cannot be taken out: %d %s\n%s", code, errs, read(t, home, codexFile))
	}

	theirs := strings.Replace(server, "/opt/rashomon", "rashomon", 1)
	putFiles(t, home, map[string]string{codexMCP: theirs})
	if out, errs, code := said(t, "detach", "--agent", "codex"); code != exitOK || strings.Contains(out, "took the MCP server") || read(t, home, codexMCP) != theirs || read(t, home, codexFile) != theirCodex {
		t.Errorf("a server a person wrote: %d %s%s\n%s", code, out, errs, read(t, home, codexMCP))
	}
}

// An install adds to each agent's hook file and changes nothing else in it, a
// second one changes nothing, and detach gives back the file there was, or no
// file. Break: leave the file detach emptied, and Cursor keeps one nobody made.
func TestWatchAgents_DetachGivesBackWhatWasThere(t *testing.T) {
	home := agentsHome(t)
	id, _ := watched(t, agentAll)
	for file, n := range map[string]int{codexFile: 4, cursorFile: 2, geminiFile: 2} {
		if got := strings.Count(read(t, home, file), "/opt/rashomon hook --agent "); got != n || strings.Count(read(t, home, file), id) != n {
			t.Errorf("%s has %d entries, want %d:\n%s", file, got, n, read(t, home, file))
		}
	}
	has(t, read(t, home, codexFile), `{"hooks": [{"type": "command", "command": "say done"}]}`)
	first := read(t, home, codexFile) + read(t, home, cursorFile) + read(t, home, geminiFile)
	if again, said := watched(t, agentAll); again != "" || strings.Count(said, "already answering") != 3 {
		t.Errorf("a second install wrote: %q", said)
	}
	if now := read(t, home, codexFile) + read(t, home, cursorFile) + read(t, home, geminiFile); now != first {
		t.Error("a second install changed a file")
	}
	status, _, _ := said(t, "status")
	has(t, status, "Codex: "+filepath.Join(home, codexFile)+"\n  hooks: 4 of 4 present\n", "Antigravity: ", "Cursor: ")
	out, errs, code := said(t, "detach", "--agent", "cursor")
	if code != exitOK || !strings.Contains(out, "2 entries) from "+filepath.Join(home, cursorFile)) || read(t, home, cursorFile) != "" || read(t, home, codexFile) == theirCodex {
		t.Errorf("detach --agent cursor: %d %s%s", code, out, errs)
	}
	if out, errs, code = said(t, "detach"); code != exitOK {
		t.Fatalf("detach: %s", errs)
	}
	if read(t, home, codexFile) != theirCodex || read(t, home, geminiFile) != "" {
		t.Errorf("detach left\n%s\n%s", read(t, home, codexFile), read(t, home, geminiFile))
	}
	if strings.Contains(out, cursorFile) {
		t.Errorf("detach names a file it had nothing in: %s", out)
	}
	if status, _, _ = said(t, "status"); strings.Contains(status, "Codex:") {
		t.Error("status names an agent with no hook of ours")
	}
}

// An agent that is not here is left out and named, and one asked for by name is
// refused, with nothing written. Antigravity's files share a folder with another
// tool's, which alone is no sign of it.
func TestWatchAgents_OnlyWhatIsHere(t *testing.T) {
	home := agentsHome(t)
	if err := os.RemoveAll(filepath.Join(home, ".gemini", "antigravity")); err != nil {
		t.Fatal(err)
	}
	putFiles(t, home, map[string]string{".gemini/settings.json": "{}", cursorFile: `{"version":2,"hooks":{}}`})
	if _, err := planAgents("gemini", aProgram, io.Discard); err == nil || !strings.Contains(err.Error(), "nothing was written") {
		t.Errorf("an agent that is not here: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, "store")); err == nil {
		t.Error("a refused install made a store")
	}
	_, out := watched(t, agentAll)
	has(t, out, "Antigravity left out: there is no ", "Cursor left out: ", "not version 1")
	if read(t, home, geminiFile) != "" || read(t, home, cursorFile) != `{"version":2,"hooks":{}}` || !strings.Contains(read(t, home, codexFile), "/opt/rashomon") {
		t.Error("all wrote for an agent that was left out, or left out the one that is here")
	}
	for _, args := range [][]string{{"watch", "--agent"}, {"watch", "--agent", "copilot"}, {"detach", "--agent", "codex", "--agent", "cursor"}} {
		if _, errs, code := said(t, args...); code != exitFail || !strings.Contains(errs, "--agent takes one") {
			t.Errorf("%v: exit %d, %s", args, code, errs)
		}
	}
}

// A write that fails takes back the ones before it and the store with them.
func TestWatchAgents_AFailureUndoesTheRest(t *testing.T) {
	home := agentsHome(t)
	p, err := planAgents(agentAll, aProgram, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	putFiles(t, home, map[string]string{geminiFile: `{"rashomon": []}`})
	if _, err := p.apply(&answers{}); err == nil || !strings.Contains(err.Error(), "nothing was left written") {
		t.Fatalf("apply: %v", err)
	}
	if read(t, home, codexFile) != theirCodex || read(t, home, cursorFile) != "" {
		t.Errorf("left\n%s\n%s", read(t, home, codexFile), read(t, home, cursorFile))
	}
	if _, err := os.Stat(filepath.Join(home, "store")); err == nil {
		t.Error("the store was left")
	}
}

// An entry the person edited is theirs to decide on: detach names it and leaves
// it until --force. --all takes every install's, reading no store, and a hook
// file with none of ours is never parsed.
func TestDetachAgents_EditedForcedAndEveryInstall(t *testing.T) {
	home := agentsHome(t)
	id, _ := watched(t, agentAll)
	putFiles(t, home, map[string]string{codexFile: strings.Replace(read(t, home, codexFile), `"timeout": 5`, `"timeout": 50`, 1), geminiFile: "{ not JSON"})
	_, errs, code := said(t, "detach")
	if code != exitFail || !strings.Contains(errs, filepath.Join(home, codexFile)) || !strings.Contains(errs, "--force") || strings.Contains(errs, geminiFile) {
		t.Errorf("an edited entry: exit %d, %s", code, errs)
	}
	if read(t, home, cursorFile) != "" || !strings.Contains(read(t, home, codexFile), `"timeout": 50`) {
		t.Error("one agent's edited entry kept another's in place, or was removed")
	}
	if _, errs, code = said(t, "detach", "--force"); code != exitOK || read(t, home, codexFile) != theirCodex {
		t.Errorf("--force: exit %d, %s\n%s", code, errs, read(t, home, codexFile))
	}

	watched(t, "codex")
	a, _ := agentNamed("codex", home)
	other := strings.Repeat("b", 32)
	two, _, err := a.apply([]byte(read(t, home, codexFile)), install.Spec{Executable: "/x/rashomon", InstallID: other})
	if err != nil {
		t.Fatal(err)
	}
	putFiles(t, home, map[string]string{codexFile: string(two)})
	if _, errs, code = said(t, "detach", "--install", id); code != exitOK || strings.Contains(read(t, home, codexFile), id) || !strings.Contains(read(t, home, codexFile), other) {
		t.Errorf("--install: exit %d, %s", code, errs)
	}
	if err := os.RemoveAll(filepath.Join(home, "store")); err != nil {
		t.Fatal(err)
	}
	if out, errs, code := said(t, "detach", "--all"); code != exitOK || !strings.Contains(out, "(every install, 4 entries)") || read(t, home, codexFile) != theirCodex {
		t.Errorf("--all with no store: exit %d, %s%s", code, out, errs)
	}
}

// The person agrees before anything is written: an agent cannot answer for them,
// and the screen says what is read, what is kept and the way back.
func TestWatchAgents_ThePersonAgreesFirst(t *testing.T) {
	home := agentsHome(t)
	all, err := agentsUnder(agentAll)
	if err != nil {
		t.Fatal(err)
	}
	screen := string(agentScreen(agentAll, all))
	has(t, screen, filepath.Join(home, codexFile), "PostToolUse", "PreInvocation", filepath.Join(home, codexMCP), "for Cursor: the MCP server rashomon", "What is read", "What is kept", "not recorded", "rashomon detach")
	for _, l := range strings.Split(screen, "\n") {
		if len(l) > 80 && !strings.Contains(l, home) {
			t.Errorf("a line of the screen is %d wide: %s", len(l), l)
		}
	}
	t.Setenv("CLAUDECODE", "1")
	var out bytes.Buffer
	if ans, err := askConsent("watch --agent codex", []byte(screen), true, false, workTreeQuestion{}, &out, "?"); err == nil || ans != nil {
		t.Errorf("an agent answered for the person: %v", err)
	}
	if _, err := store.ReadInstallID(filepath.Join(home, "store")); err == nil {
		t.Error("a store was made")
	}
	usage, _, _ := said(t, "help", "--all")
	has(t, usage, "\n  rashomon watch --agent <all|claude|codex|cursor|gemini>", "\n  rashomon hook --agent NAME --event EVENT", "\n  rashomon detach [--agent NAME]")
}

// purge says which other agents' files it takes entries out of, and does.
func TestPurge_TakesTheOtherAgentsEntriesToo(t *testing.T) {
	home := agentsHome(t)
	watched(t, agentAll)
	out, errs, code := said(t, "purge", "--yes")
	if code != exitOK {
		t.Fatalf("purge: %s", errs)
	}
	has(t, out, filepath.Join(home, codexFile)+" -- kept if it holds anything else", filepath.Join(home, codexMCP)+" -- kept if it holds anything else")
	if read(t, home, codexFile) != theirCodex || read(t, home, cursorFile) != "" || read(t, home, geminiFile) != "" ||
		read(t, home, codexMCP) != "" || read(t, home, cursorMCP) != "" || read(t, home, geminiMCP) != "" {
		t.Errorf("purge left an entry:\n%s", read(t, home, codexFile))
	}
}
