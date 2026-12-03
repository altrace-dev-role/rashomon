package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/settings"
)

// pluginEnabledInProject installs a rashomon plugin, built from the shipped
// hooks.json, and enables it only in the working directory's project
// settings: the user's own settings.json does not name it. It returns the
// plugin's key.
func pluginEnabledInProject(t *testing.T) string {
	t.Helper()
	cfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	t.Setenv("RASHOMON_MANAGED_SETTINGS_PATH", filepath.Join(cfg, "absent"))
	hooks, err := os.ReadFile("../../plugin/hooks/hooks.json")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	project := t.TempDir()
	const key = "rashomon@official"
	for path, body := range map[string]string{
		filepath.Join(root, "hooks", "hooks.json"):              string(hooks),
		filepath.Join(root, "bin", "rashomon"):                  "stub",
		filepath.Join(cfg, "plugins", "installed_plugins.json"): `{"version":2,"plugins":{"` + key + `":[{"scope":"user","installPath":` + strings.ReplaceAll(`"`+root+`"`, `\`, `\\`) + `}]}}`,
		filepath.Join(project, ".claude", "settings.json"):      `{"enabledPlugins":{"` + key + `":true}}`,
		filepath.Join(cfg, "settings.json"):                     `{}`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(project)
	return key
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
