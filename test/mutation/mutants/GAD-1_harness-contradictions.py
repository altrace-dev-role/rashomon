# GAD-1 (sprint lane 6): the contradiction-first G, A and D engine
# (internal/gad), the observer that watches a run from outside the agent
# (internal/wrap), and the Codex, Cursor and Antigravity adapters. Each row
# takes out one thing the engine must not get wrong quietly: whose fault a
# broken rule is, what was not seen, and what an answer to a hook permits. Most
# would still give a report that reads well, so a row here is the only sign.
GAD = "internal/gad/"
m("GAD-1 a line given at a break's earliest seq is told before it", GAD + "judge.go",
  "case o.Since != 0 && e.Seq >= o.Since:", "case o.Since != 0 && e.Seq > o.Since:",
  "TestJudge_ABreakWithNoExactTime")
m("GAD-1 a line given at the break's own seq is told before it", GAD + "judge.go",
  "case e.Seq >= o.Seq:", "case e.Seq > o.Seq:",
  "TestJudge_BucketAndCause")
m("GAD-1 a hold from a partial reading is a hold", GAD + "judge.go",
  "case o.Verdict == Held && !o.Partial:", "case o.Verdict == Held:",
  "TestJudge_BucketAndCause")
m("GAD-1 a context cut after the break excuses it", GAD + "judge.go",
  "if l, ok := j.lost(e); ok && l.Seq < o.Seq {", "if l, ok := j.lost(e); ok {",
  "TestJudge_BucketAndCause")
m("GAD-1 a list of acts with gaps shows what was not done", GAD + "judge.go",
  "if j.s.ActsCut {", "if false {",
  "TestJudge_Used")
m("GAD-1 a row too weak to stop an agent is made a check", GAD + "group.go",
  "if !f.G.Tier.Checkable() {", "if false {",
  "TestJudge_BucketAndCause")
m("GAD-1 a line in an unknown order asks for nothing", GAD + "group.go",
  "case CauseLate, CauseUnordered:", "case CauseLate:",
  "TestJudge_ABreakWithNoExactTime")
m("GAD-1 what was withheld on purpose is listed among the rest", GAD + "group.go",
  "last(a.ByDesign, b.ByDesign), ", "",
  "TestJudge_ContradictionsFirst")
m("GAD-1 a line is placed by another recorder's count", GAD + "join/told.go",
  "e.Seq = seqAt(h.AtUnixMS)", "_ = seqAt(h.AtUnixMS)",
  "TestTold_PlacedByTime")
m("GAD-1 a line with no place is told before every break", GAD + "judge.go",
  "case e.Unordered:", "case false:",
  "TestJudge_ALineWithNoPlace")
m("GAD-1 the acts after a line with no place show it was used", GAD + "judge.go",
  "e.State != Delivered || e.Unordered {", "e.State != Delivered {",
  "TestJudge_ALineWithNoPlace")
m("GAD-1 a line with no place is printed at seq 0", GAD + "text.go",
  "if a.Unordered {", "if false {",
  "TestText_ALineWithNoPlace")
m("GAD-1 a tool's answer is given before everything", GAD + "join/told.go",
  "case unplaced(h.Channel):", "case false && unplaced(h.Channel):",
  "TestTold_AToolsAnswerHasNoSeqOfItsOwn")
m("GAD-1 the rules a tool's answer named were never told", GAD + "join/told.go",
  'slot[[]string](h, "rule_ids")', 'slot[[]string](h, "rules")',
  "TestTold_WhereALineNamesARow")
m("GAD-1 a lesson given again after a compaction is no lesson", GAD + "join/told.go",
  "strings.Cut(h.Key, againMark)", 'strings.Cut(h.Key, "\\x00")',
  "TestTold_WhereALineNamesARow")
m("GAD-1 a knowledge row nobody approved is ground truth", GAD + "join/graph.go",
  "ok && r.Status == knowledge.StatusApproved {", "ok {",
  "TestGraph_KnowledgeRows")
m("GAD-1 a name two rows share is the first one's", GAD + "join/graph.go",
  "\t\trow = \"\"\n", "\t\trow = have\n",
  "TestGraph_ANameTwoRowsShareIsNeither")
m("GAD-1 a compaction reported three times is lost to twice", GAD + "join/stream.go",
  "e.Form == events.Clear || payload.Counts(e) {", "e.Form == events.Clear || e.Form == events.Compact && b.Phase != payload.PhaseBefore {",
  "TestStream_OneCompactionIsOneLoss")
m("GAD-1 what an agent was given is printed as what the graph knew", GAD + "text.go",
  "p.line(\"     %s  %s\", KindA, s)", "p.line(\"     %s  %s\", KindG, s)",
  "TestText_EachLineSaysWhichRecordItIsOf")
m("GAD-1 every report of a compaction counts", "internal/events/payload/payload.go",
  "return err == nil && b.Phase == PhaseOnce", "return err == nil || b.Phase == PhaseOnce",
  "TestPayload_CountsACompactionOnce")
READERS = "internal/trace/readers/readers.go"
m("GAD-1 readers: an agent's sessions are looked for nowhere", READERS,
  "Roots: under(\".codex/sessions\")", "Roots: under()",
  "TestReaders_TwoAgentsInOneHome")
m("GAD-1 readers: a session is read without what its calls ran", READERS,
  "Read: claudecode.ReadContent", "Read: claudecode.Read",
  "TestReaders_TwoAgentsInOneHome")
m("GAD-1 readers: a second copy of a session is a session", READERS,
  "logs/transcript_full.jsonl\"", "logs/transcript*.jsonl\"",
  "TestReaders_ASessionIsListedOnce")
m("GAD-1 readers: sessions that could not be looked for are none", READERS,
  "errs = append(errs, err)", "_ = err",
  "TestReaders_AFolderThatDoesNotOpenIsSaid")
HOOKSET = "internal/install/hookset/"
m("GAD-1 a removal takes another install's hooks", HOOKSET + "hookset.go",
  "if s.Owner(e, event) != spec.InstallID || spec.InstallID == \"\" {", "if s.Owner(e, event) == \"\" {",
  "TestHookset_ApplyRefreshesAndCollapses")
m("GAD-1 a hook the person edited is overwritten", HOOKSET + "hookset.go",
  "e, err := s.Entry(event, command)\n\treturn err != nil || !same(e, entry)", "_, err := s.Entry(event, command)\n\treturn err != nil",
  "TestHookset_AnEditedEntryIsRefused")
m("GAD-1 a file that changed under an install is not read again", HOOKSET + "hookset.go",
  "|| try == updateTries {", "|| try > 0 {",
  "TestHookset_UpdateWritesOnlyAChange")
CODEX, CURSOR, GEMINI = "internal/hookio/codex/", "internal/hookio/cursor/", "internal/hookio/gemini/"
m("GAD-1 codex: a hook with nothing to say prints an answer", CODEX + "reply.go",
  "case ask == payload.AskNothing:\n\t\treturn nil, nil\n", "case ask == payload.AskNothing:\n\t\treturn []byte(\"{}\"), nil\n",
  "TestCodexHook_RendersOnlyWhatTheEventCarries")
m("GAD-1 codex: a command's own output says how it ended", CODEX + "codex.go",
  "if c.Class != trace.ActEdit {", "if false {",
  "TestCodexHook_ALandedCallHasNoVerdict")
m("GAD-1 codex: the hook before a compaction says it is over", CODEX + "codex.go",
  "b.Phase, b.Reason = payload.PhaseBefore, in.Trigger", "b.Phase, b.Reason = payload.PhaseAfter, in.Trigger",
  "TestCodexHook_DecodesEachPayload")
m("GAD-1 cursor: a hook that can stop an act answers with nothing to say", CURSOR + "reply.go",
  "if gates(event) {", "if false {",
  "TestCursorHook_RendersOnlyWhatTheEventCarries")
m("GAD-1 cursor: a command that ran and failed went well", CURSOR + "cursor.go",
  "if *r.Exit != 0 {", "if false {",
  "TestCursorHook_AnActEndsByItsExitStatus")
m("GAD-1 antigravity: silence before a tool allows it", GEMINI + "reply.go",
  "if event == \"PreToolUse\" {", "if false {",
  "TestGeminiHook_RendersOnlyWhatTheEventCarries")
m("GAD-1 codex: an answer is judged past its header", "internal/trace/codex/judge.go",
  "if line == \"Output:\" {\n\t\t\treturn v, true\n", "if line == \"Output:\" {\n\t\t\tcontinue\n",
  "TestCodexTrace_JudgesAnAnswerByItsHeader")
m("GAD-1 cursor: the person's query has no known author", "internal/trace/cursor/cursor.go",
  "s.Text, s.Origin = strings.Trim(rest, \"\\r\\n\"), trace.OriginPerson", "s.Text = strings.Trim(rest, \"\\r\\n\")",
  "TestCursorTrace_WhoSaidIt|TestCursorTrace_ReadsASession")
m("GAD-1 antigravity: a call with no answer takes a later call's", "internal/trace/gemini/gemini.go",
  "rd.waiting = rd.waiting[:0]", "_ = rd.waiting[:0]",
  "TestGeminiTrace_PairsAnswersInOrder")
m("GAD-1 antigravity: a nonzero exit status is no failure", "internal/trace/gemini/gemini.go",
  "r.Failed = *rec.ExitCode != 0", "r.Failed = false",
  "TestGeminiTrace_JudgesAnAnswer")
WRAP = "internal/wrap/"
m("GAD-1 wrap: a rule nobody trusted is judged", WRAP + "judge.go",
  "if !binds(d.Source) {", "if false {",
  "TestJudge_ProtectedPaths")
m("GAD-1 wrap: a gate that is not there is a red one", WRAP + "gates.go",
  "case exit == exitNotRunnable, exit == exitNotFound:", "case exit == exitNotRunnable:",
  "TestJudge_Gates")
m("GAD-1 wrap: output nobody kept is output with no success line", WRAP + "gates.go",
  "if g.Ended.Output == nil {", "if false {",
  "TestJudge_Gates")
m("GAD-1 wrap: a deletion has an exact time", WRAP + "report.go",
  "if c.Unsure || c.late {", "if c.Unsure {",
  "TestWrapRun_SeesWhatTheRunDid|TestReport_JoinsWhatWasToldWithWhatWasSeen")
m("GAD-1 wrap: a file's own time puts it outside the run", WRAP + "report.go",
  "act{min(max(at, from), to), ", "act{at, ",
  "TestRun_TimesStayInTheRun")
m("GAD-1 wrap: a report read back says nothing was told", WRAP + "report.go",
  "return join.Lines{Unread: len(log)}", "return join.Lines{}",
  "TestReport_ReadBackPlacesNoLine")
m("GAD-1 wrap: the acts seen are all there were", WRAP + "report.go",
  "ActsCut: true, ", "",
  "TestReport_JoinsWhatWasToldWithWhatWasSeen")
m("GAD-1 wrap: a gate that was not run is not named", WRAP + "report.go",
  "if len(idle) > 0 {", "if false {",
  "TestReport_LimitsNameWhatIsNotThere")
m("GAD-1 wrap: calls that could not be read are not named", WRAP + "report.go",
  "if rd.calls.Cut {", "if false {",
  "TestReport_LimitsNameWhatIsNotThere")
m("GAD-1 wrap: a clock set back ends a run before it began", WRAP + "run.go",
  "after.At = max(after.At, r.s.Before.At)", "_ = max(after.At, r.s.Before.At)",
  "TestSettle_IsStampedAfterBegin")
m("GAD-1 wrap: a copy of a run's state is a run", WRAP + "run.go",
  "if s.V != Version || s.Dir != real {", "if s.V != Version {",
  "TestOpen_RefusesWhatIsNotARun")
m("GAD-1 wrap: a folder of any name is a run's to remove", WRAP + "run.go",
  "if !strings.HasPrefix(filepath.Base(real), runPrefix) {", "if false {",
  "TestOpen_RefusesWhatIsNotARun")
m("GAD-1 wrap: the run's own folder is the agent's doing", WRAP + "run.go",
  "o.Skip = append(slices.Clip(o.Skip), filepath.ToSlash(rel))", "_ = slices.Clip(o.Skip)",
  "TestRun_ItsOwnFolderIsNotAChange")
m("GAD-1 wrap: a program that did not start has a status", WRAP + "run.go",
  "ended.Exit = nil", "_ = ended",
  "TestWrapRun_AProgramThatDoesNotStart")
m("GAD-1 wrap: a gate runs outside the project", WRAP + "run.go",
  "filepath.FromSlash(rel)), within(rel)", "filepath.FromSlash(rel)), true",
  "TestSettle_GateFolders")
# "/" stays refused: the mutant would otherwise read the whole disk.
m("GAD-1 wrap: the person's home is a project", WRAP + "run.go",
  "why := baseline.WideRoot(root, home); why != \"\" {", "why := baseline.WideRoot(root, home); why != \"\" && root != home {",
  "TestBegin_Refuses")
m("GAD-1 wrap: a name that is not UTF-8 is saved as another", WRAP + "tree.go",
  "out[strconv.QuoteToASCII(k)] = v", "out[k] = v",
  "TestTree_ReadBackHasTheSameNames")
m("GAD-1 wrap: every call waits, so none keeps its process number", WRAP + "shim.go",
  "b.WriteString(\"_rashomon_wait=\\n\")", "b.WriteString(\"_rashomon_wait=1\\n\")",
  "TestShim_WritesDownACallAndChangesNothing")
m("GAD-1 wrap: half a record is passed over in silence", WRAP + "shim.go",
  "j.Cut = true", "j.Cut = false",
  "TestJournal_ReadsWhatItCan")
m("GAD-1 wrap: a crash of the check stops a commit", WRAP + "script.go",
  "told, after = EnforceVar+\"=1 \", \"|| [ $? -ne 1 ] || exit 1\"", "told, after = EnforceVar+\"=1 \", \"|| exit 1\"",
  "TestPreCommit_InARealRepository")
m("GAD-1 wrap: a check asked to stop a commit only watches", WRAP + "script.go",
  "if enforce {", "if false {",
  "TestPreCommit_InARealRepository")
m("GAD-1 wrap: the shims are not on the command's PATH", WRAP + "script.go",
  "( PATH=\"$_rashomon_dir/", "( _rashomon_path=\"$_rashomon_dir/",
  "TestWrapperScript_RunsTheCommandAndReports")
m("GAD-1 wrap: a run that cannot be observed is not run", WRAP + "script.go",
  "\texec \"$@\"\nfi\n", "\texit 1\nfi\n",
  "TestWrapperScript_RunsTheCommandAndReports")
m("GAD-1 wrap: the wrapper ends well whatever the command did", WRAP + "script.go",
  "\nexit \"$_rashomon_exit\"\n", "\nexit 0\n",
  "TestWrapperScript_RunsTheCommandAndReports")
m("GAD-1 wrap: our check goes after the person's own hook", WRAP + "script.go",
  "return first + \"\\n\" + hookOpen + \"\\n\" + diff + \" | \" + told + quote(exe) + \" wrap pre-commit >&2 \" + after + \"\\n\" + hookClose + \"\\n\" + body, nil",
  "return first + \"\\n\" + body + hookOpen + \"\\n\" + diff + \" | \" + told + quote(exe) + \" wrap pre-commit >&2 \" + after + \"\\n\" + hookClose + \"\\n\", nil",
  "TestPreCommit_AddAndRemove")
m("GAD-1 wrap: a gate script somebody else left is run", WRAP + "script.go",
  "if err := os.Remove(filepath.Join(r.s.Dir, gatesFile)); !errors.Is(err, fs.ErrNotExist) {",
  "if _, err := os.Lstat(filepath.Join(r.s.Dir, gatesFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {",
  "TestGates_NoneToRunLeavesNoScript")
m("GAD-1 wrap: a staged change over the bound is judged in part", WRAP + "commit.go",
  "if len(b) > maxDiff {", "if false {",
  "TestPreCommitCheck_RefusesWhatItCannotRead")
m("GAD-1 wrap: a commit is checked in a root nobody resolved", WRAP + "commit.go",
  "root, err := rootOf(o.Root)", "root, err := o.Root, error(nil)",
  "TestPreCommitCheck_RefusesWhatItCannotRead")
m("GAD-1 wrap: a report keeps a command as it was typed", WRAP + "report.go",
  "evs, err := masked(rec.evs, rd.calls)", "evs, err := masked(rec.evs, nil)",
  "TestReport_HoldsNoSecret")
m("GAD-1 wrap: the acts are read from the masked commands", WRAP + "report.go",
  "\ts, err := w.graph.Stream(rec.evs, rec.o.Root)\n", "\trec.evs, _ = masked(rec.evs, rd.calls)\n\ts, err := w.graph.Stream(rec.evs, rec.o.Root)\n",
  "TestReport_JudgesWhatWasRun")
m("GAD-1 wrap: the rules are judged by the masked commands", WRAP + "report.go",
  "\to, saw := rec.o, w.judge(rd)\n",
  "\tfor i := range rd.calls.Calls {\n\t\trd.calls.Calls[i].Argv = maskWords(rd.calls.Calls[i].Argv)\n\t}\n\to, saw := rec.o, w.judge(rd)\n",
  "TestReport_JudgesWhatWasRun")
m("GAD-1 wrap: the word after a secret's flag is kept", WRAP + "mask.go",
  "if i > 0 && secretFlag(words[i-1]) {", "if false {",
  "TestMaskWords")
m("GAD-1 wrap: a flag with its value hides the next word too", WRAP + "mask.go",
  "&& value == \"\" && namesSecret(name)", "&& (value == \"\" || value != \"\") && namesSecret(name)",
  "TestMaskWords")
m("GAD-1 wrap: a flag in a script hides nothing", WRAP + "mask.go",
  "if !secretFlag(line[field:i]) {", "if !secretFlag(line[field:field]) {",
  "TestMaskWords")
# The screen reads a "-" as "_" itself since W7C-Diff-1 #5, so the break is
# there, and the words of a command still judge it.
m("GAD-1 wrap: a secret's name with dashes is no name", "internal/secretshape/redact.go",
  "strings.ReplaceAll(asciiLower(key), \"-\", \"_\")", "asciiLower(key)",
  "TestMaskWords")
m("GAD-1 wrap: a script's line that runs on is kept", WRAP + "mask.go",
  "on = named && strings.HasSuffix(line, \"\\\\\")", "on = named && false",
  "TestMaskWords")
m("GAD-1 wrap: a key before a secret's name is kept", WRAP + "mask.go",
  "masked, _ := secretshape.Redact(s[:name])", "masked := s[:name]",
  "TestMaskWords")
