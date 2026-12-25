# W11 (Wave XI, audit 3): the three graph readers (scip, pylite, treesit), the
# shape of a call's line, and the two places outside them the same slice
# touched, a record's own commit (internal/learn) and a secret whose quotes are
# escaped (internal/secretshape). One break per finding at the least. The bound
# the -c lines of a call share is RES-29_list-set.py's.
SRC, RD = "internal/learn/sources.go", "internal/secretshape/redact.go"
X, V = "internal/graph/lang/scip/index.go", "internal/graph/lang/scip/prove.go"
SS, WR = "internal/graph/lang/scip/source.go", "internal/graph/lang/scip/wire.go"
PS, PN = "internal/graph/lang/pylite/scan.go", "internal/graph/lang/pylite/names.go"
PL, SQ = "internal/graph/lang/pylite/pylite.go", "internal/graph/lang/pylite/sqltable.go"
Q, TR, TS = "internal/graph/lang/treesit/quotes.go", "internal/graph/lang/treesit/read.go", "internal/graph/lang/treesit/shared.go"
LR, SH = "internal/shape/linereading.go", "internal/shape/shape.go"
LA, AR, MP = "internal/shape/launch.go", "internal/shape/afterrun.go", "internal/shape/masked_parse.go"

# A source record's own commit is no key, and any other run of its length is one.
OWN = "TestW11_ARecordNamesItsOwnCommit"
m("W11 a ticket's commit is read as a key", SRC, 'case r.Source == "ticket" && knowledge.IsFullSHA(r.Commit):', 'case false && r.Source == "ticket" && knowledge.IsFullSHA(r.Commit):', OWN)
m("W11 whatever follows a ticket's @ is its commit", SRC, 'id = strings.TrimSuffix(id, "@"+r.Commit)', 'id, _, _ = strings.Cut(id, "@")', OWN)
m("W11 a link that is a commit is read as a key", SRC, "if !knowledge.IsFullSHA(l) {", "if true || !knowledge.IsFullSHA(l) {", OWN)
m("W11 a link as long as a commit is not read", SRC, "if !knowledge.IsFullSHA(l) {", "if len(l) < 32 {", OWN)

# A member whose quotes are escaped.
ESC = "TestW11H3_AnEscapedMemberTakesItsValue"
m("W11 an escaped quote ends no member's name", RD, "for k > 0 && lower[k-1] == '\\\\' {", "for false && k > 0 && lower[k-1] == '\\\\' {", ESC)
m("W11 an escaped quote opens no value", RD, "escapedQuote(line, i); depth > 0 {", "escapedQuote(line, i); false && depth > 0 {", ESC)
m("W11 any run of backslashes escapes a quote", RD, "\tcase 1, 3, 7, 15:\n", "\tcase 1, 2, 3, 4, 5, 6, 7, 15:\n", "TestW11H3_RunsOfBackslashesAreReadOnce")
m("W11 a value ends at its own escaped quote", RD, "if run < depth || (run-depth)%(2*(depth+1)) == 0 {", "if true || run < depth || (run-depth)%(2*(depth+1)) == 0 {", ESC)

# scip, H1: a use is proven where its place spells what it is of.
USE = "TestW11H1_AUseSpelledOtherwiseIsNotProven"
m("W11 a call is proven whatever its place spells", V, "t.id, t.proven && said, called)", "t.id, t.proven, called)", USE)
m("W11 a reference is proven whatever its place spells", V, "t.id, t.proven && said, map[string]string", "t.id, t.proven, map[string]string", USE)
m("W11 an import is proven whatever its path names", V, "m, s.names(rel, at, end), nil)", "m, true, nil)", "TestW11H1_AnImportOfAnotherFileIsNotProven")
m("W11 a constructor is spelled by its own name alone", SS, "return text == written(ds, n) || made && text == plain(ds[n-1].name)", "return text == written(ds, n) || false && made && text == plain(ds[n-1].name)", "TestW11H1_WhatSpellsASymbol")

# scip, M18: one line of a bundle, and one symbol of a file's length.
m("W11 a character is counted from its line's start", SS, "if len(text) <= markEvery {", "if true || len(text) <= markEvery {", "TestW11M18_OneLineIsReadOnce")
m("W11 a place kept counts every character as one", SS, "mark{at.col + cols, at.at + size}", "mark{at.col + min(cols, 1), at.at + size}", "TestW11M18_APlaceIsTheOneCountedFromTheStart")
m("W11 a symbol of any length is kept", X, "if len(b) > maxSymbolBytes {", "if false && len(b) > maxSymbolBytes {", "TestW11M18_ALongSymbolIsNone")
m("W11 a byte before every declaration is in the first", TS, "\t\tif !found {\n\t\t\tk--\n\t\t}\n\t\tif k < 0 ||", "\t\tif false && !found {\n\t\t\tk--\n\t\t}\n\t\tif k < 0 || k == len(edges) ||", "TestW11_AroundIsTheSmallest")

# scip, M19: a file that did not change is not stale. L11: a range's numbers.
SAME = "TestW11M19_AFileUnchangedIsNotStale"
m("W11 a dotted name is looked for whole", SS, "\t\ttext := last(whole)\n", "\t\ttext := whole\n", SAME)
m("W11 a Java constructor is not its class's name", SS, "if i > 0 && ds[i].name == inits && ds[i-1].kind == '#' {", "if false && i > 0 && ds[i].name == inits && ds[i-1].kind == '#' {", SAME)
m("W11 a byte order mark moves the first line", SS, "bytes.TrimPrefix(b, []byte(bom)), strings.TrimPrefix(d.text, bom)", "bytes.TrimPrefix(b, nil), d.text", SAME)
m("W11 a range is read past its four numbers", WR, "if !ok || len(at) == maxPlace {", "if !ok {", "TestW11L11_ARangeStopsPastFourNumbers")

# pylite, H3: a name of a file's length.
LONG = "TestW11H3_ALongNameIsNotWrittenForEachUse"
m("W11 a class's name has no bound", PS, "if len(cd.path) > maxNameBytes {", "if false && len(cd.path) > maxNameBytes {", LONG)
m("W11 a def's name has no bound", PS, "\tif len(name) > maxNameBytes {\n\t\treturn def{}", "\tif false && len(name) > maxNameBytes {\n\t\treturn def{}", LONG)
m("W11 an annotation has no bound", PS, "len(a) <= maxNameBytes && pats().dotted", "pats().dotted", LONG)

# pylite, M12 to M15.
HIDE, SEMI = "TestW11M12_ALocalHidesTheModuleItsNameIs", "TestW11M13_AnImportEndsAtASemicolon"
START = "TestW11M14_ANameTextIsPutAfterIsTheStartOfOne"
m("W11 a local hides only a bare name", PN, 'if head, _, _ := strings.Cut(c.name, "."); head != "self" && head != "cls" {', 'if head := c.name; !strings.Contains(head, ".") {', HIDE)
m("W11 an import runs on past a semicolon", PS, 'range strings.Split(stmt, ";") {', "range []string{stmt} {", SEMI)
m("W11 an import binds what is no name", PS, "if !pats().bare.MatchString(attr) || !pats().bare.MatchString(alias) || len(attr)", "if len(attr)", SEMI)
m("W11 the start of a table's name is a table", SQ, "if r.last && joined(src, next, depth > 0) {", "if false && r.last && joined(src, next, depth > 0) {", START)
m("W11 a table text is put after is none", SQ, "if r.last && joined(src, next, depth > 0) {", "if joined(src, next, depth > 0) {", START)
m("W11 a string on the next line joins nothing", SQ, "joined(src, next, depth > 0) {", "joined(src, next, depth < 0) {", START)
m("W11 a name begins after a letter of another script", PS, "pyApart      = `(?:^|[^\\p{L}\\p{M}\\p{Nd}_.])`", "pyApart      = `(?:^|[^A-Za-z0-9_.])`", "TestW11M15_ANameIsWholeInAnyScript")

# pylite, L6 to L8.
m("W11 a module's path is cut at its first dot", PL, "dot := strings.LastIndexByte(name, '.')", "dot := strings.IndexByte(name, '.')", "TestW11L6_AModuleImportedByItsPathIsCalledByIt")
m("W11 a comment before a string hides its table", SQ, "case n >= 0 && notes[n][0] < k && k <= notes[n][1]:", "case false && n >= 0 && notes[n][0] < k && k <= notes[n][1]:", "TestW11L7_ACommentBeforeAStringHidesNoTable")
m("W11 a def does not hold its first line", SQ, "return defs[k].line > line })", "return defs[k].line >= line })", "TestW11L8_TheDefAroundALineIsFoundByItsPlace")
m("W11 a def holds the lines after it", SQ, "if n == 0 || line > defs[n-1].end {", "if n == 0 {", "TestW11L8_TheDefAroundALineIsFoundByItsPlace")

# treesit: M16, M17, L9, L10.
ONCE = "TestW11M17_ABodyIsLookedForOnce"
m("W11 a word after a dot is a word of the language", Q, "(attribute || l.value(operandTS))", "(attribute && false || l.value(operandTS))", "TestW11M16_AWordAfterADotIsAValue")
m("W11 a body is looked for from every declaration", TR, "if was := r.bodies[i]; int(was.end) == end {", "if was := r.bodies[i]; false && int(was.end) == end {", ONCE)
m("W11 Rust's type arguments end a call", TS, '|| r.is(k, "::") && r.is(k+1, "<") {', '|| false && r.is(k, "::") && r.is(k+1, "<") {', "TestW11L9_ACallWithTypeArgumentsInRust")
m("W11 a tag's type arguments close it", Q, "\tl.to(l.typeArgs(l.i))\n", "", "TestW11L10_ATagWithTypeArguments")

# shape, M1: the -c lines of a call and the bound they share.
m("W11 a call whose -c lines are cut does not say so", SH, "\tcut = cut || reading.cutWithin() //", "\t//", "TestW11M1_LinesPastTheirBoundTogetherAreSaid")
m("W11 a -c line is charged where a walk asks for it", LR, "\t\tr.readLines(0)\n", "", "TestW11M1_TheAfterRunCountsTheTargetsTheLineNames")
m("W11 a -c line's answers are found again", LR, "\tif !k.read {\n", "\tif true || !k.read {\n", "TestW11M1_ALineIsWalkedOnceForItsLaunch")
m("W11 a body in a -c line is read past the shared bound", LR, "toFirstBody(r.set.read(r.cmd, false))", "toFirstBody(tokenizeProgram(r.cmd + \"\"))", "TestW11M1_ABodyInACLineIsReadOnce")

# shape, M2: compound commands inside each other. L5: a line's own depth.
NEST, DEPTH = "TestW11M2_CompoundsNestToTheirBound", "TestW11L5_ALineIsReadAtItsOwnDepth"
m("W11 compounds nest without a bound", MP, "|| p.nested > maxCompound {", "|| false && p.nested > maxCompound {", NEST)
m("W11 compounds side by side count as nested", MP, "\tdefer func() { p.nested-- }()\n", "", NEST)
m("W11 the first run is looked for from the call's line", AR, "if launch(line, d, depth) || py", "if launch(line, d, 0) || py", DEPTH)
# quietTail's depth is not here: its parser refuses every line with a -c on it
# before the depth is read, so 0 there changes no answer.
m("W11 a launch is looked for from the call's line", LA, "if launch(line, d, depth) || py", "if launch(line, d, 0) || py", DEPTH)
