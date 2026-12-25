# Wave X-C, review 3: what a wrapped run, a staged commit, a shared page, the MCP
# server, the trust screen and three readers said that was not so. Each row
# undoes one of the fixes.
S, K, SG = "internal/wrap/script.go", "internal/wrap/mask.go", "internal/wrap/staged.go"
W, C = "cmd/rashomon/wrap.go", "cmd/rashomon/wrap_commit.go"

# H1, M5 and L5: the seal and the gates are the script's to keep, to the end.
m("W10C end reports from a state nobody sealed", W,
  "\tif err := r.CheckSeal(seal); err != nil {\n\t\treturn fmt.Errorf(\"nothing is reported",
  "\tif err := r.CheckSeal(seal); false && err != nil {\n\t\treturn fmt.Errorf(\"nothing is reported",
  "TestWrap_ARewrittenStateIsNotReported")
m("W10C a script that asks for no seal is given one", W, "\tif seal {\n\t\tline +=", "\tif true {\n\t\tline +=",
  "TestWrap_AnOlderScriptIsGivenTheFolderAlone")
m("W10C a folder where a gate writes keeps it from running", S, "\"rm -rf \" + out", "\"rm -f \" + out",
  "TestGates_WriteThroughNothingPlanted")
m("W10C a gate runs over files that were not cleared", S, "exit + \" && {\\n\"", "exit + \"; {\\n\"",
  "TestGates_FilesThatCannotBeClearedAreNoVerdict")

# M2: a spec that is not what was trusted, and rules nobody read.
EDITED = "TestWrapPreCommit_AnEditedSpecIsNotNoRuleBroken"
m("W10C an edited spec passes the hook", C, "path != \"\" && len(rep.Changes) > 0 {", "path != \"\" && len(rep.Changes) < 0 {", EDITED)
m("W10C a removed spec was not edited", C, "\t\tif err != nil {\n\t\t\treturn path\n", "\t\tif err != nil {\n\t\t\treturn \"\"\n", EDITED)
m("W10C a commit of nothing is stopped by an edited spec", C, "path != \"\" && len(rep.Changes) > 0 {", "path != \"\" {", EDITED)
m("W10C rules nobody read are rules kept", C, "notJudged); some {", "notJudged); false && some {",
  "TestWrapPreCommit_ASpecNobodyTrustedIsNotNoRuleBroken")

# L4 and L9.
m("W10C a cluster's password is kept", K, "\tif s.prog == \"curl\" {\n", "\tif false {\n", "TestMaskWords_ShortFlagsOfKnownPrograms")
m("W10C a letter in another flag's value is a flag", K, "strings.IndexAny(word[1:], curlValued) + 1", "strings.IndexAny(word[1:], \"uU\") + 1",
  "TestMaskWords_ShortFlagsOfKnownPrograms")
m("W10C a link in a binary file's place was not read", SG, "\t\tif !code[c][1] {\n", "\t\tif false {\n", "TestStaged_ALinkInABinaryFilesPlaceIsRead")

# M1: a page names every path a command did.
m("W10C a bare space joins two paths", "internal/ui/pagetext/pagetext.go",
  "regexp.MustCompile(quote + root + name", "regexp.MustCompile(lead + root + name", "TestFillTakesNoSecondPathForAName")
m("W10C a bare space joins two Windows paths", "internal/ui/pagetext/pagetext.go",
  "regexp.MustCompile(quote + drive", "regexp.MustCompile(driveLead + drive", "TestFillTakesNoSecondPathForAName")

# M3 and M4: the MCP server answers for the project served.
T = "cmd/rashomon/mcp_tools.go"
m("W10C an index above the project is read", T, "\tcase !m.pushed && !m.serves(", "\tcase false && !m.serves(",
  "TestMCP_AnIndexAboveTheProjectServedIsNotRead")
m("W10C a directory spelled as the one served is not checked", T, "ok = err == nil && m.serves(abs)",
  "ok = err == nil && (filepath.Base(dir) == filepath.Base(m.dir) || m.serves(abs))", "TestMCP_ADirectorySpelledAsTheOneServedIsChecked")
m("W10C the server's directory moves with the process", "cmd/rashomon/mcp.go", "err == nil {\n\t\tdir = abs\n", "err == nil {\n\t\t_ = abs\n",
  "TestMCP_ADirectoryIsGivenBackResolved")
m("W10C a file spelled through a link is not found", "cmd/rashomon/mcp_impact.go", "p, root = realDir(p), baseline.Resolve(root)",
  "root = baseline.Resolve(root)", "TestMCP_AFileSpelledThroughALinkToTheProjectIsFound")

# M6, L1 and L8: the readers.
R = "internal/trace/claudecode/claudecode.go"
DRIFT = "TestWaveXC_ADriftedMessageIsCounted"
m("W10C the agent's drifted message is not counted", R,
  "\tlist, ok := trace.List[block](l.Message.Content)\n\tif !ok {\n\t\trd.cut++\n", "\tlist, ok := trace.List[block](l.Message.Content)\n\tif !ok {\n", DRIFT)
m("W10C the person's drifted message is not counted", R,
  "\tblocks, ok := rd.blocks(c)\n\tif !ok {\n\t\trd.cut++\n", "\tblocks, ok := rd.blocks(c)\n\tif !ok {\n", DRIFT)
m("W10C a flag that does not read is a false one", R, "unread: v != \"true\" && v != \"false\" && v != \"null\"}", "unread: false}", DRIFT)
m("W10C a record is counted twice", R, "\t\trd.cut = min(rd.cut, was+1)\n", "\t\t_ = was\n", DRIFT)
D = "internal/directive/typed.go"
m("W10C a line lost at a boundary is not said", D, "k.torn = p.unread > before", "k.torn = p.unread < before && false",
  "TestW10_AChainCutAtALostLineIsPartial")
m("W10C a line lost before the first typed leaves the intent known", D, "ok && (e.lost == 0 || first.Line < e.lost) {", "ok {",
  "TestReadAt_TheIntentAfterALineLostAtABoundary")
m("W10C a reason starts at the last sign", "internal/trace/codex/judge.go", "command != \"\" && at >= 0 {", "false && at >= 0 {",
  "TestCodexTrace_AReasonThatHoldsTheSignIsReadWhole")

# L2 and L7: what a person reads before they trust, and in a plan's note.
m("W10C the trust screen hides what a rule leaves out", "cmd/rashomon/spec.go", "\tlist(\"exclude_paths\", r.ExcludePaths)\n", "",
  "TestSpec_TheTrustScreenShowsWhatARuleLeavesOut")
m("W10C a plan's note is reordered by a rule's id", "cmd/rashomon/plan.go", "return \"decision \" + shown(planWord(r.ID))",
  "return \"decision \" + planWord(r.ID)", "TestPlanFactText_ReordersNothing")
