# DAY0-1: the first day of an install. The rashomon MCP server is listed for
# each other agent watch installs for and taken out by detach
# (internal/install/hookset/mcp*.go, toml.go, cmd/rashomon/watch_agents.go);
# watch names the first index of the repository, and --index builds it, from the
# source where no pgraph has synced it (watch_index.go, graph.go, graph_sync.go);
# and a turn that edits a file in a session whose start no hook saw is told what
# the record holds of it at its Stop (verify/uncovered.go, recap/unrecorded.go).
# Each break below undoes one of those.
W = "cmd/rashomon/watch_agents.go"
X = "cmd/rashomon/watch_index.go"
M = "internal/install/hookset/mcp.go"
SERVED = "TestWatchAgents_TheMCPServerComesAndGoesWithTheHooks"
HINT = "TestDAY0_WithoutTheFlagOneLineIsPrintedAndNothingWritten"
FLAG = "TestDAY0_TheFlagIndexesTheRepositoryFromItsSource"
KEPT = "TestGraphIndexSource_IsAskedForAndIsKeptUp"
EVERY = "TestStopHonest_AnEditWithNoRunIsSaidAtEveryStop"
NOT = "TestStopHonest_WhatTheUnseenStartDoesNotSay"
m("DAY0-1 a missing server is no change", W, "\tchanges = changes || lists\n", "\t_ = lists\n", SERVED)
m("DAY0-1 detach leaves the server", W, "\tif !a.holds(left) && bytes.Contains(servers", "\tif false && bytes.Contains(servers", SERVED)
m("DAY0-1 the hint names the sync's index for a repository with none", X, "\tif !index.WantsTool(root, units) {\n", "\tif true || !index.WantsTool(root, units) {\n", HINT)
m("DAY0-1 a synced Go module is offered its source", "internal/graph/index/memory.go", "return ok && !p.ToolRan(root)", "return ok && (true || !p.ToolRan(root))", HINT)
m("DAY0-1 the hint does not name the root from below it", X, "\tif !sameDir(root, cwd) {\n", "\tif false && !sameDir(root, cwd) {\n", HINT)
m("DAY0-1 an indexed repository is told to index", X, "\tcase !now && (!ok || at != \"\"):\n", "\tcase !now && !ok:\n", FLAG)
m("DAY0-1 --index asks for a sync", X, "graphIndex([]string{flagSource, root}, stdout)", "graphIndex([]string{root}, stdout)", FLAG)
m("DAY0-1 the hook asks a source index for a sync", X, "\tif index.FromSource(h) {\n\t\treturn", "\tif false && index.FromSource(h) {\n\t\treturn", KEPT)
m("DAY0-1 --source is not read", "cmd/rashomon/graph.go", "\tif source {\n\t\tbuild = ", "\tif false && source {\n\t\tbuild = ", KEPT)
m("DAY0-1 a source index does not say so", X, "\tif !index.FromSource(h) {\n", "\tif true || !index.FromSource(h) {\n", KEPT)
m("DAY0-1 a session whose start no hook saw is told nothing", "internal/verify/uncovered.go", "\tif v.Snap.Recording == Complete || ", "\tif true || v.Snap.Recording == Complete || ", EVERY)
m("DAY0-1 a turn that edited nothing is told of a run", "internal/verify/uncovered.go", " || v.Turn.FilesEdited() == 0 ||", " ||", NOT)
m("DAY0-1 a failed run is told as none", "internal/recap/unrecorded.go", "g, run = &t.gates[i], \" pass recorded\"", "g = &t.gates[i]", NOT)
m("DAY0-1 the notice drops the turn's facts", "internal/recap/endline.go", " && unrecorded(p.View, false, 0) == \"\":\n", ":\n", EVERY)
