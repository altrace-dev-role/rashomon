# TREESIT-1: the structural reader's promises (internal/graph/lang/treesit,
# PLAN.md W-M6.2). What it writes is algorithmic and never proven, and a
# contract is under the confidence a certain edge carries; a symbol two files
# of one module name has one declaration, where its body is; a file that does
# not read or does not balance is named and the rest is read; an overlay has
# the ids of the index and carries only what one file can say; an import ends
# in the file, the unit or the module its language looks in; a unit is the
# nearest manifest, or the topmost where the tool writes one a directory; a
# contract is written from a literal and never from a guess, and holds no
# password, query or expression. Each break below is one of those undone.
# Not anchored: a declaration file's rank after its source, which has no
# body either, so the rule on bodies orders the two first.
R = "internal/graph/lang/treesit/records.go"
m("TREESIT-1 an edge is proven", R,
  "Dst: dst, Attrs: attrs, Tier: graph.Algorithmic,", "Dst: dst, Attrs: attrs, Tier: graph.Proven,",
  "TestExtract_Monorepo")
m("TREESIT-1 a contract is certain", R, "confContract = 0.7", "confContract = 1.0", "TestExtract_Monorepo")
m("TREESIT-1 each file of a module declares the symbol", R,
  "return best[r.symbol(sp, s.at, d)].file != i", "return false && best[r.symbol(sp, s.at, d)].file != i",
  "TestExtract_OneDeclarationPerSymbol")
m("TREESIT-1 the last suffix declares the symbol", R,
  "rank(s, d) < b.rank", "rank(s, d) > b.rank", "TestExtract_OneDeclarationPerSymbol")
m("TREESIT-1 a declaration with no body ranks as one with", R,
  "\t\tif !d.body {\n\t\t\tn += 2 * len(sp.suffixes)\n\t\t}\n", "", "TestExtract_OneDeclarationPerSymbol")
m("TREESIT-1 a file that does not balance is not named", R,
  "\t\t\trefused = append(refused, graph.Refusal{Path: rel, Line: pe.Line, Reason: pe.Why})\n", "",
  "TestExtract_RefusesAndGoesOn")
m("TREESIT-1 a file that does not read is not named", R,
  "\t\t\trefused = append(refused, graph.Refusal{Path: rel, Reason: readReason(err)})\n", "",
  "TestExtract_RefusesAndGoesOn")
m("TREESIT-1 an overlay is at the commit", R,
  "rev: graph.RevOverlay(base.Commit, seq), conf: confOverlay", "rev: base, conf: confOverlay",
  "TestOverlay_SameIdsAsExtract")
m("TREESIT-1 an overlay says its unit contains the file", R,
  "\tif w.rev.Kind == graph.RevKindCommit {\n", "\tif true {\n", "TestOverlay_SameIdsAsExtract")
T = "internal/graph/lang/treesit/treesit.go"
m("TREESIT-1 an overlay with no modules carries imports", T,
  "\tif r.Modules == nil {\n\t\treturn graph.Carried{graph.Declares}\n\t}\n", "", "TestOverlay_SameIdsAsExtract")
m("TREESIT-1 a file is in the first unit over it", T,
  "(!found || best == \".\" || u != \".\" && len(u) > len(best))", "!found", "TestExtract_Monorepo")
S = "internal/graph/lang/treesit/resolve.go"
m("TREESIT-1 an import by a package's name ends nowhere", S,
  "\t\tif u, ok := r.named(im.Spec); ok {\n\t\t\tadd(graph.UnitID(r.Of, u))\n\t\t\tcontinue\n\t\t}\n", "",
  "TestExtract_Monorepo")
m("TREESIT-1 an index file is a module of its own", S,
  "\tif sp.index != \"\" {\n\t\tstem = strings.TrimSuffix(stem, \"/\"+sp.index)\n\t}\n", "", "TestExtract_Monorepo")
m("TREESIT-1 an import from the unit's root is looked for under src alone", S,
  "{{path.Join(at.unit, \"src\", rest), path.Join(at.unit, rest)}}", "{{path.Join(at.unit, \"src\", rest)}}",
  "TestImports_OutsideTheFilesOwnRoot")
m("TREESIT-1 a minified file is read", "internal/graph/lang/treesit/spec.go",
  "\tif strings.HasSuffix(rel, \".min.js\") {\n\t\treturn \"\"\n\t}\n", "", "TestLanguages")
I = "internal/graph/lang/treesit/infer.go"
m("TREESIT-1 source with no manifest is a unit beside those with one", I,
  "\t\tcase bare:\n", "\t\tcase bare || true:\n", "TestInfer_NearestManifest")
m("TREESIT-1 a manifest a directory is a unit a directory", I,
  "\t\t\tif outermost {\n\t\t\t\tbreak\n\t\t\t}\n", "\t\t\t_ = outermost\n", "TestInfer_TopmostManifest")
m("TREESIT-1 a mark that is not there leaves a directory out", I,
  "\tif err != nil || !fi.Mode().IsRegular() {\n\t\treturn \"\", false\n\t}\n", "\t_, _ = fi, err\n",
  "TestLeftOut_ToolOutput")
C = "internal/graph/lang/treesit/contract.go"
m("TREESIT-1 a verb called on anything is a route", C,
  "\tcase verb != \"\" && serves(recv):\n", "\tcase verb != \"\":\n", "TestScan_NoContractFromAGuess")
m("TREESIT-1 an emitter's own event is a contract", C,
  "\tif !isTopic(topic) || (name == \"emit\" || name == \"on\") && !strings.ContainsAny(topic, \".:/\") {\n",
  "\tif !isTopic(topic) {\n", "TestScan_NoContractFromAGuess")
m("TREESIT-1 any text is a topic", C,
  "\tif !isTopic(topic) || (name == \"emit\"", "\tif topic == \"\" || (name == \"emit\"", "TestScan_NoContractFromAGuess")
m("TREESIT-1 a sentence is a statement", C,
  "\t\tif slices.Contains([]string{\"a\", \"an\", \"the\", \"this\", \"that\", \"your\", \"our\"}, q.Name) {\n"
  "\t\t\tcontinue // a sentence that starts as a statement does\n\t\t}\n", "", "TestScan_NoContractFromAGuess")
m("TREESIT-1 a doc string is a statement", C,
  "\"exec\", \"query\") || r.alone(i) {", "\"exec\", \"query\") {", "TestContracts_KeepNoSecret")
m("TREESIT-1 a route keeps its query", C,
  "\tif k := strings.IndexAny(path, \"?#\"); k >= 0 {\n\t\tpath = path[:k]\n\t}\n", "", "TestContracts_KeepNoSecret")
m("TREESIT-1 a base keeps its password", "internal/graph/lang/treesit/address.go",
  "host[strings.LastIndexByte(host, '@')+1:]", "host", "TestContracts_KeepNoSecret")
J = "internal/graph/lang/treesit/joins.go"
m("TREESIT-1 a route from two bases names one", J,
  "\t\t\tif was, ok := out[id]; ok && was != c.Base {\n\t\t\t\tc.Base = \"\"\n\t\t\t}\n", "",
  "TestConsumer_TwoBasesBindNeither")
m("TREESIT-1 a request is a route known to be there", J,
  "\t\tif c.Pred != graph.Exposes {\n\t\t\tstatus = graph.Unresolved\n\t\t}\n", "", "TestConsumer_IsUnresolved")
m("TREESIT-1 what a function left out reads is lost", J,
  "File{Decls: s.all}", "File{Decls: s.f.Decls}", "TestExtract_OneDeclarationPerSymbol")
m("TREESIT-1 a spread is one argument", "internal/graph/lang/treesit/shared.go",
  "\t\t\treturn -1\n", "\t\t\treturn len(args)\n", "TestCalls_CountsWhatIsPassed")
m("TREESIT-1 a file that does not balance is read", "internal/graph/lang/treesit/read.go",
  "\tif err := pairs(t); err != nil {\n\t\treturn File{Lang: sp.lang}, err\n\t}\n", "",
  "TestScan_RefusesWhatDoesNotBalance")
