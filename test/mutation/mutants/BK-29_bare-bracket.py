# RULES-29 B: a bare `[` or `[[` that starts a command is the test builtin, not
# a word the shell expands, so the command walk reads `[ X ]` and `[[ X ]]` as
# `test X` and goes on to the stages after the guard (shape.bracketTest, in
# eachCommand). One break per rule of the lift, and one per case it still
# refuses; each is killed by a row of the tests named.
#
# Not here: the `last <= p` test in bracketTest's `[` case. A `[` alone has the
# program as its last word, which is no `]`, so the test after it refuses it
# whatever that one says; it only keeps the index in range.

C = "internal/shape/commands.go"
TRIO = "TestBR29_ABracketGuardReadsAsTest"
PLACE = "TestBR29_ABracketGuardIsOneCommandInItsPlace"
STOP = "TestBR29_ABracketStopsWhereItCannotBeRead"
LAUNCH = "TestBR29_ALaunchAfterABracketGuardIsRead"

# What is lifted.
m("BK29 a bare [ is not lifted", C,
  '\tcase bareWord(toks[p], "["):\n',
  '\tcase bareWord(toks[p], "[x"):\n', TRIO)
m("BK29 a bare [[ is not lifted", C,
  '\tcase bareWord(toks[p], "[["):\n',
  '\tcase bareWord(toks[p], "[[x"):\n', TRIO)
m("BK29 a launch after a [ guard is not read", C,
  '\tcase bareWord(toks[p], "["):\n',
  '\tcase bareWord(toks[p], "[x"):\n', LAUNCH)
m("BK29 a launch after a [[ guard is not read", C,
  '\tcase bareWord(toks[p], "[["):\n',
  '\tcase bareWord(toks[p], "[[x"):\n', LAUNCH)

# How a `[` is read.
m("BK29 a [ with no closing ] is lifted", C,
  '\t\tif last <= p || !bareWord(toks[last], "]") {\n',
  '\t\tif last <= p {\n', STOP)
m("BK29 the closing ] stays a word", C,
  '\t\tn := len(read.Words) - 1\n',
  '\t\tn := len(read.Words)\n', TRIO)
m("BK29 the [ stays the program", C,
  '\t\tc.Words = append([]string{"test"}, read.Words[1:n]...)\n',
  '\t\tc.Words = append([]string{"["}, read.Words[1:n]...)\n', TRIO)
m("BK29 a [ guard marks no word as expanding", C,
  '\t\tc.Expands = append([]bool{false}, read.Expands[1:n]...)\n',
  '\t\tc.Expands = append([]bool{false}, make([]bool, n-1)...)\n', TRIO)
m("BK29 the last word is not tracked", C,
  '\t\t\tlast = j\n',
  '', TRIO)
m("BK29 a [ guard ends the line's reading", C,
  '\t\treturn c, next, true\n',
  '\t\treturn c, len(toks), true\n', PLACE)

# How a `[[` is read.
m("BK29 a [[ guard marks no word as expanding", C,
  '\t\t\t\tc.Expands = append(c.Expands, expands(u))\n',
  '\t\t\t\tc.Expands = append(c.Expands, false)\n', TRIO)
m("BK29 a [[ with && inside is cut at the &&", C,
  '\t\t\t\treturn c, j + 1, true\n',
  '\t\t\t\treturn c, next, true\n', PLACE)
m("BK29 the walk goes on from the stage's end after a [[", C,
  '\t\t\t\tif c, next, ok = bracketTest(toks, b+p, e, next); !ok {\n',
  '\t\t\t\tif c, _, ok = bracketTest(toks, b+p, e, next); !ok {\n', PLACE)
m("BK29 a && inside [[ ]] is not allowed", C,
  'var doubleBracketOperator = map[string]bool{"&&": true, "||": true,',
  'var doubleBracketOperator = map[string]bool{"||": true,', PLACE)
m("BK29 a < or > inside [[ ]] is not allowed", C,
  '"<": true, ">": true}',
  '}', PLACE)
m("BK29 a ; inside [[ ]] is allowed", C,
  'var doubleBracketOperator = map[string]bool{"&&": true,',
  'var doubleBracketOperator = map[string]bool{";": true, "&&": true,', STOP)
m("BK29 a newline inside [[ ]] is read", C,
  '\t\t\tcase u.nlBefore || u.opaque || u.ticks > 0:\n',
  '\t\t\tcase u.opaque || u.ticks > 0:\n', STOP)
m("BK29 an expansion the tokenizer splits is read inside [[ ]]", C,
  '\t\t\tcase u.nlBefore || u.opaque || u.ticks > 0:\n',
  '\t\t\tcase u.nlBefore || u.ticks > 0:\n', STOP)
m("BK29 anything may follow the ]]", C,
  '\t\t\t\tif k := j + 1; k < len(toks) &&',
  '\t\t\t\tif k := j + 1; k < 0 &&', STOP)
m("BK29 a ) after the ]] stops the walk", C,
  '(toks[k].text == ")" || stageSeparator(toks, k))',
  '(stageSeparator(toks, k))', PLACE)
