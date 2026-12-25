# PG2-GAPS1 (PF-PG2, Wave VIII, rules version 37): mix test's output is read by
# a row of its own; a line of a run's output is read without the carriage
# return a CRLF output ends it with; cp, mv and install with -t name each
# source in the directory; zsh's `>! file` names its target beside bash's; the
# masked-runs sentence follows verify's rule for a per-unit runner's tail; and
# the test command's inference reads a CI step as the shell runs it, within
# its bounds.
T = "internal/gateout/tables.go"
X = "internal/gateout/mix.go"
G = "internal/gateout/gateout.go"
Y = "internal/gateout/tally.go"
K = "internal/gateout/skiplist.go"
ST = "internal/gateout/stated.go"

# gateout: mix's row. The tally line reads a pass by its numbers, so a count
# let out of the pattern makes a run of excluded tests a pass.
m("PG2-GAPS1 a mix run whose every test was excluded passed", X,
  "0 failures(?:, (\\d+) excluded)?", "0 failures(?:, \\d+ excluded)?", "TestPG2_MixAllExcludedIsEmptyRun")
m("PG2-GAPS1 a mix line that counts an invalid test is a pass", X,
  "excluded)?(?:, (\\d+) skipped)?$`", "excluded)?(?:, \\d+ invalid)?(?:, (\\d+) skipped)?$`", "TestPG2_MixSummaryPass")
m("PG2-GAPS1 a mix failure is no failure", T,
  "tally: compile(mixTally), fail: compile(mixFail),", "tally: compile(mixTally),", "TestPG2_MixSummaryFail")
m("PG2-GAPS1 mix is no per-unit runner", T,
  '{program: "mix", perUnit: true,', '{program: "mix", perUnit: false,', "TestPG2_MixIsPerUnit")
m("PG2-GAPS1 mix's row is signed by nothing", T,
  "empty: compile(mixZero, mixNone), sig: compile(mixTime, mixSeed)},", "empty: compile(mixZero, mixNone)},",
  "TestPG2_MixDelegatedAndWrapped")

# gateout: CRLF, the pairs and the fraction group.
m("PG2-GAPS1 a line keeps its carriage return", G,
  "\t\tline = trimCR(line)\n\t\tif facts != nil", "\t\tif facts != nil", "TestW8_ACRLFLineIsReadAsItsLine")
m("PG2-GAPS1 a total's count line keeps its carriage return", Y,
  "\tline = trimCR(line)\n\tat := count.FindSubmatchIndex(line)", "\tat := count.FindSubmatchIndex(line)",
  "TestW8_RecordedRunsReadTheSameWithCRLF")
m("PG2-GAPS1 a total of one pattern is read", Y,
  "if len(row.total) > 1 && row.total[0].Match(line) {", "if len(row.total) > 0 && row.total[0].Match(line) {",
  "TestW8_APatternGroupShortOfItsPairReadsNothing")
m("PG2-GAPS1 a skip list of one pattern is read", K,
  "\tif len(row.skipList) < 2 {\n\t\treturn 0, false\n\t}\n", "", "TestW8_APatternGroupShortOfItsPairReadsNothing")
m("PG2-GAPS1 a stated line is read by a fraction group it has not", ST,
  "\tif l.frac >= 0 && m[2*l.frac] >= 0 {\n", "\tif m[2*l.frac] >= 0 {\n", "TestW8_AStatedLineWithNoFractionGroupIsRead")

# shape: zsh's `>!` and the destination of cp, mv and install.
W = "internal/shape/writetargets.go"
C = "internal/shape/copytargets.go"
m("PG2-GAPS1 zsh's target of >! is not named", W,
  "\t\t\t\tif writes && w.bang(end+1, e) && positional(o.rule) {\n", "\t\t\t\tif false && writes && w.bang(end+1, e) && positional(o.rule) {\n",
  "TestWT1b_")
m("PG2-GAPS1 a stage that reads by place stays complete past >!", C,
  "\treturn rule == ruleLast || rule == ruleSed || rule == rulePerl\n", "\treturn rule == ruleLast && rule == ruleSed\n", "TestWT1b_")
m("PG2-GAPS1 a ! after a blank is zsh's operator", C,
  "\tif !t.glued || t.opaque || t.quotedAt == 0 ||", "\tif t.opaque || t.quotedAt == 0 ||", "TestWT1b_")
m("PG2-GAPS1 a quoted ! is zsh's operator", C,
  "\tif !t.glued || t.opaque || t.quotedAt == 0 ||", "\tif !t.glued || t.opaque ||", "TestWT1b_")
m("PG2-GAPS1 -t's directory is the file written", W,
  "\tif dir {\n\t\treturn dest, off, true, unsure\n\t}\n", "\tif dir {\n\t\treturn dest, off, false, unsure\n\t}\n", "TestWT4_")
m("PG2-GAPS1 a -t that ends a cluster is not read", C,
  "\t\tcase c == 't' && last:\n", "\t\tcase c == 't' && last && k == 1:\n", "TestWT4b_")
m("PG2-GAPS1 a source's whole path is joined to the directory", C,
  "\to.target(src, path.Join(dir.text[o.off:], base))\n", "\to.target(src, path.Join(dir.text[o.off:], src.text))\n", "TestWT4b_")
m("PG2-GAPS1 a source that is a directory is named", C,
  "\t\tstrings.HasSuffix(src.text, \"/\") || base == \".\" || base == \"..\" {\n", "\t\tbase == \"..\" {\n", "TestWT4b_")
m("PG2-GAPS1 a recursive copy is complete", C,
  "\t\tcase c == 'r' || c == 'R' || c == 'a':\n\t\t\to.unsure = true\n", "\t\tcase c == 'r' || c == 'R' || c == 'a':\n\t\t\to.unsure = false\n",
  "TestWT4c_")
m("PG2-GAPS1 --recursive is complete", C,
  "\t\tcase word == \"--recursive\" || word == \"--archive\":\n\t\t\to.unsure = true\n",
  "\t\tcase word == \"--recursive\" || word == \"--archive\":\n\t\t\to.unsure = false\n", "TestWT4c_")
m("PG2-GAPS1 install's mode is its destination", C,
  "\t\tcase name == \"install\" && (c == 'm' || c == 'o' || c == 'g'):\n", "\t\tcase false:\n", "TestWT4d_")
m("PG2-GAPS1 a line the runner list refuses is not refused", "internal/shape/not_a_run.go",
  "\treturn refused\n", "\treturn false\n", "TestW8_RefusesRunIsTheRunnerMatchsRefusal")

# report: the masked-runs sentence counts what verify leaves masked.
R = "internal/report/account.go"
TP = "TestW8_APerUnitTailsPassIsNotASummaryRead"
m("PG2-GAPS1 a per-unit runner's pass through a tail is a summary read", R,
  "\ttailed := rulesVersion >= shape.PerUnitTailRulesVersion && ", "\ttailed := false && ", TP)
m("PG2-GAPS1 the tail rule reads a record written before it", R,
  "\ttailed := rulesVersion >= shape.PerUnitTailRulesVersion && ", "\ttailed := ", TP)
m("PG2-GAPS1 a pass beside the run's own word stays counted", R,
  "\treturn !gateout.Delegated(program) && (gateout.WholeRun(program) || !tailed)\n", "\treturn !gateout.Delegated(program) && !tailed\n", TP)
m("PG2-GAPS1 a failed call is a summary read", R,
  "\tif e.Outcome != store.ExecOK {\n\t\treturn false\n\t}\n", "", "TestW8_AFailedCallIsNotASummaryRead")

# gateinfer: a CI step read as the shell runs it, within its bounds.
CI = "internal/gateinfer/ci.go"
GI = "internal/gateinfer/gateinfer.go"
GR = "internal/gateinfer/read.go"
m("PG2-GAPS1 a block line that goes on is a command of its own", CI,
  "\t\tmore := continues(text)\n", "\t\tmore := false && continues(text)\n", "TestW8_ABlockLineThatGoesOnIsOneCommand")
m("PG2-GAPS1 an escaped backslash carries the line on", CI,
  "\treturn n%2 == 1\n", "\treturn n > 0\n", "TestW8_ABlockLineThatGoesOnIsOneCommand")
m("PG2-GAPS1 a gathered command has no bound", CI,
  "r.pending.Len()+len(sep)+len(text) > MaxLine; r.over {", "false; r.over {", "TestW8_ABlockLineThatGoesOnIsOneCommand")
m("PG2-GAPS1 a here-document's body is read as commands", CI,
  "\tif !r.folded {\n\t\tr.docs = hereDocs(cmd)\n\t}\n", "", "TestW8_AHereDocumentsBodyIsNoCommand")
m("PG2-GAPS1 a here-string opens a body", CI,
  "\t\tcase strings.HasPrefix(cmd[i:], \"<<<\"):\n\t\t\ti += 2\n", "", "TestW8_AHereDocumentsBodyIsNoCommand")
m("PG2-GAPS1 a folded scalar is read line by line", CI,
  "\t\tr.block, r.folded, r.first = column+1, v[0] == '>', -1\n", "\t\tr.block, r.folded, r.first = column+1, false, -1\n",
  "TestW8_AFoldedScalarIsOneLine")
m("PG2-GAPS1 a block line's quotes are taken off", CI,
  "\tsegs, ok := segments(cmd)\n", "\tsegs, ok := segments(unquote(cmd))\n", "TestW8_OnlyAScalarsQuotesAreYAMLs")
WD = "TestW8_AStepsWorkingDirectoryIsWhereItRuns"
m("PG2-GAPS1 a step's working-directory is not read", CI,
  "\tcase isDir:\n", "\tcase false && isDir:\n", WD)
m("PG2-GAPS1 a default working-directory is read as the root", CI,
  "\tif r.step == 0 {\n\t\tr.void, r.out, r.late = true, nil, nil\n\t\treturn\n\t}\n", "\tif r.step == 0 {\n\t\treturn\n\t}\n", WD)
m("PG2-GAPS1 a working-directory out of the checkout is followed", CI,
  "\t\t\tif !r.dirKnown {\n\t\t\t\treturn\n\t\t\t}\n", "", WD)
m("PG2-GAPS1 a working-directory after its run moves nothing", CI,
  "\tr.out, r.late = r.under(r.out), r.under(r.late)\n", "", WD)
m("PG2-GAPS1 a nested list starts another step", CI,
  " && (r.step == 0 || indent < r.step) {", " {", WD)
CD = "TestW8_ADirectoryChangeTheLineDoesNotGiveIsUnknown"
m("PG2-GAPS1 cd ~ is a directory of the checkout", CI,
  " || strings.HasPrefix(args[0], \"~\") {", " {", CD)
m("PG2-GAPS1 cd - is a directory of the checkout", CI,
  "(strings.HasPrefix(args[0], \"-\") || strings.HasPrefix(args[0], \"+\")) {", "strings.HasPrefix(args[0], \"+\") {", CD)
m("PG2-GAPS1 a cd of any other form is passed over", GI,
  "\t\tcase moves(argv[0]):\n", "\t\tcase moves(argv[0]) && len(argv) == 2:\n", CD)
m("PG2-GAPS1 a popd is passed over", CI,
  "\treturn program == \"cd\" || program == \"pushd\" || program == \"popd\"\n", "\treturn program == \"cd\" || program == \"pushd\"\n", CD)
m("PG2-GAPS1 a line that runs no test names the gate", GI,
  " && !shape.RefusesRun(argv):\n", " && (!shape.RefusesRun(argv) || true):\n", "TestW8_ACIStepThatRunsNoTestNamesNoGate")
m("PG2-GAPS1 a line the bound cut is read", GR,
  "\t\tif atEOF && in.N == 0 && ", "\t\tif false && atEOF && in.N == 0 && ", "TestW8_ALineTheBoundCutIsNotRead")
BD = "TestW8_DirectoriesAreListedWithinTheirBound"
m("PG2-GAPS1 every workflow is read", GI,
  "len(files) < MaxWorkflows && e.Type().IsRegular()", "e.Type().IsRegular()", BD)
m("PG2-GAPS1 the workflows are listed past a walk's bound", GI,
  "readDir(root, \".github/workflows\", MaxWalk)", "readDir(root, \".github/workflows\", 2*MaxWalk)", BD)
m("PG2-GAPS1 the root is listed past a walk's bound", GI,
  "readDir(root, \"\", MaxWalk)", "readDir(root, \"\", 2*MaxWalk)", BD)
m("PG2-GAPS1 a Makefile's ::= is a rule", GI,
  "\t\tassigns := strings.HasPrefix(rest, \":=\") || strings.HasPrefix(rest, \"::=\")\n", "\t\tassigns := false\n",
  "TestGI1_AMakefileVariableIsNoTarget")
m("PG2-GAPS1 mix test is no command of the table", GI,
  "\t{\"mix\", \"test\"},\n", "", "TestW8_MixProjectsNameMixTest")
m("PG2-GAPS1 a Mix project's manifest names nothing", GI,
  "\t\t\t{file: lang.MixManifest, argv: []string{\"mix\", \"test\"}},\n", "", "TestW8_MixProjectsNameMixTest")
