# W9 (audit 1), internal/graph: the engine's units, and the names, scopes and
# caps of the pylite and treesit readers.
U = "internal/graph/engine/units.go"
N, CL, RE, OR = (f"internal/graph/lang/pylite/{f}.go" for f in ("names", "closure", "reach", "order"))
A, RD, L = (f"internal/graph/lang/treesit/{f}.go" for f in ("address", "read", "lex"))

m("W9 a claim reorders the corpus's name", U, "uniq(slices.Clone(f.Name))", "uniq(f.Name)", "TestUnits_AClaimLeavesTheCorpusNameAsItWas")
IMPORTS["W9 a claim reorders the corpus's name"] = (U, '\t"slices"\n', "")
m("W9 a bare name its scope binds is a module def", N, "if x.shadows(c.caller, c.lexScope, c.name) {", "if false && x.shadows(c.caller, c.lexScope, c.name) {", "TestW8_ABareNameItsScopeBindsIsNoModuleDef")
m("W9 a name a target only reads hides its def", RE, "\t\tif !b.loose {\n", "\t\tif !b.loose || true {\n", "TestW8C_ANameATargetOnlyReadsHidesNoModuleDef")
m("W9 a cut method order says it is whole", OR, "\t\tif len(out) >= maxOrder {\n\t\t\treturn out, true, true\n", "\t\tif len(out) >= maxOrder {\n\t\t\treturn out, false, true\n", "TestW8_AMethodOrderIsCutAtMaxOrder")
m("W9 a query is part of the host", A, 'strings.IndexAny(rest, "/?#")', 'strings.IndexAny(rest, "/")', "TestContracts_AQueryIsNoPartOfTheHost")
m("W9 a mark in a password makes a base", A, "rest[k] != '/' && strings.Contains(after, \"@\") {", "false && rest[k] != '/' && strings.Contains(after, \"@\") {", "TestContracts_AMarkInAPasswordMakesNoBase")
m("W9 an overlong qualified name is kept", RD, "cmp.Or(sp.read(r), r.refused(), r.overlong())", "cmp.Or(sp.read(r), r.refused())", "TestH1_AQualifiedNamePastTheCapIsRefused")
m("W9 a file's names have no budget", RD, "r.qual > maxQualSum {", "r.qual > maxQualSum && false {", "TestM5_TheNamesOfOneFileAreHeldToABudget")
m("W9 each open bracket is walked again", RD, "\tfor _, k := range open {\n\t\tr.angles[k] = k\n\t}\n", "\tif len(open) > 0 {\n\t\tr.angles[i] = i\n\t}\n", "TestAngle_OneWalkAnswersEveryBracketItPasses")
m("W9 a byte order mark joins the first token", L, "if strings.HasPrefix(src, bom) {", "if false && strings.HasPrefix(src, bom) {", "TestScan_AByteOrderMarkIsNoPartOfTheFirstToken")
