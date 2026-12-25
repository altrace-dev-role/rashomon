# PG2-CHECK1 (PF-PG2): a lint, typecheck or scan run is read by a row of its own
# kind (gateout's table.kind), and unittest's pass by its count line and the
# verdict under it, read together. Each break lets a run that checked nothing,
# another kind's run, or a printed 0 stand for a pass, and names the test that
# holds it.
T = "internal/gateout/tables.go"
Y = "internal/gateout/tally.go"
UT = "TestPG2_UnittestsCountAndVerdictAreReadTogether"
KIND = "TestPG2_ACheckRowReadsNoOtherKind"
SILENT = "TestPG2_ARunnerSilentOnAPassNeverPasses"

# unittest: neither line is a pass alone.
m("PG2-CHECK1 a bare OK is unittest's pass, whatever its count", T,
  '{program: "unittest", fail:', '{program: "unittest", pass: compile(`^OK$`), fail:', UT)
m("PG2-CHECK1 a run whose every test was skipped passed", Y,
  "\tcase skipped == tests:\n\t\treturn \"empty\"\n\t}\n\treturn \"pass\"\n}\n\n// firstLine",
  "\tcase false && skipped == tests:\n\t\treturn \"empty\"\n\t}\n\treturn \"pass\"\n}\n\n// firstLine", UT)
m("PG2-CHECK1 an OK further down is the count's verdict", Y,
  "\t\tif line = trimCR(line); len(line) > 0 {\n", "\t\tif line = trimCR(line); bytes.HasPrefix(line, []byte(\"OK\")) {\n", UT)

# A row counts in a run of its own kind, and a delegate's in any.
m("PG2-CHECK1 a check row counts in a test run's output", T,
  "\treturn row.delegate || rowKind(row) == kind\n", "\treturn row.delegate || rowKind(row) == kind || true\n", KIND)
m("PG2-CHECK1 a delegate's failure marker is not read in a check run", T,
  "\treturn row.delegate || rowKind(row) == kind\n", "\treturn rowKind(row) == kind\n",
  "TestPG2_ADelegatesMarkerFailsACheckRun")
m("PG2-CHECK1 a check runner is a wrapper's runner", T,
  '\treturn row != nil && !row.delegate && row.kind == ""\n', "\treturn row != nil && !row.delegate\n", KIND)

# The rows that are silent on a pass have a fail line alone.
m("PG2-CHECK1 a tsc that printed nothing passed", T,
  '{program: "tsc", kind: "typecheck", fail:', '{program: "tsc", kind: "typecheck", pass: compile(`^$`), fail:',
  SILENT + "|TestMO1_EveryRunnerHasASummaryForm")
m("PG2-CHECK1 eslint's warnings alone are a failure", T,
  r'kind: "lint", fail: compile(`^\x{2716} [1-9]\d* problems? \([1-9]\d* errors?,`)',
  r'kind: "lint", fail: compile(`^\x{2716} [1-9]\d* problems? \(\d+ errors?,`)', SILENT)

# The hook reads a check run as its own kind and keeps the read over a printed 0.
m("PG2-CHECK1 a printed 0 replaces a check runner's failing summary", "internal/hook/post.go",
  "\tcase kind == shape.RunnerTest, checkKind(kind):\n", "\tcase kind == shape.RunnerTest:\n",
  "TestPG2_APrintedZeroKeepsACheckRunsRead")
m("PG2-CHECK1 the hook classifies a check run as a test", "internal/hook/gateoutput.go",
  "\t\t\tnext = gateout.ClassifyWithin(kind, program, text, deadline, now)\n", "\t\t\tnext = gateout.ClassifyWithin(shape.RunnerTest, program, text, deadline, now)\n",
  "TestPG2_ACheckRunsOutputIsClassified")
