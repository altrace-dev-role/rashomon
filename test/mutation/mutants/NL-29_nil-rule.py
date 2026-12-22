# RULES-29: after_run is nil only where nothing stands past the run (shape
# shellLineAfterRun, innerAfterRun, runStage, pastClosers, wrapperAfterRun and
# lineAfterRun). One break per place that read nil before and says Unread or
# counts now, each killed by a row of the table read at the shape level
# (TestNL1_...), whose verdict is the call's line with a file changed after the
# run.
#
# Not here:
# - The `if !ok { return nil }` after runStage, and the guards of onRunnerList
#   (`b >= e`, the programToken test). A line that has no launch or runner
#   stage must stay nil, and the guards only spare a read of an empty stage.
# - The exact count after a quiet tail (`return joinAfter(inner,
#   p.afterRunPast(from))`). Dropping the call leaves p unused, and the build
#   stops before any test runs.

A = "internal/shape/afterrun.go"
NL1 = "TestNL1_AnAfterRunOfNilMeansNothingStandsPastTheRun"

# shellLineAfterRun: a tail the reading does not take is Unread, not nil.
m("NL29 a tail that is not read says nil", A,
  'return joinAfter(inner, &AfterRun{Unread: true})',
  'return inner', NL1)

# runStage: the first run is the first launch only, so a runner that stands
# before it is passed.
m("NL29 the first run is the first launch only", A,
  'if launch(line, d, 0) || py && pythonFile(d) || onRunnerList(toks, s) {',
  'if launch(line, d, 0) || py && pythonFile(d) {', NL1)

# innerAfterRun: a -c line that is not taken as written, or not read, is Unread.
m("NL29 a -c line that is not read says nil", A,
  '\tif !ok || controlByte(line) {\n\t\treturn &AfterRun{Unread: true}\n\t}\n',
  '\tif !ok || controlByte(line) {\n\t\treturn nil\n\t}\n', NL1)

# innerAfterRun and wrapperAfterRun: a shell on its standard input is Unread.
m("NL29 a shell on its input says nil where the line is refused", A,
  '\t\tif readsStdin(c) {\n\t\t\treturn &AfterRun{Unread: true}\n',
  '\t\tif false && readsStdin(c) {\n\t\t\treturn &AfterRun{Unread: true}\n', NL1)
m("NL29 a shell on its input says nil where the line is read", A,
  '\tif readsStdin(c) {\n\t\treturn joinAfter(&AfterRun{Unread: true}, after)\n',
  '\tif false && readsStdin(c) {\n\t\treturn joinAfter(&AfterRun{Unread: true}, after)\n', NL1)

# lineAfterRun: two runners that hide their status in a -c line.
m("NL29 two hidden runners in a -c line say nil", A,
  '\tcase len(hidden) > 1:\n\t\treturn &AfterRun{Unread: true}\n',
  '\tcase len(hidden) > 1:\n\t\treturn nil\n', NL1)

# pastClosers: the word that closes a compound command stands past nothing.
m("NL29 a closing word stands past the run", A,
  '\tfrom = pastClosers(toks, from)\n',
  '\t_ = pastClosers\n', NL1)
