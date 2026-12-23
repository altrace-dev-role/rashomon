# IMPACT-1: Impact, what a change to one symbol reaches (internal/graph/
# engine, PF-PL6 to PF-PL8 and PF-PL11). Each figure is two counts, the
# proven and all but the inferred; a zero is known only where every file that
# could hold a use was read, and a count over a gap is at least that many;
# the walk ends at its depth and its size and says so; it goes through a
# contract to another repository's end and not on from there; a possible call
# rests on every file of its language; a name two nodes hold is refused with
# what it may have meant. Each break below is one of those undone. Not
# anchored: that a proven count leaves out a possible call a producer calls
# proven, since no producer does, and that it leaves out one through a
# contract, since the one reader that writes a contract proves nothing.
I = "internal/graph/engine/impact.go"
m("IMPACT-1 a proven zero is always known", I,
  "ProvenKnown: proven > 0 || !unproven", "ProvenKnown: true", "TestImpact_AZeroIsKnownOnlyWhereEveryFileWasRead")
m("IMPACT-1 an inclusive zero is always known", I,
  "InclusiveKnown: inclusive > 0 || !blind", "InclusiveKnown: true", "TestImpact_ATypeIsUsedWithoutACall")
m("IMPACT-1 a count over a gap is exact", I,
  "Truncated: cut || blind && inclusive > 0 || unproven && proven > 0", "Truncated: cut",
  "TestImpact_AZeroIsKnownOnlyWhereEveryFileWasRead")
m("IMPACT-1 the walk has no depth", I,
  "if depth >= bound.Depth || len(found) >= bound.Nodes {", "if _ = depth; len(found) >= bound.Nodes {",
  "TestImpact_TheWalkIsBounded")
m("IMPACT-1 the walk has no size", I,
  "if depth >= bound.Depth || len(found) >= bound.Nodes {", "if depth >= bound.Depth {", "TestImpact_TheWalkIsBounded")
m("IMPACT-1 an inferred edge is counted", I,
  "if e.Src == id || e.Tier == graph.Inferred {", "if e.Src == id {", "TestImpact_TwoCountsOfEachFigure")
m("IMPACT-1 a symbol uses itself", I,
  "if e.Src == id || e.Tier == graph.Inferred {", "if e.Tier == graph.Inferred {", "TestImpact_TwoCountsOfEachFigure")
m("IMPACT-1 a node met twice is counted twice", I,
  "if seen[d.ID] || d.Stale ||", "if d.Stale ||", "TestImpact_TwoCountsOfEachFigure")
m("IMPACT-1 another repository's use is proven", I,
  "via == \"\" && !foreign}", "via == \"\" && (foreign || !foreign)}", "TestImpact_ReachesThroughAContract")
m("IMPACT-1 a possible call rests on its own file", I,
  "\tif e.Pred == graph.MayCall && slices.ContainsFunc(w.possibleGaps(symbolLang(e.Dst)), func(g Gap) bool { return g.Why == Edited }) {\n"
  "\t\treturn true\n\t}\n", "\t_ = slices.Contains([]Cause{}, Edited)\n", "TestImpact_APossibleCallRestsOnEveryFile")
m("IMPACT-1 a zero of possible calls over an edit is known", I,
  "\t\t\tf.Inclusive, f.InclusiveKnown = 0, false\n", "", "TestImpact_APossibleCallRestsOnEveryFile")
m("IMPACT-1 an edge of an edited file still stands", I,
  "return ok && file.Rev.Kind == graph.RevKindOverlay", "return false && ok && file.Rev.Kind == graph.RevKindOverlay",
  "TestImpact_AnEditedFile")
m("IMPACT-1 the walk ends at another repository in silence", I,
  "\t\t\t\t\tcut = true\n\t\t\t\t\tcontinue\n", "\t\t\t\t\tcontinue\n", "TestImpact_ReachesThroughAContract")
m("IMPACT-1 what reads a contract is not looked for", I,
  "out = append(out, need{\"\", userPred(e.Dst)})", "_ = e", "TestImpact_ReachesThroughAContract")
m("IMPACT-1 a type is used by a call alone", I,
  "\treturn graph.References\n}", "\treturn graph.Calls\n}", "TestImpact_ATypeIsUsedWithoutACall")
C = "internal/graph/engine/impactcover.go"
m("IMPACT-1 a refused file is no gap of its own", C,
  "\tcase f.refused:\n\t\treturn Refused\n", "", "TestImpact_ARefusedFileIsOneGap")
m("IMPACT-1 an edited file carries what the index did", C,
  "= u.Edited, true, false", "= u.Carried, true, false", "TestImpact_AnEditedFile")
m("IMPACT-1 a refusal the header does not name is lost", C,
  "map[Cause]int{Refused: c.h.Refused - len(c.h.RefusedFiles)}", "map[Cause]int{}",
  "TestImpact_AZeroIsKnownOnlyWhereEveryFileWasRead")
m("IMPACT-1 a file of another language is a gap", C,
  "\t\tif n.lang != \"\" && !c.ends[n.lang][path.Ext(f.path)] {\n\t\t\tcontinue\n\t\t}\n", "",
  "TestImpact_AZeroIsKnownOnlyWhereEveryFileWasRead")
m("IMPACT-1 a name two nodes hold is the first", C,
  "\tif len(hits) == 1 {\n", "\tif len(hits) > 0 {\n", "TestImpact_ANameIsOneNodeOrRefused")
m("IMPACT-1 a unit is named by the end of a word", C,
  "strings.HasSuffix(unit, \"/\"+in)", "strings.HasSuffix(unit, in)", "TestImpact_ANameIsOneNodeOrRefused")
m("IMPACT-1 a contract of no known scope is a hit", C,
  "case prefixed && !strings.HasPrefix(string(n.ID), \"contract:\"+string(contractKind(n.ID))+\":\"+graph.UnknownScope+\":\"):",
  "case prefixed:", "TestImpact_ANameIsOneNodeOrRefused")
m("IMPACT-1 a refused name is answered with every node", C,
  "near[:min(len(near), maxNear)]", "near", "TestImpact_ANameIsOneNodeOrRefused")
