# RULES-29: a shell's -c line behind `timeout DURATION` or `time [-p]` is read
# as the shell's own is. One reading of "prefix, then shell" (shape.shellPast)
# serves the three readers of a -c line: shellLine (what the line runs and
# writes), shellLineAt (which stage costs a Command) and shellLineAfterRun (the
# stages after a run in a shell's line). One break per place the prefix is
# stepped past, each killed by a row of the table read bare and behind every
# prefix, or by the verdict of a call whose line edits past the run.
#
# Not here:
# - The `len(c.Words) == 0` guard in shellPast and `args := c.Words[at+1:]` in
#   shellLine. Both index c.Words with no bound after the break, so the test
#   binary panics instead of misreading a line.
# - The `first >= len(args)` guard in shellLine. Without it c.word(at+1+first)
#   indexes past the words.
# - The `ok &&` in shellPast. A refused prefix leaves prog at timeout or time,
#   and no entry of shells names either, so the test is always true where it
#   is reached and a mutant that drops it reads the same lines.
# - The test at the head of shellLineAt as a whole (meta, shells, timeout and
#   time). It only spares a Command to a stage that cannot be a shell: shellLine
#   reads the same words through shellPast and refuses them there. The rows
#   below break it by one name, which does change what is read.
# - The still-no-shell group of TestSP1_AShellBehindALauncherOrAnOptionIsStillNoShell
#   (`timeout -k 5 60`, sudo, env, uv run, `timeout 60 sudo`). It pins named
#   limits, not a rule of the reading, and no row here breaks the reading
#   toward those lines.

L = "internal/shape/launch.go"
A = "internal/shape/afterrun.go"
SP1 = "TestSP1_AShellsCLineIsReadBehindThePrefix"
SP29A = "TestSP29_AnEditPastTheRunInTheSameCallIsNotVerified"

# shellPast: the shell is the one past the prefix.
m("SP29 the shell is the first word of the command", L,
  'at, prog, ok := prefixIn(c.word, 0, path.Base(c.Words[0]), len(c.Words))',
  'at, prog, ok := 0, path.Base(c.Words[0]), true', SP1)

# shellLine: the -c operand is counted from the shell, not from the command.
m("SP29 the line is counted from the command's first word", L,
  'return c.word(at + 1 + first)',
  'return c.word(1 + first)', SP1)

# shellLineAt: a stage whose program is a prefix is read.
m("SP29 a stage behind timeout is not read", L,
  '!shells[name] && name != "timeout" && name != "time"',
  '!shells[name] && name != "time"', SP1)
m("SP29 a stage behind time is not read", L,
  '!shells[name] && name != "timeout" && name != "time"',
  '!shells[name] && name != "timeout"', SP1)

# shellLineAfterRun: the after-run reading steps past the prefix too.
m("SP29 the after-run reading takes the shell to be the first word", A,
  'at, isShell := shellPast(c)',
  'at, isShell := 0, shells[path.Base(c.Words[0])]', SP29A)
# Its one use of at is the operand count, so the break keeps at in use with
# `_ = at` (as B6_session-window.py does), or the build stops on "declared and
# not used" before any test runs.
m("SP29 the after-run reading counts the operands from the first word", A,
  '\tif _, cline, _ := shellOperand(c.Words[at+1:]); !cline {',
  '\t_ = at\n\tif _, cline, _ := shellOperand(c.Words[1:]); !cline {', SP1)
