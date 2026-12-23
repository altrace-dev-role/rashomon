# VD-1: the routes, requests and events two readers take from string literals
# (internal/graph/lang/pylite/contracts.go, internal/graph/lang/gopg/contracts.go),
# and what a line of nested calls costs (pylite/brackets.go, CRIT-2.4).
P = "internal/graph/lang/pylite/contracts.go"
PY = "internal/graph/lang/pylite/pylite.go"
S = "internal/graph/lang/pylite/brackets.go"
G = "internal/graph/lang/gopg/contracts.go"

m("VD-1 a literal that is part of an address is read whole", P,
  "rest == \"\" || rest[0] != ',' && rest[0] != ')'", "rest == \"\"", "TestVD1a_")
m("VD-1 any argument is the first", P,
  "\tbefore, ok := strings.CutSuffix(before, \"(\")\n\tif !ok {", "\tbefore, ok := strings.CutSuffix(strings.TrimRight(before, \"x, \"), \"(\")\n\tif !ok {", "TestVD1a_")
m("VD-1 a call that is no decorator serves a route", P,
  "case a.decorates && verb != \"\"", "case verb != \"\"", "TestVD1a_")
m("VD-1 a router's prefix is dropped", P,
  "path := under[a.recv] + src[from:to]", "path := src[from:to]", "TestVD1a_")
m("VD-1 any call's prefix is a router's", P,
  "\t\t\tif !ok {\n\t\t\t\treturn \"\"\n\t\t\t}\n\t\t\treturn strings.ToLower", "\t\t\tif !ok {\n\t\t\t\treturn \"app\"\n\t\t\t}\n\t\t\treturn strings.ToLower", "TestVD1a_")
m("VD-1 any receiver makes a request", P,
  "!a.decorates && verb != \"\" && sends(a.recv)", "!a.decorates && verb != \"\"", "TestVD1a_")
m("VD-1 a base added before the path is lost", P,
  "\t\tif a.base != \"\" {\n\t\t\tbase = a.base", "\t\tif false && a.base != \"\" {\n\t\t\tbase = a.base", "TestVD1a_")
m("VD-1 an expression's text is a base", P,
  "dottedBefore(expr) == expr", "true || dottedBefore(expr) == expr && name != \"\"", "TestVD1a_")
m("VD-1 a user and password stay on the host", P,
  "host = host[strings.LastIndexByte(host, '@')+1:]; ", "", "TestVD1a_")
m("VD-1 a query stays on the path", P,
  "if k := strings.IndexAny(path, \"?#\"); k >= 0 {", "if k := strings.IndexAny(path, \"?#\"); false && k >= 0 {", "TestVD1a_")
m("VD-1 a call of on takes an event", P,
  "if pred = graph.Subscribes; !a.decorates {", "if pred = graph.Subscribes; false && !a.decorates {", "TestVD1a_")
m("VD-1 any text is a topic", P,
  "fstring(src, i) || !topicName(topic)", "fstring(src, i)", "TestVD1a_")
m("VD-1 a decorator's route is the file's", P,
  "k != \"\" || !c.decorates", "true || !c.decorates", "TestVD1b_")
m("VD-1 a request is a route of the unit", P,
  "\t\tif c.pred == graph.Exposes {\n", "\t\tif c.pred != graph.Publishes {\n", "TestVD1b_")
m("VD-1 a def holds one contract twice", P,
  "\t\tif seen[e.Key()] {", "\t\tif false && seen[e.Key()] {", "TestVD1b_")
m("VD-1 the last base binds every request of a route", P,
  "ok && was != c.base", "false && ok && was != c.base", "TestVD1c_")
m("VD-1 an overlay writes contracts", PY,
  "return r.write(s, newTable(r, []scanned{s}), graph.RevOverlay(base.Commit, seq), 0.9, 0.7, 0.4, false), nil",
  "s.contracts = contracts(string(content))\n\treturn append(r.write(s, newTable(r, []scanned{s}), graph.RevOverlay(base.Commit, seq), 0.9, 0.7, 0.4, false), contractRecords(s, nil, base)...), nil",
  "TestVD1d_")
m("VD-1 a call on one line copies its inside", S,
  "\t\treturn lines[i][open+1 : closeAt], end, closeAt, true", "\t\treturn strings.Clone(lines[i][open+1 : closeAt]), end, closeAt, true", "TestVD2a_")
m("VD-1 brackets nest without end", PY,
  "depth > maxBrackets", "false && depth > maxBrackets", "TestVD2b_")
m("VD-1 the depth allowed is one short", PY,
  "depth > maxBrackets", "depth >= maxBrackets", "TestVD2b_")

m("VD-1 a pattern's method is not read", G,
  "if m, rest, ok := strings.Cut(text, \" \"); ok &&", "if m, rest, ok := strings.Cut(text, \" \"); false && ok &&", "TestVD3a_")
m("VD-1 a route group's path is dropped", G,
  "within+w.prefix(sel.X)+strings.TrimSuffix(text, \"/\"))", "\"\")", "TestVD3a_")
m("VD-1 a named group's path is dropped", G,
  "\t\treturn w.under[id.Name]\n", "\t\treturn w.under[\"/\"+id.Name]\n", "TestVD3a_")
m("VD-1 a request sets a route", G,
  " || onClient(sel.X)", "", "TestVD3a_")
m("VD-1 a stored text is a handler", G,
  " || isText(c.Args[1])", "", "TestVD3a_")
m("VD-1 a lookup with no handler sets a route", G,
  "len(c.Args) < 2 ||", "len(c.Args) < 2 && name != \"Get\" ||", "TestVD3a_")
m("VD-1 any text is an event", G,
  "\t\tif topicName(text) {", "\t\tif true || topicName(text) {", "TestVD3a_")
m("VD-1 a function holds one route twice", G,
  "\t\t\tif seen[e.Key()] {", "\t\t\tif false && seen[e.Key()] {", "TestVD3b_")
m("VD-1 an init's route is an unnamed symbol's", G,
  "d.Name.Name != \"init\" && ", "", "TestVD3b_")
m("VD-1 the source writes no contract", "internal/graph/lang/gopg/source.go",
  "\t\t\tout = append(out, contractRecs(s.fset, f.syntax, f.rel, s.rev)...)\n", "\t\t\t_ = f\n", "TestVD3b_")
m("VD-1 a sync writes no contract", "internal/graph/lang/gopg/gopg.go",
  "m.imports(root), m.contracts(root))", "m.imports(root))", "TestVD3c_")
m("VD-1 a file not asked for gives its routes", G,
  "if m.keepFile(rel) && !strings", "if !strings", "TestVD3c_")
