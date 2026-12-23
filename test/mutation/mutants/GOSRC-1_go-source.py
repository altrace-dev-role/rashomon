# GOSRC-1: Go read from its own source where no sync is (internal/graph/lang/
# gopg, S18). It is read only where there is no sync, and nothing it says is
# proven: a call is what a name leads to through declared types, and what may
# stand behind an interface is inferred. A name a scope holds is not the
# package's; an import ends in the module its path starts with, and in none
# where two directories hold that path; what a sync leaves out is left out;
# a file that does not read is named. Each break below is one of those
# undone.
S = "internal/graph/lang/gopg/source.go"
m("GOSRC-1 a node is proven", S,
  "Tier: graph.Algorithmic, Conf: 1.0, Rev: w.rev", "Tier: graph.Proven, Conf: 1.0, Rev: w.rev", "TestSource_NothingIsProven")
m("GOSRC-1 an edge is proven", S,
  "Tier: graph.Algorithmic, Conf: conf, Rev: w.rev", "Tier: graph.Proven, Conf: conf, Rev: w.rev", "TestSource_NothingIsProven")
m("GOSRC-1 what may stand behind an interface does", S,
  "Tier: graph.Inferred, Conf: mayCallConf", "Tier: graph.Algorithmic, Conf: mayCallConf",
  "TestSource_WhatMayStandBehindAnInterface")
m("GOSRC-1 the source is read over a sync", S,
  "if !errors.Is(err, platform.ErrNotSynced) {", "if err != nil && !errors.Is(err, platform.ErrNotSynced) {",
  "TestSource_IsReadOnlyWhereThereIsNoSync")
m("GOSRC-1 a call is as sure as a declaration", S,
  "const srcCallConf = 0.9", "const srcCallConf = 1.0", "TestSource_CallsEndAtTheirDeclaration")
m("GOSRC-1 a test file is read", S,
  "if strings.HasSuffix(rel, \"_test.go\") || skippedByGo(path.Dir(rel))", "if skippedByGo(path.Dir(rel))",
  "TestSource_ReadsWhatPgraphLoads")
m("GOSRC-1 a directory go skips is read", S,
  "\"_test.go\") || skippedByGo(path.Dir(rel)) ||", "\"_test.go\") ||", "TestSource_ReadsWhatPgraphLoads")
m("GOSRC-1 a vendored file is read", S,
  "skippedByGo(path.Dir(rel)) || vendored(path.Dir(rel)) {", "skippedByGo(path.Dir(rel)) {", "TestSource_ReadsWhatPgraphLoads")
m("GOSRC-1 init is a function a call can name", S,
  "if d.Name.Name == \"_\" || qual == \"init\" {", "if d.Name.Name == \"_\" {", "TestSource_ReadsWhatPgraphLoads")
m("GOSRC-1 a file that does not parse is not named", S,
  "parser.ParseComments)\n\t\tif err != nil {\n\t\t\trefused = append(refused, unread(rel, err))\n",
  "parser.ParseComments)\n\t\tif err != nil {\n", "TestSource_AFileThatDoesNotReadIsNamed")
m("GOSRC-1 a file that does not read is not named", S,
  "maxSourceBytes)\n\t\tif err != nil {\n\t\t\trefused = append(refused, unread(rel, err))\n",
  "maxSourceBytes)\n\t\tif err != nil {\n", "TestSource_AFileThatDoesNotReadIsNamed")
m("GOSRC-1 an import ends in its own module alone", S,
  "append([]goModule{s.module(dir)}, s.named...)", "[]goModule{s.module(dir)}", "TestSource_EachModuleNamesItsOwnPackages")
m("GOSRC-1 a path two modules hold is one of them", S,
  "\t\tif len(dirs) == 1 {\n", "\t\tif len(dirs) > 0 {\n", "TestSource_AModulePathHeldTwiceIsNeithers")
m("GOSRC-1 an import's own name is not read", S,
  "\t\tcase spec.Name != nil:\n\t\t\tf.imports[spec.Name.Name] = q\n", "", "TestSource_CallsEndAtTheirDeclaration")
m("GOSRC-1 a constant with no type has the last one's", S,
  "if said == nil || spec.Type != nil", "if true || said == nil || spec.Type != nil", "TestSource_CallsEndAtTheirDeclaration")
m("GOSRC-1 an alias embeds what it names", S,
  "ptr || spec.Assign.IsValid() {", "false && (ptr || spec.Assign.IsValid()) {", "TestSource_EmbedsAreReferences")
B = "internal/graph/lang/gopg/sourcebody.go"
m("GOSRC-1 a local name is the package's function", B,
  "\t\tif _, ok := w.local(x.Name); ok {\n\t\t\tbreak\n\t\t}\n", "", "TestSource_CallsEndAtTheirDeclaration")
m("GOSRC-1 a local name is an import", B,
  "\tif _, ok := w.local(id.Name); ok {\n\t\treturn nil\n\t}\n", "", "TestSource_CallsEndAtTheirDeclaration")
m("GOSRC-1 a scope does not end", B,
  "\t\tw.scopes = w.scopes[:len(w.scopes)-1]\n", "", "TestSource_CallsEndAtTheirDeclaration")
m("GOSRC-1 a case of two types is the first", B,
  "len(a.Lhs) == 1 && len(c.List) == 1 {", "len(a.Lhs) == 1 && len(c.List) > 0 {", "TestSource_CallsEndAtTheirDeclaration")
m("GOSRC-1 what a range gives has no type", B,
  "ok && r.Tok == token.DEFINE {", "ok && false && r.Tok == token.DEFINE {", "TestSource_CallsEndAtTheirDeclaration")
Y = "internal/graph/lang/gopg/sourcetypes.go"
m("GOSRC-1 a type from another project hides nothing", Y,
  "if hits > 1 || apart {", "if hits > 1 {", "TestSource_CallsEndAtTheirDeclaration")
m("GOSRC-1 a type that promotes nothing hides everything", Y,
  "apart = apart || !plain(u.e)", "apart = apart || !plain(u.e) || true", "TestSource_CallsEndAtTheirDeclaration")
m("GOSRC-1 an alias is a type of its own", Y,
  "if d == nil || !d.spec.Assign.IsValid() {", "if true || d == nil || !d.spec.Assign.IsValid() {",
  "TestSource_CallsEndAtTheirDeclaration")
F = "internal/graph/lang/gopg/sourceifaces.go"
m("GOSRC-1 a method that takes other values may stand behind", F,
  "has.Params.NumFields() != m.typ.Params.NumFields() || ", "", "TestSource_WhatMayStandBehindAnInterface")
m("GOSRC-1 a method that gives other values may stand behind", F,
  " || has.Results.NumFields() != m.typ.Results.NumFields()", "", "TestSource_WhatMayStandBehindAnInterface")
m("GOSRC-1 another package's own method may stand behind", F,
  "if fn == nil || (fn.pkg != m.pkg && !ast.IsExported(m.name)) {", "if fn == nil {",
  "TestSource_WhatMayStandBehindAnInterface")
m("GOSRC-1 an interface that is not all known is asked for in part", F,
  "\t\t\tif !ok {\n\t\t\t\treturn nil, false\n\t\t\t}\n", "\t\t\t_ = ok\n", "TestSource_WhatMayStandBehindAnInterface")
