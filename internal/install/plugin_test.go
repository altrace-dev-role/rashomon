package install

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/settings"
)

// shippedHooks is the hooks.json this repository ships in its plugin, read
// from the source tree rather than restated here, so these tests judge the
// file users receive.
const shippedHooks = "../../plugin/hooks/hooks.json"

// pluginRoot builds a plugin tree in a temporary directory: the given
// hooks.json and a stub bin/rashomon, which is all pluginDeclaresEvent reads.
func pluginRoot(t *testing.T, hooks []byte) string {
	t.Helper()
	root := t.TempDir()
	for path, body := range map[string][]byte{
		filepath.Join(root, "hooks", "hooks.json"):    hooks,
		filepath.Join(root, pluginBinDir, "rashomon"): []byte("stub"),
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func readShippedHooks(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(shippedHooks)
	if err != nil {
		t.Fatalf("reading the shipped plugin hooks: %v", err)
	}
	return b
}

// TestRubricHLD1_ShippedHooksDeclareEveryEvent: the hooks.json the plugin
// ships fires our command on every call, under the same coverageIntact
// check a settings entry is held to for coverage. A shipped matcher of
// "Bash" fails here, not in a user's report.
func TestRubricHLD1_ShippedHooksDeclareEveryEvent(t *testing.T) {
	root := pluginRoot(t, readShippedHooks(t))
	for _, event := range Events() {
		ok, err := pluginDeclaresEvent(root, event)
		if err != nil {
			t.Fatalf("%s: %v", event, err)
		}
		if !ok {
			t.Errorf("the shipped hooks.json does not declare %s as watch installs it", event)
		}
	}
}

// TestRubricHLD1_NarrowedPluginEntryIsNotDeclared: a plugin entry whose
// matcher narrows which calls it fires on -- "Bash" on a tool event, any
// value at all on an event with no matcher to narrow -- does not count as
// declaring the event whole. A narrowed PreToolUse matcher means Edit,
// Write and every MCP call go unrecorded, and reading that as
// present_plugin would let the run render verified over them.
func TestRubricHLD1_NarrowedPluginEntryIsNotDeclared(t *testing.T) {
	cases := []struct {
		name  string
		event string
		field string
		value any
	}{
		{"PreToolUse matcher Bash", EventPreToolUse, "matcher", "Bash"},
		{"PostToolUseFailure matcher Bash", EventPostToolUseFailure, "matcher", "Bash"},
		{"SessionStart given a matcher", EventSessionStart, "matcher", "startup"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := pluginRoot(t, editShipped(t, c.event, c.field, c.value))
			ok, err := pluginDeclaresEvent(root, c.event)
			if err != nil {
				t.Fatal(err)
			}
			if ok {
				t.Errorf("a %s entry with %s=%v reads as declared; it must read absent", c.event, c.field, c.value)
			}
			// Every other event is untouched and must still read declared:
			// the check is per group, not a verdict on the whole file.
			for _, other := range Events() {
				if other == c.event {
					continue
				}
				if ok, err := pluginDeclaresEvent(root, other); err != nil || !ok {
					t.Errorf("editing %s cost %s its declaration (ok=%v err=%v)", c.event, other, ok, err)
				}
			}
		})
	}
}

// TestRubricHLD1_TimeoutMatcherEquivalenceAndExtraHooksDoNotCostCoverage:
// a timeout different from the one watch installs, a matcher spelled nil
// or "" rather than the literal "*", and a second hook added alongside
// ours all still read declared AND whole for coverage, because none of
// them changes whether our command fires on every call -- a different
// timeout changes how long Claude Code waits for it, an equivalent matcher
// spelling is still match-all, and the other hook is something else
// running beside ours. Before coverageIntact existed, all three read
// absent beside a session that had in fact recorded cleanly.
func TestRubricHLD1_TimeoutMatcherEquivalenceAndExtraHooksDoNotCostCoverage(t *testing.T) {
	cases := []struct {
		name  string
		event string
		field string
		value any
	}{
		{"PreToolUse timeout 600", EventPreToolUse, "timeout", 600},
		{"Stop timeout 600", EventStop, "timeout", 600},
		{"PreToolUse matcher removed", EventPreToolUse, "matcher", nil},
		{"PreToolUse matcher empty", EventPreToolUse, "matcher", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := pluginRoot(t, editShipped(t, c.event, c.field, c.value))
			declared, whole, err := pluginDeclaration(root, c.event)
			if err != nil {
				t.Fatal(err)
			}
			if !declared || !whole {
				t.Errorf("%s with %s=%v: declared=%v whole=%v, want both true", c.event, c.field, c.value, declared, whole)
			}
		})
	}

	t.Run("an extra hook in the group", func(t *testing.T) {
		var doc map[string]any
		if err := json.Unmarshal(readShippedHooks(t), &doc); err != nil {
			t.Fatal(err)
		}
		group := doc["hooks"].(map[string]any)[EventPreToolUse].([]any)[0].(map[string]any)
		group["hooks"] = append(group["hooks"].([]any), map[string]any{
			"type": "command", "command": "a-linter", "timeout": 5,
		})
		out, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		root := pluginRoot(t, out)
		declared, whole, err := pluginDeclaration(root, EventPreToolUse)
		if err != nil {
			t.Fatal(err)
		}
		if !declared || !whole {
			t.Errorf("PreToolUse with an extra hook in the group: declared=%v whole=%v, want both true", declared, whole)
		}
	})
}

// TestRubricHLD1_HandEditedPluginEntryStillDeclares: a group whose matcher
// narrows it is not the entry watch installs, but Claude Code still runs it
// on the calls that matcher does match, so it still counts as declaring
// the event. That second answer is the one watch's refusal and status's
// overlap need: a narrowed plugin entry records every call it fires on,
// twice beside a settings install.
func TestRubricHLD1_HandEditedPluginEntryStillDeclares(t *testing.T) {
	cases := []struct {
		name  string
		event string
		field string
		value any
	}{
		{"PreToolUse matcher Bash", EventPreToolUse, "matcher", "Bash"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := pluginRoot(t, editShipped(t, c.event, c.field, c.value))
			declared, whole, err := pluginDeclaration(root, c.event)
			if err != nil {
				t.Fatal(err)
			}
			if !declared || whole {
				t.Errorf("%s with %s=%v: declared=%v intact=%v, want declared=true intact=false",
					c.event, c.field, c.value, declared, whole)
			}
		})
	}
	// A group whose command does not resolve under the plugin's own bin/ is
	// not ours, edited or not.
	t.Run("command outside the plugin", func(t *testing.T) {
		body := strings.ReplaceAll(string(readShippedHooks(t)), pluginRootVar+"/bin/", "/nonexistent/bin/")
		root := pluginRoot(t, []byte(body))
		declared, whole, err := pluginDeclaration(root, EventPreToolUse)
		if err != nil || declared || whole {
			t.Errorf("declared=%v intact=%v err=%v, want false false nil", declared, whole, err)
		}
	})
}

// TestRunsOurCommand_TheCommandIsInThePluginsOwnBin (W7-Audit M10): a group
// runs our command only where its command, cleaned, is a regular file in
// <root>/bin itself. A path that opens with the root and climbs out of it
// named any program on the machine and read as the plugin's own recorder; a
// file elsewhere under the root, or under a folder of bin, is not the
// recorder either. Every refused path here names a regular file that is
// there, so it is the path that refuses it and not a missing file.
func TestRunsOurCommand_TheCommandIsInThePluginsOwnBin(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "plugin")
	for _, file := range []string{
		filepath.Join(root, pluginBinDir, "rashomon"),
		filepath.Join(root, pluginBinDir, "nested", "rashomon"),
		filepath.Join(root, "rashomon"),
		filepath.Join(root, "hooks", "hooks.json"),
		filepath.Join(root, "binary", "rashomon"),
		filepath.Join(parent, "elsewhere", "rashomon"),
		filepath.Join(parent, "plugin-other", pluginBinDir, "rashomon"),
	} {
		writeTestFile(t, file, []byte("stub"))
	}
	want := strings.Fields(subcommand(EventPreToolUse))
	runs := func(root, command string) bool {
		t.Helper()
		raw, err := json.Marshal(map[string]any{"hooks": []map[string]any{{"type": "command", "command": command, "args": want}}})
		if err != nil {
			t.Fatal(err)
		}
		return runsOurCommand(raw, root, want)
	}
	for _, c := range []struct {
		name, command string
		want          bool
	}{
		{"the recorder", pluginRootVar + "/bin/rashomon", true},
		{"spelled the long way round", pluginRootVar + "/hooks/..//bin/./rashomon", true},
		{"by its own path, with no variable", filepath.Join(root, pluginBinDir, "rashomon"), true},
		{"out of the root", pluginRootVar + "/../elsewhere/rashomon", false},
		{"out of the root through bin", pluginRootVar + "/bin/../../elsewhere/rashomon", false},
		{"a root that opens with this one's name", pluginRootVar + "-other/bin/rashomon", false},
		{"at the root", pluginRootVar + "/rashomon", false},
		{"at the root through bin", pluginRootVar + "/bin/../rashomon", false},
		{"another file of the plugin's", pluginRootVar + "/hooks/hooks.json", false},
		{"a folder that opens with bin's name", pluginRootVar + "/binary/rashomon", false},
		{"under a folder of bin", pluginRootVar + "/bin/nested/rashomon", false},
		{"bin itself", pluginRootVar + "/bin", false},
		{"a file that is not there", pluginRootVar + "/bin/gone", false},
		{"another program", filepath.Join(parent, "elsewhere", "rashomon"), false},
		{"no command", "", false},
	} {
		if got := runs(root, c.command); got != c.want {
			t.Errorf("%s (%s): runs our command %v, want %v", c.name, c.command, got, c.want)
		}
	}
	// A root as installed_plugins.json may spell it is the same root.
	if !runs(root+string(filepath.Separator), pluginRootVar+"/bin/rashomon") {
		t.Error("a root with a separator at its end no longer holds its own recorder")
	}
	// And the whole read agrees: a hooks.json that climbs out declares nothing.
	body := strings.ReplaceAll(string(readShippedHooks(t)), pluginRootVar+"/bin/", pluginRootVar+"/bin/../../elsewhere/")
	writeTestFile(t, filepath.Join(root, "hooks", "hooks.json"), []byte(body))
	if declared, whole, err := pluginDeclaration(root, EventPreToolUse); err != nil || declared || whole {
		t.Errorf("a hooks.json that climbs out of the root: declared=%v intact=%v err=%v, want false false nil", declared, whole, err)
	}
}

// editShipped returns the shipped hooks.json with one field of one event's
// group changed. A nil value removes the field. timeout lives on the hook,
// matcher on the group, as in the file itself.
func editShipped(t *testing.T, event, field string, value any) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(readShippedHooks(t), &doc); err != nil {
		t.Fatal(err)
	}
	group := doc["hooks"].(map[string]any)[event].([]any)[0].(map[string]any)
	target := group
	if field == "timeout" {
		target = group["hooks"].([]any)[0].(map[string]any)
	}
	if value == nil {
		delete(target, field)
	} else {
		target[field] = value
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestRubricNAMING11_EventsCannotBeChangedByACaller: the event list decides
// what watch writes and what detach removes, so a caller that edits the slice
// it was handed must not change what the next caller gets.
func TestRubricNAMING11_EventsCannotBeChangedByACaller(t *testing.T) {
	got := Events()
	want := append([]string(nil), got...)
	got[0] = "Narrowed"
	if extended := append(got[:1], "Extra"); len(extended) != 2 {
		t.Fatalf("append produced %d events, want 2", len(extended))
	}
	if again := Events(); strings.Join(again, ",") != strings.Join(want, ",") {
		t.Errorf("Events() after a caller edited its copy = %v, want %v", again, want)
	}
}

// twoPlugins registers two rashomon installs, each a plugin tree built from
// the shipped hooks.json, in a configuration directory of their own, and
// returns the settings layers to write enabledPlugins into: none of them
// exists yet. The keys are the arrangement a contributor has who added this
// repository's own marketplace beside the official one.
func twoPlugins(t *testing.T) settings.Locations {
	t.Helper()
	return twoPluginsWith(t, readShippedHooks(t))
}

// twoPluginsWith is twoPlugins with rashomon@dev's hooks.json given.
func twoPluginsWith(t *testing.T, devHooks []byte) settings.Locations {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	doc, err := json.Marshal(map[string]any{"version": 2, "plugins": map[string]any{
		"rashomon@dev":      []any{map[string]any{"scope": "user", "installPath": pluginRoot(t, devHooks)}},
		"rashomon@official": []any{map[string]any{"scope": "user", "installPath": pluginRoot(t, readShippedHooks(t))}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, "plugins", "installed_plugins.json"), doc)
	project := t.TempDir()
	return settings.Locations{
		User:    filepath.Join(dir, "settings.json"),
		Project: filepath.Join(project, ".claude", "settings.json"),
		Local:   filepath.Join(project, ".claude", "settings.local.json"),
	}
}

func writeTestFile(t *testing.T, path string, body []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
}

// enablePlugins writes a settings file holding only enabledPlugins.
func enablePlugins(t *testing.T, path, enabled string) {
	t.Helper()
	writeTestFile(t, path, []byte(`{"enabledPlugins": `+enabled+`}`))
}

// findEvery calls FindPlugin many times and fails unless every call gives
// the same key and the same Live answer, which it returns. installed_plugins
// is a map, and an answer that rode on its iteration order changed from call
// to call.
func findEvery(t *testing.T, loc settings.Locations) (string, bool) {
	t.Helper()
	var key string
	var live bool
	for i := 0; i < 200; i++ {
		p, err := FindPlugin(loc)
		if err != nil {
			t.Fatal(err)
		}
		if p == nil {
			t.Fatal("FindPlugin found no plugin with two installed")
		}
		if i == 0 {
			key, live = p.Key, p.Live()
			continue
		}
		if p.Key != key || p.Live() != live {
			t.Fatalf("call %d gave %s live=%v; call 0 gave %s live=%v", i, p.Key, p.Live(), key, live)
		}
	}
	return key, live
}

// TestRubricHLD1_FindPluginTwoInstallsOneEnabledIsLive: one install enabled
// and the other disabled is a live plugin on every call, and the one named is
// the enabled one -- the one watch's refusal tells the user to disable.
func TestRubricHLD1_FindPluginTwoInstallsOneEnabledIsLive(t *testing.T) {
	loc := twoPlugins(t)
	enablePlugins(t, loc.User, `{"rashomon@official": true, "rashomon@dev": false}`)
	key, live := findEvery(t, loc)
	if !live || key != "rashomon@official" {
		t.Errorf("got %s live=%v, want rashomon@official live", key, live)
	}
}

// TestRubricHLD1_FindPluginTwoInstallsBothDisabledIsNotLive: neither enabled
// is not live, and the install named is the first key in sorted order every
// call.
func TestRubricHLD1_FindPluginTwoInstallsBothDisabledIsNotLive(t *testing.T) {
	loc := twoPlugins(t)
	enablePlugins(t, loc.User, `{"rashomon@official": false, "rashomon@dev": false}`)
	key, live := findEvery(t, loc)
	if live || key != "rashomon@dev" {
		t.Errorf("got %s live=%v, want rashomon@dev not live", key, live)
	}
}

// TestRubricHLD1_FindPluginTwoInstallsBothEnabledNamesTheFirst: both enabled
// is live, and the install named is the first key in sorted order every call.
func TestRubricHLD1_FindPluginTwoInstallsBothEnabledNamesTheFirst(t *testing.T) {
	loc := twoPlugins(t)
	enablePlugins(t, loc.User, `{"rashomon@official": true, "rashomon@dev": true}`)
	key, live := findEvery(t, loc)
	if !live || key != "rashomon@dev" {
		t.Errorf("got %s live=%v, want rashomon@dev live", key, live)
	}
}

// TestRubricHLD1_FindPluginAnEnabledInstallThatFiresOutranksOneThatDoesNot: an
// enabled install whose hooks.json declares none of our events does not
// hide a later enabled one that records every call.
func TestRubricHLD1_FindPluginAnEnabledInstallThatFiresOutranksOneThatDoesNot(t *testing.T) {
	loc := twoPluginsWith(t, []byte(`{"hooks": {}}`))
	enablePlugins(t, loc.User, `{"rashomon@official": true, "rashomon@dev": true}`)
	key, live := findEvery(t, loc)
	if !live || key != "rashomon@official" {
		t.Errorf("got %s live=%v, want rashomon@official live", key, live)
	}
}

// TestRubricHLD1_FindPluginEnabledInTheProjectLayerIsLive: a plugin enabled
// in a project's .claude/settings.json runs there, though the user's own file
// does not name it.
func TestRubricHLD1_FindPluginEnabledInTheProjectLayerIsLive(t *testing.T) {
	loc := twoPlugins(t)
	enablePlugins(t, loc.Project, `{"rashomon@official": true}`)
	key, live := findEvery(t, loc)
	if !live || key != "rashomon@official" {
		t.Errorf("got %s live=%v, want rashomon@official live", key, live)
	}
}

// TestRubricHLD1_FindPluginAHigherLayerDecides: a layer that names a plugin
// overrides every layer below it, in Claude Code's order -- managed, local,
// project, user -- and a layer that does not name it leaves the one below to
// decide.
func TestRubricHLD1_FindPluginAHigherLayerDecides(t *testing.T) {
	cases := []struct {
		name                         string
		managed, local, project, usr string
		live                         bool
	}{
		{"project off over user on", "", "", `{"rashomon@official": false}`, `{"rashomon@official": true}`, false},
		{"local on over project off", "", `{"rashomon@official": true}`, `{"rashomon@official": false}`, "", true},
		{"managed off over local on", `{"rashomon@official": false}`, `{"rashomon@official": true}`, "", "", false},
		{"local naming another plugin leaves project on", "", `{"other@x": false}`, `{"rashomon@official": true}`, "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			loc := twoPlugins(t)
			loc.Managed = filepath.Join(t.TempDir(), "managed-settings.json")
			for path, body := range map[string]string{loc.Managed: c.managed, loc.Local: c.local, loc.Project: c.project, loc.User: c.usr} {
				if body != "" {
					enablePlugins(t, path, body)
				}
			}
			// rashomon@dev is named nowhere and has no manifest, so it reads
			// disabled throughout.
			if _, live := findEvery(t, loc); live != c.live {
				t.Errorf("live=%v, want %v", live, c.live)
			}
		})
	}
}
