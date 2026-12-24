# CRIT-2: a file a clone brings with it does not end the hook that reads it.
# A Go program that overflows its stack or panics exits 2, which a Stop hook's
# caller reads as an order to go on, and no recover catches an overflow or an
# out-of-memory, so each input is bounded where it is read. One break per
# bound: the loop in an index's edges, the depth of a source file (and the
# level given back), the place of a constant past its values, the names a
# version 4 index spells out, and the two diffs read a line at a time.
E = "internal/graph/engine/reach.go"
m("CRIT-2 a loop of declares is walked for ever", E,
  "\t\tif visited[id] {\n", "\t\tif visited[id] && false {\n", "TestCRIT2_OutsideEndsOnALoop")
m("CRIT-2 one question's walk hides the next one's", E,
  "\t\tclear(visited)\n", "", "TestCRIT2_OutsideEndsOnALoop")

T = "internal/graph/lang/treesit/"
NEST = "\tif !r.nest(i) {\n\t\treturn\n\t}\n\tdefer r.unnest()\n"
DEEP = "TestCRIT2_NestingPastTheCapIsRefused"
m("CRIT-2 rust modules nest without a cap", T + "rust.go",
  "func (r *reader) itemsRust(i, end int, scope string, member bool) {\n" + NEST,
  "func (r *reader) itemsRust(i, end int, scope string, member bool) {\n", DEEP)
m("CRIT-2 rust use trees nest without a cap", T + "rust.go",
  "func (r *reader) useRust(i, end int, prefix string) {\n" + NEST,
  "func (r *reader) useRust(i, end int, prefix string) {\n", DEEP)
m("CRIT-2 typescript blocks nest without a cap", T + "ts.go",
  "func (r *reader) blockTS(i, end int, scope string) {\n" + NEST,
  "func (r *reader) blockTS(i, end int, scope string) {\n", DEEP)
m("CRIT-2 typescript types nest without a cap", T + "ts.go",
  "\tif !r.nest(i) {\n\t\treturn i\n\t}\n\tdefer r.unnest()\n", "", DEEP)
m("CRIT-2 c++ blocks nest without a cap", T + "cpp.go", NEST, "", DEEP)
m("CRIT-2 java types nest without a cap", T + "java.go",
  "\tif !r.nest(open) {\n\t\treturn x.last + 1\n\t}\n\tdefer r.unnest()\n", "", DEEP)
m("CRIT-2 code in strings nests without a cap", T + "lex.go",
  "\tif !l.enter(l.line) {\n\t\treturn len(l.src)\n\t}\n\tdefer l.unnest()\n", "", DEEP)
m("CRIT-2 code in markup nests without a cap", T + "quotes.go",
  "\tif !l.enter(l.line) {\n\t\treturn\n\t}\n\tdefer l.unnest()\n", "", DEEP)
m("CRIT-2 a file cut at the cap is read by halves", T + "read.go",
  "cmp.Or(sp.read(r), r.refused(), r.overlong())", "cmp.Or(sp.read(r), nil, r.overlong())", DEEP)
m("CRIT-2 a level left is not given back", T + "read.go",
  "func (n *nesting) unnest() { n.depth-- }\n", "func (n *nesting) unnest() {}\n", "TestCRIT2_DepthIsNotLength")
m("CRIT-2 a use tree with no colons is sliced past its start", T + "rust.go",
  "\t\t\tspec = strings.TrimSuffix(prefix, \"::\")", "\t\t\tspec = strings.TrimSpace(prefix[:len(prefix)-len(\"::\")])",
  "TestCRIT2_AUseTreeWithNoColons")

m("CRIT-2 a constant past its spec's values is indexed", "internal/graph/lang/gopg/sourcebody.go",
  "\tcase len(values) == n && i < len(values):\n", "\tcase len(values) == n:\n", "TestSource_CallsEndAtTheirDeclaration")

G = "internal/gitindex/gitindex.go"
m("CRIT-2 a version 4 name has no bound", G,
  "\t\tif keep+nul > maxPathV4 {\n", "\t\tif false && keep+nul > maxPathV4 {\n", "TestCRIT2_ANameV4SpellsOutIsBounded")
m("CRIT-2 version 4 names have no bound together", G,
  "ix.Version == 4 && spelled > maxPathsV4 {", "ix.Version == 4 && spelled < 0 {", "TestCRIT2_ANameV4SpellsOutIsBounded")

C = "internal/trace/codex/call.go"
m("CRIT-2 a patch's hunk keeps the one before it", C, "\t\tbefore.Reset()\n", "", "TestCRIT2_APatchIsReadInItsOwnSize")
m("CRIT-2 a patch's side is copied for every line", C,
  "\t\t\tbefore.WriteString(text)\n",
  "\t\t\twas := before.String()\n\t\t\tbefore.Reset()\n\t\t\tbefore.WriteString(was + text)\n", "TestCRIT2_APatchIsReadInItsOwnSize")
W = "internal/wrap/staged.go"
m("CRIT-2 a staged hunk keeps the one before it", W, "\t\tremoved.Reset()\n", "", "TestCRIT2_AStagedDiffIsReadInItsOwnSize")
m("CRIT-2 a staged file's last hunk is dropped", W, "\tend()\n\treturn out, true\n", "\treturn out, true\n",
  "TestCRIT2_AStagedDiffIsReadInItsOwnSize")
m("CRIT-2 a staged side is copied for every line", W,
  "\t\t\tadded.WriteString(l[1:])\n",
  "\t\t\twas := added.String()\n\t\t\tadded.Reset()\n\t\t\tadded.WriteString(was + l[1:])\n", "TestCRIT2_AStagedDiffIsReadInItsOwnSize")
