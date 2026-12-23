# WM-4.3 (W-M4.3): watch subscribes SubagentStart and SubagentStop to one
# entry, `probe subagent`, which leaves the event's fired marker and nothing
# else, and status never reads a session without subagents as a hook that did
# not fire. Each row drops one event or one guard.
I = "internal/install/install.go"
P = "cmd/rashomon/probe_subagent.go"
S = "cmd/rashomon/verbs_status.go"
SUBSCRIBES = "TestWM43_TheInstallerSubscribesTheSubagentEvents"
MARKER = "TestWM43_ASubagentEventLeavesItsMarkerAndNothingElse"
ASIDE = "TestWM43_ASubagentEntryStandsAside"
m("WM-4.3 a subagent's start is not subscribed", I, "\t\tEventSubagentStart,\n", "", SUBSCRIBES)
m("WM-4.3 a subagent's stop is not subscribed", I, "\t\tEventSubagentStop,\n", "", SUBSCRIBES)
m("WM-4.3 the subagent events run the session's probe", I, "\t\treturn \"probe subagent\"\n", "\t\treturn \"probe start\"\n", SUBSCRIBES)
m("WM-4.3 a star on a subagent event narrows it", I,
  "\t\tevent == EventSubagentStart || event == EventSubagentStop\n", "\t\tfalse\n", "TestCoverageIntact_")
m("WM-4.3 the store refuses a subagent event's marker", "internal/store/fired.go",
  "\t\"SubagentStart\", \"SubagentStop\",\n", "", MARKER)
m("WM-4.3 the subagent word goes to the session's handler", P,
  "\tif len(args) > 0 && args[0] == probeSubagent {\n", "\tif false {\n", MARKER)
m("WM-4.3 a stop counts as a start", P,
  "markFired(st, sessionOf(payload), event)", "markFired(st, sessionOf(payload), install.EventSubagentStart)", MARKER)
m("WM-4.3 another event is marked", P,
  "\tif name == install.EventSubagentStart || name == install.EventSubagentStop {\n", "\tif name != \"\" {\n", ASIDE)
IMPORTS["WM-4.3 another event is marked"] = (P, "\t\"github.com/altrace-dev-role/rashomon/internal/install\"\n", "")
m("WM-4.3 a paused machine is marked", P, " || pausedNow() {", " {", ASIDE)
m("WM-4.3 another install's entry marks", P, " || standsDown(args, st, stderr) {", " {", ASIDE)
m("WM-4.3 no start reads as a hook that did not fire", S,
  "\t\treturn false, \"Claude starts a subagent\"\n", "\t\treturn false, \"\"\n", "TestSV1b_")
m("WM-4.3 no stop reads as a hook that did not fire", S,
  "\t\treturn false, \"a subagent finishes\"\n", "\t\treturn false, \"\"\n", "TestSV1b_")
