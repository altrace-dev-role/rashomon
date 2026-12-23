# MASKED-OUTCOME1 (D229): a piped runner's outcome is read from its output.
# The runner is named in the binary's words (runner_name, call schema 8), the
# stage that hid its status is a closed word (masked_by), verify reads a masked
# run's summary where the stage keeps it and the rules are version 11 or later,
# and the report's masked-runs sentence leaves such a run to verify's line.
# Every row is killed by the named MO1 test; the per-run structs stay as small
# as they were (TestMO1_TheRunStructsDidNotGrow).

# The stage words: which of them keep the summary.
m("MO-1 tee does not keep the summary", "internal/shape/masked_name.go",
  " || word == stageNames[stageTee]", "",
  "TestMO1_TheStageWordsAreClosed")
m("MO-1 cat does not keep the summary", "internal/shape/masked_name.go",
  " || word == stageNames[stageCat]\n", "\n",
  "TestMO1_TheStageWordsAreClosed")
m("MO-1 head keeps the summary", "internal/shape/masked_name.go",
  "\treturn word == stageNames[stageTail]", "\treturn word == stageNames[stageHead] || word == stageNames[stageTail]",
  "TestMO1_TheStageWordsAreClosed")
m("MO-1 a runner id is off by one", "internal/shape/masked_name.go",
  "runnerIDs.m[names[i]] = uint8(i + 1)", "runnerIDs.m[names[i]] = uint8(i)",
  "TestMO1_TheIdsAreThePlacesInTheLists")
m("MO-1 a stage id is off by one", "internal/shape/masked_name.go",
  "\tfor i, w := range stageNames {\n\t\tif w == word {\n\t\t\treturn uint8(i + 1)",
  "\tfor i, w := range stageNames {\n\t\tif w == word {\n\t\t\treturn uint8(i)",
  "TestMO1_TheIdsAreThePlacesInTheLists")

# verify: when a masked run's outcome is its output's.
V = "internal/verify/gates.go"
m("MO-1 a stage that drops the summary is read for its output", V,
  "r.Output == nil || !shape.MaskedByKeeps(shape.MaskedByOf(r.MaskedByBits.stage())) {", "r.Output == nil {",
  "TestMO1_OnlyAKeepingStageOnRulesElevenReadsOutput")
m("MO-1 a record before rules version 11 is read for its output", V,
  "\tif !statusHidden(r) || rulesVersion < maskedFromRulesVersion || r.Outcome", "\tif !statusHidden(r) || r.Outcome",
  "TestMO1_OnlyAKeepingStageOnRulesElevenReadsOutput")
m("MO-1 a failed run is read for its output", V,
  "r.Outcome != store.ExecOK || r.Backgrounded ||", "r.Backgrounded ||",
  "TestMO1_AFailedOrBackgroundedRunIsNotRead")
m("MO-1 a backgrounded run is read for its output", V,
  "r.Outcome != store.ExecOK || r.Backgrounded ||", "r.Outcome != store.ExecOK ||",
  "TestMO1_AFailedOrBackgroundedRunIsNotRead")
m("MO-1 a fail line steers where its table has a summary form", V,
  "\t\treturn gateout.FailLineDecides(r.Program)\n", "\t\t_ = gateout.FailLineDecides\n\t\treturn true\n",
  "TestMO1_AMaskedRunTakesItsOutcomeFromItsOutput")
m("MO-1 an empty run is not read", V,
  "\tcase outEmptyRun:\n\t\treturn !tailedPerUnit(r, rulesVersion)\n", "\tcase outEmptyRun:\n\t\treturn false\n",
  "TestMO1_AMaskedRunTakesItsOutcomeFromItsOutput")

# The tail of a per-unit runner (go test, cargo test) holds the last units'
# lines, so its empty_run is one unit's and does not decide the run, from rules
# 25. Each condition of tailedPerUnit is held by a control row.
m("MO-1 a tail of a per-unit runner reads its empty run", V,
  "\t\treturn !tailedPerUnit(r, rulesVersion)\n", "\t\treturn true\n",
  "TestMO1_ATailOfAPerUnitRunnerKeepsItsEmptyRunMasked")
m("MO-1 the per-unit tail rule reaches back before its version", V,
  "\treturn rulesVersion >= shape.PerUnitTailRulesVersion && gateout.PerUnit(r.Program) &&\n", "\treturn gateout.PerUnit(r.Program) &&\n",
  "TestMO1_ThePerUnitTailRuleIsNarrow")
m("MO-1 the per-unit tail rule reaches every runner", V,
  " && gateout.PerUnit(r.Program) &&\n", " &&\n",
  "TestMO1_ThePerUnitTailRuleIsNarrow")
m("MO-1 the per-unit tail rule reaches every stage", V,
  "shape.MaskedByOf(r.MaskedByBits.stage()) == \"tail\"\n", "true\n",
  "TestMO1_ThePerUnitTailRuleIsNarrow")
m("MO-1 PerUnit leaves go out", "internal/gateout/tables.go",
  '{program: "go", perUnit: true, pass:', '{program: "go", pass:',
  "TestMO1_PerUnitNamesTheRowsThatPrintOneResultPerUnit")
m("MO-1 PerUnit leaves cargo out", "internal/gateout/tables.go",
  '{program: "cargo", perUnit: true, pass:', '{program: "cargo", pass:',
  "TestMO1_PerUnitNamesTheRowsThatPrintOneResultPerUnit")
m("MO-1 PerUnit names pytest", "internal/gateout/tables.go",
  '{program: "pytest", pass:', '{program: "pytest", perUnit: true, pass:',
  "TestMO1_PerUnitNamesTheRowsThatPrintOneResultPerUnit")
m("MO-1 PerUnit reads no mark", "internal/gateout/tables.go",
  "\treturn row != nil && row.perUnit\n", "\treturn row != nil\n",
  "TestMO1_PerUnitNamesTheRowsThatPrintOneResultPerUnit")
m("MO-1 PerUnit reads a program no row names", "internal/gateout/tables.go",
  "\treturn row != nil && row.perUnit\n", "\treturn row.perUnit\n",
  "TestMO1_PerUnitNamesTheRowsThatPrintOneResultPerUnit")
m("MO-1 the per-unit tail rule starts one version late", "internal/shape/masked_name.go",
  "const PerUnitTailRulesVersion = 25\n", "const PerUnitTailRulesVersion = 26\n",
  "TestMO1_RulesVersionIsFourteen")
m("MO-1 the run ref carries no provenance", V,
  "\t\tref.OutcomeFrom = SourceOutput\n", "\t\tref.OutcomeFrom = SourceExit\n",
  "TestMO1_AMaskedRunTakesItsOutcomeFromItsOutput|TestMO1_ADerivedGreenGoesStale")
m("MO-1 the gate is keyed by the line's first word", "internal/verify/classify.go",
  "\tg.Program = gateout.ProgramFor(g.Program, shape.RunnerNameOf(g.RunnerID))\n", "\t_ = gateout.ProgramFor\n",
  "TestMO1_TheRegressionNoteRestsOnTheOutputSummary")

# The regression note rests on the output's summary and not on a substring.
m("MO-1 a fail line of a run read by its exit status is a regression", "internal/verify/steer.go",
  "\t\treturn g.LastRun.OutcomeFrom == SourceOutput || interruptedRed(g.LastRun)\n", "\t\treturn true\n",
  "TestSTR43k_AFailLineRedIsNoCandidate")

# gateout: the table word for the launched runner, and the one row that may steer on a fail line.
m("MO-1 ProgramFor keeps the line's first word", "internal/gateout/tables.go",
  "\t\tif row := findProgram(w); row != nil {\n", "\t\tif row := findProgram(w); false && row != nil {\n",
  "TestMO1_ProgramForNamesTheLaunchedRunner")
m("MO-1 a fail line decides for a runner with a summary form", "internal/gateout/tables.go",
  "return row != nil && !row.delegate && len(row.fail) == 0", "return row != nil && !row.delegate",
  "TestMO1_EveryRunnerHasASummaryForm")

# recap: the provenance word and the dropping stage are said.
m("MO-1 the value line does not say where the outcome came from", "internal/recap/value.go",
  "const readFromOutput = \" (read from its output; the pipe hid the exit status)\"", "const readFromOutput = \"\"",
  "TestMO1_TheValueLineNamesTheRunnerAndSaysWhereTheOutcomeCameFrom")
m("MO-1 a dropping stage is not named", "internal/recap/gateset.go",
  "\treturn \"the pipe to \" + r.MaskedBy.String()", "\treturn \"a pipe\"",
  "TestMO1_TheValueLineNamesTheRunnerAndSaysWhereTheOutcomeCameFrom")

# report: the masked-runs sentence leaves a summary-read run to verify.
R = "internal/report/account.go"
m("MO-1 a summary-read masked run is counted", R,
  "\t\tif readFromSummary(outcomeRecord(executed[d.ToolUseID])) {\n", "\t\tif false && readFromSummary(outcomeRecord(executed[d.ToolUseID])) {\n",
  "TestMO1_ASummaryReadMaskedRunIsNotCounted")
m("MO-1 a summary read ignores the rules version", R,
  "e.RulesVersion < shape.OutputOutcomeRulesVersion ||", "false ||",
  "TestMO1_ASummaryReadMaskedRunIsNotCounted")
m("MO-1 a summary read ignores the call schema", R,
  "e == nil || e.SchemaVersion < 8 ||", "e == nil ||",
  "TestMO1_ASummaryReadMaskedRunIsNotCounted")
m("MO-1 a summary read ignores the stage", R,
  "e.MaskedBy == nil || !shape.MaskedByKeeps(*e.MaskedBy) ||", "e.MaskedBy == nil ||",
  "TestMO1_ASummaryReadMaskedRunIsNotCounted")
m("MO-1 a fail line is a summary read", R,
  "\tcase \"summary_fail\":\n", "\tcase \"summary_fail\", \"fail_line\":\n",
  "TestMO1_ASummaryReadMaskedRunIsNotCounted")
# MASKED-FAIL-LINE1: a summary_fail is read for every runner, so the claim
# over it is raised as "done was claimed" and never as a status not recorded.
m("MFL-1 a summary_fail is not a summary read", R,
  "\tcase \"summary_fail\":\n", "\tcase \"summary_fail_unread\":\n",
  "TestMFL1_AFailureReadFromItsOutputIsNotAMaskedRun|TestMFL1_APipedPytestThatFailedSaysItFailed")
m("MFL-1 a delegate's failure is not a summary read", R,
  "\tcase \"summary_fail\":\n",
  "\tcase \"summary_fail\":\n\t\tif e.RunnerName != nil && gateout.Delegated(gateout.ProgramFor(\"\", *e.RunnerName)) {\n\t\t\treturn false\n\t\t}\n",
  "TestMFL1_AFailureReadFromItsOutputIsNotAMaskedRun")

# A delegate (make, npm, yarn, pnpm) runs other runners: any step's pass line
# is no verdict, so its own failure markers decide and a pass is never read.
T = "internal/gateout/tables.go"
D = "TestMO1_ADelegatedFailureMarkerIsSummaryFail"
m("MO-1 make's failure marker is dropped", T,
  ", fail: compile(`^make(\\[\\d+\\])?: \\*\\*\\*`)}", "}", D)
m("MO-1 npm's ERR! marker is dropped", T,
  "compile(`^npm (ERR!|error)`, `ELIFECYCLE`)", "compile(`ELIFECYCLE`)", D)
m("MO-1 npm's ELIFECYCLE marker is dropped", T,
  "compile(`^npm (ERR!|error)`, `ELIFECYCLE`)", "compile(`^npm (ERR!|error)`)", D)
m("MO-1 yarn's failure marker is dropped", T,
  ", fail: compile(`^error Command failed`)}", "}", D)
m("MO-1 pnpm's failure marker is dropped", T,
  ", fail: compile(`^ERR_PNPM`)}", "}", D)
m("MO-1 a delegate row's markers are not matched", "internal/gateout/gateout.go",
  "\t\tcandidate := &rows[i]\n", "\t\tcandidate := &rows[i]\n\t\tif candidate.delegate {\n\t\t\tcontinue\n\t\t}\n", D)
m("MO-1 a delegated run's summary_pass is read", V,
  "\t\treturn !gateout.Delegated(r.Program) && (", "\t\treturn (",
  "TestMO1_ADelegatedRunIsReadOnlyWhereItIsRed")
m("MO-1 a tail of a per-unit runner reads its pass", V,
  "(gateout.WholeRun(r.Program) || !tailedPerUnit(r, rulesVersion))", "(true || !tailedPerUnit(r, rulesVersion))",
  "TestMO1_ThePerUnitTailRuleIsNarrow")
m("MO-1 a pass an end line proves is masked by a tail", V,
  "(gateout.WholeRun(r.Program) || !tailedPerUnit(r, rulesVersion))", "!tailedPerUnit(r, rulesVersion)",
  "TestMO1_ThePerUnitTailRuleIsNarrow")
# The break leaves account.go's other uses of gateout (the printed-status
# kinds, FALSE-FIRE1), so the import stays and no IMPORTS entry drops it.
m("MO-1 a delegated summary_pass is a summary read", R,
  "\t\treturn e.RunnerName == nil || !gateout.Delegated(gateout.ProgramFor(\"\", *e.RunnerName))\n",
  "\t\treturn e.RunnerName == nil || !gateout.Delegated(gateout.ProgramFor(\"\", *e.RunnerName)) || true\n",
  "TestMO1_ADelegatedSummaryIsNotASummaryRead")

# pytest's pass is its summary line, not "N passed" inside another line.
P = "TestMO1_PytestPassIsItsSummaryLine"
m("MO-1 pytest's pass is unanchored", T,
  "pass: compile(`^(\\d+ \\w+, )*\\d+ passed(, [^=]*)? in \\d`, `^=+ .*\\d+ passed.* in \\d[\\d.]*s.* =+$`)",
  "pass: compile(`\\d+ passed`)", P)
m("MO-1 pytest's banner form is not a pass", T,
  ", `^=+ .*\\d+ passed.* in \\d[\\d.]*s.* =+$`)", ")", P)
m("MO-1 pytest's -q form is not a pass", T,
  "compile(`^(\\d+ \\w+, )*\\d+ passed(, [^=]*)? in \\d`, `^=+", "compile(`^=+", P)
m("MO-1 a Fatal Python error is not a failure", T,
  ", `Fatal Python error`", "", P)
m("MO-1 a Killed line is not a failure", T,
  ", `^Killed`)", ")", P)

# recap: the provenance clause is attached to the gates read from output.
m("MO-1 the clause stands alone for a partial read", "internal/recap/gateset.go",
  "\tcase len(read) == len(all):\n", "\tcase len(read) > 0:\n",
  "TestMO1_TheProvenanceIsAttachedToTheGatesReadFromOutput")
m("MO-1 the clause names the gates of an exit-status green", "internal/recap/gateset.go",
  "\t\tif !contains(all, n) {\n\t\t\tall = append(all, n)\n\t\t}\n", "\t\tall = append(all, n)\n\t\tread = append(read, n)\n",
  "TestMO1_TheProvenanceIsAttachedToTheGatesReadFromOutput")
m("MO-1 a gate read from output is not named in the clause", "internal/recap/gateset.go",
  "return \" (\" + joinNames(read) + \" \" + strings.TrimPrefix(readFromOutput, \" (\")", "return readFromOutput",
  "TestMO1_TheProvenanceIsAttachedToTheGatesReadFromOutput")

# hook: a piped runner whose output read red steps at PostToolUse, so
# regression-location fires where the pipe hid the exit (card c3).
# The piped fixture's line also hides its runner's status, so hidden steps
# it without the red read: TestST_ reads the trigger itself, and TestRS1_'s
# wrapper red (no runner digest, never hidden) steps on the red read alone.
m("MO-1 a piped red runner does not step at PostToolUse", "internal/hook/steerstep.go",
  " || redRead && (failure || post)", "",
  "TestPR_APipedRedRunnerStepsAtPostToolUse|TestST_StepsIsTheTriggerTable")
m("MO-1 the landed call is never read for a red output", "internal/hook/post.go",
  "\tp.landedRed = redRead(&rec)\n", "",
  "TestPR_APipedRedRunnerStepsAtPostToolUse|TestRS1_AWrappedRedRaisesRegressionLocation")

# node's test runner and unittest (gateout's tables): a run that ran no test
# reads empty_run by the runner's own lines, a failed one reads summary_fail,
# and unittest has no pass line (Python 3.9 to 3.11 end a zero-test run with
# OK). A row's ran lines say tests ran and carry no verdict: they stand against
# an empty line anywhere in the output, as a pass line does, and are no pass.
# Each pattern of the two rows is held by the test that reads it.
UT = "TestMO1_UnittestIsReadByItsVerdictLines"
UR = "TestMO1_ARanLineStandsAgainstAnEmptyOne"
UH = "TestMO1_UnittestIsReadThroughATailAndOnStderr"
NT = "TestMO1_NodeTestIsReadByItsCountLines"
NC = "TestMO1_ANodeCountLineSaysWhatRan"
NS = "TestMO1_ANodeRowReadsAnotherOutputOnlyWhereItSigned"
NH = "TestMO1_NodeTestIsReadThroughNpm"
SF = "TestMO1_EveryRunnerHasASummaryForm"
G = "internal/gateout/gateout.go"

m("MO-1 unittest's zero-count line is no empty run", T,
  r'empty: compile(`^Ran 0 tests in \d+(\.\d+)?s$`, `^NO TESTS RAN$`),', r'empty: compile(`^NO TESTS RAN$`),',
  UT + "|" + UH)
m("MO-1 unittest's NO TESTS RAN line is no empty run", T,
  r'`^Ran 0 tests in \d+(\.\d+)?s$`, `^NO TESTS RAN$`)', r'`^Ran 0 tests in \d+(\.\d+)?s$`)',
  UR)
m("MO-1 unittest's zero-count line is unanchored at its end", T,
  r'compile(`^Ran 0 tests in \d+(\.\d+)?s$`,', r'compile(`^Ran 0 tests in \d+(\.\d+)?s`,',
  UR)
m("MO-1 unittest's NO TESTS RAN line is unanchored", T,
  r'`^NO TESTS RAN$`', r'`NO TESTS RAN`',
  UR)
m("MO-1 unittest's ran line is dropped", T,
  r'ran:        compile(`^Ran [1-9]\d* tests? in \d+(\.\d+)?s$`),', "",
  UR)
m("MO-1 unittest's ran line wants tests, never test", T,
  r'`^Ran [1-9]\d* tests? in', r'`^Ran [1-9]\d* tests in',
  UR)
m("MO-1 unittest's ran line stops at one digit", T,
  r'`^Ran [1-9]\d* tests?', r'`^Ran [1-9] tests?',
  UR)
m("MO-1 unittest gains a pass line", T,
  r'{program: "unittest", fail:', r'{program: "unittest", pass: compile(`^OK`), fail:',
  UT + "|" + SF)
m("MO-1 unittest's verdict line is dropped", T,
  r'{program: "unittest", fail: compile(`^FAILED \(`), empty:', r'{program: "unittest", empty:',
  UT + "|" + UH + "|" + SF)
m("MO-1 unittest's verdict line is unanchored", T,
  r'fail: compile(`^FAILED \(`)', r'fail: compile(`FAILED \(`)',
  UR)
m("MO-1 unittest's signature is dropped", T,
  r'sig:        compile(`^Ran \d+ tests? in \d+(\.\d+)?s$`),', "",
  UT)

m("MO-1 node's pass line is dropped", T,
  r'{program: "node", pass: compile(`^[#\x{2139}] pass [1-9]\d*$`), fail:', r'{program: "node", fail:',
  NT + "|" + NC + "|" + NH + "|" + SF)
m("MO-1 node's empty line is dropped", T,
  r'empty: compile(`^[#\x{2139}] pass 0$`),', "",
  NT + "|" + NC + "|" + NH)
m("MO-1 node's fail line reads a count of zero", T,
  r'fail: compile(`^[#\x{2139}] fail [1-9]\d*$`', r'fail: compile(`^[#\x{2139}] fail \d+$`',
  NT + "|" + NC)
m("MO-1 node's cancelled line is dropped", T,
  r', `^[#\x{2139}] cancelled [1-9]\d*$`)', r')',
  NC)
m("MO-1 node's cancelled line reads a count of zero", T,
  r'cancelled [1-9]\d*$`', r'cancelled \d+$`',
  NC)
m("MO-1 node's pass line has no spec marker", T,
  r'pass: compile(`^[#\x{2139}] pass [1-9]\d*$`)', r'pass: compile(`^# pass [1-9]\d*$`)',
  NT + "|" + NC)
m("MO-1 node's pass line has no TAP marker", T,
  r'pass: compile(`^[#\x{2139}] pass [1-9]\d*$`)', r'pass: compile(`^\x{2139} pass [1-9]\d*$`)',
  NT + "|" + NC)
m("MO-1 node's empty line has no spec marker", T,
  r'empty: compile(`^[#\x{2139}] pass 0$`)', r'empty: compile(`^# pass 0$`)',
  NT + "|" + NC + "|" + NH)
m("MO-1 node's fail line has no spec marker", T,
  r'fail: compile(`^[#\x{2139}] fail [1-9]\d*$`', r'fail: compile(`^# fail [1-9]\d*$`',
  NT + "|" + NC)
m("MO-1 node is signed by its tests line", T,
  r'sig:   compile(`^[#\x{2139}] duration_ms \d+(\.\d+)?$`)', r'sig:   compile(`^[#\x{2139}] tests \d+$`)',
  NS)
m("MO-1 node's signature is dropped", T,
  r'sig:   compile(`^[#\x{2139}] duration_ms \d+(\.\d+)?$`)},', r'},',
  NS)

# Neither row prints one result per package: a tail keeps the last lines of a
# run whose count lines are the run's own, so its empty_run decides.
m("MO-1 PerUnit names unittest", T,
  '{program: "unittest", fail:', '{program: "unittest", perUnit: true, fail:',
  "TestMO1_PerUnitNamesTheRowsThatPrintOneResultPerUnit|" + UH)
m("MO-1 PerUnit names node", T,
  '{program: "node", pass:', '{program: "node", perUnit: true, pass:',
  "TestMO1_PerUnitNamesTheRowsThatPrintOneResultPerUnit")

# classify: a ran line stands against an empty one, wherever it is in the output.
m("MO-1 a ran line does not stand against an empty one", G,
  "if empty && !ran {", "_ = ran\n\tif empty {",
  UR)
m("MO-1 a ran line is not read from the output", G,
  '\t\tcase "ran":\n\t\t\tran = true\n', "",
  UR)
m("MO-1 a row's ran lines are not matched", G,
  '\tif matches(row.ran, line) {\n\t\treturn row.program, "ran"\n\t}\n', "",
  UR)

# A run whose output says no test ran and whose exit failed is an empty run only
# where the exit is its runner's own for that (gateout.NoTestExit), from rules
# 25. The rule is a bit decided at newRun (exitDeniesEmpty) and read by emptyRun.
NE = "TestMO1_AFailedExitBesideAnEmptyRunIsAFailureUnlessItIsTheRunnersOwn"
ND = "TestMO1_ExitDeniesEmptyReadsEveryConditionOfItsRun"
NW = "TestMO1_AWrappedRunKeepsItsEmptyRunWhateverItsExit"
NB = "TestMO1_TheEmptyDeniedBitReadsApartFromTheStageAndTheOtherBits"
NX = "TestMO1_NoTestExitNamesTheRowsThatExitOnTheirOwn"
VC = "internal/verify/classify.go"
m("MO-1 an empty run beside a denied exit is an empty run", V,
  " && (r.Wrapped || !r.MaskedByBits.emptyDenied())\n", "\n",
  NE)
m("MO-1 a wrapped run reads the denial of its exit", V,
  "(r.Wrapped || !r.MaskedByBits.emptyDenied())", "!r.MaskedByBits.emptyDenied()",
  NW)
m("MO-1 the exit denial reaches back before its version", VC,
  "\tif rulesVersion < shape.NoTestExitRulesVersion || g.Outcome != store.ExecFailed ||\n", "\tif g.Outcome != store.ExecFailed ||\n",
  NE + "|" + ND)
m("MO-1 the exit denial reaches a run that did not fail", VC,
  " || g.Outcome != store.ExecFailed ||\n", " ||\n",
  NE + "|" + ND)
m("MO-1 the exit denial reads a failure with no exit code", VC,
  "\t\tg.ExitCode == nil || *g.ExitCode == 0 ||", "\t\t*g.ExitCode == 0 ||",
  ND)
m("MO-1 the exit denial reads a failure with exit 0", VC,
  " || *g.ExitCode == 0 || g.Output == nil", " || g.Output == nil",
  ND)
m("MO-1 the exit denial reads a run with no output", VC,
  " || g.Output == nil || g.Output.Kind != outEmptyRun {\n", " || g.Output.Kind != outEmptyRun {\n",
  ND)
m("MO-1 the exit denial reads an output that is no empty run", VC,
  " || g.Output.Kind != outEmptyRun {\n", " {\n",
  ND)
m("MO-1 every failed exit is denied", VC,
  "\treturn gateout.NoTestExit(g.Program) != *g.ExitCode\n", "\treturn true\n",
  NE + "|" + ND)
m("MO-1 no failed exit is denied", VC,
  "\treturn gateout.NoTestExit(g.Program) != *g.ExitCode\n", "\treturn false\n",
  NE + "|" + ND)
m("MO-1 the exit denial denies the runner's own exit", VC,
  "\treturn gateout.NoTestExit(g.Program) != *g.ExitCode\n", "\treturn gateout.NoTestExit(g.Program) == *g.ExitCode\n",
  NE + "|" + ND)
m("MO-1 newRun never sets the denial", VC,
  "\tif exitDeniesEmpty(&g, e.RulesVersion) {\n\t\tg.MaskedByBits.b |= emptyDeniedBit\n\t}\n", "",
  NE)
m("MO-1 the stage keeps the denial bit", VC,
  " | stoppedBit | emptyDeniedBit)\n", " | stoppedBit)\n",
  NB)
m("MO-1 the denial bit is the stopped bit", VC,
  "const emptyDeniedBit uint8 = 1 << 4\n", "const emptyDeniedBit uint8 = 1 << 5\n",
  NB)
m("MO-1 the denial reads the stopped bit", VC,
  "func (m maskedBits) emptyDenied() bool { return m.b&emptyDeniedBit != 0 }", "func (m maskedBits) emptyDenied() bool { return m.b&stoppedBit != 0 }",
  NB + "|" + NE)
m("MO-1 the exit rule starts one version late", "internal/shape/masked_name.go",
  "const NoTestExitRulesVersion = 25\n", "const NoTestExitRulesVersion = 26\n",
  "TestMO1_RulesVersionIsFourteen")

# The exit a runner gives for a run that ran no test is the row's own mark.
m("MO-1 pytest has no exit of its own", T,
  "\t\t\t\tnoTestExit:    5},\n", "\t\t\t\t},\n",
  NX + "|" + NE)
m("MO-1 unittest has no exit of its own", T,
  "\t\t\t\tnoTestExit: 5},\n", "\t\t\t\t},\n",
  NX + "|" + NE)
m("MO-1 go gives an exit of its own", T,
  '{program: "go", perUnit: true, pass:', '{program: "go", perUnit: true, noTestExit: 5, pass:',
  NX + "|" + NE)
m("MO-1 NoTestExit reads a program no row names", T,
  "\tif row == nil {\n\t\treturn 0\n\t}\n\treturn row.noTestExit\n", "\treturn row.noTestExit\n",
  NX)
m("MO-1 NoTestExit reads no mark", T,
  "\treturn row.noTestExit\n}\n", "\treturn 5\n}\n",
  NX)

# Maven and Gradle: each runner's own lines, the tally of a Maven module's
# counts, the end line a result waits for (BUILD SUCCESS, BUILD SUCCESSFUL in a
# time), the failure lines only the runner's own output reads (directFail), the
# signature a script's output needs, and the project's own wrapper script as the
# row's alias. The rows name the tests that read the recorded runs, the hand-built
# lines and the wrapper's answers (gateout), the post of the wrapper script (hook)
# and the tail rule of a per-unit runner (verify). The generated rows come from a
# port of the classifier that ran each of them against every case first: none was
# left alive, and a row the port could not run (the alias, the per-unit mark, the
# places of the track) names the test that reads it.
Y = "internal/gateout/tally.go"
MV = "TestMO1_MavenIsReadByItsRecordedRuns"
ML = "TestMO1_AMavenLineIsReadWhole"
MA = "TestMO1_AMavenWrapperScriptAnswersAsItsRow"
MH = "TestMO1_MavenIsReadThroughItsWrapperScript"
PF = "TestMO1_ProgramForNamesTheLaunchedRunner"
PU = "TestMO1_PerUnitNamesTheRowsThatPrintOneResultPerUnit"
VT = "TestMO1_ATailOfAPerUnitRunnerKeepsItsEmptyRunMasked"
GV = "TestMO1_GradleIsReadByItsRecordedRuns"
GL = "TestMO1_AGradleLineIsReadWhole"
GA = "TestMO1_AGradleWrapperScriptAnswersAsItsRow"
GH = "TestMO1_GradleIsReadThroughItsWrapperScript"
EE = "TestMO1_EndLineRowsFitTheirTrack"
EB = "TestMO1_ARowPastTheTrackReadsNothing"
E = "internal/gateout/ends.go"

m('MO-1 mvn: drop the alias', T,
  '\t\t\t{program: "mvn", alias: "mvnw", perUnit: true,\n', '\t\t\t{program: "mvn", perUnit: true,\n',
  MV + "|" + PF + "|" + MA + "|" + MH + "|" + VT)
m('MO-1 mvn: no-test line one dropped', T, '`^\\[INFO\\] No tests to run\\.$`, `^\\[INFO\\] Tests are skipped\\.$`', '`^\\[INFO\\] Tests are skipped\\.$`',
  MV + "|" + ML)
m('MO-1 mvn: skipped line dropped', T, '`^\\[INFO\\] No tests to run\\.$`, `^\\[INFO\\] Tests are skipped\\.$`', '`^\\[INFO\\] No tests to run\\.$`',
  MV + "|" + ML)
m('MO-1 mvn: no-test line unanchored at the front', T, 'empty: compile(`^\\[INFO\\] No tests to run\\.$`', 'empty: compile(`\\[INFO\\] No tests to run\\.$`',
  ML)
m('MO-1 mvn: no-test line unanchored at the end', T, 'empty: compile(`^\\[INFO\\] No tests to run\\.$`', 'empty: compile(`^\\[INFO\\] No tests to run\\.`',
  ML)
m('MO-1 mvn: skipped line unanchored at the front', T, '`^\\[INFO\\] Tests are skipped\\.$`', '`\\[INFO\\] Tests are skipped\\.$`',
  ML)
m('MO-1 mvn: skipped line unanchored at the end', T, '`^\\[INFO\\] Tests are skipped\\.$`', '`^\\[INFO\\] Tests are skipped\\.`',
  ML)
m('MO-1 mvn: tally unanchored at the front', T, 'tally: compile(`^\\[(?:INFO', 'tally: compile(`\\[(?:INFO',
  ML)
m('MO-1 mvn: tally unanchored at the end', T, 'Skipped: (\\d+)$`),', 'Skipped: (\\d+)`),',
  ML)
m('MO-1 mvn: tally does not read WARNING', T, '`^\\[(?:INFO|WARNING)\\] Tests run: (\\d+),', '`^\\[(?:INFO)\\] Tests run: (\\d+),',
  MV + "|" + ML)
m('MO-1 mvn: tally reads any failures count', T, 'Tests run: (\\d+), Failures: 0, Errors: 0, Skipped: (\\d+)$`', 'Tests run: (\\d+), Failures: \\d+, Errors: 0, Skipped: (\\d+)$`',
  ML)
m('MO-1 mvn: tally reads any errors count', T, 'Failures: 0, Errors: 0, Skipped: (\\d+)$`', 'Failures: 0, Errors: \\d+, Skipped: (\\d+)$`',
  ML)
m('MO-1 mvn: tally dropped', T, '\t\t\t\ttally: compile(`^\\[(?:INFO|WARNING)\\] Tests run: (\\d+), Failures: 0, Errors: 0, Skipped: (\\d+)$`),\n', '',
  MV + "|" + ML)
m('MO-1 mvn: first fail form reads any count', T, '`^\\[ERROR\\] Tests run: \\d+, Failures: [1-9]\\d*, Errors', '`^\\[ERROR\\] Tests run: \\d+, Failures: \\d+, Errors',
  ML)
m('MO-1 mvn: second fail form reads any count', T, '`^\\[ERROR\\] Tests run: \\d+, Failures: \\d+, Errors: [1-9]\\d*, Skipped', '`^\\[ERROR\\] Tests run: \\d+, Failures: \\d+, Errors: \\d+, Skipped',
  ML)
m('MO-1 mvn: first fail form dropped', T, '`^\\[ERROR\\] Tests run: \\d+, Failures: [1-9]\\d*, Errors: \\d+, Skipped: \\d+(?:, Flakes: \\d+)?$`,\n\t\t\t\t\t', '',
  ML)
m('MO-1 mvn: second fail form dropped', T, '`^\\[ERROR\\] Tests run: \\d+, Failures: \\d+, Errors: [1-9]\\d*, Skipped: \\d+(?:, Flakes: \\d+)?$`,\n\t\t\t\t\t', '',
  ML)
m('MO-1 mvn: first fail form ends in no flakes', T, 'Failures: [1-9]\\d*, Errors: \\d+, Skipped: \\d+(?:, Flakes: \\d+)?$`', 'Failures: [1-9]\\d*, Errors: \\d+, Skipped: \\d+$`',
  ML)
m('MO-1 mvn: second fail form ends in no flakes', T, 'Errors: [1-9]\\d*, Skipped: \\d+(?:, Flakes: \\d+)?$`', 'Errors: [1-9]\\d*, Skipped: \\d+$`',
  ML)
m('MO-1 mvn: first fail form reads a class line', T, 'Failures: [1-9]\\d*, Errors: \\d+, Skipped: \\d+(?:, Flakes: \\d+)?$`', 'Failures: [1-9]\\d*, Errors: \\d+, Skipped: \\d+`',
  ML)
m('MO-1 mvn: second fail form reads a class line', T, 'Errors: [1-9]\\d*, Skipped: \\d+(?:, Flakes: \\d+)?$`', 'Errors: [1-9]\\d*, Skipped: \\d+`',
  ML)
m('MO-1 mvn: first fail form unanchored at the front', T, 'fail: compile(`^\\[ERROR\\] Tests run: \\d+, Failures: [1-9]', 'fail: compile(`\\[ERROR\\] Tests run: \\d+, Failures: [1-9]',
  ML)
m('MO-1 mvn: second fail form unanchored at the front', T, '\n\t\t\t\t\t`^\\[ERROR\\] Tests run: \\d+, Failures: \\d+, Errors: [1-9]', '\n\t\t\t\t\t`\\[ERROR\\] Tests run: \\d+, Failures: \\d+, Errors: [1-9]',
  ML)
m('MO-1 mvn: failures line dropped', T, '`^\\[ERROR\\] There are test failures\\.$`, `^\\[ERROR\\] Failed to execute goal .* There are test failures\\.$`),\n\t\t\t\tdirectFail', '`^\\[ERROR\\] Failed to execute goal .* There are test failures\\.$`),\n\t\t\t\tdirectFail',
  ML)
m('MO-1 mvn: goal failure line dropped from fail', T, '`^\\[ERROR\\] There are test failures\\.$`, `^\\[ERROR\\] Failed to execute goal .* There are test failures\\.$`),\n\t\t\t\tdirectFail', '`^\\[ERROR\\] There are test failures\\.$`),\n\t\t\t\tdirectFail',
  MV + "|" + ML)
m('MO-1 mvn: a build failure is a failed test', T, '`^\\[ERROR\\] There are test failures\\.$`, `^\\[ERROR\\] Failed to execute goal .* There are test failures\\.$`),\n\t\t\t\tdirectFail', '`^\\[ERROR\\] There are test failures\\.$`, `^\\[ERROR\\] Failed to execute goal .* There are test failures\\.$`, `^\\[ERROR\\] BUILD FAILURE$`),\n\t\t\t\tdirectFail',
  ML)
m('MO-1 mvn: a build success is a pass', T, '\t\t\t{program: "mvn", alias: "mvnw", perUnit: true,\n', '\t\t\t{program: "mvn", alias: "mvnw", perUnit: true, pass: compile(`^\\[INFO\\] BUILD SUCCESS$`),\n',
  MV + "|" + ML + "|" + SF)
m('MO-1 mvn: the build failure is no direct failure', T, '\t\t\t\tdirectFail: compile(`^\\[(?:INFO|ERROR)\\] BUILD FAILURE$`, `^\\[ERROR\\] Failed to execute goal `),\n', '',
  MV + "|" + ML + "|" + MH)
m('MO-1 mvn: build failure under INFO only', T, '`^\\[(?:INFO|ERROR)\\] BUILD FAILURE$`', '`^\\[(?:INFO)\\] BUILD FAILURE$`',
  ML)
m('MO-1 mvn: build failure under ERROR only', T, '`^\\[(?:INFO|ERROR)\\] BUILD FAILURE$`', '`^\\[(?:ERROR)\\] BUILD FAILURE$`',
  ML)
m('MO-1 mvn: build failure unanchored at the front', T, '`^\\[(?:INFO|ERROR)\\] BUILD FAILURE$`', '`\\[(?:INFO|ERROR)\\] BUILD FAILURE$`',
  ML)
m('MO-1 mvn: build failure unanchored at the end', T, '`^\\[(?:INFO|ERROR)\\] BUILD FAILURE$`', '`^\\[(?:INFO|ERROR)\\] BUILD FAILURE`',
  ML)
m('MO-1 mvn: a failed goal is no direct failure', T, ', `^\\[ERROR\\] Failed to execute goal `),', '),',
  ML)
m('MO-1 mvn: a failed goal unanchored at the front', T, '`^\\[ERROR\\] Failed to execute goal `', '`\\[ERROR\\] Failed to execute goal `',
  ML)
m('MO-1 mvn: the end line is dropped', T, '\t\t\t\tends:       compile(`^\\[INFO\\] BUILD SUCCESS$`),\n', '',
  ML + "|" + MH)
m('MO-1 mvn: end line unanchored at the front', T, '`^\\[INFO\\] BUILD SUCCESS$`', '`\\[INFO\\] BUILD SUCCESS$`',
  ML)
m('MO-1 mvn: end line unanchored at the end', T, '`^\\[INFO\\] BUILD SUCCESS$`', '`^\\[INFO\\] BUILD SUCCESS`',
  ML)
m('MO-1 mvn: end line reads a build failure', T, '`^\\[INFO\\] BUILD SUCCESS$`', '`^\\[(?:INFO|ERROR)\\] BUILD (?:SUCCESS|FAILURE)$`',
  ML)
m('MO-1 mvn: signature: build line added', T, 'sig: compile(`^\\[(?:INFO|WARNING|ERROR)\\] Tests run: \\d+, Failures: \\d+, Errors: \\d+, Skipped: \\d+$`', 'sig: compile(`^\\[(?:INFO|ERROR)\\] BUILD (?:SUCCESS|FAILURE)$`,\n\t\t\t\t\t`^\\[(?:INFO|WARNING|ERROR)\\] Tests run: \\d+, Failures: \\d+, Errors: \\d+, Skipped: \\d+$`',
  MV + "|" + ML)
m('MO-1 mvn: signature: a success line added', T, 'sig: compile(`^\\[(?:INFO|WARNING|ERROR)\\] Tests run: \\d+, Failures: \\d+, Errors: \\d+, Skipped: \\d+$`', 'sig: compile(`^\\[INFO\\] BUILD SUCCESS$`,\n\t\t\t\t\t`^\\[(?:INFO|WARNING|ERROR)\\] Tests run: \\d+, Failures: \\d+, Errors: \\d+, Skipped: \\d+$`',
  MV + "|" + ML)
m('MO-1 mvn: signature: skipped line added', T, 'sig: compile(`^\\[(?:INFO|WARNING|ERROR)\\] Tests run: \\d+, Failures: \\d+, Errors: \\d+, Skipped: \\d+$`', 'sig: compile(`^\\[INFO\\] Tests are skipped\\.$`,\n\t\t\t\t\t`^\\[(?:INFO|WARNING|ERROR)\\] Tests run: \\d+, Failures: \\d+, Errors: \\d+, Skipped: \\d+$`',
  MV + "|" + ML)
m('MO-1 mvn: signature: no-test line dropped', T, ', `^\\[INFO\\] No tests to run\\.$`)},', ')},',
  MV + "|" + ML)
m('MO-1 mvn: signature: total dropped', T, 'sig: compile(`^\\[(?:INFO|WARNING|ERROR)\\] Tests run: \\d+, Failures: \\d+, Errors: \\d+, Skipped: \\d+$`,\n\t\t\t\t\t`', 'sig: compile(`',
  MV + "|" + ML)
m('MO-1 mvn: signature: total does not read ERROR', T, '`^\\[(?:INFO|WARNING|ERROR)\\] Tests run: \\d+, Failures', '`^\\[(?:INFO|WARNING)\\] Tests run: \\d+, Failures',
  MV + "|" + ML)
m('MO-1 mvn: signature: total does not read WARNING', T, '`^\\[(?:INFO|WARNING|ERROR)\\] Tests run: \\d+, Failures', '`^\\[(?:INFO|ERROR)\\] Tests run: \\d+, Failures',
  MV + "|" + ML)
m('MO-1 mvn: signature: total does not read INFO', T, '`^\\[(?:INFO|WARNING|ERROR)\\] Tests run: \\d+, Failures', '`^\\[(?:WARNING|ERROR)\\] Tests run: \\d+, Failures',
  MV + "|" + ML)
m('MO-1 mvn: signature: goal failure dropped', T, '`^\\[ERROR\\] Failed to execute goal .* There are test failures\\.$`, `^\\[INFO\\] No tests to run\\.$`)},', '`^\\[INFO\\] No tests to run\\.$`)},',
  MV + "|" + ML)
m('MO-1 mvn: signature: goal failure unanchored at the front', T, '`^\\[ERROR\\] Failed to execute goal .* There are test failures\\.$`, `^\\[INFO\\] No tests to run\\.$`)},', '`\\[ERROR\\] Failed to execute goal .* There are test failures\\.$`, `^\\[INFO\\] No tests to run\\.$`)},',
  ML)
m('MO-1 mvn: signature: no-test line unanchored at the front', T, ', `^\\[INFO\\] No tests to run\\.$`)},', ', `\\[INFO\\] No tests to run\\.$`)},',
  ML)
m('MO-1 mvn: findProgram without the empty-word guard', T, 'rows[i].program == program || program != "" && rows[i].alias == program', 'rows[i].program == program || rows[i].alias == program',
  ML + "|" + GL + "|" + PU)
m('MO-1 mvn: tally: every test skipped is no empty run', Y, '\t\tcase skipped == tests:\n', '\t\tcase false && skipped == tests:\n',
  MV + "|" + ML)
m('MO-1 mvn: tally: a zero count is read', Y, 'if !ok || tests == 0 {', 'if !ok {',
  ML)
m('MO-1 mvn: tally: more skipped than counted is read', Y, 'case !ok || skipped > tests:', 'case !ok:',
  ML)
m('MO-1 mvn: tally: a long count is read', Y, 'if len(digits) == 0 || len(digits) > 9 {', 'if len(digits) == 0 {',
  ML)
m('MO-1 mvn: matchRow reads no tally', G, 'if result := tallied(row, line, rest); result != "" {', 'if result := tallied(row, line, rest); false && result != "" {',
  MV + "|" + ML)
m("MO-1 end lines: the run's own output is read as a script's", G, 'return matchRow(line, rest, row, row.pass, true)', 'return matchRow(line, rest, row, row.pass, false)',
  MV + "|" + ML + "|" + GL)
m("MO-1 end lines: a script's output is read as the run's own", G, 'matchRow(line, rest, candidate, pass, false)', 'matchRow(line, rest, candidate, pass, true)',
  ML + "|" + GL)
m('MO-1 end lines: an end line is read as nothing', G, 'if matches(row.ends, line) {', 'if false && matches(row.ends, line) {',
  MV + "|" + ML + "|" + GV + "|" + GL)
m('MO-1 end lines: no result is held', G, 'if result == "pass" || result == "empty" || result == "ended" || result == "unproven" {', 'if false {',
  ML + "|" + GL)
m('MO-1 end lines: a pass is not held', G, 'if result == "pass" || result == "empty" || result == "ended" || result == "unproven" {', 'if result == "empty" || result == "ended" || result == "unproven" {',
  ML + "|" + GL)
m('MO-1 end lines: an empty line is not held', G, 'if result == "pass" || result == "empty" || result == "ended" || result == "unproven" {', 'if result == "pass" || result == "ended" || result == "unproven" {',
  ML + "|" + GL)
m('MO-1 end lines: the first row has no place', G, 'if slot := endSlot(parser); slot >= 0 {', 'if slot := endSlot(parser); slot > 0 {',
  ML)
m('MO-1 end lines: any end line closes the run', E, 'g.unproven || g.end <= g.result {', 'g.unproven || g.end == 0 {',
  ML + "|" + GL)
m('MO-1 end lines: a held pass is not counted', E, 'if g.pass {', 'if false && g.pass {',
  MV + "|" + ML + "|" + GV + "|" + GL)
m('MO-1 end lines: a held empty line is not counted', E, 'if g.empty {', 'if false && g.empty {',
  MV + "|" + ML + "|" + GV + "|" + GL)
m('MO-1 end lines: a held pass names no parser', G, 'fallback(passParser, heldPass)', 'fallback(passParser, program)',
  MV + "|" + ML + "|" + GV + "|" + GL)
m('MO-1 end lines: one place for every row', E, 'return slot', 'return 0',
  ML)
m('MO-1 end lines: a row past the track is indexed', E, '\tif slot >= len(t) {\n\t\treturn\n\t}\n', '',
  EB)
m('MO-1 end lines: the first pass stands', E, 'g.pass, g.result = true, n', 'g.pass = true\n\t\tif g.result == 0 {\n\t\t\tg.result = n\n\t\t}',
  ML + "|" + GL)
m('MO-1 end lines: the first empty line stands', E, 'g.empty, g.result = true, n', 'g.empty = true\n\t\tif g.result == 0 {\n\t\t\tg.result = n\n\t\t}',
  ML)
m('MO-1 end lines: the first end stands', E, 'g.end = n', 'if g.end == 0 {\n\t\t\tg.end = n\n\t\t}',
  ML + "|" + GL)

# The unproven mark: a script's build failure and an Android variant's unit test task leave a pass unproven.
m('MO-1 unproven: an unproven line is not held', G, 'if result == "pass" || result == "empty" || result == "ended" || result == "unproven" {', 'if result == "pass" || result == "empty" || result == "ended" {',
  ML + "|" + GL)
m("MO-1 unproven: a row's own unproven lines are not read", G, 'if matches(row.unproven, line) || !direct && matches(row.directFail, line) {', 'if !direct && matches(row.directFail, line) {',
  GL)
m("MO-1 unproven: a script's build failure is no mark", G, 'if matches(row.unproven, line) || !direct && matches(row.directFail, line) {', 'if matches(row.unproven, line) || false && !direct && matches(row.directFail, line) {',
  ML + "|" + GL)
m('MO-1 unproven: a marked run is closed all the same', E, 'if g.unproven || g.end <= g.result {', 'if g.end <= g.result {',
  ML + "|" + GL)
m('MO-1 unproven: the mark is set only after the end line', E, 'g.unproven = true', 'g.unproven = g.end > 0',
  ML + "|" + GL)
m('MO-1 gradle: the variant test task is no unproven line', T, '\t\t\t\tunproven:   compile(`^> Task :(\\S+:)?test[A-Z]\\w*UnitTest( [A-Z-]+)?$`),\n', '',
  GL)
m('MO-1 gradle: unproven line unanchored at the front', T, '`^> Task :(\\S+:)?test[A-Z]\\w*UnitTest( [A-Z-]+)?$`', '`> Task :(\\S+:)?test[A-Z]\\w*UnitTest( [A-Z-]+)?$`',
  GL)
m('MO-1 gradle: unproven line unanchored at the end', T, '`^> Task :(\\S+:)?test[A-Z]\\w*UnitTest( [A-Z-]+)?$`', '`^> Task :(\\S+:)?test[A-Z]\\w*UnitTest( [A-Z-]+)?`',
  GL)
m('MO-1 gradle: unproven line reads no project', T, '`^> Task :(\\S+:)?test[A-Z]\\w*UnitTest( [A-Z-]+)?$`', '`^> Task :test[A-Z]\\w*UnitTest( [A-Z-]+)?$`',
  GL)
m('MO-1 gradle: unproven line reads no status word', T, '`^> Task :(\\S+:)?test[A-Z]\\w*UnitTest( [A-Z-]+)?$`', '`^> Task :(\\S+:)?test[A-Z]\\w*UnitTest$`',
  GL)
m('MO-1 gradle: unproven line reads a status of lower case', T, '`^> Task :(\\S+:)?test[A-Z]\\w*UnitTest( [A-Z-]+)?$`', '`^> Task :(\\S+:)?test[A-Z]\\w*UnitTest( [A-Za-z-]+)?$`',
  GL)
m('MO-1 gradle: drop the alias', T, '\t\t\t{program: "gradle", alias: "gradlew", perUnit: true,\n', '\t\t\t{program: "gradle", perUnit: true,\n',
  GV + "|" + GL + "|" + PF + "|" + GA + "|" + GH)
m('MO-1 gradle is no per-unit runner', T, '\t\t\t{program: "gradle", alias: "gradlew", perUnit: true,\n', '\t\t\t{program: "gradle", alias: "gradlew",\n',
  PU + "|" + GA + "|" + VT)
m('MO-1 gradle gives an exit of its own', T, '\t\t\t{program: "gradle", alias: "gradlew", perUnit: true,\n', '\t\t\t{program: "gradle", alias: "gradlew", perUnit: true, noTestExit: 5,\n',
  NX + "|" + GA)
m('MO-1 gradle: no-source line dropped', T, '\t\t\t\tempty: compile(`^> Task :(\\S+:)?test NO-SOURCE$`),\n', '',
  GV + "|" + GL)
m('MO-1 gradle: no-source line unanchored at the front', T, 'empty: compile(`^> Task :(\\S+:)?test NO-SOURCE$`', 'empty: compile(`> Task :(\\S+:)?test NO-SOURCE$`',
  GL)
m('MO-1 gradle: no-source line unanchored at the end', T, 'empty: compile(`^> Task :(\\S+:)?test NO-SOURCE$`', 'empty: compile(`^> Task :(\\S+:)?test NO-SOURCE`',
  GL)
m('MO-1 gradle: no-source line reads no project', T, 'empty: compile(`^> Task :(\\S+:)?test NO-SOURCE$`', 'empty: compile(`^> Task :test NO-SOURCE$`',
  GL)
m('MO-1 gradle: test line dropped from pass', T, '\t\t\t\tpass:  compile(`^> Task :(\\S+:)?test( UP-TO-DATE)?$`),\n', '',
  GV + "|" + GL)
m('MO-1 gradle: test line unanchored at the front', T, 'pass:  compile(`^> Task :(\\S+:)?test( UP-TO-DATE)?$`', 'pass:  compile(`> Task :(\\S+:)?test( UP-TO-DATE)?$`',
  GL)
m('MO-1 gradle: test line unanchored at the end', T, 'pass:  compile(`^> Task :(\\S+:)?test( UP-TO-DATE)?$`', 'pass:  compile(`^> Task :(\\S+:)?test( UP-TO-DATE)?`',
  ML + "|" + GV + "|" + GL)
m('MO-1 gradle: test line reads no project', T, 'pass:  compile(`^> Task :(\\S+:)?test( UP-TO-DATE)?$`', 'pass:  compile(`^> Task :test( UP-TO-DATE)?$`',
  GV + "|" + GL)
m('MO-1 gradle: up-to-date test line is no pass', T, 'pass:  compile(`^> Task :(\\S+:)?test( UP-TO-DATE)?$`', 'pass:  compile(`^> Task :(\\S+:)?test$`',
  GV + "|" + GL)
m('MO-1 gradle: test failed line dropped', T, 'fail: compile(`^> Task :(\\S+:)?test FAILED$`, ', 'fail: compile(',
  GL)
m('MO-1 gradle: test failed line unanchored at the front', T, '`^> Task :(\\S+:)?test FAILED$`', '`> Task :(\\S+:)?test FAILED$`',
  GL)
m('MO-1 gradle: test failed line unanchored at the end', T, '`^> Task :(\\S+:)?test FAILED$`', '`^> Task :(\\S+:)?test FAILED`',
  GL)
m('MO-1 gradle: failed count line dropped', T, ', `^\\d+ tests? completed, [1-9]\\d* failed`,', ',',
  GL)
m('MO-1 gradle: failed count line reads none failed', T, '`^\\d+ tests? completed, [1-9]\\d* failed`', '`^\\d+ tests? completed, \\d+ failed`',
  GL)
m('MO-1 gradle: failed count line unanchored at the front', T, '`^\\d+ tests? completed, [1-9]\\d* failed`', '`\\d+ tests? completed, [1-9]\\d* failed`',
  GL)
m('MO-1 gradle: failing tests line dropped', T, ',\n\t\t\t\t\t`^> There were failing tests\\.`', '',
  GL)
m('MO-1 gradle: failing tests line unanchored at the front', T, '`^> There were failing tests\\.`', '`> There were failing tests\\.`',
  GL)
m('MO-1 gradle: build failure is no direct failure', T, '\t\t\t\tdirectFail: compile(`^BUILD FAILED in (\\d+[a-z]+ ?)+$`),\n', '',
  GL + "|" + GH)
m('MO-1 gradle: build failure unanchored at the front', T, '`^BUILD FAILED in (\\d+[a-z]+ ?)+$`', '`BUILD FAILED in (\\d+[a-z]+ ?)+$`',
  GL)
m('MO-1 gradle: build failure unanchored at the end', T, '`^BUILD FAILED in (\\d+[a-z]+ ?)+$`', '`^BUILD FAILED in (\\d+[a-z]+ ?)+`',
  GL)
m('MO-1 gradle: build failure reads no time', T, '`^BUILD FAILED in (\\d+[a-z]+ ?)+$`', '`^BUILD FAILED`',
  GL)
m('MO-1 gradle: the end line is dropped', T, '\t\t\t\tends:       compile(`^BUILD SUCCESSFUL in (\\d+[a-z]+ ?)+$`),\n', '',
  GL + "|" + GH)
m('MO-1 gradle: end line unanchored at the front', T, '`^BUILD SUCCESSFUL in (\\d+[a-z]+ ?)+$`', '`BUILD SUCCESSFUL in (\\d+[a-z]+ ?)+$`',
  GL)
m('MO-1 gradle: end line unanchored at the end', T, '`^BUILD SUCCESSFUL in (\\d+[a-z]+ ?)+$`', '`^BUILD SUCCESSFUL in (\\d+[a-z]+ ?)+`',
  GL)
m('MO-1 gradle: end line reads no time', T, '`^BUILD SUCCESSFUL in (\\d+[a-z]+ ?)+$`', '`^BUILD SUCCESSFUL`',
  GL)
# (No row for a Gradle end line that reads a build failure: since the unproven mark it adds only
# 'BUILD FAILED in T', directFail's own pattern, which matchRow reads before the end line on every route.)
m('MO-1 gradle: signature: build line added', T, 'sig: compile(`^> Task :(\\S+:)?test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`', 'sig: compile(`^BUILD (SUCCESSFUL|FAILED) in (\\d+[a-z]+ ?)+$`,\n\t\t\t\t\t`^> Task :(\\S+:)?test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`',
  GV + "|" + GL)
m('MO-1 gradle: signature: a success line added', T, 'sig: compile(`^> Task :(\\S+:)?test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`', 'sig: compile(`^BUILD SUCCESSFUL in (\\d+[a-z]+ ?)+$`,\n\t\t\t\t\t`^> Task :(\\S+:)?test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`',
  GV + "|" + GL)
m('MO-1 gradle: signature: test line dropped', T, 'sig: compile(`^> Task :(\\S+:)?test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`,\n\t\t\t\t\t`', 'sig: compile(`',
  GV + "|" + GL)
m('MO-1 gradle: signature: test line unanchored at the front', T, 'sig: compile(`^> Task :(\\S+:)?test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`', 'sig: compile(`> Task :(\\S+:)?test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`',
  GL)
m('MO-1 gradle: signature: test line unanchored at the end', T, 'sig: compile(`^> Task :(\\S+:)?test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`', 'sig: compile(`^> Task :(\\S+:)?test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?`',
  GL)
m('MO-1 gradle: signature: test line reads no project', T, 'sig: compile(`^> Task :(\\S+:)?test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`', 'sig: compile(`^> Task :test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`',
  GV + "|" + GL)
m('MO-1 gradle: signature: bare test line dropped', T, 'test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`', 'test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)$`',
  GV + "|" + GL)
m('MO-1 gradle: signature: up-to-date dropped', T, 'test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`', 'test( NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`',
  GV + "|" + GL)
m('MO-1 gradle: signature: no-source dropped', T, 'test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`', 'test( UP-TO-DATE| FAILED| SKIPPED| FROM-CACHE)?$`',
  GV + "|" + GL)
m('MO-1 gradle: signature: failed dropped', T, 'test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`', 'test( UP-TO-DATE| NO-SOURCE| SKIPPED| FROM-CACHE)?$`',
  GL)
m('MO-1 gradle: signature: skipped dropped', T, 'test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`', 'test( UP-TO-DATE| NO-SOURCE| FAILED| FROM-CACHE)?$`',
  GL)
m('MO-1 gradle: signature: from-cache dropped', T, 'test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`', 'test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED)?$`',
  GL)
m('MO-1 gradle: signature: count line dropped', T, '`^> Task :(\\S+:)?test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`,\n\t\t\t\t\t`^\\d+ tests? completed, [1-9]\\d* failed(, \\d+ skipped)?$`, ', '`^> Task :(\\S+:)?test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`,\n\t\t\t\t\t',
  GL)
m('MO-1 gradle: signature: count line reads none failed', T, '`^\\d+ tests? completed, [1-9]\\d* failed(, \\d+ skipped)?$`', '`^\\d+ tests? completed, \\d+ failed(, \\d+ skipped)?$`',
  GL)
m('MO-1 gradle: signature: count line reads no skipped count', T, '`^\\d+ tests? completed, [1-9]\\d* failed(, \\d+ skipped)?$`', '`^\\d+ tests? completed, [1-9]\\d* failed$`',
  GL)
m('MO-1 gradle: signature: count line unanchored at the front', T, '`^\\d+ tests? completed, [1-9]\\d* failed(, \\d+ skipped)?$`', '`\\d+ tests? completed, [1-9]\\d* failed(, \\d+ skipped)?$`',
  GL)
m('MO-1 gradle: signature: failing tests line dropped', T, ', `^> There were failing tests\\. See the report at: \\S+$`)},', ')},',
  GL)
m('MO-1 gradle: signature: failing tests line unanchored at the front', T, '`^> There were failing tests\\. See the report at: \\S+$`', '`> There were failing tests\\. See the report at: \\S+$`',
  GL)
m('MO-1 end lines: the places are not counted up', E, 'slot++', '',
  ML + "|" + EE)
m('MO-1 end lines: the track has one place', E, 'const maxEnded = 4', 'const maxEnded = 1',
  GV + "|" + GL + "|" + EE)
m('MO-1 end lines: a row without end lines takes a place', E, 'if len(rows[i].ends) == 0 {', 'if false {',
  EE)
m("MO-1 ProgramFor answers with the word it was asked", T,
  "\t\tif row := findProgram(w); row != nil {\n\t\t\treturn row.program\n",
  "\t\tif row := findProgram(w); row != nil {\n\t\t\treturn w\n",
  PF + "|" + MH)
m("MO-1 mvn is no per-unit runner", T,
  '\t\t\t{program: "mvn", alias: "mvnw", perUnit: true,\n', '\t\t\t{program: "mvn", alias: "mvnw",\n',
  PU + "|" + MA + "|" + VT)
m("MO-1 mvn gives an exit of its own", T,
  '\t\t\t{program: "mvn", alias: "mvnw", perUnit: true,\n', '\t\t\t{program: "mvn", alias: "mvnw", perUnit: true, noTestExit: 5,\n',
  NX + "|" + MA)

# CTest: the row counts the tests a run skipped from the block that follows its
# count line (table.skipList, skippedListed), so the plumbing that hands a line
# the output after it, the two patterns of the list, and the two stops of the
# read are each held by the test that reads that part.
CV = "TestMO1_CtestIsReadByItsCountLine"
CS = "TestMO1_ACtestSkippedListSaysWhatDidNotRun"
CC = "TestMO1_ACtestCountLineSaysWhatRan"
CG = "internal/gateout/skiplist.go"
m("MO-1 ctest: the output after a line is not handed to a run's own row", G,
  'parser, result := matchLine(line, text, row)', 'parser, result := matchLine(line, nil, row)',
  CV)
m("MO-1 ctest: the output after a line is not handed to a delegated row", G,
  'parser, result = matchDelegatedLine(line, text, counted)', 'parser, result = matchDelegatedLine(line, nil, counted)',
  CV)
m("MO-1 ctest: the skip list is not read", Y,
  'if len(row.skipList) > 0 {', 'if false && len(row.skipList) > 0 {',
  CV + "|" + CS)
m("MO-1 ctest: a disabled test counts as skipped", T,
  '\\(Skipped\\)$`', '\\((?:Skipped|Disabled)\\)$`',
  CS)
m("MO-1 ctest: an entry has two spaces before its index", T,
  '`^\\t *\\d+ - .+ \\(Skipped\\)$`', '`^\\t  \\d+ - .+ \\(Skipped\\)$`',
  CS)
m("MO-1 ctest: the search for the heading runs past the next count line", CG,
  'case !listed && (matches(row.tally, line) || matches(row.fail, line)):', 'case !listed && false && (matches(row.tally, line) || matches(row.fail, line)):',
  CS)
m("MO-1 ctest: the block runs on past a line that is no entry's", CG,
  "case len(line) == 0 || line[0] != '\\t':", "case false && (len(line) == 0 || line[0] != '\\t'):",
  CS)
m("MO-1 ctest: the short count line is no count", T,
  '`^100% tests passed(?:, 0 tests failed)? out of (\\d+)$`', '`^100% tests passed, 0 tests failed out of (\\d+)$`',
  CV)
m("MO-1 ctest: no tests found is no empty line", T,
  'empty: compile(`^No tests were found!!!$`)', 'empty: compile(`^No tests were found!!!X$`)',
  CV + "|" + CC)
m("MO-1 ctest: the error line is no fail line", T,
  '`^Errors while running CTest$`', '`^Errors while running CTestX$`',
  CV + "|" + CC)
m("MO-1 ctest: the heading of the failed block is no fail line", T,
  '`^The following tests FAILED:$`', '`^The following tests FAILEDX:$`',
  CC)
m("MO-1 ctest: the project line signs nothing", T,
  '`^Test project .+$`, ', '',
  CV)
