# GRAPHCLI-1: the graph and xray verbs a person types (cmd/rashomon/
# graph_views.go, graph_enrich.go, xray.Run and xray.View). impact prints a
# count that was not read as unknown and never as 0, keeps the proven count
# and the inclusive one apart, names what was not read once, and never
# guesses a name: the last part of one is taken only where the graph has a
# single symbol of it. view and xray write a page with no index and no
# session. A request goes over no file that is out, an answer's rows are held
# to the code, and the lexicon it writes reaches the prompt brief. Each break
# below is one of those undone.
V = "cmd/rashomon/graph_views.go"
E = "cmd/rashomon/graph_enrich.go"
G = "cmd/rashomon/graph.go"
FIG = "TestGraphImpact_FiguresInWords"
m("GRAPHCLI-1 a count not read is a number", V, "\t\tcase !known:\n\t\t\treturn \"unknown\"\n", "", FIG)
m("GRAPHCLI-1 a count cut short is whole", V, "case f.Truncated:", "case false && f.Truncated:", FIG)
m("GRAPHCLI-1 the proven count is the inclusive one", V, "num(f.Proven, f.ProvenKnown)", "num(f.Inclusive, f.InclusiveKnown)", FIG)
m("GRAPHCLI-1 the files a gap does not name are not counted", V, "more > 0 && len(named) > 0 {", "false && more > 0 && len(named) > 0 {", FIG)
UNK = "TestGraphImpact_SaysUnknownAndNeverZero"
m("GRAPHCLI-1 one gap is said twice", V, "return slices.ContainsFunc(b.Gaps, func", "return false && slices.ContainsFunc(b.Gaps, func", UNK)
m("GRAPHCLI-1 what was not read is not said", V, "\tfor _, gap := range gaps {\n", "\tfor _, gap := range gaps[:0] {\n", UNK)
NAME = "TestGraphImpact_ANameIsNeverGuessed"
m("GRAPHCLI-1 one of two symbols of a name is taken", V, "if len(e.Near) != 1 || e.More > 0 {", "if len(e.Near) == 0 {", NAME)
m("GRAPHCLI-1 a name another symbol ends in is taken", V, "if _, q := symName(e.Near[0]); !strings.HasSuffix(q, \".\"+e.Name) {",
  "if _, q := symName(e.Near[0]); q == \"\" {", NAME)
m("GRAPHCLI-1 a file's path names nothing", V, "if len(e.Near) > 0 || err != nil {", "if true || len(e.Near) > 0 || err != nil {", NAME)
m("GRAPHCLI-1 what a name may have meant is not said", V, "\tfor _, id := range e.Near {\n", "\tfor _, id := range e.Near[:0] {\n", NAME)
PAGE = "TestPages_NeedNoSetup"
m("GRAPHCLI-1 graph view writes where it always does", V, "\t\t\tout = args[i]\n", "", PAGE)
m("GRAPHCLI-1 xray takes a word it does not read", "internal/xray/command.go", "if fs.NArg() > 0 {", "if false && fs.NArg() > 0 {", PAGE)
BRIEF = "TestGraphEnrich_TheAnswerReachesTheBrief"
m("GRAPHCLI-1 the prompt brief reads no lexicon", G,
  "\topt.Lexicon, _, _ = lexicon.Load(root, s, rev) // one that does not read adds no word; graph brief says so\n", "", BRIEF)
m("GRAPHCLI-1 graph brief reads no lexicon", G, "\topt.Lexicon = terms\n", "\t_ = terms\n", BRIEF)
m("GRAPHCLI-1 a lexicon that does not read is not said", E, "\tcase err != nil:\n\t\tfmt.Fprintf(w, \"lexicon: not used, it",
  "\tcase false && err != nil:\n\t\tfmt.Fprintf(w, \"lexicon: not used, it", BRIEF)
m("GRAPHCLI-1 a request goes over one that is out", E, "os.O_CREATE|os.O_EXCL", "os.O_CREATE|os.O_TRUNC", BRIEF)
m("GRAPHCLI-1 a row left out is not said", E, "\tfor _, r := range refused {\n", "\tfor _, r := range refused[:0] {\n", BRIEF)
m("GRAPHCLI-1 an answer with no row empties the lexicon", E, "\tif len(rows) == 0 {\n", "\tif false && len(rows) == 0 {\n", BRIEF)
REF = "TestGraphEnrich_RefusesWhatItCannotDo"
m("GRAPHCLI-1 a request is made with no index", E, "\tif root == \"\" {\n\t\treturn graph.ErrNoGraph\n", "\tif false && root == \"\" {\n\t\treturn graph.ErrNoGraph\n", REF)
m("GRAPHCLI-1 an answer is read as if it asked for knowledge", E, "case a.answer != \"\" && a.opt", "case false && a.answer != \"\" && a.opt", REF)
m("GRAPHCLI-1 the usage screen names no graph page", "cmd/rashomon/main.go", "graphUsage+graphViewsUsage+", "graphUsage+", "TestUsage_NamesTheGraphVerbsAndXray")
m("GRAPHCLI-1 the usage screen names no xray", "cmd/rashomon/verbs.go", "\tmcpUsage +\n\txrayUsage +\n", "\tmcpUsage +\n", "TestUsage_NamesTheGraphVerbsAndXray")
