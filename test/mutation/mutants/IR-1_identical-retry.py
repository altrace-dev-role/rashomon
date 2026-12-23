# IR-1 identical-retry: one command line that failed, ran again and failed
# again. The rows break what counts as a failure, where the count starts over,
# which writes lie between, what a line is named by, the script names a run
# keeps and their bounds, and the producer at PostToolUseFailure.
V = "internal/verify/retry.go"
H = "internal/hook/retry.go"
F = "internal/hook/failedscripts.go"
S = "internal/shape/script.go"
T = "internal/steer/render/render_retry.go"

m("IR-1 one failure is a retry", V,
  "\tif len(f.Failures) < 2 {\n", "\tif len(f.Failures) < 1 {\n", "TestIR1_ALineThatFailsAgainIsARetry")
m("IR-1 a pass does not start the count over", V,
  "\t\tif runs[i].passed {\n\t\t\tbreak\n\t\t}\n", "\t\tif runs[i].passed {\n\t\t\tcontinue\n\t\t}\n",
  "TestIR1_ALineThatFailsAgainIsARetry")
m("IR-1 a line is one line in every directory", V,
  "return r.digest == o.digest && r.cwd == o.cwd }", "return r.digest == o.digest }",
  "TestIR1_ALineThatFailsAgainIsARetry")
m("IR-1 a probe is a run", V,
  "if d.ToolName != \"Bash\" || d.Probe {", "if d.ToolName != \"Bash\" {", "TestIR1_ALineThatFailsAgainIsARetry")
m("IR-1 a call still running passed", V,
  "*e.Seq > limit || e.Backgrounded {", "*e.Seq > limit {", "TestIR1_ALineThatFailsAgainIsARetry")
m("IR-1 a command the shell could not start failed", V,
  "\treturn e.Outcome == store.ExecFailed && (e.ExitCode == nil || *e.ExitCode != 126 && *e.ExitCode != 127)\n",
  "\treturn e.Outcome == store.ExecFailed\n", "TestIR1_ALineThatFailsAgainIsARetry")
m("IR-1 the writes are taken from the first failure", V,
  "f.Failures[len(f.Failures)-2], landed, toolUseID)", "f.Failures[0], landed, toolUseID)",
  "TestIR1b_TheWritesNamedLieBetweenTheLastTwoFailures")
m("IR-1 a file tool that failed wrote", V,
  "d.ToolUseID == self || d.ToolName != \"Bash\" && e != nil && e.Outcome != store.ExecOK {", "d.ToolUseID == self {",
  "TestIR1b_TheWritesNamedLieBetweenTheLastTwoFailures")
m("IR-1 a call that names no write is not counted", V,
  "\t\tif missed {\n", "\t\tif false && missed {\n", "TestIR1b_TheWritesNamedLieBetweenTheLastTwoFailures")
m("IR-1 a pass of the program's other line is not seen", V,
  "return r.passed && r.program == last.program })", "return r.passed && r.same(last) })",
  "TestIR1c_APassOfTheProgramsOtherLineIsReported")
m("IR-1 the unnamed writes read as no edit", T,
  "\t\tunnamed = failed + \"; calls that may have written files since its previous failure: {calls}.\"\n",
  "\t\tunnamed = failed + \" and no recorded file edits between the runs; calls: {calls}.\"\n", "TestIR1d_RetryTextsWhole")
m("IR-1 a python file's name is not read", S,
  "\tcase pythonFile(run):\n", "\tcase false && pythonFile(run):\n", "TestIR1e_ScriptWordsNameWhatRunsAndNeverItsData")
m("IR-1 any program's operand is a script", S,
  "\tcase strings.Contains(run.Words[0], \"/\") && !run.Expands[0]:\n\t\treturn run.Words[:1]\n",
  "\tcase !run.Expands[0]:\n\t\treturn run.Words\n", "TestIR1e_ScriptWordsNameWhatRunsAndNeverItsData")
m("IR-1 the failure step reads no run", H,
  "\treturn p.event == FailureEvent && p.landedSeq > 0 &&", "\treturn false && p.event == FailureEvent && p.landedSeq > 0 &&",
  "TestIR1f_TheSecondFailureIsSaidOnce")
m("IR-1 the note is keyed by its call", H,
  "Key: line.Digest, Priority", "Key: p.toolUseID, Priority", "TestIR1f_TheSecondFailureIsSaidOnce")
m("IR-1 a v4 record keeps a script's name", H,
  "\tif p.scopeV5 {\n", "\tif true || p.scopeV5 {\n", "TestIR1h_RecordScopeV4KeepsNoScriptName")
# Encloses has no row of its own: slot.Path refuses the ".." a path outside
# the project starts with, so dropping either test alone changes no answer.
m("IR-1 a folder is a script", F,
  "err != nil || !info.Mode().IsRegular() ||", "err != nil || false && !info.Mode().IsRegular() ||",
  "TestIR1i_ScriptOfNamesOneProjectFile")
m("IR-1 a cd step does not move the script's directory", F,
  "\t\tdir, cmds = joined(dir, c.Words[1]), cmds[1:]\n", "\t\tcmds = cmds[1:]\n", "TestIR1i_ScriptOfNamesOneProjectFile")
m("IR-1 a line of two commands names one", F,
  "\tif root == \"\" || len(cmds) != 1 {\n", "\tif root == \"\" || len(cmds) == 0 {\n", "TestIR1i_ScriptOfNamesOneProjectFile")
m("IR-1 the script names have no count bound", F,
  "\tentries = entries[max(0, len(entries)-maxFailedScripts):]\n", "", "TestIR1j_TheScriptNamesAreBounded")
m("IR-1 the script names have no byte bound", F,
  "\t\tif len(b) <= maxFailedScriptsBytes {\n", "\t\tif true || len(b) <= maxFailedScriptsBytes {\n",
  "TestIR1j_TheScriptNamesAreBounded")
m("IR-1 a kept path is not checked on read", F,
  "\t\tif e.Digest != \"\" && slot.Path(e.Path).Validate() == nil {\n", "\t\tif e.Digest != \"\" {\n",
  "TestIR1j_TheScriptNamesAreBounded")
m("IR-1 forget leaves the script names", "internal/store/treestate.go",
  "\tif len(doomed) > 0 {\n", "\tif false && len(doomed) > 0 {\n", "TestIR1k_ForgetDropsTheScriptNames")
