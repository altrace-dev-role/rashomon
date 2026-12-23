# SCIP-1: the reader of a compiler's index beside the source
# (internal/graph/lang/scip, PLAN.md W-M6.1). Proven is what the index says
# of a file that reads as it did when the index was written, and nothing
# else: a possible call and a use that ends in an edited file are not. A file
# newer than the index is named, and none of its uses is told; an index in a
# package describes that package's files alone; a place is one place in each
# of the encodings and forms the format has; an index cut or changed at any
# byte is refused. Each break below is one of those undone.
P = "internal/graph/lang/scip/prove.go"
m("SCIP-1 a possible call is proven", P,
  "tier, conf = graph.Algorithmic, confMay", "tier, conf = graph.Proven, 1.0", "TestExtract_ProvesWhatTheIndexConfirms")
m("SCIP-1 a use of an edited file's symbol is proven", P,
  "tier, conf = graph.Algorithmic, confNamed", "tier, conf = graph.Proven, 1.0", "TestExtract_AFileNewerThanTheIndex")
m("SCIP-1 a symbol of an edited file is a proven target", P,
  "target{id, s.current}", "target{id, true}", "TestExtract_AFileNewerThanTheIndex")
m("SCIP-1 an edited file's declarations are proven", P,
  "\t\tif s.current {\n\t\t\theld[graph.FileID(s.doc.path)] = true\n", "\t\tif true {\n\t\t\theld[graph.FileID(s.doc.path)] = true\n",
  "TestExtract_AFileNewerThanTheIndex")
m("SCIP-1 an import both readers found is two edges", P,
  "string(r.Edge.Dst)]:\n\t\t\tcontinue\n", "string(r.Edge.Dst)]:\n", "TestExtract_ProvesWhatTheIndexConfirms")
m("SCIP-1 the uses of an edited file are told", P,
  "\t\tif s.current {\n\t\t\tp.uses(s)\n\t\t}\n", "\t\tp.uses(s)\n", "TestExtract_AFileNewerThanTheIndex")
R = "internal/graph/lang/scip/scip.go"
m("SCIP-1 a file newer than the index is not named", R,
  "\t\tif !s.current {\n\t\t\trefused = append(refused, graph.Refusal{Path: d.path, Reason: staleReason})\n\t\t}\n", "",
  "TestExtract_AFileNewerThanTheIndex")
m("SCIP-1 a possible call rests on one file", R,
  "Whole: graph.Carried{graph.MayCall}, Proves: true", "Proves: true", "TestUses_ACountOverAnIndex")
m("SCIP-1 the producer names one reader of the two", R,
  " + \"+\" + r.Resolver.Producer()", "", "TestProducer_ChangesWithEitherReader")
m("SCIP-1 an index that does not read is not named", R,
  "\t\t\trefused = append(refused, graph.Refusal{Path: at, Reason: reason(err)})\n", "", "TestExtract_AnIndexThatDoesNotRead")
m("SCIP-1 a file in no unit is read", R,
  "\t\tif _, ok := r.Module(d.path); !ok {\n\t\t\tcontinue // in no unit, so treesit passed it\n\t\t}\n", "",
  "TestExtract_AFileInNoUnit")
S = "internal/graph/lang/scip/source.go"
m("SCIP-1 the content the index kept is not compared", S,
  "return s.doc.text == s.text", "return true", "TestExtract_ContentTheIndexKept")
m("SCIP-1 a name cut short is the name", S, "if !ok || !s.whole(a, b) {", "if !ok {", "TestExtract_AFileNewerThanTheIndex")
m("SCIP-1 a name changed for one as long is no change", S,
  "if want, ok := defined(o); ok && want != text {", "if want, ok := defined(o); false && ok && want != text {",
  "TestExtract_AFileNewerThanTheIndex")
m("SCIP-1 a declaration the index does not have is no change", S,
  "if !named[name{d.Line, text}] &&", "if false && !named[name{d.Line, text}] &&", "TestExtract_AFileNewerThanTheIndex")
m("SCIP-1 a character over two units counts as one", S,
  "if c > 0xffff && s.doc.enc != encUTF32 {", "if false && c > 0xffff && s.doc.enc != encUTF32 {",
  "TestExtract_ReadsEachFormOfAPlace")
m("SCIP-1 a column in bytes is one in characters", S,
  "if s.doc.enc == encUTF8 {", "if false && s.doc.enc == encUTF8 {", "TestExtract_ReadsEachFormOfAPlace")
X = "internal/graph/lang/scip/index.go"
m("SCIP-1 a place on one line keeps a fourth number", X,
  "\t\t\tif f.num == occLine {\n\t\t\t\tat = ns[:3]\n\t\t\t}\n", "", "TestExtract_ReadsEachFormOfAPlace")
m("SCIP-1 a package's index describes files outside it", X,
  " || rel == \"..\" || strings.HasPrefix(rel, \"../\")", "", "TestExtract_AnIndexInAPackage")
m("SCIP-1 a space in a package's name ends it", X,
  "\t\t\tif !strings.HasPrefix(symbol[i:], \" \") {\n\t\t\t\tbreak\n\t\t\t}\n\t\t\ti++\n", "\t\t\tbreak\n",
  "TestDescriptors_Spelling")
m("SCIP-1 a length over the rest is taken", "internal/graph/lang/scip/wire.go",
  "\tif n > uint64(len(m.b)) {\n\t\treturn nil, false\n\t}\n", "", "TestParse_NeverPanics")
