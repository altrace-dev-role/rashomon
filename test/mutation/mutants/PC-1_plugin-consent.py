# PLUGIN-CONSENT1 (B287): enabling the plugin is that route's act of
# consent; its own SessionStart entry records it before the probe syncs the
# markers, so the first session's notes reach the model, and tells the person
# once, naming the plugin's own binary.
P = "cmd/rashomon/plugin_consent.go"
MAIN = "cmd/rashomon/main.go"
J = "plugin/.claude-plugin/plugin.json"

m("PC-1 the plugin's start records no consent", MAIN,
  "lead := pluginConsent(phase, payload, args, st.Root())", "lead := \"\"", "TestPC1_")
m("PC-1 a settings entry's start consents too", P,
  "if phase != store.PhaseStart || payload == nil || !briefFromPlugin(args) {",
  "if phase != store.PhaseStart || payload == nil {", "TestPC1_")
m("PC-1 every session consents again", P,
  "if err != nil || consent.Covers(recs) {", "if err != nil {", "TestPC1_")
m("PC-1 a watch consent makes the enable an upgrade", P,
  "ok && last.Via == consent.ViaPluginEnable {", "ok && (last.Via == consent.ViaPluginEnable || true) {", "TestPC1_")
m("PC-1 a plugin update is a fresh enable", P,
  "via = consent.ViaUpgradeNotice", "via = consent.ViaPluginEnable", "TestPC1_")
m("PC-1 the record hashes the line, not the description", P,
  "text := disclose.PluginDescription", "text := disclose.PluginOnLine", "TestPC1_")
# Screen 20 (S4, ruling 52): an upgrade notice's text_sha256 is the hash of
# the update lines it shows, not of the description.
m("PC-1 an upgrade notice hashes the description, not the lines shown", P,
  "\t\t\ttext = strings.Join(block, \"\\n\")\n", "", "^TestPC1_OnlyAPluginEnableIsConsent$")
# The break removes plugin_consent.go's only use of filepath, so it drops the import
# beside it; without it the mutant does not build, which sweep.py read as red (MASKED-BUILD1).
IMPORTS['PC-1 the lines name a rashomon on PATH'] = ('cmd/rashomon/plugin_consent.go',
  '\t"path/filepath"\n', '')
m("PC-1 the lines name a rashomon on PATH", P,
  "bin := filepath.Join(filepath.Dir(exe), install.PluginName)", "bin := install.PluginName", "TestPC1_|TestPC1b_")
m("PC-1 a quoted path takes a ~", P,
  "err == nil && shown == bin && strings.HasPrefix", "err == nil && strings.HasPrefix", "TestPC1b_")
m("PC-1 plugin.json says less than the disclosure", J,
  "disabling it in /plugin stops all of it.", "disabling it in /plugin stops recording.", "TestPC1c_")

# TestPC1_OnlyAPluginEnableIsConsent, the update case: the record an update
# writes carries this build's scope, not the scope of the record on file.
m("PC-1 an update is written at the scope on file", P,
  "\t\tScopeVersion:    disclose.ScopeVersion,\n",
  "\t\tScopeVersion:    func() int { if last, ok := consent.LastAccepted(recs); ok && via == consent.ViaUpgradeNotice { return last.ScopeVersion }; return disclose.ScopeVersion }(),\n",
  "^TestPC1_OnlyAPluginEnableIsConsent$")
