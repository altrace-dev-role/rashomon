# RULES-29 C: a script or a shell behind `timeout DURATION` or `time [-p]` is a
# launch (shape.prefixIn, read by launch), and a launch behind a time limit
# whose exit status is not its own is a pass the post hook keeps unread where
# the call lasted until the limit (shape.LaunchLimit, launchGroup and
# ownsStatus, hook.launchLimitFired and the new case of the wrapper branch of
# the post hook). One break per rule of the prefix, one per rule of the limit's
# reading, and one per place a run may stand; each is killed by a row of the
# tests named.
#
# Not here:
# - The `k >= end` guard in prefixIn's text, and its named(i+2) and named(next)
#   guards. Command.word(k) indexes c.Words[k] with no bound, so a break there
#   panics the test binary instead of misreading a line.
# - The `&& named(next)` after `w == "-p"`. The word is `-p` itself, with no
#   expansion and no escape in it, and plainWord accepts it: the test is
#   always true, so a mutant that drops it reads the same lines.
# - The `!plain` test on the duration word. isDuration already refuses any word
#   an expansion or an escape leaves in the text, so it adds nothing to it.
# - The `if !ok { return false }` in launch. A refused prefix leaves the
#   program word at timeout or time, and neither is a launch.
# - The `return runs == 1` in ownsStatus. A group has at least one run, and a
#   second one that holds always fails the `k != last` test first, so the count
#   at the end is 1 wherever it is reached.
# - The strings.Contains(cmd, "timeout") and launchWord tests in LaunchLimit.
#   They only spare the tokenizer a line that cannot say a limit; without them
#   the same line reads as no limit.
# - The !failure test of the new case in the post hook. A failure event's read
#   could not be derived without running Go; it is the test the printed
#   status's case carries too, and no hook test pins that one either.

V = "internal/shape/verb.go"
L = "internal/shape/launch.go"
M = "internal/shape/masked_limit.go"
P = "internal/shape/masked_probe.go"
G = "internal/hook/gateoutput.go"
H = "internal/hook/post.go"
BOTH = "TestLP1_BothReadersTakeTheSamePrefix"
LAUNCHES = "TestLP1_AScriptBehindATimeOrATimeoutIsALaunch"
LL = "TestLL1_LaunchLimit"
ONLY = "TestLL1_OnlyAShellToolsLineIsRead"
HK = "TestLL1_ALaunchBehindALimitThatMayHaveFiredIsNotAPass"
PF = "TestLL1_APrintedFailingStatusSaysMoreThanTheLimit"
BG = "TestLL1_ABackgroundedLaunchKeepsItsRead"

# The prefix: which words are stepped past, and which lines refuse.
m("LP29 the timeout prefix is not stepped past", V,
  '\tif prog == "timeout" {\n\t\tif d, plain := text(i + 1);',
  '\tif false && prog == "timeout" {\n\t\tif d, plain := text(i + 1);', LAUNCHES)
m("LP29 any word is a duration", V,
  '!plain || !isDuration(d) || !named(i+2)',
  '!plain || d == "" || !named(i+2)', BOTH)
m("LP29 the time prefix is not stepped past", V,
  '\tif prog == "time" {\n\t\tnext := i + 1\n\t\tif w, _ := text(next);',
  '\tif false && prog == "time" {\n\t\tnext := i + 1\n\t\tif w, _ := text(next);', LAUNCHES)
m("LP29 time is not read after a timeout", V,
  '\tif prog == "time" {\n\t\tnext := i + 1\n\t\tif w, _ := text(next);',
  '\tif prog == "time" && i == 0 {\n\t\tnext := i + 1\n\t\tif w, _ := text(next);', LAUNCHES)
m("LP29 time -p is not read", V,
  'w == "-p" && named(next)',
  'w == "-x" && named(next)', LAUNCHES)
m("LP29 a word plainWord refuses names a program", V,
  '\t\treturn plain && plainWord(w)\n',
  '\t\treturn plain && (plainWord(w) || w != "")\n', BOTH)
m("LP29 the program after a timeout is one word early", V,
  '\t\ti, prog = i+2, path.Base(w)\n',
  '\t\ti, prog = i+1, path.Base(w)\n', BOTH)
m("LP29 a refused timeout reads as no prefix", V,
  '\t\t\treturn i, prog, false\n\t\t}\n\t\tw, _ := word(i + 2)\n',
  '\t\t\treturn i, prog, true\n\t\t}\n\t\tw, _ := word(i + 2)\n', BOTH)
m("LP29 a refused time reads as no prefix", V,
  '\t\tif !named(next) {\n\t\t\treturn i, prog, false\n\t\t}\n',
  '\t\tif !named(next) {\n\t\t\treturn i, prog, true\n\t\t}\n', BOTH)

# How launch reads the words after the prefix.
m("LP29 launch reads no prefix", L,
  '\ti, prog, ok := prefixIn(c.word, 0, path.Base(c.Words[0]), len(c.Words))\n',
  '\ti, prog, ok := 0, path.Base(c.Words[0]), true\n', LAUNCHES)
m("LP29 a launch's arguments start at the first word", L,
  '\targs := c.Words[i+1:]\n',
  '\targs := c.Words[1:]\n', LAUNCHES)
m("LP29 a launcher behind a prefix is read from the first word", L,
  'unwrappedIn(c.word, i, prog, len(c.Words))',
  'unwrappedIn(c.word, 0, prog, len(c.Words))', LAUNCHES)

# What LaunchLimit reads.
m("LP29 a tool that is no shell is read", M,
  '\tif verbForTool(toolName) != VerbExecute {\n\t\treturn 0, false, false\n',
  '\tif false && verbForTool(toolName) != VerbExecute {\n\t\treturn 0, false, false\n', ONLY)
m("LP29 a control byte is read", M,
  '|| controlByte(cmd) || !launchWord(cmd) {',
  '|| !launchWord(cmd) {', LL)
m("LP29 a limit before a command that launches nothing is read", M,
  'limited && launch(reading, c, 0) && (!ok || ms < limitMS)',
  'limited && (!ok || ms < limitMS)', LL)
m("LP29 the largest limit is taken", M,
  '(!ok || ms < limitMS)',
  '(!ok || ms > limitMS)', LL)
m("LP29 a walk that stopped reads as no limit", M,
  '\tif !walked {\n',
  '\tif !walked && false {\n', LL)
m("LP29 a line with no limit still answers", M,
  '\tif !ok {\n\t\treturn 0, false, false\n\t}\n\tp := &lineParser{',
  '\tif !ok && false {\n\t\treturn 0, false, false\n\t}\n\tp := &lineParser{', LL)
m("LP29 a line the parser refuses says no limit", M,
  '\t\treturn limitMS, false, true\n\t}\n\tg, found := p.launchGroup(true)\n',
  '\t\treturn 0, false, false\n\t}\n\tg, found := p.launchGroup(true)\n', LL)
m("LP29 a line the parser refuses owns its status", M,
  '\t\treturn limitMS, false, true\n\t}\n\tg, found := p.launchGroup(true)\n',
  '\t\treturn limitMS, true, true\n\t}\n\tg, found := p.launchGroup(true)\n', LL)
m("LP29 the group is every launch", M,
  'p.launchGroup(true)',
  'p.launchGroup(false)', LL)
m("LP29 a launch is owned where one is found", M,
  'found && p.ownsStatus(body, g)',
  'found || p.ownsStatus(body, g)', LL)
m("LP29 a script's own number is a limit", M,
  'if len(c.Words) < 2 || path.Base(c.Words[0]) != "timeout" {',
  'if len(c.Words) < 2 || path.Base(c.Words[0]) != "timeout" && false {', LL)
m("LP29 the duration is read from the program word", M,
  'return durationMS(c.Words[1])',
  'return durationMS(c.Words[0])', LL)

# Which runs the limit's group holds, and where a run owns the status.
m("LP29 the limited group is the launches with no limit", P,
  '\t\t\truns = runs && behind\n',
  '\t\t\truns = runs && !behind\n', LL)
m("LP29 a printed status is read for the limited launches", P,
  '\tg, ok := p.launchGroup(false)\n',
  '\tg, ok := p.launchGroup(true)\n', PF)
m("LP29 a run owns the status wherever its item stands", P,
  '\t\tif !ok || holds && (k != last || stage != stages-1) {\n',
  '\t\tif !ok || holds && (k != last && false || stage != stages-1) {\n', LL)
m("LP29 a run owns the status wherever its pipe stands", P,
  '\t\tif !ok || holds && (k != last || stage != stages-1) {\n',
  '\t\tif !ok || holds && (k != last || stage != stages-1 && false) {\n', LL)
m("LP29 a run that cannot be placed is skipped", P,
  '\t\tif !ok || holds && (k != last || stage != stages-1) {\n',
  '\t\tif !ok && false || holds && (k != last || stage != stages-1) {\n', LL)

# What the hook refuses.
m("LP29 a limit that fired is refused where the launch owns the status", G,
  '\treturn ok && !owns && limitFired(limit, duration)\n',
  '\treturn ok && owns && limitFired(limit, duration)\n', HK)
m("LP29 a launch's own status is refused too", G,
  '\treturn ok && !owns && limitFired(limit, duration)\n',
  '\treturn ok && (!owns || owns) && limitFired(limit, duration)\n', HK)
m("LP29 a line with no limit is refused", G,
  '\treturn ok && !owns && limitFired(limit, duration)\n',
  '\treturn (ok || !ok) && !owns && limitFired(limit, duration)\n', HK)
m("LP29 a call's length is not asked", G,
  '\treturn ok && !owns && limitFired(limit, duration)\n',
  '\treturn ok && !owns && limitFired(limit, nil)\n', HK)

# Where the refusal stands in the wrapper branch.
LIMIT_CASE = (
    '\t\t\tcase !failure && !rec.Backgrounded && out.Kind == "summary_pass" &&\n'
    '\t\t\t\tlaunchLimitFired(pl.ToolName, pl.ToolInput, pl.DurationMS):\n'
    '\t\t\t\tout = gateout.NoSummary(out.Parser)\n')
PRINTED_CASE = (
    '\t\t\tcase !failure && !rec.Backgrounded && out.Kind == "summary_pass" &&\n'
    '\t\t\t\tlaunchPrintedFail(payload, pl.ToolName, pl.ToolInput, deadline, p.now):\n'
    '\t\t\t\tout = gateout.PassAndPrintedFail(out.Parser)\n')
m("LP29 the limit's case is never taken", H,
  '\t\t\tcase !failure && !rec.Backgrounded && out.Kind == "summary_pass" &&\n\t\t\t\tlaunchLimitFired(',
  '\t\t\tcase false && !failure && !rec.Backgrounded && out.Kind == "summary_pass" &&\n\t\t\t\tlaunchLimitFired(', HK)
m("LP29 a backgrounded call is refused", H,
  '\t\t\tcase !failure && !rec.Backgrounded && out.Kind == "summary_pass" &&\n\t\t\t\tlaunchLimitFired(',
  '\t\t\tcase !failure && out.Kind == "summary_pass" &&\n\t\t\t\tlaunchLimitFired(', BG)
m("LP29 a read of any kind is refused", H,
  'out.Kind == "summary_pass" &&\n\t\t\t\tlaunchLimitFired(pl.ToolName, pl.ToolInput, pl.DurationMS):\n',
  'true &&\n\t\t\t\tlaunchLimitFired(pl.ToolName, pl.ToolInput, pl.DurationMS):\n', HK)
m("LP29 the limit's case stands before the printed status", H,
  PRINTED_CASE + LIMIT_CASE,
  LIMIT_CASE + PRINTED_CASE, PF)
