# S1E T33 leaf 1 (ruling 226 item 2(c)): a red line whose start repository
# holds two passes, on a line the failure's lead already runs past 80 columns,
# folds them to a count ("<one> and 1 more passed after the last edit") and
# still says the start repository's outcome, naming no check that did not
# pass. Each row breaks one thing that row reads. The file claims no row
# identity on purpose (TestS1E_ has no number before its underscore), as
# T88_interrupt-trace.py does, so no shared-test declaration is owed.
G = "internal/recap/gateset.go"
GG = "internal/recap/gateset_greens.go"  # the greens' words (LAW10: gateset.go stays under 500)
T = "TestS1E_T33_AFoldedPassCountKeepsTheStartRepositorysOutcome"

m("S1E-T33 the red row's passes ignore k", G,
  '\treturn "; " + u.passedWhere(v, k, " after the last edit", true) + u.fromOutput()',
  '\treturn "; " + u.passedWhere(v, maxGateNames, " after the last edit", true) + u.fromOutput()', T)
m("S1E-T33 the fold drops its outcome word", GG,
  '+" more passed"+o.phrase)', '+" more"+o.phrase)', T)
m("S1E-T33 the start repository's passes are not folded", GG,
  "\t\t\tif i == 0 && len(o.names) > capAt {", "\t\t\tif i != 0 && len(o.names) > capAt {", T)
# Dropping the !g.NotRunSinceEdit() term outright is not the break: a green
# gate holds no LastWrite (stateOf counts only the writes after its last
# green run), so g.LastWrite.Seq would dereference nil and the row would be
# red by a panic, whatever the clause said. This break keeps the nil guard and
# turns what it does with a gate that holds no write: named, not skipped.
m("S1E-T33 a check with no edit after its run is named not run", G,
  "\t\tif !g.NotRunSinceEdit() || g.LastWrite.Seq < first || failed[t.repoOf(g)] {",
  "\t\tif g.LastWrite != nil && (!g.NotRunSinceEdit() || g.LastWrite.Seq < first) || failed[t.repoOf(g)] {", T)
