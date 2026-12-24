# PY-N, the Python reader keeps no source text: a constant is its name and
# its line, a signature names its parameters only, a call keeps its argument
# count and its line and no keyword text, no record comes from a string
# literal, the reader is pylite/4 so an edit under an index of pylite/2 says
# the unindexed line, rashomon graph index writes the index whole, and the
# inside of each string and comment is blanked before any line is read, a
# string in one quote that never closes ending at its line end. One row per
# pin, each killed by the test it names; each was run once with its killer
# alone, by go test -overlay.
pylite = "internal/graph/lang/pylite/pylite.go"
scan = "internal/graph/lang/pylite/scan.go"
blank = "internal/graph/lang/pylite/blank.go"
persist = "internal/graph/persist.go"

m("PY-N a constant keeps a value", pylite,
  '"symkind": "const", "line"', '"symkind": "const", "value": c.name, "line"',
  "TestPYN_TheReaderWritesOnlyTheseAttributeKeys")
m("PY-N a call keeps a keyword's text", pylite,
  '"argc": strconv.Itoa(c.argc), "line"', '"argc": strconv.Itoa(c.argc), "kw." + c.name: c.name, "line"',
  "TestPYN_TheReaderWritesOnlyTheseAttributeKeys")
m("PY-N a signature keeps defaults and annotations", scan,
  "shown = append(shown, paramName(p))", "shown = append(shown, p)",
  "TestPYN_ASignatureNamesItsParametersOnly")
# The anchor ends at the version's opening quote, so a bump of provVersion
# leaves it standing; the break comments the real value out.
m("PY-N the reader stays pylite/2", pylite,
  '\tprovVersion   = "', '\tprovVersion   = "2" // was "',
  "TestPYN_AnIndexOfTheSecondPyliteSaysTheUnindexedLine")
# Since TABLE LINKS write holds no byte of the file: read keeps the tables
# its SQL strings name and drops the rest. So the loop that is put back
# ranges over those, and gives each a table node and a reads edge from the
# file with a cols attribute, on the overlay's write as on a committed one.
m("PY-N the SQL loop is put back, a table read from a string", pylite,
  "\trecs = append(recs, r.extras(u, f, file, rev, defConf, algo)...)\n",
  "\trecs = append(recs, r.extras(u, f, file, rev, defConf, algo)...)\n"
  "\tfor _, q := range s.tables {\n"
  "\t\ttbl := graph.TableID(q.name)\n"
  "\t\trecs = append(recs,\n"
  '\t\t\tgraph.Record{Node: &graph.Node{ID: tbl, Kind: "table", Tier: graph.Algorithmic, Conf: callConf, Rev: rev, Prov: algo,\n'
  '\t\t\t\tAttrs: map[string]string{"name": q.name}}},\n'
  "\t\t\tgraph.Record{Edge: &graph.Edge{Src: file, Pred: graph.Reads, Dst: tbl, Tier: graph.Algorithmic, Conf: callConf, Rev: rev, Prov: algo,\n"
  '\t\t\t\tAttrs: map[string]string{"line": strconv.Itoa(q.line), "cols": q.name}}})\n'
  "\t}\n",
  "TestPYN_TheIndexAndTheOverlayKeepNoSourceText")
m("PY-N graph index carries the older index", persist,
  "\treturn rootio.ReplaceFile(r, filepath.FromSlash(GraphFile), 0o600, MaxGraphFileBytes, func(w io.Writer) error { return Save(w, s, h) })\n",
  "\told, _ := r.ReadFile(filepath.FromSlash(GraphFile))\n"
  "\treturn rootio.ReplaceFile(r, filepath.FromSlash(GraphFile), 0o600, MaxGraphFileBytes, func(w io.Writer) error {\n"
  "\t\tif _, err := w.Write(old); err != nil {\n"
  "\t\t\treturn err\n"
  "\t\t}\n"
  "\t\treturn Save(w, s, h)\n"
  "\t})\n",
  "TestPYN_GraphIndexWritesTheIndexWhole")
m("PY-N lines are read with strings and comments as written", pylite,
  '\tsrc := blank(strings.TrimPrefix(string(content), "\\xef\\xbb\\xbf"))\n', '\tsrc := string(content)\n',
  "TestPYN_StringsAndCommentsChangeNothing")
m("PY-N a string in one quote that never closes runs on", blank,
  '\t\t\tif len(cl) == 1 {\n\t\t\t\treturn j\n\t\t\t}\n\t\t\tj++\n\t\tcase strings.HasPrefix(s[j:], cl):\n\t\t\treturn j\n\t\tcase f && strings.HasPrefix(s[j:], "{{"):\n',
  '\t\t\tif false {\n\t\t\t\treturn j\n\t\t\t}\n\t\t\tj++\n\t\tcase strings.HasPrefix(s[j:], cl):\n\t\t\treturn j\n\t\tcase f && strings.HasPrefix(s[j:], "{{"):\n',
  "TestPYN_AStringNeverClosedEndsAtItsLineOrAtTheEnd")
