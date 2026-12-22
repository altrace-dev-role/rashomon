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
  "\t\treturn !gateout.Delegated(r.Program)\n", "\t\treturn true\n",
  "TestMO1_ADelegatedRunIsReadOnlyWhereItIsRed")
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

# Maven: mvn test's own lines, the tally of a module's counts, and the project's
# own wrapper script as the row's alias. The rows name the tests that read the
# recorded runs, the hand-built lines and the wrapper's answers (gateout), the
# post of the wrapper script (hook) and the tail rule of a per-unit runner
# (verify). The generated rows come from a port of the classifier that ran each
# of them against every case first.
Y = "internal/gateout/tally.go"
MV = "TestMO1_MavenIsReadByItsRecordedRuns"
ML = "TestMO1_AMavenLineIsReadWhole"
MA = "TestMO1_AMavenWrapperScriptAnswersAsItsRow"
MH = "TestMO1_MavenIsReadThroughItsWrapperScript"
PF = "TestMO1_ProgramForNamesTheLaunchedRunner"
PU = "TestMO1_PerUnitNamesTheRowsThatPrintOneResultPerUnit"
VT = "TestMO1_ATailOfAPerUnitRunnerKeepsItsEmptyRunMasked"

m('MO-1 mvn: drop the alias', T,
  '\t\t\t{program: "mvn", alias: "mvnw", perUnit: true,\n', '\t\t\t{program: "mvn", perUnit: true,\n',
  MV + "|" + PF + "|" + MA + "|" + MH + "|" + VT)
m('MO-1 mvn: no-test line one dropped', T,
  '`^\\[INFO\\] No tests to run\\.$`, `^\\[INFO\\] Tests are skipped\\.$`', '`^\\[INFO\\] Tests are skipped\\.$`',
  MV + "|" + ML)
m('MO-1 mvn: skipped line dropped', T,
  '`^\\[INFO\\] No tests to run\\.$`, `^\\[INFO\\] Tests are skipped\\.$`', '`^\\[INFO\\] No tests to run\\.$`',
  MV + "|" + ML)
m('MO-1 mvn: no-test line unanchored at the front', T,
  '`^\\[INFO\\] No tests to run\\.$`', '`\\[INFO\\] No tests to run\\.$`',
  ML)
m('MO-1 mvn: no-test line unanchored at the end', T,
  '`^\\[INFO\\] No tests to run\\.$`', '`^\\[INFO\\] No tests to run\\.`',
  ML)
m('MO-1 mvn: skipped line unanchored at the end', T,
  '`^\\[INFO\\] Tests are skipped\\.$`', '`^\\[INFO\\] Tests are skipped\\.`',
  ML)
m('MO-1 mvn: tally unanchored at the front', T,
  'tally: compile(`^\\[(?:INFO', 'tally: compile(`\\[(?:INFO',
  ML)
m('MO-1 mvn: tally unanchored at the end', T,
  'Skipped: (\\d+)$`),', 'Skipped: (\\d+)`),',
  ML)
m('MO-1 mvn: tally does not read WARNING', T,
  '`^\\[(?:INFO|WARNING)\\] Tests run: (\\d+),', '`^\\[(?:INFO)\\] Tests run: (\\d+),',
  MV + "|" + ML)
m('MO-1 mvn: tally reads any failures count', T,
  'Tests run: (\\d+), Failures: 0, Errors: 0, Skipped: (\\d+)$`', 'Tests run: (\\d+), Failures: \\d+, Errors: 0, Skipped: (\\d+)$`',
  ML)
m('MO-1 mvn: tally reads any errors count', T,
  'Failures: 0, Errors: 0, Skipped: (\\d+)$`', 'Failures: 0, Errors: \\d+, Skipped: (\\d+)$`',
  ML)
m('MO-1 mvn: tally dropped', T,
  '\t\t\t\ttally: compile(`^\\[(?:INFO|WARNING)\\] Tests run: (\\d+), Failures: 0, Errors: 0, Skipped: (\\d+)$`),\n', '',
  MV + "|" + ML)
m('MO-1 mvn: first fail form reads any count', T,
  '`^\\[ERROR\\] Tests run: \\d+, Failures: [1-9]`', '`^\\[ERROR\\] Tests run: \\d+, Failures: \\d+`',
  ML)
m('MO-1 mvn: second fail form reads any count', T,
  '`^\\[ERROR\\] Tests run: \\d+, Failures: \\d+, Errors: [1-9]`', '`^\\[ERROR\\] Tests run: \\d+, Failures: \\d+, Errors: \\d+`',
  ML)
m('MO-1 mvn: first fail form dropped', T,
  '`^\\[ERROR\\] Tests run: \\d+, Failures: [1-9]`, `^\\[ERROR\\] Tests run: \\d+, Failures: \\d+, Errors: [1-9]`', '`^\\[ERROR\\] Tests run: \\d+, Failures: \\d+, Errors: [1-9]`',
  ML)
m('MO-1 mvn: second fail form dropped', T,
  '`^\\[ERROR\\] Tests run: \\d+, Failures: [1-9]`, `^\\[ERROR\\] Tests run: \\d+, Failures: \\d+, Errors: [1-9]`,\n\t\t\t\t\t`^\\[ERROR\\] There are test failures\\.$`', '`^\\[ERROR\\] Tests run: \\d+, Failures: [1-9]`,\n\t\t\t\t\t`^\\[ERROR\\] There are test failures\\.$`',
  ML)
m('MO-1 mvn: failures line dropped', T,
  '`^\\[ERROR\\] Tests run: \\d+, Failures: \\d+, Errors: [1-9]`,\n\t\t\t\t\t`^\\[ERROR\\] There are test failures\\.$`, `^\\[ERROR\\] Failed to execute goal .* There are test failures\\.$`),\n', '`^\\[ERROR\\] Tests run: \\d+, Failures: \\d+, Errors: [1-9]`,\n\t\t\t\t\t`^\\[ERROR\\] Failed to execute goal .* There are test failures\\.$`),\n',
  ML)
m('MO-1 mvn: goal failure line dropped from fail', T,
  '`^\\[ERROR\\] There are test failures\\.$`, `^\\[ERROR\\] Failed to execute goal .* There are test failures\\.$`),\n\t\t\t\tsig:', '`^\\[ERROR\\] There are test failures\\.$`),\n\t\t\t\tsig:',
  MV)
m('MO-1 mvn: a build failure is a failed test', T,
  '`^\\[ERROR\\] There are test failures\\.$`, `^\\[ERROR\\] Failed to execute goal .* There are test failures\\.$`),\n', '`^\\[ERROR\\] There are test failures\\.$`, `^\\[ERROR\\] Failed to execute goal .* There are test failures\\.$`, `^\\[ERROR\\] BUILD FAILURE$`),\n',
  MV + "|" + ML)
m('MO-1 mvn: a build success is a pass', T,
  '\t\t\t{program: "mvn", alias: "mvnw", perUnit: true,\n', '\t\t\t{program: "mvn", alias: "mvnw", perUnit: true, pass: compile(`^\\[INFO\\] BUILD SUCCESS$`),\n',
  MV + "|" + ML + "|" + SF)
m('MO-1 mvn: signature: build line dropped', T,
  '`^\\[(?:INFO|ERROR)\\] BUILD (?:SUCCESS|FAILURE)$`,\n\t\t\t\t\t`^\\[(?:INFO|WARNING|ERROR)\\] Tests run: \\d+, Failures: \\d+, Errors: \\d+, Skipped: \\d+$`', '`^\\[(?:INFO|WARNING|ERROR)\\] Tests run: \\d+, Failures: \\d+, Errors: \\d+, Skipped: \\d+$`',
  MV + "|" + ML)
m('MO-1 mvn: signature: build line is INFO only', T,
  '`^\\[(?:INFO|ERROR)\\] BUILD (?:SUCCESS|FAILURE)$`', '`^\\[(?:INFO)\\] BUILD (?:SUCCESS|FAILURE)$`',
  MV + "|" + ML)
m('MO-1 mvn: signature: build line is SUCCESS only', T,
  'BUILD (?:SUCCESS|FAILURE)$`', 'BUILD (?:SUCCESS)$`',
  MV + "|" + ML)
m('MO-1 mvn: signature: total dropped', T,
  '`^\\[(?:INFO|ERROR)\\] BUILD (?:SUCCESS|FAILURE)$`,\n\t\t\t\t\t`^\\[(?:INFO|WARNING|ERROR)\\] Tests run: \\d+, Failures: \\d+, Errors: \\d+, Skipped: \\d+$`,\n\t\t\t\t\t`^\\[ERROR\\] Failed to execute goal .* There are test failures\\.$`)},\n', '`^\\[(?:INFO|ERROR)\\] BUILD (?:SUCCESS|FAILURE)$`,\n\t\t\t\t\t`^\\[ERROR\\] Failed to execute goal .* There are test failures\\.$`)},\n',
  ML)
m('MO-1 mvn: signature: total does not read ERROR', T,
  '`^\\[(?:INFO|WARNING|ERROR)\\] Tests run: \\d+, Failures', '`^\\[(?:INFO|WARNING)\\] Tests run: \\d+, Failures',
  ML)
m('MO-1 mvn: signature: total does not read WARNING', T,
  '`^\\[(?:INFO|WARNING|ERROR)\\] Tests run: \\d+, Failures', '`^\\[(?:INFO|ERROR)\\] Tests run: \\d+, Failures',
  ML)
m('MO-1 mvn: signature: goal failure dropped', T,
  '`^\\[(?:INFO|WARNING|ERROR)\\] Tests run: \\d+, Failures: \\d+, Errors: \\d+, Skipped: \\d+$`,\n\t\t\t\t\t`^\\[ERROR\\] Failed to execute goal .* There are test failures\\.$`)},\n', '`^\\[(?:INFO|WARNING|ERROR)\\] Tests run: \\d+, Failures: \\d+, Errors: \\d+, Skipped: \\d+$`)},\n',
  MV)
m('MO-1 mvn: findProgram without the empty-word guard', T,
  'rows[i].program == program || program != "" && rows[i].alias == program', 'rows[i].program == program || rows[i].alias == program',
  ML + "|" + PU)
m('MO-1 mvn: tally: every test skipped is no empty run', Y,
  '\t\tcase skipped == tests:\n', '\t\tcase false && skipped == tests:\n',
  MV + "|" + ML)
m('MO-1 mvn: tally: a zero count is read', Y,
  'if !ok || tests == 0 {', 'if !ok {',
  ML)
m('MO-1 mvn: tally: more skipped than counted is read', Y,
  'case !ok || skipped > tests:', 'case !ok:',
  ML)
m('MO-1 mvn: tally: a long count is read', Y,
  'if len(digits) == 0 || len(digits) > 9 {', 'if len(digits) == 0 {',
  ML)
m('MO-1 mvn: matchRow reads no tally', G,
  'if result := tallied(row.tally, line); result != "" {', 'if result := tallied(row.tally, line); false && result != "" {',
  MV + "|" + ML)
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
