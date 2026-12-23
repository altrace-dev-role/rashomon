# INMEM-1: a repository nothing was set up in is a graph in memory
# (internal/graph/index, S18). Its units are found by their manifests; a
# configuration that is there is the answer, and one that does not read is
# the error; a language with no producer's output is read from its source,
# and only here, so the saved index still holds nothing a producer did not
# prove; the walk ends at its bound, and each directory it did not open and
# each file no project is over is named. Each break below is one of those
# undone. Not anchored: the bound's value, which is a measurement (the tests
# set their own), and that the walk goes a level at a time, which no one edit
# undoes.
I = "internal/graph/index/memory.go"
m("INMEM-1 units a person declared are not read", I,
  "\tcase err == nil:\n", "\tcase err == nil && len(c.Units) == 0:\n", "TestS18_AConfigurationIsTheAnswerWhereThereIsOne")
m("INMEM-1 a configuration that does not read is guessed over", I,
  "\tcase !errors.Is(err, fs.ErrNotExist):\n", "\tcase false && !errors.Is(err, fs.ErrNotExist):\n",
  "TestS18_AConfigurationIsTheAnswerWhereThereIsOne")
m("INMEM-1 the search for projects has no bound", I,
  "m.reg.Leavers(), m.most)", "m.reg.Leavers(), 0)", "TestS18_WhatIsNotLookedAtIsNamed")
m("INMEM-1 a directory not opened is not named", I,
  "\t\tf.unopened[l.Path] = l.Why\n", "\t\t_ = l\n", "TestS18_WhatIsNotLookedAtIsNamed")
m("INMEM-1 a file of no project is not named", I,
  "\t\tf.loose = append(f.loose, graph.LeftDir{Path: l.Path, Why: l.Why})\n", "\t\t_ = l\n", "TestS18_AFileOfNoProjectIsNamed")
m("INMEM-1 a repository with no sync is not read", I,
  "extract: inProcess, most: maxSeen", "extract: lang.Resolver.Extract, most: maxSeen", "TestS18_AFreshGoRepositoryHasItsCalls")
m("INMEM-1 the saved index is written from source", I,
  "extract: lang.Resolver.Extract}", "extract: inProcess}", "TestS18_AFreshGoRepositoryHasItsCalls")
m("INMEM-1 no unit is no error", I,
  "\tif len(inf) == 0 {\n", "\tif false && len(inf) == 0 {\n", "TestS18_UnitsAreFoundByTheirManifests")
W = "internal/graph/index/infer.go"
m("INMEM-1 the walk opens directories past its bound", W,
  "if most > 0 && seen >= most {", "if false && most > 0 && seen >= most {", "TestS18_WhatIsNotLookedAtIsNamed")
m("INMEM-1 the walk names only what is a level further down", W,
  "range slices.Concat(level[i:], next) {", "range slices.Concat(level[:0*i], next) {", "TestS18_WhatIsNotLookedAtIsNamed")
