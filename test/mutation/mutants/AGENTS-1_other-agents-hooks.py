# AGENTS-1: rashomon hook --agent and watch --agent (cmd/rashomon/agents.go,
# agenthook.go, watch_agents.go). A hook of another agent exits 0 whatever it is
# given, says nothing it was not switched on to say, tells a rule once until the
# context starts over, and files one line for what went out and none for what did
# not. An install writes only for an agent that is here, a second one changes
# nothing, a failed one is undone, and detach gives back the file there was. Each
# break below is one of those undone.
H = "cmd/rashomon/agenthook.go"
G = "cmd/rashomon/agents.go"
W = "cmd/rashomon/watch_agents.go"
ZERO = "TestHookAgent_SaysNothingAndExitsZeroOnWhatItCannotAnswer"
m("AGENTS-1 a panic keeps the answer from being the event's word for nothing", H, "err := safe.Guard(func() error { p = answerAgent(a, event, args, stdin); return nil })", "p = answerAgent(a, event, args, stdin)\n\t\tvar err error", ZERO)
m("AGENTS-1 another install's entry is answered", H, "id != \"\" && id != st.InstallID() || notesOff", "false && id != st.InstallID() || notesOff", ZERO)
m("AGENTS-1 a hook makes a store", H, "st, err := openStoreForRead()", "st, err := openStore()", ZERO)
FRESH = "TestHookAgent_AFreshContextIsGivenTheBrief"
m("AGENTS-1 a resumed session is told again", H, "e.Form == events.Clear ||", "e.Form == events.Clear || e.Form == events.Resume ||", FRESH)
m("AGENTS-1 a subagent is told nothing", H, "|| e.Form == events.SubagentStart ||", "||", FRESH)
m("AGENTS-1 a compaction is told nothing", H, "|| payload.Counts(e))", "|| false && payload.Counts(e))", FRESH)
m("AGENTS-1 an answer nobody asked for reads as a call's", H, "now: time.Now, pushed: true}", "now: time.Now}", FRESH)
m("AGENTS-1 the log cannot name the agents' event", "cmd/rashomon/verbs_steer.go", "case l.Event == string(steer.EventMCPCall), l.Event == string(steer.EventAgentHook):", "case l.Event == string(steer.EventMCPCall):", FRESH)
m("AGENTS-1 an agent that is not recorded is sent to its record", "cmd/rashomon/mcp_tools.go", "\tif m.pushed {\n", "\tif false && m.pushed {\n", FRESH)
m("AGENTS-1 every session of an agent is one log", "internal/store/serverrun.go", "agent + \"\\x00\" + session))", "agent + \"\\x00\"))\n\t_ = session", "TestServerRun_IsASessionToNobody")
PROMPT = "TestHookAgent_APromptIsGivenWhatTheIndexHolds"
m("AGENTS-1 a line is kept for an answer that had no way out", H, "\t\t\tp = agentPush{}\n", "", PROMPT)
m("AGENTS-1 a line is kept for an answer of no words", H, "return tool, a, err == nil && a.text != \"\"", "return tool, a, err == nil", PROMPT)
RULE = "TestHookAgent_AnEditIsGivenTheRuleItMetOnce"
m("AGENTS-1 a subagent is taken to know what its session was told", H, "\t\twho += \"/\" + b.Subagent\n", "\t\twho += \"\"\n", RULE)
m("AGENTS-1 a rule is told at every edit", H, "return slices.ContainsFunc(ids, func(id string) bool { return !told[id] })", "return len(ids) > 0", RULE)
m("AGENTS-1 an edit that met no rule is answered", H, "!newRules(st, m.run, a.ruleIDs) {", "!newRules(st, m.run, a.ruleIDs) && len(a.ruleIDs) > 0 {", RULE)
m("AGENTS-1 a compaction does not start the rules over", H, "\t\t\tclear(told)\n", "", RULE)
m("AGENTS-1 a prompt's brief starts the rules over", H, "l.Pattern == steer.ToolBrief && l.Slots.Fresh", "l.Pattern == steer.ToolBrief", RULE)
m("AGENTS-1 an edit that did not land is answered", H, "e.Kind == events.ActLanded && b.Call != nil", "(e.Kind == events.ActLanded || e.Kind == events.ActFailed) && b.Call != nil", RULE)
m("AGENTS-1 a project's rules are not looked for", "cmd/rashomon/mcp_tools.go", "(k == spec.Boundary || k == spec.ProtectPath) && engine.RuleTrust(sp.TrustOf(d.Source))\n\t}) {", "k == spec.Boundary && engine.RuleTrust(sp.TrustOf(d.Source))\n\t}) {", RULE)
OFF = "TestHookAgent_ThePersonsSwitchesHold"
m("AGENTS-1 the notes' switch does not hold here", H, "|| c.SteerOffUser() ||", "||", OFF)
m("AGENTS-1 a project's switch does not hold here", H, "|| len(c.SteerProjects) > 0 && c.SteerOffFor(baseline.Key(dir)) ||", "|| false && c.SteerOffFor(baseline.Key(dir)) ||", OFF)
m("AGENTS-1 a config that does not read is on", H, "return err != nil || c.SteerOffUser()", "return err == nil && c.SteerOffUser()", OFF)
m("AGENTS-1 a run nobody watches is told", H, "os.Getenv(\"CI\") != \"\" && !c.SteerHeadlessOn()", "os.Getenv(\"CI\") == \"never\" && !c.SteerHeadlessOn()", OFF)
m("AGENTS-1 the opt-in for one is not read", H, "os.Getenv(\"CI\") != \"\" && !c.SteerHeadlessOn()", "os.Getenv(\"CI\") != \"\"", OFF)
m("AGENTS-1 a paused install answers", H, "err != nil || pausedNow() {", "err != nil {", OFF)
m("AGENTS-1 the off arm is told", H, "\tif p.withheld {\n", "\tif false && p.withheld {\n", OFF)
BACK = "TestWatchAgents_DetachGivesBackWhatWasThere"
m("AGENTS-1 a file only an install made is left", W, "if bytes.Equal(left, a.bare()) {", "if false && bytes.Equal(left, a.bare()) {", BACK)
m("AGENTS-1 one agent's detach takes the others'", W, "if a, ok := agentNamed(n, home); ok && (name == n || name == agentAll) {", "if a, ok := agentNamed(n, home); ok {", BACK)
m("AGENTS-1 detach alone leaves the other agents'", W, "err != nil || one {\n", "err != nil || one || name == \"\" {\n", BACK)
m("AGENTS-1 status names no agent", "cmd/rashomon/verbs_status.go", "\tstatusAgents(stdout, installID)\n", "", BACK)
HERE = "TestWatchAgents_OnlyWhatIsHere"
m("AGENTS-1 an agent that is not here is installed for", W, "\tif !a.here() {\n", "\tif false && !a.here() {\n", HERE)
m("AGENTS-1 a folder two tools share is a sign of one", G, "filepath.Join(up, \"antigravity*\")", "up", HERE)
m("AGENTS-1 a name that is no agent's is taken", W, "!slices.Contains(known, name) {", "false && !slices.Contains(known, name) {", HERE)
m("AGENTS-1 a failed install leaves what it wrote", W, "\t\tw.done = append(w.done, undoStep{a.file,", "\t\t_ = append(w.done, undoStep{a.file,", "TestWatchAgents_AFailureUndoesTheRest")
FORCE = "TestDetachAgents_EditedForcedAndEveryInstall"
m("AGENTS-1 a file with none of ours is parsed", W, "\t\tif !a.holds(data) {\n", "\t\tif false && !a.holds(data) {\n", FORCE)
m("AGENTS-1 --force does not reach the other agents", W, "install.Spec{InstallID: id}, force)", "install.Spec{InstallID: id}, false)", FORCE)
m("AGENTS-1 --all takes this install's alone", W, "\t\tif all {\n\t\t\tids", "\t\tif false && all {\n\t\t\tids", FORCE)
m("AGENTS-1 an edited entry is taken out unasked", "internal/install/hookset/hookset.go", "if !force && s.edited(e, event) {", "if false && s.edited(e, event) {", "TestHookset_AnEditedEntryIsRefused")
PURGE = "TestPurge_TakesTheOtherAgentsEntriesToo"
m("AGENTS-1 purge leaves the other agents' entries", "cmd/rashomon/purge.go", "cmdDetachAgents([]string{", "cmdDetach([]string{", PURGE)
m("AGENTS-1 purge does not say which files it edits", "cmd/rashomon/purge.go", "range agentFilesOf(t.rec.InstallID) {", "range agentFilesOf(\"\") {", PURGE)
m("AGENTS-1 the screen does not say what is kept", W, "What is kept\n", "What is not kept\n", "TestWatchAgents_ThePersonAgreesFirst")
m("AGENTS-1 the usage screen names no --agent", "cmd/rashomon/usage_hooks.go", "  rashomon watch --agent <all|claude|codex|cursor|gemini>", "  rashomon watch --for <all|claude|codex|cursor|gemini>", "TestWatchAgents_ThePersonAgreesFirst")
m("AGENTS-1 codex: every tool runs the hook", "internal/hookio/codex/install.go", "patch := \"apply_patch\"", "patch := \"*\"", "TestCodexHook_ConfigIsWhatCodexReads")
m("AGENTS-1 cursor: every tool runs the hook", "internal/hookio/cursor/install.go", "\"^(Write|StrReplace|EditNotebook|Delete)$\"", "\"\"", "TestCursorHook_OnlyAnEditIsAnswered")
m("AGENTS-1 a pushed answer reads as before everything", "internal/gad/join/told.go", "channel == \"mcp\" || channel == \"agent_hook\"", "channel == \"mcp\"", "TestTold_AToolsAnswerHasNoSeqOfItsOwn")
m("AGENTS-1 a pushed line is a tool call's", "internal/steer/exposure.go", "\tif e.Pushed {\n", "\tif false && e.Pushed {\n", "TestNewExposure_IsDeliveredOrWithheldAndHoldsNoText")
