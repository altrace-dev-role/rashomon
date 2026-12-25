# CHK-1: a project's own checks. The failed-fix loop, the note before a push or
# a pull request, and a spec's declared_fact rule. One break per rule.
L = "internal/verify/failedloop.go"
G = "internal/verify/prgate.go"
F = "internal/verify/factrule.go"
C = "cmd/rashomon/pretool_pr.go"
N = "internal/hook/scriptname.go"

# The loop.
m("CHK-1 a loop needs no edit", L,
  "\tif edits == 0 {", "\tif false && edits == 0 {", "TestFailedLoop")
m("CHK-1 a pass before a failure is a failure", L,
  "\tif first < 0 || !runs[first].failed() {", "\tif first < 0 {", "TestFailedLoop")
m("CHK-1 a check that now passed is a loop", L,
  "\tif last < 0 || !runs[last].failed() {", "\tif last < 0 {", "TestFailedLoop")
m("CHK-1 a program the shell did not find failed its check", L,
  "*c.x.ExitCode != exitNotFound && ", "", "TestFailedLoop")
m("CHK-1 a file the shell could not run failed its check", L,
  " && *c.x.ExitCode != exitNotRunnable", "", "TestFailedLoop")
m("CHK-1 an interpreter names its check", L,
  "*a.d.Shape.Program == *b.d.Shape.Program && scriptFile(*a.d.Shape.Program)", "*a.d.Shape.Program == *b.d.Shape.Program", "TestFailedLoop")
m("CHK-1 the step passes over a launch", "internal/hook/steerstep.go",
  "p.landedRunner || p.landedLaunch", "p.landedRunner || false && p.landedLaunch", "TestPRGate_TheRetryLoop")

# The script a line names.
m("CHK-1 a line that changes its directory names a script", N,
  "\t\tcase \"cd\", \"pushd\", \"popd\":", "\t\tcase \"pushd\", \"popd\":", "TestScriptNamed")
m("CHK-1 a line of two scripts names the last", N,
  "\t\tif found != \"\" && found != file {", "\t\tif false && found != \"\" {", "TestScriptNamed")
m("CHK-1 a script that is no file is named", N,
  "err != nil || !fi.Mode().IsRegular()", "err != nil || false && !fi.Mode().IsRegular()", "TestScriptNamed")

# The boundary.
m("CHK-1 a check that ran since still counts", G,
  " || ranSince(runs[i+1:], c)", " || false && ranSince(runs[i+1:], c)", "TestPRGate_Quiet")
m("CHK-1 any failed interpreter line is a check", G,
  "\t\tif name == \"\" && !c.d.Launch {", "\t\tif false && name == \"\" {", "TestPRGate_Quiet")
m("CHK-1 a claim about every check is no claim", G,
  "whole.admits(&s, p, len(pred))", "false && whole.admits(&s, p, len(pred))", "TestPRGate_TheRetryLoop")
m("CHK-1 the steer line keeps the script's path", G,
  "\treturn note, record\n}", "\treturn note, note\n}", "TestPRGate_TheRetryLoop")
m("CHK-1 a dry run is a push", C,
  "!slices.Contains(words, \"--dry-run\")", "true", "TestPRGate_BoundaryCall")
m("CHK-1 git's own options hide a push", "internal/verify/windows.go",
  "case w == \"-C\" || w == \"-c\" || ", "case w == \"-c\" || ", "TestPRGate_BoundaryCall")
m("CHK-1 a server's read is a pull request", C,
  "|| !slices.Contains([]string{\"create\", \"update\", \"edit\", \"merge\"}, verb)", "|| verb == \"\"", "TestPRGate_BoundaryCall")

# The declared fact.
m("CHK-1 an untrusted clause reaches the agent", F,
  "\t\tif !binding(sp.TrustOf(dr.Source)) {", "\t\tif false && !binding(sp.TrustOf(dr.Source)) {", "TestFactRule_")
m("CHK-1 a list in plain text is code", F,
  "\t\tcase \"\", \".txt\",", "\t\tcase \"\",", "TestFactRule_")
m("CHK-1 a fact is told at every write", "internal/hook/firstfact.go",
  "\t\treturn given\n", "\t\treturn false && given\n", "TestFactRule_")
m("CHK-1 a clause of any length parses", "internal/spec/kinds.go",
  "\tcase len(s) > MaxClauseBytes:", "\tcase false && len(s) > MaxClauseBytes:", "TestFactClause")
m("CHK-1 a clause of any character parses", "internal/spec/kinds.go",
  "\tcase strings.ContainsFunc(s, outsideClause):", "\tcase false && strings.ContainsFunc(s, outsideClause):", "TestFactClause")
m("CHK-1 a gate's failure states no fact", F,
  "failedGate(sp, dr.Rule.Gate, call):", "false && failedGate(sp, dr.Rule.Gate, call):", "TestFactGate")
m("CHK-1 a failure of two commands is the gate's", F,
  "\t\tif ran != nil {\n\t\t\treturn false\n\t\t}\n", "", "TestFactGate")
m("CHK-1 a gate that never ran failed", F,
  "(*call.Exit == exitNotFound || *call.Exit == exitNotRunnable)", "false", "TestFactGate")
m("CHK-1 an exact gate takes more words", F,
  " || exact && len(c.Words) != len(argv)", " || false && exact", "TestFactGate")
