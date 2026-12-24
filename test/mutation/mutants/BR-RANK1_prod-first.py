# BR-RANK1: production code before documentation before tests wherever the
# brief orders files, units, symbols or lines (engine/pathrole.go), the
# request's words and the repository's own weights (.rashomon/rank.json) in
# the rank, who imports a target's module listed apart from who uses it, and
# pgraph found on PATH. Each break below is one of those undone. The pgraph
# module's cold-cache words are judged by that module's own tests.
#
# Not a row: the role as a tie-break inside Rank. The role already weighs the
# score, so two roles share one only at zero, and Select's order settles the
# lines there.
P = "internal/graph/engine/pathrole.go"
PATHS = "TestBRRANK1_PathRole"
m("BR-RANK1 a test directory holds documentation", P,
  "\t\t\treturn roleTest\n\t\tcase \"doc\",", "\t\t\tclass = roleDoc\n\t\tcase \"doc\",", PATHS)
m("BR-RANK1 a mark before the extension is not read", P,
  "\t\tif strings.Contains(p, mark) {\n", "\t\tif false && strings.Contains(p, mark) {\n", PATHS)
m("BR-RANK1 a directory that ends in _doc is production", P,
  "if strings.HasSuffix(dir, \"_doc\") ||", "if false && strings.HasSuffix(dir, \"_doc\") ||", PATHS)
m("BR-RANK1 a test file's prefix is not read", P,
  "if strings.HasPrefix(rest, \"test_\") ||", "if false && strings.HasPrefix(rest, \"test_\") ||", PATHS)
IDS = "TestBRRANK1_FileRoleReadsEachID"
m("BR-RANK1 another repository's test is production", P, "\t\tid = local\n", "\t\t_ = local\n", IDS)
m("BR-RANK1 a symbol's file is not asked", P,
  "declaring(g, rev, id); file != \"\" {", "declaring(g, rev, id); false && file != \"\" {", IDS)

# The scores.
SCORE = "TestBRRANK1_TheScoreHoldsTheWordsAndTheRole"
WEIGHTS = "TestBRRANK1_TheRepositorysWeightsScoreTheFeatures"
K = "internal/graph/engine/rank.go"
m("BR-RANK1 a test seeds level with the code it repeats", "internal/graph/engine/scope.go",
  "\t\t\ts *= roleWeight(", "\t\t\t_ = roleWeight(", "TestBRRANK1_ATestScoresUnderTheCodeItRepeats")
m("BR-RANK1 the words are not in the score", K,
  "s := c.Base + LexWeight*share\n", "s := c.Base + 0*LexWeight*share\n", SCORE)
m("BR-RANK1 the role is not in the score", K,
  "c.Score = weighRole(c.sum(share, weights), c.PathRole)\n", "c.Score = c.sum(share, weights)\n", SCORE)
m("BR-RANK1 the repository's weights score nothing", K,
  "\tif weights != nil {\n", "\tif false && weights != nil {\n", WEIGHTS)
m("BR-RANK1 an inferred record has a declared one's authority", K,
  "\tauthority := 0.3\n", "\tauthority := 1.0\n", WEIGHTS)
m("BR-RANK1 a test gains by a score below zero", P,
  "\tif s < 0 {\n", "\tif false && s < 0 {\n", WEIGHTS)
m("BR-RANK1 a match past the seeds loses its words", "internal/graph/engine/brief.go",
  "Rank(g, nb, b.Rows, outside,", "Rank(g, nb, b.Rows[:len(b.Seeds)], outside,", "TestBRRANK1_AMatchPastTheSeedsKeepsItsWords")

# The orders.
TIE = "TestBRRANK1_ATiedLineIsSettledByWhatItIs"
S = "internal/graph/engine/select.go"
m("BR-RANK1 a tied line's role is not asked", S,
  "\tcase a.PathRole != b.PathRole:\n", "\tcase false && a.PathRole != b.PathRole:\n", TIE)
m("BR-RANK1 a tied line's words are not asked", S,
  "\tcase a.BestLex != b.BestLex:\n", "\tcase false && a.BestLex != b.BestLex:\n", TIE)
m("BR-RANK1 a tied line's members are not counted", S,
  "\tcase len(a.Members) != len(b.Members):\n", "\tcase false && len(a.Members) != len(b.Members):\n", TIE)
UNIT = "TestBRRANK1_ATiedUnitIsTheProductionOne"
U = "internal/graph/engine/units.go"
m("BR-RANK1 a tied unit is the first by path", U,
  "return unitRole(tied[i].Path) < unitRole(tied[j].Path)", "return false && unitRole(tied[i].Path) < unitRole(tied[j].Path)", UNIT)
m("BR-RANK1 a unit's nodes are ordered by id alone", U,
  "rb := role(a.id), role(b.id); ra != rb {", "rb := role(a.id), role(b.id); false && ra != rb {", UNIT)
USERS = "TestBRRANK1_ConsumersNameProductionFirst"
R = "internal/graph/engine/roles.go"
m("BR-RANK1 the target's consumers are ordered with no role", R,
  "\t\t\tcase ta.role != tb.role:\n", "\t\t\tcase false && ta.role != tb.role:\n", USERS)
m("BR-RANK1 a test that calls the target leads the unit's list", R,
  "return fileRole(unit[i]) < fileRole(unit[j])", "return false && fileRole(unit[i]) < fileRole(unit[j])", USERS)
m("BR-RANK1 the unit brief's consumers are ordered with no role", "internal/graph/engine/unitbrief.go",
  "fileRole(files[j]); ri != rj {", "fileRole(files[j]); false && ri != rj {", USERS)

# Who imports the target's module.
APART = "TestBRRANK1_ImportersAreInNoCount"
I = "internal/graph/engine/impact.go"
m("BR-RANK1 an import of the file's module is not read", I,
  "\t\tif isModule(e.Dst) {\n", "\t\tif false && isModule(e.Dst) {\n", APART)
m("BR-RANK1 an import of the target's unit is not read", I,
  "graph.Node{ID: file}); unit != \"\" {", "graph.Node{ID: file}); false && unit != \"\" {", APART)
m("BR-RANK1 a file imports itself", I,
  "if from == file || e.Tier == graph.Inferred {", "if false && from == file || e.Tier == graph.Inferred {", APART)
m("BR-RANK1 an inferred import is listed", I,
  "if from == file || e.Tier == graph.Inferred {", "if from == file || false && e.Tier == graph.Inferred {", APART)
m("BR-RANK1 importers are ordered by id alone", I,
  "cmp.Or(cmp.Compare(nodeRole(", "cmp.Or(0*cmp.Compare(nodeRole(", APART)
SECTION = "TestBRRANK1_ImpactListsImportersApartFromCalls"
m("BR-RANK1 graph impact prints no importer", "cmd/rashomon/graph_views.go", "\tg.importerLines(&w, b)\n", "", SECTION)
m("BR-RANK1 the agent's tool reads no import of a module", "cmd/rashomon/mcp_impact.go",
  "symName(e.Dst); kind == \"mod\" {", "symName(e.Dst); false && kind == \"mod\" {", SECTION)

# The repository's weights in a live brief.
LIVE = "TestBRRANK1_ABriefRanksByTheRepositorysWeights"
G = "cmd/rashomon/graph.go"
C = "cmd/rashomon/learn_brief.go"
m("BR-RANK1 the prompt's brief reads no weights", G,
  "opt.RankWeights, _ = liveRankWeights(root)", "_, _ = liveRankWeights(root)", LIVE)
m("BR-RANK1 the typed brief reads no weights", G,
  "opt.RankWeights, rankErr = liveRankWeights(root)", "_, rankErr = liveRankWeights(root)", LIVE)
m("BR-RANK1 a repository with no weights ranks by the default ones", C,
  "\tif err != nil || !found {\n", "\tif err != nil || false && !found {\n", LIVE)
m("BR-RANK1 weights that do not read are not said", C,
  "\tcase err != nil:\n\t\tfmt.Fprintf(stdout, \"rank weights: not used",
  "\tcase false && err != nil:\n\t\tfmt.Fprintf(stdout, \"rank weights: not used", LIVE)

# pgraph on PATH.
FOUND = "TestSETUP1_NS4_PgraphOnPathGivesTwoLines"
N = "cmd/rashomon/graph_notsynced.go"
m("BR-RANK1 a pgraph on PATH is not found", N,
  "\tif pgraphOnPath() != \"\" {\n", "\tif false && pgraphOnPath() != \"\" {\n", FOUND)
m("BR-RANK1 a relative directory of PATH is read", N,
  "\t\tif !filepath.IsAbs(dir) {\n", "\t\tif false && !filepath.IsAbs(dir) {\n", FOUND)
m("BR-RANK1 a directory named pgraph is a program", N,
  "if err != nil || !fi.Mode().IsRegular() {\n\t\t\tcontinue\n", "if err != nil || false && !fi.Mode().IsRegular() {\n\t\t\tcontinue\n", FOUND)
m("BR-RANK1 a file that may not be run is a program", N,
  "fi.Mode().Perm()&0o111 != 0 {", "fi.Mode().Perm()&0o111 != 0 || true {", FOUND)
