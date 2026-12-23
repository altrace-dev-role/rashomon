# RANK-12: the brief's ranker (LEARNING.md section 12.2, pull request 415)
# and where its five numbers are kept. The ranker is a linear score over
# five features of a candidate line, fitted offline by ridge least squares
# and judged by recall at k. `rashomon learn brief-fit FILE` writes the
# weights to .rashomon/rank.json under the repository's root (the folder of
# the index, else the git root, else the working directory), or to the file
# --weights names; `brief-eval` reads them from there. The store keeps none
# of it, so no inventory row and no consent screen names it. One break per
# rule; the kill row is the named test's.
#
# Not rows: a named weights file written through a link (no one-line break
# of replaceRank gives a write by path), and a flag-shaped FILE (it is
# refused as a second FILE or as a file that is not there).
R = "internal/learn/rank.go"
F = "internal/learn/rankfit.go"
E = "internal/learn/rankeval.go"
K = "internal/learn/rankfile.go"
C = "cmd/rashomon/learn_brief.go"
SCORE = "TestRank12_ScoreIsTheDotProductOfWeightsAndFeatures"
ORDER = "TestRank12_RankRowsOrdersByScoreThenIDAndKeepsTheInput"
SELECT = "TestRank12_SelectBriefKeepsSixLinesAnd1600Bytes"
ROWS = "TestRank12_ParseRankRowsRefusesAnUnknownAuthorityAndNamesTheLine"
FIT = "TestRank12_FitRecoversAPlantedWeightVectorDeterministically"
EVAL = "TestRank12_RecallAtKAndPrecisionOfSample"
REPO = "TestRank12_WeightsRoundTripThroughTheRepositoryAndMissingMeansDefault"
INSIDE = "TestRank12_TheWriteMakesTheIgnoreFileAndStaysInTheRepository"
VERBS = "TestRank12_BriefFitWritesTheRepositorysWeightsAndEvalReadsThem"
PLACE = "TestRank12_TheWeightsGoWhereTheIndexIsElseTheGitRoot"
FLAG = "TestRank12_WeightsFlagNamesTheFile"

# The score and the order.
m("RANK-12 a score reads one feature for all five", R,
  "\t\ts += w[i] * f[i]\n", "\t\ts += w[i] * f[0]\n", SCORE)
m("RANK-12 the lowest score ranks first", R,
  "\t\t\treturn si > sj\n", "\t\t\treturn si < sj\n", ORDER)
m("RANK-12 a tie is left in the order it came", R,
  "\t\treturn out[i].ID < out[j].ID\n", "\t\treturn false\n", ORDER)
m("RANK-12 RankRows sorts the rows it was given", R,
  "\tout := append([]RankRow(nil), rows...)\n", "\tout := rows\n", ORDER)

# The brief's budget.
m("RANK-12 a brief keeps a seventh line", R,
  "\t\tif len(out) == BriefMaxLines {\n", "\t\tif len(out) == BriefMaxLines+1 {\n", SELECT)
m("RANK-12 a line over the byte budget is kept", R,
  "\t\tif r.Text == \"\" || used+len(r.Text)+1 > BriefMaxBytes {\n",
  "\t\tif r.Text == \"\" || false && used+len(r.Text)+1 > BriefMaxBytes {\n", SELECT)
m("RANK-12 a row with no text is a line", R,
  "\t\tif r.Text == \"\" || used+len(r.Text)+1 > BriefMaxBytes {\n",
  "\t\tif false && r.Text == \"\" || used+len(r.Text)+1 > BriefMaxBytes {\n", SELECT)

# A file of rows, and a weights file's bytes.
m("RANK-12 a row of an unknown authority is taken", R,
  "\tif _, ok := authorityValue(r.Authority); !ok {\n",
  "\tif _, ok := authorityValue(r.Authority); false && !ok {\n", ROWS)
m("RANK-12 a refused row's line is not named", R,
  "\"learn: rows line %d: %w\"", "\"learn: rows row %d: %w\"", ROWS)
m("RANK-12 a weights file of another version is read", R,
  "\tif f.V != 1 || len(f.W) != RankFeatures {\n",
  "\tif false && f.V != 1 || len(f.W) != RankFeatures {\n", REPO)
m("RANK-12 a weight out of range is read", R,
  "\t\tif math.IsNaN(x) || math.Abs(x) > rankWeightMax {\n",
  "\t\tif math.IsNaN(x) || false && math.Abs(x) > rankWeightMax {\n", REPO)

# The fit.
m("RANK-12 the fit adds no ridge", F,
  "\t\ta[i][i] += lambda\n", "\t\ta[i][i] += 0 * lambda\n", FIT)
m("RANK-12 a fit of no rows is a fit", F,
  "\tif len(rows) == 0 {\n", "\tif false && len(rows) == 0 {\n", FIT)
m("RANK-12 a fit with no ridge is taken", F,
  "\tif !(lambda > 0) || math.IsInf(lambda, 0) {\n",
  "\tif false && !(lambda > 0) || math.IsInf(lambda, 0) {\n", FIT)

# Recall and precision.
m("RANK-12 recall counts an id each time it is ranked", E,
  "\t\tif needed[id] && !seen[id] {\n", "\t\tif needed[id] {\n", EVAL)
m("RANK-12 recall reads past k", E,
  "\tfor _, id := range ranked[:max(k, 0)] {\n", "\tfor _, id := range ranked {\n", EVAL)
m("RANK-12 recall of nothing needed is a number", E,
  "\tif total == 0 {\n\t\treturn 0, false\n", "\tif total == 0 {\n\t\treturn 0, true\n", EVAL)
m("RANK-12 precision of an empty sample is a number", E,
  "\tif len(sample) == 0 {\n\t\treturn 0, false\n", "\tif len(sample) == 0 {\n\t\treturn 0, true\n", EVAL)

# The repository's weights file.
m("RANK-12 a repository with no weights file is an error", K,
  "\tif errors.Is(err, fs.ErrNotExist) {\n\t\treturn DefaultRankWeights(), false, nil\n",
  "\tif false && errors.Is(err, fs.ErrNotExist) {\n\t\treturn DefaultRankWeights(), false, nil\n", REPO)
m("RANK-12 the default is said to be a file's", K,
  "\t\treturn DefaultRankWeights(), false, nil\n", "\t\treturn DefaultRankWeights(), true, nil\n", REPO)
m("RANK-12 a weights file that does not read gives the default", K,
  "\t\treturn RankWeights{}, false, fmt.Errorf(\"%s: %w\", filepath.Join(root, filepath.FromSlash(FileRank)), err)\n",
  "\t\treturn DefaultRankWeights(), false, nil\n", REPO)
m("RANK-12 the error of a weights file does not name it", K,
  "fmt.Errorf(\"%s: %w\", filepath.Join(root, filepath.FromSlash(FileRank)), err)",
  "fmt.Errorf(\"%s: %w\", FileRank, err)", REPO)
m("RANK-12 weights the reader refuses are written", K,
  "\tif _, err := ParseRankWeights(b); err != nil {\n\t\treturn err\n\t}\n", "", REPO)
m("RANK-12 the weights are read by path, through a link", K,
  "\tb, err := rootio.ReadRegular(r, filepath.FromSlash(FileRank), RankReadCap)\n",
  "\tb, err := regfile.ReadCapped(filepath.Join(root, filepath.FromSlash(FileRank)), RankReadCap)\n", INSIDE)
m("RANK-12 the write makes no ignore file", K,
  "\tif err := graph.EnsureIgnoreBeside(r); err != nil {\n\t\treturn \"\", err\n\t}\n", "", INSIDE)
IMPORTS["RANK-12 the write makes no ignore file"] = (
    K, "\t\"github.com/altrace-dev-role/rashomon/internal/graph\"\n", "")

# The two verbs.
m("RANK-12 the weights go where the command ran, not where the index is", C,
  "\tif at := graph.FindIndex(cwd); at != \"\" {\n",
  "\tif at := graph.FindIndex(cwd); false && at != \"\" {\n", PLACE)
m("RANK-12 the weights go where the command ran, not to the git root", C,
  "\tif root, ok := gitRootOf(cwd); ok {\n", "\tif root, ok := gitRootOf(cwd); false && ok {\n", PLACE)
m("RANK-12 brief-fit writes the repository's file whatever --weights names", C,
  "\tif out != \"\" {\n\t\terr = learn.WriteRankWeightsTo(out, w)\n",
  "\tif false && out != \"\" {\n\t\terr = learn.WriteRankWeightsTo(out, w)\n", FLAG)
m("RANK-12 brief-eval ranks by the repository's file whatever --weights names", C,
  "\tif named != \"\" {\n\t\tw, err := learn.ReadRankWeights(named)\n",
  "\tif false && named != \"\" {\n\t\tw, err := learn.ReadRankWeights(named)\n", FLAG)
m("RANK-12 --weights is taken twice", C,
  "\t\t\tif named || i+1 == len(args) || args[i+1] == \"\" {\n",
  "\t\t\tif false && named || i+1 == len(args) || args[i+1] == \"\" {\n", FLAG)
m("RANK-12 a second FILE of rows is taken for the first", C,
  "\t\tcase file != \"\":\n", "\t\tcase false && file != \"\":\n", FLAG)
m("RANK-12 brief-eval does not say which weights it ranked by", C,
  "\tfmt.Fprintln(stdout, from)\n", "\t_ = from\n", VERBS)
m("RANK-12 brief-eval says the default is the repository's file", C,
  "\tif err != nil || kept {\n", "\tif err != nil || !kept {\n", VERBS)
# The weights file is one more thing the product creates under .rashomon, and
# the path to its writer is pinned with the others: the verb a person types
# reaches it, and the hook's sync does not (TestSETUP1_A5).
A5 = "TestSETUP1_A5_OneHookPathReachesCreateFile"
S = "cmd/rashomon/graph_sync.go"
IMPORTS["RANK-12 the hook's sync writes the weights too"] = (S,
  '\t"github.com/altrace-dev-role/rashomon/internal/hookio"\n',
  '\t"github.com/altrace-dev-role/rashomon/internal/hookio"\n\t"github.com/altrace-dev-role/rashomon/internal/learn"\n')
m("RANK-12 the hook's sync writes the weights too", S,
  "func syncRoot(root, rec string) error {\n",
  "func syncRoot(root, rec string) error {\n\t_, _ = learn.WriteRankWeights(root, learn.RankWeights{})\n", A5)
m("RANK-12 a read-only verb writes the weights", C,
  "\tw, kept, err := learn.LoadRankWeights(root)\n",
  "\t_, _ = learn.WriteRankWeights(root, learn.RankWeights{})\n\tw, kept, err := learn.LoadRankWeights(root)\n", VERBS)
