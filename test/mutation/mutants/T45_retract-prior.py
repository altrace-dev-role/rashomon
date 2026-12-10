# T45: retractPrior (internal/verify/evaluate.go), the step that takes D38's
# fail-closed prior back from a learned row where something owed stands at its
# root, on a store that has learned nothing. One break per predicate: the step
# itself, where it runs, which rows hold the prior, what is owed, where owed
# stands, and what a retraction does. Line 162 of evaluate.go (the prior
# itself) is the VER-1.5 rows' anchor and is not touched here.
#
# The killers are the TestT45_ tests of t45_newstore_test.go: the owed
# subtests of TestT45_WhereSomethingIsOwed... fail when a row that should be
# taken back is not, and the TestT45_Control_ tests fail when one that should
# stay required is taken back. A single inversion of `owed == nil` is not a
# row: owedAt over a nil slice is false, so the early return is a fast path
# and its removal an equivalent mutant.
E = "internal/verify/evaluate.go"
STEP = '\tif !learned {\n\t\tretractPrior(&snap)\n\t}\n'
PRIOR = '\t\treturn g.Required && g.Source == sourceLearned && !g.otherRoot(snap.ProjectRoot)\n'

m("T45 the step never runs", E, STEP, '\tif false {\n\t\tretractPrior(&snap)\n\t}\n', "TestT45_")
m("T45 the step runs on an established index too", E, STEP, '\t{\n\t\tretractPrior(&snap)\n\t}\n', "TestT45_")
m("T45 the prior is taken back wherever, owed or not", E,
  '\tif owed == nil {\n\t\treturn\n\t}\n\tfor i := range snap.Gates {\n\t\tif g := &snap.Gates[i]; prior(g) && owedAt(owed, g.root) {\n\t\t\tg.Required = false\n\t\t}\n\t}\n',
  '\tfor i := range snap.Gates {\n\t\tif g := &snap.Gates[i]; prior(g) {\n\t\t\tg.Required = false\n\t\t}\n\t}\n',
  "TestT45_")
m("T45 another project's row holds the prior", E, PRIOR, '\t\treturn g.Required && g.Source == sourceLearned\n', "TestT45_")
m("T45 a declared or inferred row holds the prior", E, PRIOR, '\t\treturn g.Required && !g.otherRoot(snap.ProjectRoot)\n', "TestT45_")
m("T45 owed is read over every required row", E,
  '\t\tif g := &snap.Gates[i]; g.Required && !prior(g) {\n', '\t\tif g := &snap.Gates[i]; g.Required {\n', "TestT45_")
m("T45 an owed row stands at every root", E,
  '\t\t\towed = append(owed, g.root)\n', '\t\t\towed = append(owed, "")\n', "TestT45_")
