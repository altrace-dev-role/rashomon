package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/settings"
)

// pluginKey is the plugin the fixtures install.
const pluginKey = "rashomon@official"

// enabledBody is a settings file that sets pluginKey on or off.
func enabledBody(on bool) string {
	if on {
		return `{"enabledPlugins":{"` + pluginKey + `":true}}`
	}
	return `{"enabledPlugins":{"` + pluginKey + `":false}}`
}

// layerBodies are the settings files a fixture writes, one per layer: the
// managed policy, the user's settings.json and the working directory's local
// and project files. An empty body writes no file.
type layerBodies struct {
	managed, user, local, project string
}

// shippedHooks is the hooks.json this repository ships for the plugin.
func shippedHooks(t *testing.T) string {
	t.Helper()
	hooks, err := os.ReadFile("../../plugin/hooks/hooks.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(hooks)
}

// quietHooks is a hooks.json that declares none of our events: a plugin that
// carries it is installed and may be enabled, and records nothing.
const quietHooks = `{"hooks": {}}`

// installPlugins rewrites installed_plugins.json to hold the plugins given,
// each key with the hooks.json its install carries.
func installPlugins(t *testing.T, hooksByKey map[string]string) {
	t.Helper()
	plugins := map[string]any{}
	for key, hooks := range hooksByKey {
		root := t.TempDir()
		for path, body := range map[string]string{
			filepath.Join(root, "hooks", "hooks.json"): hooks,
			filepath.Join(root, "bin", "rashomon"):     "stub",
		} {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		plugins[key] = []any{map[string]any{"scope": "user", "installPath": root}}
	}
	body, err := json.Marshal(map[string]any{"version": 2, "plugins": plugins})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "plugins", "installed_plugins.json")
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
}

// pluginWithLayers installs a rashomon plugin, built from the shipped
// hooks.json, writes the layers given, and works from the project directory.
// It returns the plugin's key.
func pluginWithLayers(t *testing.T, layers layerBodies) string {
	t.Helper()
	cfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	managed := filepath.Join(cfg, "absent")
	if layers.managed != "" {
		managed = filepath.Join(cfg, "managed-settings.json")
	}
	t.Setenv("RASHOMON_MANAGED_SETTINGS_PATH", managed)
	root := t.TempDir()
	project := t.TempDir()
	files := map[string]string{
		filepath.Join(root, "hooks", "hooks.json"):              shippedHooks(t),
		filepath.Join(root, "bin", "rashomon"):                  "stub",
		filepath.Join(cfg, "plugins", "installed_plugins.json"): `{"version":2,"plugins":{"` + pluginKey + `":[{"scope":"user","installPath":` + strings.ReplaceAll(`"`+root+`"`, `\`, `\\`) + `}]}}`,
	}
	files[managed] = layers.managed
	files[filepath.Join(cfg, "settings.json")] = layers.user
	files[filepath.Join(project, ".claude", "settings.local.json")] = layers.local
	files[filepath.Join(project, ".claude", "settings.json")] = layers.project
	for path, body := range files {
		if body == "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(project)
	return pluginKey
}

// pluginEnabledInProject installs a rashomon plugin and enables it only in
// the working directory's project settings: the user's own settings.json
// does not name it. It returns the plugin's key.
func pluginEnabledInProject(t *testing.T) string {
	t.Helper()
	return pluginWithLayers(t, layerBodies{user: `{}`, project: enabledBody(true)})
}

// TestRubricHLD1_PluginLayersWatchRefusesUnderAProjectEnabledPlugin: a
// plugin the project enables records every call made there, so watch run
// there refuses as it does under one the user's file enables.
func TestRubricHLD1_PluginLayersWatchRefusesUnderAProjectEnabledPlugin(t *testing.T) {
	key := pluginEnabledInProject(t)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	loc, err := settings.DefaultLocations(cwd)
	if err != nil {
		t.Fatal(err)
	}
	if err := refuseUnrunnable(loc); err == nil || !strings.Contains(err.Error(), key) {
		t.Errorf("watch beside a project-enabled plugin: %v, want a refusal naming %s", err, key)
	}
}

// TestRubricHLD1_PluginLayersPurgeRefusesUnderAProjectEnabledPlugin: the
// plugin's next hook in that project would create the store again.
func TestRubricHLD1_PluginLayersPurgeRefusesUnderAProjectEnabledPlugin(t *testing.T) {
	key := pluginEnabledInProject(t)
	if err := refuseUnderEnabledPlugin(); err == nil || !strings.Contains(err.Error(), key) {
		t.Errorf("purge beside a project-enabled plugin: %v, want a refusal naming %s", err, key)
	}
}

// TestRubricHLD1_PluginLayersStatusReadsAProjectEnabledPluginAsLive:
// status's plugin line, the overlap half it returns, the recording line's
// plugin check and the per-event installed column all read the project's
// enable.
func TestRubricHLD1_PluginLayersStatusReadsAProjectEnabledPluginAsLive(t *testing.T) {
	key := pluginEnabledInProject(t)
	var out bytes.Buffer
	live, err := statusPlugin(&out)
	if err != nil {
		t.Fatal(err)
	}
	if !live || !strings.Contains(out.String(), "plugin: "+key+" (enabled)") {
		t.Errorf("statusPlugin live=%v, want true and the plugin named enabled:\n%s", live, out.String())
	}
	if on, err := pluginEnabled(); err != nil || !on {
		t.Errorf("pluginEnabled() = %v, %v; want true", on, err)
	}
	if on := installedEvents(""); slices.Contains(on, false) {
		t.Errorf("installedEvents = %v, want every event provided by the plugin", on)
	}
}

// guardRows are the states watch's and purge's refusals are held to. Both
// guard what applies in every directory -- the one user settings file and the
// one store -- so they answer for the plugin wherever it is enabled, not for
// the working directory alone: they refuse in every state the user layer
// alone enabled it, and in the working directory's enables besides. status,
// which answers for the working directory, reads a project's off over the
// user's on as not live (internal/install's table pins that).
var guardRows = []struct {
	name    string
	layers  layerBodies
	refuses bool
}{
	{"user on, local off in the working directory", layerBodies{user: enabledBody(true), local: enabledBody(false)}, true},
	{"user on, project off in the working directory", layerBodies{user: enabledBody(true), project: enabledBody(false)}, true},
	{"user on, local and project off", layerBodies{user: enabledBody(true), local: enabledBody(false), project: enabledBody(false)}, true},
	{"user on, the working directory silent", layerBodies{user: enabledBody(true)}, true},
	{"user off, project on", layerBodies{user: enabledBody(false), project: enabledBody(true)}, true},
	{"user silent, local on", layerBodies{user: `{}`, local: enabledBody(true)}, true},
	{"managed on, user off, local off", layerBodies{managed: enabledBody(true), user: enabledBody(false), local: enabledBody(false)}, true},
	{"managed off over user on", layerBodies{managed: enabledBody(false), user: enabledBody(true)}, true},
	// The controls: without them the rows above would pass for a guard that
	// refuses always.
	{"control: no layer names the plugin", layerBodies{user: `{}`}, false},
	{"control: every layer off", layerBodies{managed: enabledBody(false), user: enabledBody(false), local: enabledBody(false), project: enabledBody(false)}, false},
}

// TestRubricHLD1_PluginLayersWatchRefusesWhereverTheUserOrTheDirectoryEnables:
// watch writes the user settings file, which applies in every directory, so a
// project that switches the plugin off in the working directory does not
// make that write safe: the plugin still runs everywhere else.
func TestRubricHLD1_PluginLayersWatchRefusesWhereverTheUserOrTheDirectoryEnables(t *testing.T) {
	for _, row := range guardRows {
		t.Run(row.name, func(t *testing.T) {
			key := pluginWithLayers(t, row.layers)
			cwd, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			loc, err := settings.DefaultLocations(cwd)
			if err != nil {
				t.Fatal(err)
			}
			err = refuseUnrunnable(loc)
			if refused := err != nil && strings.Contains(err.Error(), key); refused != row.refuses {
				t.Errorf("watch: %v, want a refusal naming %s: %v", err, key, row.refuses)
			}
			if !row.refuses && err != nil {
				t.Errorf("watch refused for another reason: %v", err)
			}
		})
	}
}

// TestRubricHLD1_PluginLayersPurgeRefusesWhereverTheUserOrTheDirectoryEnables:
// purge removes the one store, which the plugin's next hook in any other
// directory creates again.
func TestRubricHLD1_PluginLayersPurgeRefusesWhereverTheUserOrTheDirectoryEnables(t *testing.T) {
	for _, row := range guardRows {
		t.Run(row.name, func(t *testing.T) {
			key := pluginWithLayers(t, row.layers)
			err := refuseUnderEnabledPlugin()
			if refused := err != nil && strings.Contains(err.Error(), key); refused != row.refuses {
				t.Errorf("purge: %v, want a refusal naming %s: %v", err, key, row.refuses)
			}
			if !row.refuses && err != nil {
				t.Errorf("purge refused for another reason: %v", err)
			}
		})
	}
}

// TestRubricHLD1_PluginLayersStatusStillAnswersForTheWorkingDirectory: the
// guards read wider than status does, and status keeps its reading -- the
// plugin the working directory switches off is disabled there, and not live.
func TestRubricHLD1_PluginLayersStatusStillAnswersForTheWorkingDirectory(t *testing.T) {
	key := pluginWithLayers(t, layerBodies{user: enabledBody(true), local: enabledBody(false)})
	var out bytes.Buffer
	live, err := statusPlugin(&out)
	if err != nil {
		t.Fatal(err)
	}
	if live || !strings.Contains(out.String(), "plugin: "+key+" (disabled)") {
		t.Errorf("statusPlugin live=%v, want false and the plugin named disabled:\n%s", live, out.String())
	}
	if on, err := pluginEnabled(); err != nil || on {
		t.Errorf("pluginEnabled() = %v, %v; want false", on, err)
	}
}

// guardErrors runs watch's refusal and purge's for the working directory.
func guardErrors(t *testing.T) (watchErr, purgeErr error) {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	loc, err := settings.DefaultLocations(cwd)
	if err != nil {
		t.Fatal(err)
	}
	return refuseUnrunnable(loc), refuseUnderEnabledPlugin()
}

// TestRubricHLD1_PluginLayersTheGuardsPreferTheInstallThatRecords: two
// installs, the official one the user enables and a dev one that records
// nothing. The working directory switches the official one off and the dev
// one on, so its own answer is an enabled install that fires nothing; the
// official plugin still records in every other directory, and both guards
// refuse for it.
func TestRubricHLD1_PluginLayersTheGuardsPreferTheInstallThatRecords(t *testing.T) {
	shipped := shippedHooks(t) // read before pluginWithLayers changes directory
	key := pluginWithLayers(t, layerBodies{
		user:  enabledBody(true),
		local: `{"enabledPlugins":{"` + pluginKey + `":false,"rashomon@dev":true}}`,
	})
	installPlugins(t, map[string]string{pluginKey: shipped, "rashomon@dev": quietHooks})
	watchErr, purgeErr := guardErrors(t)
	if watchErr == nil || !strings.Contains(watchErr.Error(), key) {
		t.Errorf("watch: %v, want a refusal naming %s", watchErr, key)
	}
	if purgeErr == nil || !strings.Contains(purgeErr.Error(), key) {
		t.Errorf("purge: %v, want a refusal naming %s", purgeErr, key)
	}
}

// TestRubricHLD1_PluginLayersAnEnabledInstallThatFiresNothingStopsPurgeOnly:
// the user enables a plugin that records nothing and the working directory
// switches it off. purge refuses on Enabled alone, as it does on main; watch
// has nothing to double and goes ahead.
func TestRubricHLD1_PluginLayersAnEnabledInstallThatFiresNothingStopsPurgeOnly(t *testing.T) {
	pluginWithLayers(t, layerBodies{
		user:  `{"enabledPlugins":{"rashomon@dev":true}}`,
		local: `{"enabledPlugins":{"rashomon@dev":false}}`,
	})
	installPlugins(t, map[string]string{"rashomon@dev": quietHooks})
	watchErr, purgeErr := guardErrors(t)
	if watchErr != nil {
		t.Errorf("watch: %v, want no refusal beside a plugin that records nothing", watchErr)
	}
	if purgeErr == nil || !strings.Contains(purgeErr.Error(), "rashomon@dev") {
		t.Errorf("purge: %v, want a refusal naming rashomon@dev", purgeErr)
	}
}
