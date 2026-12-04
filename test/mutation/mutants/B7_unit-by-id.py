# B7: a unit is its id, not its path. A Go and a Python unit can share a
# directory; a lookup that starts from a file or a symbol takes the unit of
# that node's own language, a word that names the shared path alone is
# disclosed and names neither, and the ladder claims each unit apart, a tie
# between them refused as ambiguous in the order of their ids. Each break
# below folds the two units back into one or lets the path alone pick one.
U = "internal/graph/engine/unitid.go"
T = "TestUnits_TwoLanguagesInOneDirectory_ThePathAloneIsAmbiguous"
m("B7 the corpus keeps one unit per path", U,
  "\t\tc.unitsAt[p] = slices.Insert(ids, i, id)\n", "\t\tc.unitsAt[p] = slices.Insert(ids[:0], i-i, id)\n", T)
m("B7 a node does not settle the unit of a shared path", U,
  "if i, ok := c.index[n]; ok && c.units[i] == p {", "if i, ok := c.index[n]; ok && c.units[i] == p && false {",
  "TestUnits_TwoLanguagesInOneDirectory_TheNamedThingsLanguageWins|TestUnits_TwoLanguagesInOneDirectory_ARecordClaimsItsEvidencesUnit")
m("B7 a path of two units reads as a path of one", U,
  "if n := len(c.unitsAt[p]); n > 1 {", "if n := len(c.unitsAt[p]); n > 2 {", T)
m("B7 a name undeclared in a shared path keeps the path", U,
  "\tif why := c.ambiguousAt(unit); why != \"\" {\n\t\treturn \"\", \"\", why\n", "\tif why := c.ambiguousAt(unit); why != \"\" && false {\n\t\treturn \"\", \"\", why\n", T)
m("B7 the ladder's claim on a shared path is not refused", U,
  "\tat[0].Refused, at[0].Tied = \"ambiguous: \"+why, len(at)\n", "\tat[0].Tied = len(at)\n", T)
m("B7 a claim with no unit on a shared path stands", U,
  "if why := c.ambiguousAt(r.Picks[0].Path); why != \"\" {", "if why := c.ambiguousAt(r.Picks[0].Path); why != \"\" && false {",
  "TestUnits_AClaimOnASharedPathWithNoUnitIsRefused")
R = "internal/graph/engine/roles.go"
m("B7 the roles never refuse a claim with no unit", R,
  "\tr.refuseUnsettled(c)\n", "", "TestUnits_AClaimOnASharedPathWithNoUnitIsRefused")
m("B7 the named word's node does not settle the unit", R,
  "ID: c.unitIDAt(n.Unit, n.Node)", "ID: c.unitIDAt(n.Unit, n.Node[:0])",
  "TestUnits_TwoLanguagesInOneDirectory_TheNamedThingsLanguageWins|TestUnits_AClaimOnASharedPathWithNoUnitIsRefused")
m("B7 a record's evidence does not settle the unit", R,
  "pick.ID = c.unitIDAt(u, pick.Nodes...)", "pick.ID = c.unitIDAt(u, pick.Nodes[:0]...)",
  "TestUnits_TwoLanguagesInOneDirectory_ARecordClaimsItsEvidencesUnit")
N = "internal/graph/engine/names.go"
m("B7 a test name of a shared path names it", N,
  "if why := c.ambiguousAt(unit); why != \"\" {\n\t\treturn NamedWord{Word: w, Kind: NamedTest",
  "if why := c.ambiguousAt(unit); why != \"\" && false {\n\t\treturn NamedWord{Word: w, Kind: NamedTest", T)
m("B7 an owner word of a shared path names it", N,
  "if nw.Why = c.ambiguousAt(unit); nw.Why == \"\" {\n\t\t\t\tnw.Unit, nw.Node = unit, c.unitIDAt(unit)",
  "if nw.Why = c.ambiguousAt(unit); true {\n\t\t\t\tnw.Unit, nw.Node = unit, c.unitIDAt(unit)", T)
m("B7 a shared path written as a path names it", N,
  "if nw.Why = c.ambiguousAt(unit); nw.Why == \"\" {\n\t\t\t\tnw.Node, nw.Unit = c.unitIDAt(unit), unit",
  "if nw.Why = c.ambiguousAt(unit); true {\n\t\t\t\tnw.Node, nw.Unit = c.unitIDAt(unit), unit", T)
m("B7 a file the index lacks in a shared directory names it", N,
  "if nw.Why = c.ambiguousAt(unit); nw.Why == \"\" {\n\t\t\t\tnw.Unit, nw.Why = unit, word+\" is not in the index; its directory is the unit\"",
  "if nw.Why = c.ambiguousAt(unit); true {\n\t\t\t\tnw.Unit, nw.Why = unit, word+\" is not in the index; its directory is the unit\"", T)
m("B7 a file name spelled as a shared path names it", N,
  "if nw.Why = c.ambiguousAt(unit); nw.Why == \"\" {\n\t\t\tnw.Unit, nw.Why = unit, word+\" is not in the index; its name is the unit's\"",
  "if nw.Why = c.ambiguousAt(unit); true {\n\t\t\tnw.Unit, nw.Why = unit, word+\" is not in the index; its name is the unit's\"", T)
m("B7 a scope tag of a shared path names it", N,
  "if nw.Why = c.ambiguousAt(unit); nw.Why == \"\" {\n\t\t\tnw.Unit = unit\n",
  "if nw.Why = c.ambiguousAt(unit); true {\n\t\t\tnw.Unit = unit\n",
  T + "|TestUnits_TwoLanguagesInOneDirectory_TheNamedThingsLanguageWins")
C = "internal/graph/engine/claim.go"
m("B7 a unit named by a shared path takes the ladder's claim on either", C,
  "if why != \"\" && (i > 0 || p.Refused != \"\") {", "if why != \"\" && false {", T)
L = "internal/graph/engine/units.go"
m("B7 the ladder claims one unit per path", L,
  "\t\tfor _, id := range ids {\n\t\t\tclaims[id] = newClaim(u, T)\n", "\t\tfor _, id := range ids[:1] {\n\t\t\tclaims[id] = newClaim(u, T)\n", T)
m("B7 tied claims on one path are not in the order of their ids", L,
  "\t\treturn a.ID < b.ID\n", "\t\treturn a.ID > b.ID\n", T)
