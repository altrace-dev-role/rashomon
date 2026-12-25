# MCP-1: `rashomon mcp` answers four read-only tools over stdin and stdout,
# says what each answer could not see, and leaves one exposure line a call.
# Each row drops one of the guards that keep an answer from reading as more
# than it is, or a line from holding or claiming more than it may.
S = "cmd/rashomon/mcp.go"
T = "cmd/rashomon/mcp_tools.go"
I = "cmd/rashomon/mcp_impact.go"
E = "cmd/rashomon/mcp_exposure.go"
SHAKE = "TestMCP_TheHandshakeAnswersAVersionTheServerSpeaks"
MODERN = "TestMCP_ARequestThatNamesItsVersionNeedsNoHandshake"
BAD = "TestMCP_ABadMessageIsAnsweredAndTheServerGoesOn"
MEETS = "TestMCP_ConflictsNamesEachRuleAPlanMeets"
UNREAD = "TestMCP_ConflictsSaysWhatItDidNotRead"
WHO = "TestMCP_ImpactNamesWhoCallsAndImports"
NOTREAD = "TestMCP_ImpactNeverSaysNoneOfCallsItDidNotRead"
BEHIND = "TestMCP_ImpactSaysWhenTheIndexIsBehind"
LINE = "TestMCP_EachCallLeavesOneExposureLine"
NONE = "TestMCP_NoStoreAndAPauseRecordNothing"
OFF = "TestMCP_TheOffArmGetsNoAnswer"
LOG = "TestMCP_OnlyTheSteerLogShowsAnExposure"
m("MCP-1 an unknown handshake version is echoed", S,
  "\t\tif slices.Contains(mcpLegacyVersions(), p.ProtocolVersion) {\n", "\t\tif len(mcpLegacyVersions()) > 0 {\n", SHAKE)
IMPORTS["MCP-1 an unknown handshake version is echoed"] = (S, "\t\"slices\"\n", "")
m("MCP-1 a named version is not read", S, "\tif !modern {\n", "\tif true || !modern {\n", MODERN)
m("MCP-1 an unsupported version is served", S, "\tif v != mcpModern {\n", "\tif v == \"\" {\n", MODERN)
m("MCP-1 undeclared capabilities are served", S, "\tif len(caps) == 0 || caps[0] != '{' {\n", "\tif false {\n", MODERN)
m("MCP-1 a notification is answered", S, "\tcase len(id) == 0:\n\t\treturn nil\n", "", SHAKE)
m("MCP-1 a null id is taken", S, "\tif len(id) > 0 && id[0] != '\"' &&", "\tif len(id) > 0 && id[0] != 'n' && id[0] != '\"' &&", BAD)
m("MCP-1 an oversized line is held", S, "len(line)+len(part) > mcpMaxMessage; over {", "len(line)+len(part) > 8*mcpMaxMessage; over {", BAD)
m("MCP-1 an unknown argument is dropped", T, "\tdec.DisallowUnknownFields()\n", "", "TestMCP_ABadArgumentIsToldToTheAgent")
m("MCP-1 a plan that names nothing is a clean answer", T,
  "\tif len(n.Diff.Files)+len(n.Diff.Touched)+len(n.Planned) == 0 {\n", "\tif false {\n", MEETS)
m("MCP-1 no rule read is a clean answer", T, "\tcase rules > 0:\n", "\tcase rules >= 0:\n", UNREAD)
m("MCP-1 an untrusted spec's rules are not said", T, "; withheld > 0 {", "; false && withheld > 0 {", UNREAD)
m("MCP-1 the plan check hides a held row", T, "\tif n.Held > 0 {\n", "\tif false {\n", "TestMCP_ARowNobodyTrustedIsCounted")
m("MCP-1 the brief hides a held row", T, "n := len(ib.Held) + len(ib.Changed); n > 0 {", "n := len(ib.Held) + len(ib.Changed); n < 0 {", "TestMCP_ARowNobodyTrustedIsCounted")
m("MCP-1 a refused spec file is not said", T, "\tif sp != nil && len(sp.Errors) > 0 {\n", "\tif false {\n", UNREAD)
m("MCP-1 a path that is not here is not said", "cmd/rashomon/plan.go", "\t\t\tn.Unread = append(n.Unread, p)\n", "", UNREAD)
m("MCP-1 the plan's cut tail is not said", T, "named > intent.MaxPaths || ", "named < 0 || ", UNREAD)
m("MCP-1 the brief says nothing of an empty index answer", T,
  "\t\ttext += \"\\n\\nthe repository index holds nothing for that task\"\n", "", "TestMCP_BriefIsTheVerbsAndWritesNothing")
m("MCP-1 a file's own callers are listed", I,
  "_, in := slices.BinarySearch(files, v.fileOf(id)); return !in }", "return len(files) > 0 }", WHO)
m("MCP-1 a possible caller is a certain one", I, "v.sources(syms, graph.MayCall,", "v.sources(syms, graph.Calls,", WHO)
m("MCP-1 calls nobody read are none", I, "\tif len(sure) == 0 && len(gaps) > 0 {\n", "\tif false {\n", NOTREAD)
m("MCP-1 the files not read for calls are not named", I, "\tfor _, gap := range gaps {\n", "\tfor _, gap := range gaps[:0] {\n", NOTREAD)
m("MCP-1 a file read for calls is a gap", "internal/graph/engine/impactcover.go",
  "\t\tgaps, _ := c.gaps(need{l, graph.Calls})\n", "\t\tgaps, _ := c.gaps(need{l, graph.Imports})\n", WHO)
m("MCP-1 HEAD past the index is not said", I, "head != noCommit && head != commit {", "head == commit {", BEHIND)
m("MCP-1 a changed file is not said", I,
  "graph.ContentDigest(now) != n.Attrs[\"digest\"]:", "graph.ContentDigest(now) == \"\":", BEHIND)
m("MCP-1 the off arm is answered", E, "\t\ta.text, a.isErr = mcpArmOffText, true\n", "", OFF)
m("MCP-1 a paused machine records", E, "\tif !pausedNow() {\n", "\tif true {\n", NONE)
m("MCP-1 a client's own words are kept", E, "\t\t\tb[i] = '_'\n", "\t\t\tb[i] = c\n", LINE)
m("MCP-1 the rules an answer named are not kept", E, "\tif ids = slices.Compact(ids); len(ids) > 0 {\n", "\tif false {\n", LINE)
m("MCP-1 the session readers meet a server's run", "internal/store/read.go",
  "\treturn slices.DeleteFunc(names, IsServerRun), err\n", "\treturn names, err\n", "TestServerRun_IsASessionToNobody")
IMPORTS["MCP-1 the session readers meet a server's run"] = ("internal/store/read.go", "\t\"slices\"\n", "")
m("MCP-1 a name that starts like a server's run is one", "internal/store/serverrun.go",
  "ok && len(id) == 32 && ", "ok && ", "TestServerRun_IsASessionToNobody")
m("MCP-1 an evicted server run is a session", "internal/report/gather/gather.go",
  "!seen[dir] && !store.IsServerRun(dir) {", "!seen[dir] {", "TestRunNames_AnEvictedServerRunIsNoSession")
m("MCP-1 a withheld answer counts as given", "internal/steer/exposure.go",
  "\tif e.Withheld {\n", "\tif false {\n", "TestNewExposure_IsDeliveredOrWithheldAndHoldsNoText")
m("MCP-1 the steer log leaves the server's runs out", "cmd/rashomon/verbs_steer.go",
  "readSteerRows(stdout, allRuns)", "readSteerRows(stdout, (*store.Store).Runs)", LOG)
