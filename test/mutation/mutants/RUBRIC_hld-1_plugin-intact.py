# Rubric hld-1, test-3, hld-3: the plugin origin is held to the coverage
# check a settings entry is held to. Every group of the plugin's hooks.json
# goes through coverageIntact before its command is believed, so a
# hooks.json narrowed to "Bash" reads hook_entry absent, not present_plugin;
# and the hooks.json this repository ships is tested against that same
# check, not against its event names alone. "matcher": "*" occurs three
# times in hooks.json, so each anchor carries its event's name. A shipped
# timeout different from Timeout/RecapTimeout is not a coverage defect --
# coverageIntact does not ask about it -- so there is no mutant for one here;
# intact, unchanged, still asks and still backs Apply and RemoveIf's refusal
# to overwrite a changed timeout.
m("hld-1 the plugin check believes a group without the coverage check", "internal/install/plugin.go",
  "\t\tif coverageIntact(raw, event) == \"\" {\n\t\t\treturn true, true, nil\n",
  "\t\tif true || coverageIntact(raw, event) == \"\" {\n\t\t\treturn true, true, nil\n",
  "TestRubricHLD1_")
m("hld-1 the shipped plugin narrows PreToolUse to Bash", "plugin/hooks/hooks.json",
  "\"PreToolUse\": [\n      {\n        \"matcher\": \"*\",",
  "\"PreToolUse\": [\n      {\n        \"matcher\": \"Bash\",",
  "TestRubricHLD1_ShippedHooksDeclareEveryEvent")
m("hld-1 the shipped plugin narrows PostToolUseFailure to Bash", "plugin/hooks/hooks.json",
  "\"PostToolUseFailure\": [\n      {\n        \"matcher\": \"*\",",
  "\"PostToolUseFailure\": [\n      {\n        \"matcher\": \"Bash\",",
  "TestRubricHLD1_ShippedHooksDeclareEveryEvent")

# The refusal, the overlap line and the recording line ask whether the plugin
# fires at all, which a hand-edited group still does. Each reverting to the
# intact-only list lets watch install beside a plugin that records every call
# it fires on, and status call that arrangement clean.
m("hld-1 Live reads the intact list", "internal/install/plugin.go",
  "\treturn p.Enabled && len(p.Declared) > 0\n",
  "\treturn p.Enabled && len(p.Events) > 0\n",
  "TestRubricHLD1_")
m("hld-1 an edited group does not count as declared", "internal/install/plugin.go",
  "\t\tdeclared = true\n",
  "\t\tdeclared = intact(raw, event) == \"\"\n",
  "TestRubricHLD1_")
m("hld-1 FindPlugin lists only intact events as declared", "internal/install/plugin.go",
  "\t\tif declared {\n",
  "\t\tif declared && whole {\n",
  "TestRubricHLD1_")
m("hld-1 watch refuses only under an intact plugin", "cmd/rashomon/watch.go",
  "\t} else if p != nil && p.Live() {\n",
  "\t} else if p != nil && p.Enabled && len(p.Events) > 0 {\n",
  "TestRubricHLD1_WatchRefusesUnderAHandEditedPlugin")
m("hld-1 status sees no overlap with an edited plugin", "cmd/rashomon/main.go",
  "\t\tfmt.Fprintf(stdout, \"  plugin %s: %s\\n\", event, state)\n\t}\n\treturn p.Live(), nil\n",
  "\t\tfmt.Fprintf(stdout, \"  plugin %s: %s\\n\", event, state)\n\t}\n\treturn p.Enabled && len(p.Events) > 0, nil\n",
  "TestRubricHLD1_StatusNamesTheOverlapUnderAHandEditedPlugin")
m("hld-1 an edited plugin reads as not installed", "cmd/rashomon/main.go",
  "\tif err != nil || p == nil {\n\t\treturn false, err\n\t}\n\treturn p.Live(), nil\n",
  "\tif err != nil || p == nil {\n\t\treturn false, err\n\t}\n\treturn p.Enabled && len(p.Events) > 0, nil\n",
  "TestRubricHLD1_AHandEditedPluginStillRecords")
# The recap pointer asks whether the plugin running this binary fires on Stop
# at all: a hand-edited Stop entry is loaded, so /rashomon:report exists. Each
# break sends that entry's line to the CLI command instead.
m("hld-1 the recap pointer asks the intact-only answer", "cmd/rashomon/recap_turn.go",
  "\tpresent, err := install.PluginFires(install.EventStop)\n",
  "\tpresent, err := install.PluginPresent(install.EventStop)\n",
  "TestRubricHLD1_AHandEditedPluginsRecapPointsAtItsOwnCommand")
m("hld-1 PluginFires reads only an intact group", "internal/install/plugin.go",
  "\tdeclared, _, err := pluginDeclaration(root, event)\n\treturn declared, err\n",
  "\t_, declared, err := pluginDeclaration(root, event)\n\treturn declared, err\n",
  "TestRubricHLD1_AHandEditedPluginsRecapPointsAtItsOwnCommand")
m("hld-1 FindPlugin swallows a per-event read or parse error", "internal/install/plugin.go",
  "\t\t\treturn err\n",
  "\t\t\tcontinue\n",
  "TestRubricHLD1_UnreadablePluginHooksReadAsUnreadable")

# Two rashomon installs can be recorded at once, and enabledPlugins can be set
# in any settings layer. FindPlugin walks the installs in sorted key order and
# returns the first live, else the first enabled, else the first; it merges
# enabledPlugins managed, local, project, user, the first layer naming a
# plugin deciding it. Each break makes watch, purge or status read a live
# plugin as off, or answer differently from one call to the next.
P = "internal/install/plugin.go"
m("B4 the installs are walked in map order", P,
  "\tslices.SortFunc(found, func(a, b *Plugin) int { return strings.Compare(a.Key, b.Key) })\n",
  "\tslices.SortFunc(found, func(a, b *Plugin) int { return 0 })\n",
  "TestRubricHLD1_FindPlugin")
m("B4 an enabled install is not preferred", P,
  "\t\tif !p.Enabled {\n\t\t\tcontinue\n",
  "\t\tif !p.Enabled || true {\n\t\t\tcontinue\n",
  "TestRubricHLD1_FindPluginTwoInstallsOneEnabledIsLive")
m("B4 a live install is not preferred over an enabled one", P,
  "\t\tif p.Live() {\n\t\t\treturn p, nil\n",
  "\t\tif p.Live() && false {\n\t\t\treturn p, nil\n",
  "TestRubricHLD1_FindPluginAnEnabledInstallThatFiresOutranksOneThatDoesNot")
m("B4 the project layer is not read", P,
  "\t\t{settings.LayerProject, loc.Project},\n",
  "\t\t{settings.LayerProject, \"\"},\n",
  "TestRubricHLD1_FindPluginEnabledInTheProjectLayerIsLive")
m("B4 the local layer is not read", P,
  "\t\t{settings.LayerLocal, loc.Local},\n",
  "\t\t{settings.LayerLocal, \"\"},\n",
  "TestRubricHLD1_FindPluginAHigherLayerDecides")
m("B4 the managed layer is not read", P,
  "\t\t{settings.LayerManaged, loc.Managed},\n",
  "\t\t{settings.LayerManaged, \"\"},\n",
  "TestRubricHLD1_FindPluginAHigherLayerDecides")
m("B4 a lower layer overrides a higher one", P,
  "\t\t\tif _, decided := enabled[key]; !decided {\n",
  "\t\t\tif _, decided := enabled[key]; !decided || true {\n",
  "TestRubricHLD1_FindPluginAHigherLayerDecides")
m("B4 watch reads the user layer alone", "cmd/rashomon/watch.go",
  "\tif p, err := guardPlugin(loc); err != nil {\n",
  "\tif p, err := guardPlugin(settings.Locations{User: loc.User}); err != nil {\n",
  "TestRubricHLD1_PluginLayersWatchRefusesUnderAProjectEnabledPlugin")
m("B4 purge reads the user layer alone", "cmd/rashomon/purge.go",
  "\tp, err := guardPlugin(loc)\n",
  "\tp, err := guardPlugin(settings.Locations{User: loc.User})\n",
  "TestRubricHLD1_PluginLayersPurgeRefusesUnderAProjectEnabledPlugin")
# watch and purge guard what applies in every directory, the one user settings
# file and the one store. guardPlugin looks through every layer resolved for
# the working directory and through the user layer alone, and returns the more
# enabled answer: a project that switches the plugin off for itself leaves it
# running in the rest. Each break lets watch install, or purge delete, in a
# state where the plugin still records elsewhere.
m("B4 the guards read the working directory's layers alone", "cmd/rashomon/pluginlocations.go",
  "\teverywhere, err := install.FindPlugin(settings.Locations{User: loc.User})\n",
  "\teverywhere, err := install.FindPlugin(loc)\n",
  "TestRubricHLD1_PluginLayers")
m("B4 the guards do not take the more enabled answer", "cmd/rashomon/pluginlocations.go",
  "\tif enabledness(everywhere) > enabledness(here) {\n",
  "\tif false {\n",
  "TestRubricHLD1_PluginLayers")
m("B4 an install that records does not outrank one that is enabled", "cmd/rashomon/pluginlocations.go",
  "\tcase found.Live():\n\t\treturn 2\n",
  "\tcase found.Live():\n\t\treturn 1\n",
  "TestRubricHLD1_PluginLayersTheGuardsPreferTheInstallThatRecords")
m("B4 an enabled install does not outrank one that is not", "cmd/rashomon/pluginlocations.go",
  "\tcase found.Enabled:\n\t\treturn 1\n",
  "\tcase found.Enabled:\n\t\treturn 0\n",
  "TestRubricHLD1_PluginLayersAnEnabledInstallThatFiresNothingStopsPurgeOnly")
m("B4 status's plugin line reads the user layer alone", "cmd/rashomon/main.go",
  "\tp, err := install.FindPlugin(loc)\n\tif err != nil {\n\t\tfmt.Fprintf(stdout, \"plugin: %s\\n\", statusUnreadable)\n",
  "\tp, err := install.FindPlugin(settings.Locations{User: loc.User})\n\tif err != nil {\n\t\tfmt.Fprintf(stdout, \"plugin: %s\\n\", statusUnreadable)\n",
  "TestRubricHLD1_PluginLayersStatusReadsAProjectEnabledPluginAsLive")
m("B4 status's recording line reads the user layer alone", "cmd/rashomon/main.go",
  "\tp, err := install.FindPlugin(loc)\n\tif err != nil || p == nil {\n",
  "\tp, err := install.FindPlugin(settings.Locations{User: loc.User})\n\tif err != nil || p == nil {\n",
  "TestRubricHLD1_PluginLayersStatusReadsAProjectEnabledPluginAsLive")
m("B4 status's installed column reads the user layer alone", "cmd/rashomon/verbs_status.go",
  "\t\tp, _ = install.FindPlugin(loc)\n",
  "\t\tp, _ = install.FindPlugin(settings.Locations{User: loc.User})\n",
  "TestRubricHLD1_PluginLayersStatusReadsAProjectEnabledPluginAsLive")
m("B4 the callers' project layers are dropped with a working directory", "cmd/rashomon/pluginlocations.go",
  "\tif cwdErr != nil {\n\t\tloc.Project, loc.Local = \"\", \"\"\n",
  "\tif cwdErr != nil || true {\n\t\tloc.Project, loc.Local = \"\", \"\"\n",
  "TestRubricHLD1_PluginLayers")
