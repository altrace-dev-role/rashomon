package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/settings"
)

// PluginName is the name our own plugin manifest declares. A plugin's
// identity is its name plus the fact that its own directory carries a real
// recorder binary -- there is no install id to check, because a manifest
// shipped to every user cannot carry a per-machine secret.
const PluginName = "rashomon"

// pluginBinDir is the directory a plugin's exec-form hook commands resolve
// into, relative to CLAUDE_PLUGIN_ROOT. It doubles as the evidence that a
// resolved command belongs to the plugin and not to some unrelated path the
// manifest happened to name.
const pluginBinDir = "bin"

// pluginRootVar is the variable Claude Code substitutes into a plugin's hook
// commands. This package never asks Claude Code to do that substitution --
// it does the same replacement itself, against a root it already has from
// either self-identification or installed_plugins.json.
const pluginRootVar = "${CLAUDE_PLUGIN_ROOT}"

// PluginPresent reports whether THIS PROCESS is running as the rashomon
// plugin's own hook binary for event: evidence from where this process runs,
// not a reading of configuration -- and evidence, not proof.
//
// It answers a narrower and stronger question than "is a plugin enabled":
// there is no documented guarantee that writing enabledPlugins reaches an
// already-running session before its next hook invocation -- Claude Code
// documents /reload-plugins for the class of change that includes hooks, and
// this program's own spec names the mid-session case undocumented. Reading
// enabledPlugins off disk would therefore prove only "the file currently says
// enabled", never "the hook set this session is running right now includes
// it". Self-identification closes that gap a different way: Claude Code does
// not execute a binary from inside a disabled plugin's directory, so when
// Claude Code is what started a process running from one, that plugin's entry
// was invoked for this session a moment ago. What this function sees is only
// where the process runs, not who started it: the same binary run by hand
// from <root>/bin gets the same answer with no entry invoked and no session
// involved. So a true result is the strongest evidence available here, not
// the invocation itself.
//
// This is why PluginPresent takes no *settings.Document and does not read
// one: it has nothing to do with what settings.json currently says. Compare
// FindPlugin, which exists for callers -- watch's refusal, status's report --
// that are not themselves running as the plugin and have no such evidence
// available; those callers get a disk-based answer because a disk-based
// answer, honestly labelled as one, is the best they can do.
func PluginPresent(event string) (bool, error) {
	root, err := selfPluginRoot()
	if err != nil || root == "" {
		return false, err
	}
	return pluginDeclaresEvent(root, event)
}

// PluginFires reports whether THIS PROCESS is running as the rashomon
// plugin's own hook binary, as PluginPresent does, and that plugin runs our
// command for event at all -- intact or hand edited. It is the question the
// recap pointer asks: a plugin whose Stop entry has a changed timeout is not
// the entry watch installs, so PluginPresent and coverage call it absent, but
// Claude Code still loaded it to run this binary, and its /rashomon:report is
// there to point at. Plugin.Live reads Declared for the same reason.
func PluginFires(event string) (bool, error) {
	root, err := selfPluginRoot()
	if err != nil || root == "" {
		return false, err
	}
	declared, _, err := pluginDeclaration(root, event)
	return declared, err
}

// selfPluginRoot returns the root of the rashomon plugin running this
// process, or "" if this process is not running from inside one.
//
// A plugin's exec-form commands are "${CLAUDE_PLUGIN_ROOT}/bin/<name>" (see
// the manifest under plugin/hooks/hooks.json), so the executable's own
// directory name is the tell: a `watch` install or a developer's `go run`
// does not sit under a directory literally named "bin" whose parent declares
// itself as our plugin. Running the plugin's own binary by hand does, and
// reads as the plugin -- which is why this is evidence, not proof.
func selfPluginRoot() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(exe)
	if filepath.Base(dir) != pluginBinDir {
		return "", nil
	}
	root := filepath.Dir(dir)
	name, err := readPluginName(root)
	if err != nil {
		// Absent or unparsable manifest: not a plugin we recognise, which is
		// a normal outcome and not a failure worth reporting up. A read error
		// on OUR OWN plugin's manifest, while we are demonstrably running as
		// its binary, would be a strange machine to be honest about either;
		// treating it as "not present" rather than surfacing the error keeps
		// this function's contract simple, and Resolve already falls back to
		// "unknown" when nothing resolves.
		return "", nil
	}
	if name != PluginName {
		return "", nil
	}
	return root, nil
}

// readPluginName reads the name field out of a plugin's own manifest.
func readPluginName(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, ".claude-plugin", "plugin.json"))
	if err != nil {
		return "", err
	}
	var m struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return "", err
	}
	return m.Name, nil
}

// pluginDefaultEnabled reads a plugin's own defaultEnabled field, defaulting
// to true when the manifest omits it -- the same default Claude Code applies,
// so a plugin nobody has toggled reads the same way here as it does there.
func pluginDefaultEnabled(root string) (bool, error) {
	data, err := os.ReadFile(filepath.Join(root, ".claude-plugin", "plugin.json"))
	if err != nil {
		return false, err
	}
	m := struct {
		DefaultEnabled *bool `json:"defaultEnabled"`
	}{}
	if err := json.Unmarshal(data, &m); err != nil {
		return false, err
	}
	if m.DefaultEnabled == nil {
		return true, nil
	}
	return *m.DefaultEnabled, nil
}

// pluginHooksDoc is hooks/hooks.json's own wrapper shape -- the plugin format,
// not the settings format Document/matcherGroup read. Each event's groups stay
// raw so that every one can be put through intact(), the check a settings
// entry is held to, before anything in it is believed.
type pluginHooksDoc struct {
	Hooks map[string][]json.RawMessage `json:"hooks"`
}

// pluginGroup is the part of one plugin matcher group pluginDeclaresEvent
// reads once intact() has accepted the group's matcher, hook count, type and
// timeout: the exec-form command and its argument vector.
type pluginGroup struct {
	Hooks []struct {
		Type    string   `json:"type"`
		Command string   `json:"command"`
		Args    []string `json:"args"`
	} `json:"hooks"`
}

// pluginDeclaresEvent reports whether the plugin rooted at root declares, for
// event, an exec-form command hook whose argument vector matches our own
// subcommand contract and whose command resolves, under root, to a file that
// exists -- in a group that is intact: the matcher and the timeout watch
// installs, one hook, of type command.
//
// The intact check is what makes present_plugin mean what present_settings
// means. Without it a hooks.json narrowed to "Bash" read as declaring
// PreToolUse, Edit, Write and every MCP call went unrecorded, and the run
// rendered verified over them; a timeout of 600 passed the same way.
//
// The resolution check is not redundant with the caller having found root in
// the first place: root can come from self-identification (which only proves
// ONE event's command exists, the one that was just invoked) or from
// installed_plugins.json (which proves nothing about the filesystem at all).
// Either way, this is the one place that reads the plugin's own declaration
// for the SPECIFIC event being asked about.
func pluginDeclaresEvent(root, event string) (bool, error) {
	_, whole, err := pluginDeclaration(root, event)
	return whole, err
}

// pluginDeclaration reads the plugin rooted at root for event and answers two
// questions. declared: some group runs our command for event, so Claude Code
// fires the plugin on it, whatever its matcher or timeout -- the question
// watch's refusal and status's overlap ask, because a plugin entry edited by
// hand still records every call it fires on. whole: some such group also
// fires on every call, coverageIntact's question -- not necessarily the
// exact entry watch installs, since a different timeout or an extra hook in
// the group changes neither answer.
func pluginDeclaration(root, event string) (declared, whole bool, err error) {
	data, err := os.ReadFile(filepath.Join(root, "hooks", "hooks.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	var doc pluginHooksDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return false, false, err
	}

	want := strings.Fields(subcommand(event))
	for _, raw := range doc.Hooks[event] {
		if !runsOurCommand(raw, root, want) {
			continue
		}
		declared = true
		if coverageIntact(raw, event) == "" {
			return true, true, nil
		}
		// Narrowed to a matcher that does not fire on every call: it still
		// fires on SOME calls, but not evidence that this event is recorded
		// for every one.
	}
	return declared, false, nil
}

// runsOurCommand reports whether one plugin matcher group carries an
// exec-form command hook with our argument vector whose command resolves to a
// regular file in root's own bin directory.
//
// The command is cleaned before it is believed, and its directory is then
// <root>/bin itself (W7-Audit M10). Asking only that the text open with the
// root let "${CLAUDE_PLUGIN_ROOT}/../elsewhere/x" through: it opens with the
// root and names a file outside it, so a hooks.json could point an event of
// ours at any program on the machine and still read as this plugin's own
// recorder. pluginBinDir is where a plugin's exec-form commands live, so a
// file elsewhere under the root -- hooks/hooks.json is a regular file too --
// is no evidence either.
func runsOurCommand(raw json.RawMessage, root string, want []string) bool {
	var group pluginGroup
	if err := json.Unmarshal(raw, &group); err != nil {
		return false
	}
	bin := filepath.Join(root, pluginBinDir)
	for _, h := range group.Hooks {
		if h.Type != "command" || !equalStrings(h.Args, want) {
			continue
		}
		resolved := filepath.Clean(strings.ReplaceAll(h.Command, pluginRootVar, root))
		if filepath.Dir(resolved) != bin {
			// Declares an event of ours but points outside its own bin --
			// not evidence of anything this plugin shipped.
			continue
		}
		if info, err := os.Stat(resolved); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Plugin describes one rashomon plugin installation as found on disk, for
// callers that are not themselves running as it: watch's duplicate-install
// refusal and status's report. Unlike PluginPresent, this is a read of
// configuration and says so -- Enabled is what the files currently claim, not
// a fact about the running session.
type Plugin struct {
	// Key is the plugin's identity as installed_plugins.json and
	// enabledPlugins both spell it: "rashomon@<source>".
	Key string
	// Root is the installPath installed_plugins.json recorded, which is also
	// what CLAUDE_PLUGIN_ROOT resolves to for a copied (marketplace) install.
	Root string
	// Enabled is the resolved enabledPlugins value for Key, falling back to
	// the manifest's defaultEnabled when settings names no override.
	Enabled bool
	// Events lists which of install.Events() this installation structurally
	// declares with a command that resolves to a file under its own bin/, in
	// a group intact() accepts -- the same test PluginPresent applies, so a
	// narrowed event is absent here as it is in the coverage record.
	Events []string
	// Declared lists which of install.Events() this installation fires on at
	// all: a command that resolves under its own bin/, in any group, intact
	// or hand edited. It is a superset of Events.
	Declared []string
}

// Live reports whether this installation records on its own: enabled, and
// firing on at least one of our events. It reads Declared, not Events, because
// a plugin whose entries were all hand edited -- a changed timeout is enough --
// is absent from coverage and still records every call it fires on, so a
// settings install beside it records each of those twice.
func (p *Plugin) Live() bool {
	return p.Enabled && len(p.Declared) > 0
}

// installedPluginsFile is installed_plugins.json's own shape. It is Claude
// Code's internal bookkeeping and undocumented as a format, but it is the
// only place on disk that maps a plugin's identity to where it actually
// lives, and Part 1 has no other way to find that path without asking Claude
// Code to resolve CLAUDE_PLUGIN_ROOT for us.
type installedPluginsFile struct {
	Plugins map[string][]struct {
		InstallPath string `json:"installPath"`
	} `json:"plugins"`
}

// FindPlugin looks for an installed rashomon plugin without relying on this
// process being one. loc names the settings layers enabledPlugins is read
// from; a layer with an empty path is not read, so a caller with no project
// directory passes the user and managed layers alone.
//
// It returns nil, nil when no rashomon plugin is installed at all -- the
// common case, and not an error. A caller that needs to know plugin-not-
// enabled from plugin-not-present distinguishes them via the returned
// Plugin's Enabled field.
//
// More than one rashomon-named installation can be recorded -- a marketplace
// copy alongside one from this repository's own marketplace, say. They are
// walked in sorted key order, and the one returned is the first that is
// Live, else the first enabled, else the first: so the plugin reads live
// when any install of it records, enabled when any is enabled, and the same
// installs give the same answer on every call.
func FindPlugin(loc settings.Locations) (*Plugin, error) {
	enabled, err := enabledPlugins(loc)
	if err != nil {
		return nil, err
	}

	dir, err := settings.ConfigDir()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "plugins", "installed_plugins.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var installed installedPluginsFile
	if err := json.Unmarshal(data, &installed); err != nil {
		return nil, err
	}

	var found []*Plugin
	for key, records := range installed.Plugins {
		// A key with no marketplace part is all name.
		name, _, _ := strings.Cut(key, "@")
		if name != PluginName {
			continue
		}
		for _, rec := range records {
			if rec.InstallPath == "" {
				continue
			}
			p := &Plugin{Key: key, Root: rec.InstallPath}
			if on, explicit := enabled[key]; explicit {
				p.Enabled = on
			} else if def, err := pluginDefaultEnabled(rec.InstallPath); err == nil {
				p.Enabled = def
			}
			found = append(found, p)
			break
		}
	}
	if len(found) == 0 {
		return nil, nil
	}
	slices.SortFunc(found, func(a, b *Plugin) int { return strings.Compare(a.Key, b.Key) })

	// An enabled install's hooks are read before it is passed over: one that
	// cannot be read fails the lookup rather than letting a later install
	// stand in for it.
	var first *Plugin
	for _, p := range found {
		if !p.Enabled {
			continue
		}
		if err := p.readDeclarations(); err != nil {
			return nil, err
		}
		if p.Live() {
			return p, nil
		}
		if first == nil {
			first = p
		}
	}
	if first != nil {
		return first, nil
	}
	if err := found[0].readDeclarations(); err != nil {
		return nil, err
	}
	return found[0], nil
}

// readDeclarations fills Declared and Events from the install's hooks.json.
func (p *Plugin) readDeclarations() error {
	for _, event := range Events() {
		declared, whole, err := pluginDeclaration(p.Root, event)
		if err != nil {
			// Skipping this event and returning the plugin anyway made an
			// unreadable or unparseable hooks.json read the same as a plugin
			// that simply declares nothing for it -- indistinguishable from
			// no plugin at all to Live(), which only ever sees what did get
			// appended below. Failing the whole lookup lets watch refuse and
			// status say "unreadable" instead of installing, or reporting,
			// over a plugin whose actual state was never read.
			return err
		}
		if declared {
			p.Declared = append(p.Declared, event)
		}
		if whole {
			p.Events = append(p.Events, event)
		}
	}
	return nil
}

// enabledPlugins merges enabledPlugins across the settings layers in Claude
// Code's order, managed first: the first layer that names a plugin decides
// it, and a plugin no layer names is left to its manifest's default.
func enabledPlugins(loc settings.Locations) (map[string]bool, error) {
	layers := []struct{ name, path string }{
		{settings.LayerManaged, loc.Managed},
		{settings.LayerLocal, loc.Local},
		{settings.LayerProject, loc.Project},
		{settings.LayerUser, loc.User},
	}
	enabled := map[string]bool{}
	for _, l := range layers {
		if l.path == "" {
			continue
		}
		doc, err := settings.Load(l.path)
		var located *settings.Error
		if errors.As(err, &located) {
			// It names the file, and the line and column, already.
			return nil, fmt.Errorf("%s settings: %w", l.name, err)
		}
		if err != nil {
			return nil, fmt.Errorf("%s settings at %s: %w", l.name, l.path, err)
		}
		raw, ok := doc.Get("enabledPlugins")
		if !ok {
			continue
		}
		// A malformed enabledPlugins keeps whatever entries did decode, and a
		// plugin with none falls through to the layer below, as if unlisted.
		layer := map[string]bool{}
		_ = json.Unmarshal(raw, &layer)
		for key, on := range layer {
			if _, decided := enabled[key]; !decided {
				enabled[key] = on
			}
		}
	}
	return enabled, nil
}
