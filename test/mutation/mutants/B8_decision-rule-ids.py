# B8: no two compiled decision rules share an id. A row whose rule id an
# earlier row already holds (one id from two record directories, ids
# differing only in case, ids alike once cut to fit) carries a tag from its
# own id and source, so each decision keeps its own conflict; a row that
# collides with nothing keeps the id it had. One break per promise: the
# taken ids are read, they are marked, the tag follows the row's source,
# and a tagged id keeps the predicate's index.
R = "internal/graph/knowledge/rules.go"

m("B8 a taken rule id is not read", R, "return taken[r.ID] })", "return false && taken[r.ID] })",
  "TestRules_CollidingRowsCompileToDistinctIDs|TestRules_TwoDecisionsOfOneIDEachRaiseAConflict")
m("B8 a compiled rule id is not marked taken", R, "\t\ttaken[r.ID] = true\n", "\t\ttaken[r.ID] = false\n",
  "TestRules_CollidingRowsCompileToDistinctIDs|TestRules_TwoDecisionsOfOneIDEachRaiseAConflict")
m("B8 the tag ignores the row's source", R,
  "\ts := row.ID + \"\\x00\" + row.Source.File + \"\\x00\" + row.Source.Row\n", "\ts := row.ID\n",
  "TestRules_TagFollowsTheRowNotItsPlace")
m("B8 a tagged id drops the predicate's index", R, "\t\tsuffix = \"-\" + tag + suffix\n", "\t\tsuffix = \"-\" + tag\n",
  "TestRules_TagFollowsTheRowNotItsPlace")
