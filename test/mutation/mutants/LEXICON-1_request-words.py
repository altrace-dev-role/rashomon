# LEXICON-1: the words a lexicon adds to a request (internal/graph/engine,
# internal/graph/lexicon, AD16). An added word widens the code a brief looks
# at, at half its weight and three to a term, and says nothing of what the
# request itself names: not its words, its weights, its roles or whether it
# is a task. A row stands only while the code it was made from reads as it
# did; a file that is no lexicon is the error and no row of it is used, and
# none is written. Each break below is one of those undone.
E = "internal/graph/engine/lexicon.go"
m("LEXICON-1 an added word changes the request's weights", E,
  "maps.Clone(weights)", "weights", "TestLexicon_SaysNothingOfWhatTheRequestNames")
m("LEXICON-1 a term of no word is in every request", E,
  "if len(said) == 0 || slices", "if slices", "TestLexicon_SaysNothingOfWhatTheRequestNames")
m("LEXICON-1 a word no code holds is added", E,
  "if c.df[w] > 0 && !added[w]", "if !added[w]", "TestLexicon_SaysNothingOfWhatTheRequestNames")
m("LEXICON-1 a word the request holds is added", E,
  " && !slices.Contains(toks, w) {", " {", "TestLexicon_SaysNothingOfWhatTheRequestNames")
m("LEXICON-1 an added word weighs as one typed", E,
  "LexiconWeight * c.weights(", "c.weights(", "TestLexicon_AnAddedWordWeighsHalf")
m("LEXICON-1 a term adds every word it has", E,
  "words[:min(len(words), MaxExpansions)]", "words", "TestLexicon_IsBounded")
m("LEXICON-1 a word of two terms is added twice", E,
  "c.df[w] > 0 && !added[w] && ", "c.df[w] > 0 && ", "TestLexicon_IsBounded")
m("LEXICON-1 one word of a term is the term", E,
  "slices.ContainsFunc(said, func(t string) bool { return !slices.Contains(toks, t) })",
  "!slices.ContainsFunc(said, func(t string) bool { return slices.Contains(toks, t) })", "TestLexicon_IsBounded")
m("LEXICON-1 the words added are always named", E,
  "\tif !words {\n", "\tif false && !words {\n", "TestLexicon_ARequestInOtherWordsReachesTheCode")
m("LEXICON-1 a lexicon makes a task of what is none", "internal/graph/engine/brief.go",
  "if rule, why := noTask(b.Roles, b.Tokens); rule != \"\" {",
  "if rule, why := noTask(b.Roles, b.Tokens); rule != \"\" && len(opt.Lexicon) == 0 {",
  "TestLexicon_SaysNothingOfWhatTheRequestNames")
L = "internal/graph/lexicon/lexicon.go"
READ = "TestLexicon_AFileThatDoesNotReadIsTheError"
m("LEXICON-1 a term holds any character", L,
  "case !plain(e.Term, \" -_\") || len(engine.Tokens(e.Term)) == 0:", "case len(engine.Tokens(e.Term)) == 0:", READ)
m("LEXICON-1 a term has no word", L,
  "case !plain(e.Term, \" -_\") || len(engine.Tokens(e.Term)) == 0:", "case !plain(e.Term, \" -_\"):", READ)
m("LEXICON-1 a row gives no word", L,
  "case len(e.ExpandsTo) == 0 || len(e.ExpandsTo) > engine.MaxExpansions:",
  "case len(e.ExpandsTo) > engine.MaxExpansions:", READ)
m("LEXICON-1 a row gives any number of words", L,
  "case len(e.ExpandsTo) == 0 || len(e.ExpandsTo) > engine.MaxExpansions:", "case len(e.ExpandsTo) == 0:", READ)
m("LEXICON-1 a conf is over one", L, "case !(e.Conf > 0 && e.Conf <= 1):", "case !(e.Conf > 0):", READ)
m("LEXICON-1 a conf is zero", L, "case !(e.Conf > 0 && e.Conf <= 1):", "case !(e.Conf <= 1):", READ)
m("LEXICON-1 a row is from no code", L, "case len(e.Prov.Evidence) == 0 || len", "case len", READ)
m("LEXICON-1 a word holds any character", L,
  "if !plain(w, \"\") || len(engine.Tokens(w)) != 1 {", "if len(engine.Tokens(w)) != 1 {", READ)
m("LEXICON-1 a word is one the scorer does not read", L,
  "if !plain(w, \"\") || len(engine.Tokens(w)) != 1 {", "if !plain(w, \"\") {", READ)
m("LEXICON-1 a file has any number of rows", L,
  "if len(entries) > MaxEntries {", "if false && len(entries) > MaxEntries {", READ)
m("LEXICON-1 another schema is read", L, "if f.Schema != Schema {", "if false && f.Schema != Schema {", READ)
m("LEXICON-1 a row that is none is read", L,
  "\tif err := check(f.Entries); err != nil {\n\t\treturn nil, err\n\t}\n", "", READ)
m("LEXICON-1 a row that is none is written", L,
  "\tif err := check(entries); err != nil {\n\t\treturn \"\", err\n\t}\n", "", "TestLexicon_WriteHoldsToWhatReadTakes")
m("LEXICON-1 a row stands over code that changed", L,
  "return ok && it.Evidence() == evidence", "return ok && it.ID != \"\"", "TestLexicon_ARowStandsWhileItsCodeDoes")
m("LEXICON-1 a row stands while one of its items does", L,
  "if !slices.ContainsFunc(e.Prov.Evidence, func(ev string) bool { return !stands(ev) }) {",
  "if slices.ContainsFunc(e.Prov.Evidence, stands) {", "TestLexicon_ARowStandsWhileItsCodeDoes")
m("LEXICON-1 the least sure row is first", L,
  "cmp.Compare(b.Conf, a.Conf)", "cmp.Compare(a.Conf, b.Conf)", "TestLexicon_WhatIsWrittenIsWhatTheEngineReads")
m("LEXICON-1 a proposer is told of another repository", L,
  "\tif _, _, foreign := graph.SplitGlobal(n.ID); foreign {\n\t\treturn Item{}, false\n\t}\n", "",
  "TestLexicon_AnItemSaysNoValue")
m("LEXICON-1 an item holds two words as one", L,
  "\tif len(w) != 1 {\n", "\tif len(w) == 0 {\n", "TestLexicon_AnItemSaysNoValue")
