# W11 (Wave XI-B 3a), pgraph's own module: the callers CHA names in a
# dependency, the digests' lines, what a sync may reuse and what a walk covers,
# and the counts of what is decoded. The pgraph module's tests judge these; the
# platform reader's rows are in W11_pgraph-platform.py.
MODULE = "pgraph"
CH, SR, CX = "pgraph/cha.go", "pgraph/syncroot.go", "pgraph/codec.go"
LC, LG, CC = "pgraph/linkcodec.go", "pgraph/log.go", "pgraph/cache.go"
MA, H, BD = "pgraph/cmd/pgraph/main.go", "pgraph/cmd/pgraph/hook.go", "pgraph/boundary.go"
SPLIT, FIXED = "TestW11_H4_ADigestsLineIsBoundedBeforeItIsSplit", "TestW11_M4_OnlyTheModuleSaysAPackageIsFixed"
CAPS = "TestW11_L1_ADecodedFileHoldsABoundedCountOfRecords"

m("W11 the digests are split before a line is looked at", SR,
  '\tfor i := 0; len(b) > 0; i++ {\n\t\tvar line []byte\n\t\tline, b, _ = bytes.Cut(b, []byte("\\n"))\n\t\tif len(line) > maxDigestBytes {\n',
  '\tfor i, line := range bytes.Split(bytes.TrimSuffix(b, []byte("\\n")), []byte("\\n")) {\n\t\tif len(line) > maxDigestBytes {\n', SPLIT)
m("W11 a digests line has no length", SR, "\t\tif len(line) > maxDigestBytes {\n", "\t\tif false {\n", SPLIT)
m("W11 a recursive helper's dispatch is dropped", CH, "len(r) == 0 && fn.Synthetic == \"\" {", "false && len(r) == 0 && fn.Synthetic == \"\" {", "TestW11_H5_ARecursiveHelperKeepsItsDispatch")
m("W11 a helper's closure is its package's", CH, "; up != nil {\n\t\tn = up\n", "; false && up != nil {\n\t\tn = up\n", "TestW11_M3_AClosureInAHelperIsTheHelpersCode")
m("W11 a module replaced by a directory is fixed", CC, 'return !mod.Main && (mod.Replace == nil || mod.Replace.Version != "")', "return !mod.Main", FIXED)
m("W11 the main module is fixed", CC, "return !mod.Main && (mod.Replace", "return (mod.Replace", FIXED)
m("W11 a tree the walk does not cover is vouched for", MA, "\tcase !tree.Covers(abs, progs):\n", "\tcase false && !tree.Covers(abs, progs):\n", "TestW11_M5_AnEditOutsideTheWalkIsSynced")
m("W11 a refusal the walk does not cover is remembered", H, "treeRefused(ctx, err) && tree.CoversRefusal(root, err) {", "treeRefused(ctx, err) {", "TestW11_M5_ARefusalOutsideTheWalkIsNotRemembered")
m("W11 a confirmed fact keeps its old label", LG, "} else if f.extractor != p.String() {", "} else if false && f.extractor != p.String() {", "TestW11_M6_ANewVersionTakesOverTheFactsItConfirms")
m("W11 pgraph's list lacks an iterator", BD, '"method:reflect.Value.Seq", "method:reflect.Value.Seq2",', '"method:reflect.Value.Seq",', "TestW11_M7_TheIteratorMethodsOfReflectAreBoundaries")
m("W11 CI's floor is under the count of fuzz targets", ".github/workflows/ci.yaml", '          test "$n" -ge 5\n', '          test "$n" -ge 4\n', "TestW11_M11_CIFuzzesEveryTarget")
m("W11 no cap on a log's records", CX, "\t\tif len(l.recs) == most {\n", "\t\tif false {\n", CAPS)
m("W11 no cap on the links decoded", LC, "\t\tif len(out) == most {\n", "\t\tif false {\n", CAPS)
m("W11 links are written that no reader takes", LC, "\t\tif n++; n > most {\n", "\t\tif n++; n < 0 {\n", CAPS)
m("W11 a file's links are resolved for each symbol", "pgraph/symbols.go", "\t\t\trels[file] = rel\n", "", "TestW11_L4_AFilesLinksAreResolvedOnce")
