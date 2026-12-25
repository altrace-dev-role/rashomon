# W11 (Wave XI audit 1): the X-Ray, the miner and diagnose read every agent's
# sessions, and a figure of theirs was quietly wrong where a repository is inside
# another, a directory is spelled two ways, a command had not ended, a session
# began below its checkout, a file was read in two parts, or a fork repeated its
# parent. One break for each rule that holds one of those.
D, PR, H = "internal/xray/discover.go", "internal/xray/project.go", "internal/xray/hotspots.go"
MI, SE = "internal/xray/mistakes.go", "internal/xray/session.go"
MT, LM = "internal/learn/mine_tail.go", "cmd/rashomon/learn_mine.go"
EP, GE = "internal/episode/session.go", "internal/trace/gemini/gemini.go"
OTHER = "TestDiscover_APathInAnotherCheckoutDecides"
AROUND = "TestDiscover_TheRepositoryAroundTheRootIsNoOtherProject"
TWIN = "TestDiscover_AFolderTwoDirectoriesShareIsReadForItsPaths"
LINK = "TestDiscover_ACwdThroughALinkIsRoots"
UNREAD = "TestDiscover_AFileItCannotReadToTellIsCounted"
ASKED = "TestDiscover_AsksOnlyForWhatTheQueryDoes"
FORK = "TestAForkedSessionsMistakesAreCountedOnce"
EDITS = "TestAForkedSessionsEditsAreCountedOnce"
RUNS = "TestDetect_ARunningCommandHasNotPassed"
MARK = "TestMine_AnAnswerPastTheMarkIsOfTheCallBeforeIt"
LONG = "TestMine_ALineLongerThanAChunkIsRead"

# Whose session it is (H1, H2, M4).
m("W11 a repository inside this one is this one", PR,
  "\t\tif baseline.IsCheckout(dir) {\n", "\t\tif false && baseline.IsCheckout(dir) {\n", OTHER)
m("W11 the first root a path is under is its own", PR,
  "len(r) > len(root) && under(path, r)", "root == \"\" && under(path, r)", OTHER)
m("W11 a path is read with its dots", PR,
  "\tpath = filepath.Clean(path)\n\troot := \"\"\n", "\troot := \"\"\n", OTHER)
m("W11 a path in another project says nothing", D,
  "!own && pr.elsewhere(p); theirs {", "!own && false && pr.elsewhere(p); theirs {", OTHER)
m("W11 a path in no checkout is another project's", PR,
  "\tif !baseline.IsCheckout(repo) {\n", "\tif false && !baseline.IsCheckout(repo) {\n", OTHER)
m("W11 the repository around the root is another project", PR,
  "pr.repos = append(pr.repos, k)", "pr.repos = append(pr.repos, r)", AROUND)
m("W11 a home folder kept in git is a project", PR,
  "return baseline.WideRoot(repo, baseline.Resolve(pr.home)) == \"\" && ", "return (true || baseline.WideRoot(repo, baseline.Resolve(pr.home)) == \"\") && ", AROUND)
m("W11 a folder two directories share is each one's", D,
  "theirs = own && pr.namesake(f, p) ||", "theirs = own && false && pr.namesake(f, p) ||", TWIN)
m("W11 a directory spelled through a link is another", PR,
  "root := pr.at(baseline.Resolve(path))", "root := pr.at(path)", LINK)
m("W11 a session's root is not spelled as its paths are", PR,
  "\treturn Spelled(path, root)\n", "\treturn root\n", LINK)
m("W11 a Claude Code session's root is not spelled as its paths are", LM,
  "\t\treturn xray.Spelled(cwd, root), nil\n", "\t\treturn root, nil\n", "TestLearnMine_ASessionThroughALinkIsMinedFromItsRoot")
m("W11 the project is looked for by its resolved name alone", LM,
  "\treturn root, xray.Spelled(cwd, root), nil\n", "\treturn root, root, nil\n", "TestLearnMine_ASessionThroughALinkIsMinedFromItsRoot")

# What was left out is counted, and not opened first (M3, L1, L2).
m("W11 a file is opened before its time is looked at", D,
  "\t\t\tif q.stale(p) {\n", "\t\t\tif false && q.stale(p) {\n", UNREAD)
m("W11 a file that could not be read is another project's", D,
  "\t\t\tout.Unread++\n", "\t\t\tout.Others++\n", UNREAD)
m("W11 other projects' sessions are not counted", LM,
  "m.others+found.Others, ", "m.others+0*found.Others, ", "TestLearnMine_AgentReadsWhoseSessionsAreAskedFor")
m("W11 an agent nobody asked for is looked at", D,
  "if q.Skip != nil && q.Skip(r.Agent) {", "if false && q.Skip != nil && q.Skip(r.Agent) {", ASKED)

# A command that had not ended (H3).
m("W11 a running command passed", EP,
  "!a.result.Failed && !a.result.Running }", "!a.result.Failed }", RUNS)
m("W11 the first answer stands though the command ran on", EP,
  "(s.acts[j].result == nil || s.acts[j].result.Running) {", "s.acts[j].result == nil {", RUNS)
m("W11 the last answer stands though the command had ended", EP,
  "(s.acts[j].result == nil || s.acts[j].result.Running) {", "(true || s.acts[j].result.Running) {", RUNS)
m("W11 Codex's running command is not said to run", "internal/trace/codex/codex.go",
  "Running: v.Running, ", "", "TestCodexTrace_AnAnswerSaysItsCommandStillRuns")
m("W11 Antigravity's running command is not said to run", GE,
  "\t\tr.Running = true\n", "", "TestGeminiTrace_JudgesAnAnswer")
m("W11 a test left running passed", "internal/ui/graphview/view.go",
  "!out[i].Failed && !s.Result.Running\n", "!out[i].Failed\n", "TestOnlyAPassingTestRunCountsAsAPassedTest")
m("W11 a check left running bears out a claim", "internal/diagnose/checks.go",
  "|| c.refused || c.running:", "|| c.refused:", "TestACheckLeftRunningHasShownNothing")
m("W11 a check left running pays the gate", "internal/diagnose/preview.go",
  "&& !c.running && !c.failed", "&& !c.failed", "TestACheckLeftRunningHasShownNothing")

# Where a path is read from (H4, M7).
m("W11 the miner reads the root off the steps", "internal/learn/mine.go",
  "episode.Options{Root: src.Root, ", "episode.Options{Root: src.Root[:0], ", "TestMine_ASessionBegunBelowRootIsScopedFromRoot")
m("W11 another agent's session is mined from no root", LM,
  "Root: f.Root, Read:", "Read:", "TestLearnMine_ASessionThroughALinkIsMinedFromItsRoot")
m("W11 the X-Ray's root is where the session began", SE,
  "Agent: file.Reader.Agent, Root: file.Root}", "Agent: file.Reader.Agent}", LINK)
m("W11 Antigravity's command says nothing of its directory", GE,
  "\t\t\ts.Cwd = Dir(tc.Args)\n", "\t\t\t_ = Dir(tc.Args)\n", "TestGeminiTrace_ACommandCarriesItsDirectory")

# A transcript read in parts (M1, M2).
m("W11 what is past the mark is read by itself", MT,
  "io.MultiReader(bytes.NewReader(before), rest)", "io.MultiReader(bytes.NewReader(before[:0]), rest)", MARK)
m("W11 a prompt read before is not read for its author", MT,
  "&& steps[pre].Origin == old[pre].Origin {", "{", "TestMine_APromptPartedFromWhoTypedItIsKept")
m("W11 a line longer than a chunk is still being written", MT,
  "t.end = t.lineEnd(t.at + int64(got)); t.end < 0 {", "t.end = t.lineEnd(t.at + int64(got)); true {", LONG)
m("W11 the budget cuts a line", MT,
  "\tbetween := t.at == t.end\n", "\tbetween := true\n", LONG)
m("W11 a line of the look-back is counted again", MT,
  "max(skipped-known, 0)", "max(skipped-0*known, 0)", "TestMine_ALineBeforeTheMarkIsCountedOnce")

# What is counted, once (M5, M6, L3).
m("W11 a file of no readable line is read", "internal/xray/model.go",
  "\t\tunread += res[i].Skipped // before the steps: a file can hold no line that reads\n\t\tif len(res[i].Steps) == 0 {\n\t\t\tcontinue\n\t\t}\n",
  "\t\tif len(res[i].Steps) == 0 {\n\t\t\tcontinue\n\t\t}\n\t\tunread += res[i].Skipped\n", "TestATranscriptOfNoReadableLineIsCounted")
m("W11 a fork's mistakes are made again", MI,
  "if had && !e.At.IsZero() && ss[at.session].Path != ss[i].Path {", "if false && had && !e.At.IsZero() && ss[at.session].Path != ss[i].Path {", FORK)
m("W11 two mistakes with no stamp are one", MI,
  "if had && !e.At.IsZero() && ss", "if had && ss", FORK)
m("W11 two mistakes of one file are one", MI,
  "&& ss[at.session].Path != ss[i].Path {", "{", FORK)
m("W11 a fix only the fork shows is lost", MI,
  "\t\t\t\t\tfirst.Resolution = e.Resolution\n", "\t\t\t\t\t_ = e.Resolution\n", FORK)
m("W11 a fork's edits are made again", H,
  "if had && !st.At.IsZero() && first != s.Path {", "if false && had && !st.At.IsZero() && first != s.Path {", EDITS)
m("W11 two edits with no stamp are one", H,
  "if had && !st.At.IsZero() && first", "if had && first", EDITS)
m("W11 two edits of one file are one", H,
  "&& first != s.Path {", "&& (true || first != s.Path) {", EDITS)
m("W11 the strip leaves out a colour that happened", "internal/xray/card.go",
  "\t\tred = min(max(red, 1), cells-1)\n", "", "TestTheStripShowsBothColoursWhereBothHappened")

# What a call says (M8, L4, L5, L7, L8).
CC = "internal/trace/claudecode/content.go"
m("W11 the plan's key is matched by its case", "internal/hookio/plan.go",
  "jsonscan.NewFoldKeySet(\"plan\")", "jsonscan.NewKeySet(\"plan\")", "TestPlanText_TheKeysString")
m("W11 a decode in the hook's own package is allowed", "internal/hookio/plan.go",
  "\tvar at [1]jsonscan.Span\n", "\tvar at [1]jsonscan.Span\n\tif json.Unmarshal(toolInput, new(struct{})) != nil {\n\t\treturn nil, false\n\t}\n", "TestRES5_PayloadScannedOnce")
m("W11 an external tool's input is read for a file", CC,
  "\tif c.Class == trace.ActExternal || ", "\tif false && c.Class == trace.ActExternal || ", "TestReadContent_Calls")
m("W11 a change is made to no file", CC,
  "\tif path == \"\" {\n\t\treturn\n\t}\n\tc.Paths", "\tif false && path == \"\" {\n\t\treturn\n\t}\n\tc.Paths", "TestReadContent_Calls")
m("W11 one drifted argument loses a Claude Code call", CC,
  "!trace.Lenient(c.Input, &in)", "json.Unmarshal(c.Input, &in) != nil", "TestReadContent_Calls")
m("W11 one drifted argument loses a Codex call", "internal/trace/codex/call.go",
  "!trace.Lenient(c.Input, &in)", "json.Unmarshal(c.Input, &in) != nil", "TestCodexTrace_CallsAndTheirContent")
m("W11 one drifted argument loses a Cursor call", "internal/trace/cursor/call.go",
  "!trace.Lenient(c.Input, &in)", "!trace.Lenient(c.Input, &in) || strings.Contains(string(c.Input), \":7,\")", "TestCursorTrace_CallsAndTheirContent")
m("W11 a file edit's changes are lost", "internal/hookio/cursor/cursor.go",
  "trace.List[edit](in.Edits)", "trace.List[edit](in.Edits[:0])", "TestCursorHook_EditsAreReadToABound")
m("W11 a drifted list of edits loses the hook's event", "internal/hookio/cursor/cursor.go",
  "\tif event, err = payload.EventName(event, in.Event); err != nil {\n",
  "\tif len(in.Edits) > 0 && json.Unmarshal(in.Edits, new([]edit)) != nil {\n\t\treturn events.Event{}, false, payload.ErrHook\n\t}\n\tif event, err = payload.EventName(event, in.Event); err != nil {\n",
  "TestCursorHook_EditsAreReadToABound")
m("W11 a task's output and its stop are no command's", "internal/trace/claudecode/claudecode.go",
  ", \"TaskOutput\", \"TaskStop\":", ":", "TestActClass_EveryBuiltInTool")
