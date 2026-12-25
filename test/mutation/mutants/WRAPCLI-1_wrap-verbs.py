# WRAPCLI-1: rashomon wrap (cmd/rashomon/wrap.go, wrap_commit.go), the steps a
# script takes around a command and the check of a staged change. The rules are
# the ones the person trusts, and what binds nothing is said; the run's folder
# is removed whether or not there is a report; what the agent was told is read
# from the log that began during the run, of this project, and with two that
# fit nothing is said to have come first; the commit check ends with 1 for a
# broken rule and for nothing else; a git hook comes back to the byte. Each
# break below is one of those undone.
W = "cmd/rashomon/wrap.go"
C = "cmd/rashomon/wrap_commit.go"
STEPS = "TestWrap_TheStepsSayWhatARunBroke"
m("WRAPCLI-1 a rule about a language is judged by none", W, "wrap.Options{Lang: wrapLang(root)}", "wrap.Options{Lang: func(string) (string, bool) { return root[:0], false }}", STEPS)
m("WRAPCLI-1 a commit is judged by no rule about a language", W, "Spec: sp, Lang: wrapLang(root)}", "Spec: sp}", "TestWrapPreCommit_OnlyABrokenRuleIsAnError")
m("WRAPCLI-1 the exit status is lost", W, "\t\t\texit = &n\n", "\t\t\t_ = n\n", STEPS)
m("WRAPCLI-1 the gate asked for is not named", W, "\tfor _, p := range due {\n", "\tfor _, p := range due[:0] {\n", STEPS)
m("WRAPCLI-1 the run's folder is left", W, "err = errors.Join(err, r.Close())", "err = errors.Join(err)", STEPS)
m("WRAPCLI-1 what the reading cannot tell is not said", W, "\tfor _, l := range limits {\n", "\tfor _, l := range limits[:0] {\n", STEPS)
FREE = "TestWrap_AnUntrustedSpecRunsNothing"
m("WRAPCLI-1 an untrusted gate is not counted", W, "\t\tgates += free(d.Source)\n", "\t\tgates += 0 * free(d.Source)\n", FREE)
m("WRAPCLI-1 an untrusted rule is not counted", W, "\t\trules += free(d.Source)\n", "\t\trules += 0 * free(d.Source)\n", FREE)
m("WRAPCLI-1 what is not judged is not said", W, "\t\tfmt.Fprintln(stderr, \"rashomon:\", withheld)\n\t}\n\tline := r.Dir()\n", "\t}\n\tline := r.Dir()\n", FREE)
TOLD = "TestWrap_WhatTheAgentWasToldIsReadWithWhatItBroke"
m("WRAPCLI-1 what the agent was told is not read", W, "\ttold, how := toldDuring(rep, root)\n", "\ttold, how := toldDuring(rep, root)\n\ttold = nil\n", TOLD)
m("WRAPCLI-1 two logs are one command's", W, "\tif fits == 1 {\n", "\tif fits >= 1 {\n", TOLD)
IN = "TestToldIn_ALogThatBeganBeforeTheRunIsNotTheRuns"
m("WRAPCLI-1 a session from before the run is the run's", W, "\t\tif l.At < from {\n", "\t\tif false && l.At < from {\n", IN)
m("WRAPCLI-1 another project's log is the run's", W, "l.At <= to && l.Project == project", "l.At <= to", IN)
m("WRAPCLI-1 a log from after the run is the run's", W, "l.At <= to && l.Project == project", "l.Project == project", IN)
ORDER = "TestWrap_AStepOutOfOrder"
m("WRAPCLI-1 end takes an exit status", W, "args[i] == \"--exit\" && exits:", "args[i] == \"--exit\":", ORDER)
COMMIT = "TestWrapPreCommit_OnlyABrokenRuleIsAnError"
m("WRAPCLI-1 a broken rule passes", C, "\treturn errBroken(len(rows))\n", "\treturn nil\n", COMMIT)
m("WRAPCLI-1 a check not made stops the commit", C, "was not checked:\", err)\n\treturn nil\n", "was not checked:\", err)\n\treturn err\n", COMMIT)
m("WRAPCLI-1 a panic stops the commit", C, "err := safe.Guard(func() error { return checkStaged(stdin, stdout, stderr) })", "err := checkStaged(stdin, stdout, stderr)", COMMIT)
IMPORTS["WRAPCLI-1 a panic stops the commit"] = (C, "\t\"github.com/altrace-dev-role/rashomon/internal/safe\"\n", "")
HOOK = "TestWrapPreCommit_TheHookIsGivenBackAsItWas"
m("WRAPCLI-1 a hook's mode is changed", C, "mode, text = fi.Mode().Perm(), string(b)", "_, text = fi.Mode().Perm(), string(b)", HOOK)
m("WRAPCLI-1 a hook of the check alone is left empty", C, "\tcase now == \"\":\n", "\tcase false && now == \"\":\n", HOOK)
m("WRAPCLI-1 --enforce adds a check that stops nothing", C, "wrap.AddPreCommit(text, exe, enforce)", "wrap.AddPreCommit(text, exe, false)", "TestWrap_TheCommitHookStopsABrokenRuleAlone")
m("WRAPCLI-1 the usage screen names no wrap", "cmd/rashomon/verbs.go", "\txrayUsage +\n\twrapUsage +\n", "\txrayUsage +\n", "TestWrap_TheUsageScreenNamesIt")
