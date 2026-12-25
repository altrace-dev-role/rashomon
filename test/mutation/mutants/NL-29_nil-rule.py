# RULES-29: after_run is nil only where nothing stands past the run (shape
# shellLineAfterRun, innerAfterRun, runStage, onRunnerList, pastClosers,
# wrapperAfterRun and lineAfterRun). One break per place that read nil before
# and says Unread or counts now, each killed by a row of the tables read at the
# shape level (TestNL1_..., TestNL2_...), whose verdict is the call's line with
# a file changed after the run.
#
# Not here:
# - The `if !ok { return nil }` after runStage, and the guards of onRunnerList
#   (`b >= e`, the programToken test). A line that has no launch or runner
#   stage must stay nil, and the guards only spare a read of an empty stage.
# - The exact count after a quiet tail (`after := p.afterRunPast(from)`).
#   Dropping the call leaves p unused, and the build stops before any test runs.

A = "internal/shape/afterrun.go"
NL1 = "TestNL1_AnAfterRunOfNilMeansNothingStandsPastTheRun"
NL2 = "TestNL2_TheFirstRunIsATestRowOrALauncherRow"

# shellLineAfterRun: a tail the reading does not take is Unread beside its
# count, and not only counted.
m("NL29 a tail that is not read is counted and not unread", A,
  '\t\tafter = joinAfter(after, &AfterRun{Unread: true})\n',
  '\t\t_ = joinAfter(after, &AfterRun{Unread: true})\n', NL1)

# shellLineAfterRun: a tail the reading does not take is counted as well as
# Unread, so the count stands where call_state is null.
m("NL29 a tail that is not read has no count", A,
  '\t\tafter = joinAfter(after, &AfterRun{Unread: true})\n',
  '\t\tafter = &AfterRun{Unread: true}\n', NL1)

# runStage: the first run is the first launch only, so a runner that stands
# before it is passed.
m("NL29 the first run is the first launch only", A,
  'if launch(line, d, depth) || py && pythonFile(d) || onRunnerList(toks, s) {',
  'if launch(line, d, depth) || py && pythonFile(d) {', NL1)

# onRunnerList: the first run is a test row or a launcher row. The three breaks
# keep slices in use (`_ =` and `&& false`), or the build stops on an unused
# import before any test runs.
m("NL29 every runner list is a run again", A,
  '\t\t\treturn l.kind == RunnerTest || l.kind == RunnerBuild && slices.Contains(launcherRows, l.names()[r])\n',
  '\t\t\t_ = slices.Contains(launcherRows, l.names()[r])\n\t\t\treturn true\n', NL2)
m("NL29 a build row that is no launcher is a run", A,
  'l.kind == RunnerBuild && slices.Contains(launcherRows, l.names()[r])',
  'l.kind == RunnerBuild && (slices.Contains(launcherRows, l.names()[r]) || true)', NL2)
m("NL29 a launcher row is no run", A,
  'l.kind == RunnerBuild && slices.Contains(launcherRows, l.names()[r])',
  'l.kind == RunnerBuild && slices.Contains(launcherRows, l.names()[r]) && false', NL2)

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

# lineAfterRun: two runners that hide their status in a -c line are Unread, and
# the targets past the first of them are counted.
m("NL29 two hidden runners in a -c line say nil", A,
  '\tcase len(hidden) > 1:\n\t\treturn joinAfter(p.afterRun(hidden[0]), &AfterRun{Unread: true})\n',
  '\tcase len(hidden) > 1:\n\t\treturn nil\n', NL1)
m("NL29 two hidden runners in a -c line have no count", A,
  '\tcase len(hidden) > 1:\n\t\treturn joinAfter(p.afterRun(hidden[0]), &AfterRun{Unread: true})\n',
  '\tcase len(hidden) > 1:\n\t\treturn &AfterRun{Unread: true}\n', NL1)

# pastClosers: the word that closes a compound command stands past nothing.
m("NL29 a closing word stands past the run", A,
  '\tfrom = pastClosers(toks, from)\n',
  '\t_ = pastClosers\n', NL1)
