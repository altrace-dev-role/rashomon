# RULES-29 A2: a line that hides a delegate's status (`make check 2>&1 | tail`,
# `timeout 60 npm test 2>&1 | tail`) reads as a pass only where the pass is the
# run's. Two rules, one break per part of each, each killed by a row of the
# tests named.
#
#   (a) A build target is read for a runner's lines (the wrapper read), and its
#       own marker (`make: *** [check] Error 1`) is no runner's: the target's
#       pass stands only where the delegate's own read of the same output is a
#       pass too (delegateReadsPass), and that read can come back unread.
#   (b) On a line that names a delegate, a time limit that may have fired
#       refuses the pass of any runner, not only a per-unit one: the script
#       ran pytest and the limit cut the step after it.

P = "internal/hook/post.go"
G = "internal/hook/gateoutput.go"
LIM = "TestTL29_ADelegatesPassIsRefusedWhereALimitMayHaveFired"
TGT = "TestTL29_ABuildTargetThatFailedAfterItsTestsIsNoPass"
READ = "TestTL29_TheDelegateReadIsNoPassWhereItDidNotHappen"
OLD_IF = '\t\tif hiddenOK && out.Kind == "summary_pass" && (delegate || gateout.PerUnit(out.Parser)) {\n'
CASE = '\t\t\t\tcase hiddenOK && w.Kind == "summary_pass" && !delegateReadsPass(payload, failure, program, deadline, p.now):\n'
READ_LINE = "\tout, _ := gateOutputStated(in, failure, shape.RunnerTest, program, deadline, now, false)\n"

# (b) when the limit's refusal reaches a delegate's line.
m("DL29 a delegate's pass is kept where a limit may have fired", P,
  OLD_IF, '\t\tif hiddenOK && out.Kind == "summary_pass" && gateout.PerUnit(out.Parser) {\n', LIM)
m("DL29 only a delegate's pass is refused where a limit may have fired", P,
  OLD_IF, '\t\tif hiddenOK && out.Kind == "summary_pass" && delegate {\n',
  "TestTL29_ALimitThatMayHaveFiredIsNotAPass")

# (a) when a build target's pass is refused.
m("DL29 a target's pass is refused where its own read is a pass", P,
  CASE, CASE.replace("!delegateReadsPass", "delegateReadsPass"), TGT)
m("DL29 a target's pass is refused on a line that hid no status", P,
  CASE, CASE.replace("hiddenOK && ", ""), TGT)
m("DL29 a refused target's pass keeps a kind that states a run", P,
  "\t\t\t\t\tw = gateout.NoSummary(w.Parser)\n",
  "\t\t\t\t\tw = gateout.LongerThanCall(w.Parser)\n", TGT)

# (a) the delegate's own read.
m("DL29 the target's second read is the wrapper's", G,
  READ_LINE, READ_LINE.replace("program, deadline", "gateout.Wrapper, deadline"), TGT)
m("DL29 the target's second read takes any kind but a failure for a pass", G,
  '\treturn out.Kind == "summary_pass"\n', '\treturn out.Kind != "summary_fail"\n', READ)
m("DL29 the target's second read has more than the budget", G,
  READ_LINE, READ_LINE.replace("program, deadline,", "program, deadline.Add(time.Hour),"), READ)
