package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-ai/rashomon/internal/consent"
	"github.com/altrace-ai/rashomon/internal/install"
	"github.com/altrace-ai/rashomon/internal/install/hookset"
	"github.com/altrace-ai/rashomon/internal/settings"
	"github.com/altrace-ai/rashomon/internal/store"
)

// takeAgent is args without --agent and its value, and the value: an agent's
// name, all, or "" when the flag is not there.
func takeAgent(args []string) (name string, rest []string, err error) {
	for i := 0; i < len(args); i++ {
		if args[i] != "--agent" {
			rest = append(rest, args[i])
			continue
		}
		if i++; i == len(args) || name != "" {
			return "", nil, errors.New("--agent takes one name")
		}
		name = args[i]
	}
	if known := append([]string{"", agentAll, agentClaude}, agentNames()...); !slices.Contains(known, name) {
		return "", nil, fmt.Errorf("no agent %q; --agent takes one of %s", name, strings.Join(known[1:], ", "))
	}
	return name, rest, nil
}

// agentsUnder is the agent of that name, or every one for all, with its files
// under the person's home directory.
func agentsUnder(name string) ([]agent, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	var out []agent
	for _, n := range agentNames() {
		if a, ok := agentNamed(n, home); ok && (name == n || name == agentAll) {
			out = append(out, a)
		}
	}
	return out, nil
}

// watchAgents is the install of `rashomon watch [--agent NAME]`, and whether one
// is in place after it: not where every answer was no, nor for a screen shown.
// Without the flag it is cmdWatch, Claude Code's: its sessions are recorded,
// under a consent whose words name it alone. Another agent's hooks are answered
// and its calls not recorded, so they have a screen of their own and leave no
// consent record. all is both, for each agent this machine has.
func watchAgents(args []string, stdout io.Writer) (installed bool, err error) {
	name, rest, err := takeAgent(args)
	if err != nil {
		return false, err
	}
	if name == "" || name == agentClaude {
		err := cmdWatch(rest, stdout)
		return err == nil && watching(rest), err
	}
	yes, show, full, err := consentFlags(rest)
	if err != nil {
		return false, err
	}
	if name == agentAll {
		if err := watchClaudeIfHere(rest, stdout); err != nil {
			return false, err
		}
	}
	gate := startSignalGate(os.Stderr)
	defer gate.stop()
	p, err := planAgents(name, install.Executable, stdout)
	if err != nil {
		return false, err
	}
	before := !show && !full && (p.answered || name == agentAll && watching(rest))
	if len(p.agents) == 0 {
		return before, nil
	}
	ans, err := askConsent("watch --agent "+name, agentScreen(name, p.agents), yes, show || full, p.wt, stdout, consent.QuestionInstall)
	if err != nil || ans == nil {
		return err == nil && before, err
	}
	gate.hold()
	id, err := p.apply(ans)
	if err != nil {
		return false, err
	}
	for _, a := range p.agents {
		fmt.Fprintf(stdout, "rashomon: answering %s (install %s) via %s\n", a.shown, id, a.file)
		fmt.Fprintf(stdout, "rashomon: %s starts rashomon mcp from %s\n", a.shown, a.mcpFile)
		if a.approve != "" {
			fmt.Fprintf(stdout, "rashomon: %s\n", a.approve)
		}
	}
	printUndoLine(stdout, id)
	if s := gate.heldSignal(); s != nil {
		return true, fmt.Errorf("%s arrived while watch was writing; it was held until the install above completed", s)
	}
	return true, nil
}

// watchClaudeIfHere is watch's Claude Code part under --agent all: left out,
// and said to be, where Claude Code is not here or an entry of ours would not
// run or would be the plugin's twice.
func watchClaudeIfHere(args []string, stdout io.Writer) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	loc, err := settings.DefaultLocations(cwd)
	if err != nil {
		return err
	}
	dir := filepath.Dir(loc.User)
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(stdout, "rashomon: Claude Code left out: there is no %s\n", dir)
		return nil
	}
	if err := refuseUnrunnable(loc); err != nil {
		fmt.Fprintf(stdout, "rashomon: Claude Code left out: %v\n", err)
		return nil
	}
	return cmdWatch(args, stdout)
}

// agentsPlan is what watch --agent would write, read without writing: the
// agents whose files it changes and the store their hooks read.
type agentsPlan struct {
	agents []agent
	// answered is that some agent asked for has everything already.
	answered bool
	exe      string
	root     string
	wt       workTreeQuestion
}

// noInstallID stands for the id of a store that is not made yet, in a plan.
const noInstallID = "00000000000000000000000000000000"

// planAgents is the agents to write for. One asked for by name that is not here
// or cannot be written is an error; under all it is named and left out.
func planAgents(name string, program func() (string, error), stdout io.Writer) (*agentsPlan, error) {
	all, err := agentsUnder(name)
	if err != nil {
		return nil, err
	}
	p := &agentsPlan{}
	if p.exe, err = program(); err != nil {
		return nil, err
	}
	if p.root, err = store.DefaultRoot(); err != nil {
		return nil, err
	}
	id, err := store.ReadInstallID(p.root)
	if errors.Is(err, store.ErrNoStore) {
		id, err = noInstallID, nil
	}
	if err != nil {
		return nil, err
	}
	for _, a := range all {
		said, changes, err := a.plan(install.Spec{Executable: p.exe, InstallID: id})
		switch {
		case err != nil && name != agentAll:
			return nil, fmt.Errorf("%s: %w; nothing was written", a.shown, err)
		case err != nil:
			fmt.Fprintf(stdout, "rashomon: %s left out: %v\n", a.shown, err)
		case changes:
			p.agents = append(p.agents, a)
		default:
			p.answered = true
			fmt.Fprintf(stdout, "rashomon: %s\n", said)
		}
	}
	if len(p.agents) == 0 {
		return p, nil
	}
	top, err := store.WorkTreeTop(p.root)
	if err != nil {
		return nil, err
	}
	if top != "" {
		confirmed, err := store.RecordedRootInWorkTree(p.root)
		if err != nil {
			return nil, err
		}
		if confirmed != top {
			p.wt = workTreeQuestion{root: p.root, top: top}
		}
	}
	return p, nil
}

// plan is whether an install changes a's hook file or its list of MCP servers,
// and what to say when it changes neither. Nothing is written.
func (a agent) plan(spec install.Spec) (said string, changes bool, err error) {
	if !a.here() {
		return "", false, fmt.Errorf("there is no %s", strings.Join(a.signs, " or "))
	}
	data, err := settings.ReadOriginal(a.file)
	if err != nil {
		return "", false, err
	}
	if _, changes, err = a.apply(data, spec); err != nil {
		return "", false, fmt.Errorf("%s: %w", a.file, err)
	}
	servers, err := settings.ReadOriginal(a.mcpFile)
	if err != nil {
		return "", false, err
	}
	_, lists, err := a.mcpApply(servers, spec.Executable)
	if err != nil {
		return "", false, fmt.Errorf("%s: %w", a.mcpFile, err)
	}
	changes = changes || lists
	off, err := a.missing(data, spec)
	if err != nil {
		return "", false, err
	}
	if len(off) > 0 {
		return fmt.Sprintf("%s has the hooks, and they are turned off in %s", a.shown, a.file), changes, nil
	}
	return fmt.Sprintf("already answering %s (install %s) via %s", a.shown, spec.InstallID, a.file), changes, nil
}

// agentScreen is what the person agrees to: the files, what the hooks do, what
// is read, what is kept, and the way back.
func agentScreen(name string, agents []agent) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "rashomon watch --agent %s\n\nAdds hooks and the rashomon MCP server to\n", name)
	for _, a := range agents {
		fmt.Fprintf(&b, "  %s\n    for %s: %s\n", a.file, a.shown, strings.Join(a.installed(), ", "))
		fmt.Fprintf(&b, "  %s\n    for %s: the MCP server rashomon\n", a.mcpFile, a.shown)
	}
	b.WriteString(`
What they do
  The agent runs rashomon at those points and adds the answer to what its model
  reads: the project brief when a session starts, what the repository index
  holds for a prompt, and the project's rules an edit met. rashomon brief,
  graph brief and graph impact print the same facts for you. From the server
  entry the agent starts rashomon mcp, whose four read-only tools give its
  model those facts when it asks. It opens no socket.
What is read
  The hook's own message: the prompt, the folder, the files an edit changed.
  What the agent's model asks a tool: a prompt, a path or name, a plan.
What is kept
  For each answer: when, which agent, the project's folder, the answer's size
  and keyed digest, and the ids of the rules it named. The prompt, the edit and
  the answer's words are not kept, and these sessions are not recorded.
Where it goes
  rashomon sends nothing. What the agent is told goes where the agent sends its
  context.
To stop
  rashomon steer off silences the hooks; rashomon detach removes them and the
  server entry.
`)
	return b.Bytes()
}

// apply makes the store where there is none, then writes each agent's hook file
// and its list of MCP servers. A write that fails undoes the ones before it.
func (p *agentsPlan) apply(ans *answers) (id string, err error) {
	var w writes
	created, err := missingDirs(p.root)
	if err != nil {
		return "", err
	}
	st, undo, err := openStoreUndoably(p.root)
	if err != nil {
		return "", w.fail(stepStore, err)
	}
	w.done = append(w.done, undoStep{stepStore, undo})
	if err := recordCreatedDirs(st.Root(), created); err != nil {
		return "", w.fail(stepCreated, err)
	}
	if ans.workTree != "" {
		if err := store.SetRootInWorkTree(p.root, ans.workTree); err != nil {
			return "", w.fail(stepWorkTree, err)
		}
	}
	spec := install.Spec{Executable: p.exe, InstallID: st.InstallID()}
	for _, a := range p.agents {
		var before, after []byte
		_, err := hookset.Update(a.file, func(data []byte) ([]byte, bool, error) {
			out, changed, err := a.apply(data, spec)
			before, after = data, out
			return out, changed, err
		})
		if err != nil {
			return "", w.fail("editing "+a.file, err)
		}
		w.done = append(w.done, undoStep{a.file, func() error {
			if before == nil {
				return settings.Remove(a.file, after)
			}
			return settings.Write(a.file, after, before)
		}})
		undo, err := hookset.InstallMCP(a.mcpFile, func(data []byte) ([]byte, bool, error) { return a.mcpApply(data, p.exe) })
		if err != nil {
			return "", w.fail("editing "+a.mcpFile, err)
		}
		w.done = append(w.done, undoStep{a.mcpFile, undo})
	}
	return spec.InstallID, nil
}

// cmdDetachAgents is `rashomon detach [--agent NAME]`: Claude Code's entries,
// those of every other agent that has some, or with a name that one's alone.
func cmdDetachAgents(args []string, stdout io.Writer) error {
	name, rest, err := takeAgent(args)
	if err != nil {
		return err
	}
	one := name != "" && name != agentAll
	if !one || name == agentClaude {
		if err := cmdDetach(rest, stdout); err != nil || one {
			return err
		}
		name = agentAll
	}
	id, all, force, err := detachTarget(rest)
	if err != nil {
		return err
	}
	who := "install " + id
	if all {
		who = "every install"
	}
	agents, err := agentsUnder(name)
	if err != nil {
		return err
	}
	var errs []error
	for _, a := range agents {
		n, served, err := a.detach(id, all, force)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if n > 0 {
			fmt.Fprintf(stdout, "rashomon: detached (%s, %d entries) from %s\n", who, n, a.file)
		}
		if served {
			fmt.Fprintf(stdout, "rashomon: took the MCP server rashomon out of %s\n", a.mcpFile)
		}
		if one && n == 0 && !served {
			fmt.Fprintf(stdout, "rashomon: nothing to detach (%s) in %s\n", who, a.file)
		}
	}
	return errors.Join(errs...)
}

// holds reports whether data has an entry some install of ours wrote for a. A
// hook file with none is never parsed: whatever is wrong with it is not ours.
func (a agent) holds(data []byte) bool {
	return bytes.Contains(data, []byte(" hook --agent "+a.name+" "))
}

// detach takes the entries of the install id, or of every install, out of a's
// hook file, and returns how many there were. A file that then holds just what
// an install starts one with goes too. The server entry names no install, so it
// goes, and served says so, once no install's hook is left beside it. The two
// files are edited together or not at all: a list of servers that does not read
// stops the first edit, and one that cannot be written takes it back.
func (a agent) detach(id string, all, force bool) (n int, served bool, err error) {
	raw, err := settings.ReadOriginal(a.file)
	if err != nil {
		return 0, false, fmt.Errorf("%s: %w", a.file, err)
	}
	if !a.holds(raw) {
		return 0, false, nil
	}
	servers, err := settings.ReadOriginal(a.mcpFile)
	if err != nil {
		return 0, false, fmt.Errorf("%s: %w", a.mcpFile, err)
	}
	if bytes.Contains(servers, []byte(hookset.MCPName)) {
		if _, _, err := a.mcpRemove(servers); err != nil {
			return 0, false, fmt.Errorf("%s: %w", a.mcpFile, err)
		}
	}
	var before []byte
	wrote, err := hookset.Update(a.file, func(data []byte) ([]byte, bool, error) {
		n, before = 0, bytes.Clone(data)
		if !a.holds(data) {
			return data, false, nil
		}
		ids := []string{id}
		if all {
			ids = installsIn(data)
		}
		for _, id := range ids {
			out, took, err := a.remove(data, install.Spec{InstallID: id}, force)
			if err != nil {
				return data, false, err
			}
			data, n = out, n+took
		}
		return data, n > 0, nil
	})
	if err != nil {
		return 0, false, fmt.Errorf("%s: %w", a.file, err)
	}
	left, err := settings.ReadOriginal(a.file)
	if err != nil {
		return n, false, fmt.Errorf("%s: %w", a.file, err)
	}
	if !a.holds(left) && bytes.Contains(servers, []byte(hookset.MCPName)) {
		if served, err = hookset.RemoveMCP(a.mcpFile, a.mcpRemove); err != nil {
			err = fmt.Errorf("%s: %w", a.mcpFile, err)
			if wrote {
				err = errors.Join(err, settings.Write(a.file, left, before))
			}
			return 0, false, err
		}
	}
	if !wrote {
		return 0, served, nil
	}
	if bytes.Equal(left, a.bare()) {
		return n, served, settings.Remove(a.file, left)
	}
	return n, served, nil
}

// bare is what is left of a hook file an install made once its entries go.
func (a agent) bare() []byte {
	spec := install.Spec{Executable: "rashomon", InstallID: noInstallID}
	made, _, err := a.apply(nil, spec)
	if err != nil {
		return nil
	}
	left, _, err := a.remove(made, spec, false)
	if err != nil {
		return nil
	}
	return left
}

// installsIn is every install id a hook file's command lines name.
func installsIn(data []byte) []string {
	var ids []string
	for _, part := range bytes.Split(data, []byte(" "+install.Marker+" "))[1:] {
		if len(part) >= len(noInstallID) {
			if id := string(part[:len(noInstallID)]); !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// agentFilesOf are the other agents' hook files with an entry of the install id.
func agentFilesOf(id string) []agent {
	all, err := agentsUnder(agentAll)
	if err != nil || id == "" {
		return nil
	}
	return slices.DeleteFunc(all, func(a agent) bool {
		data, err := os.ReadFile(a.file)
		return err != nil || !a.holds(data) || !slices.Contains(installsIn(data), id)
	})
}

// statusAgents is what status says of each other agent this install answers: how
// many of its hooks are in the file, whether its MCP server is listed, and
// whether the hooks would run as this binary writes them.
func statusAgents(stdout io.Writer, id string) {
	for _, a := range agentFilesOf(id) {
		data, err := os.ReadFile(a.file)
		if err != nil {
			continue
		}
		var gone []string
		for _, e := range a.installed() {
			if !bytes.Contains(data, []byte(" --event "+e+" "+install.Marker+" "+id)) {
				gone = append(gone, e)
			}
		}
		n := len(a.installed())
		fmt.Fprintf(stdout, "%s: %s\n  hooks: %d of %d present\n", a.shown, a.file, n-len(gone), n)
		fmt.Fprintf(stdout, "  mcp: %s\n", a.mcpStatus())
		if len(gone) > 0 {
			fmt.Fprintf(stdout, "  missing: %s; rashomon watch --agent %s puts them back\n", strings.Join(gone, ", "), a.name)
			continue
		}
		exe, err := install.Executable()
		if err != nil {
			continue
		}
		if off, err := a.missing(data, install.Spec{Executable: exe, InstallID: id}); err == nil && len(off) > 0 {
			fmt.Fprintf(stdout, "  not as this binary writes them (turned off, edited, or another rashomon's): %s\n", strings.Join(off, ", "))
		}
	}
}

// mcpStatus is what status says of a's list of MCP servers. A program that
// cannot be named is not compared.
func (a agent) mcpStatus() string {
	data, err := settings.ReadOriginal(a.mcpFile)
	exe, exeErr := install.Executable()
	if exeErr != nil {
		exe = ""
	}
	gone := false
	if err == nil {
		gone, err = a.mcpMissing(data, exe)
	}
	switch {
	case err != nil:
		return fmt.Sprintf("not read: %s: %v", a.mcpFile, err)
	case gone:
		return fmt.Sprintf("missing from %s, or another rashomon's; rashomon watch --agent %s puts it back", a.mcpFile, a.name)
	}
	return "present in " + a.mcpFile
}
