# ENRICH-1: the two offline ends of asking a model for a lexicon
# (internal/graph/enrich, AD16). A request holds knowledge prose only where
# it was asked for, nothing shaped like a secret, the code most used first,
# and says how much it left and withheld; it is written only as it can be
# read back. An answer is held to the code: each word a row gives is in an
# item the row names, which reads as it was sent; an answer under another
# schema, or whose model has no plain name, is the error; no hook reaches
# either end, and neither can start a process. Each break below is one of
# those undone. Not anchored: that an item named was in the request, since
# one that was not does not read as it was sent either.
F = "internal/graph/enrich/enrich.go"
SAYS = "TestEnrich_ARequestSaysWhatItMayAndNoMore"
m("ENRICH-1 knowledge is sent unasked", F,
  "engine.IsKnowledge(n.Kind) && !opt.Knowledge:", "engine.IsKnowledge(n.Kind) && false && !opt.Knowledge:", SAYS)
m("ENRICH-1 an item named by a secret is sent", F,
  "\t\tcase secretshape.Secretish(string(it.ID)):\n", "\t\tcase false && secretshape.Secretish(string(it.ID)):\n", SAYS)
m("ENRICH-1 an item withheld is not counted", F, "\t\t\tr.Withheld++\n", "", SAYS)
m("ENRICH-1 a comment is sent with its secret", F,
  "*s, _ = secretshape.Redact(*s)", "_, _ = secretshape.Redact(*s)", SAYS)
CUT = "TestEnrich_ARequestIsCutToTheCodeMostUsed"
m("ENRICH-1 the code least used is first", F, "return b.by - a.by", "return a.by - b.by", CUT)
m("ENRICH-1 two items used as often are in any order", F,
  "return strings.Compare(string(a.it.ID), string(b.it.ID))", "return 0", CUT)
m("ENRICH-1 what a request left is not said", F, "make([]lexicon.Item, most), len(all)-most", "make([]lexicon.Item, most), 0", CUT)
HELD = "TestEnrich_AnAnswerIsHeldToTheCode"
m("ENRICH-1 a row is made from code that changed", F, "!ok || now != it {", "!ok || false && now != it {", HELD)
m("ENRICH-1 a word is taken from the model", F, "if !slices.ContainsFunc(from,", "if false && !slices.ContainsFunc(from,", HELD)
m("ENRICH-1 a row that is none is made", F, "return e, e.Check()", "return e, nil", HELD)
m("ENRICH-1 a row cites what was sent and not the code", F, "cited, _ := lexicon.ItemOf(n)", "cited := it", HELD)
NONE = "TestEnrich_AnAnswerThatIsNoneIsTheError"
m("ENRICH-1 an answer makes more rows than a file holds", F,
  "if err == nil && len(rows) == lexicon.MaxEntries {", "if false && err == nil && len(rows) == lexicon.MaxEntries {", NONE)
m("ENRICH-1 an answer under another schema is read", F, "if ans.Schema != Schema {", "if false && ans.Schema != Schema {", NONE)
m("ENRICH-1 an answer names no model", F, "if ans.Model == \"\" || len", "if len", NONE)
m("ENRICH-1 a model's name is any length", F, " || len(ans.Model) > MaxModelBytes", "", NONE)
m("ENRICH-1 a model's name holds the row's own mark", F, " || r == '+'", "", NONE)
READ = "TestEnrich_ARequestIsWrittenOnlyAsItCanBeRead"
m("ENRICH-1 a request that cannot be read back is written", F,
  "if b.Len() > MaxFileBytes {", "if false && b.Len() > MaxFileBytes {", READ)
m("ENRICH-1 a request under another schema is read", F, "if r.Schema != Schema {", "if false && r.Schema != Schema {", READ)
REACH = "TestEnrich_NoHookReachesIt"
m("ENRICH-1 the two ends can start a process", F, "\t\"io\"\n", "\t\"io\"\n\t_ \"os/exec\"\n", REACH)
m("ENRICH-1 what a hook runs reaches the two ends", "internal/graph/index/memory.go",
  "\t\"github.com/altrace-dev-role/rashomon/internal/graph\"\n",
  "\t\"github.com/altrace-dev-role/rashomon/internal/graph\"\n"
  "\t_ \"github.com/altrace-dev-role/rashomon/internal/graph/enrich\"\n", REACH)
