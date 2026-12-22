# VF-1 (rules version 28, verdict flags): a test runner's words leave out a
# flag that changes no verdict, so `pytest -q` and `pytest` digest as one
# runner, and keep every word that may change it; a run is compared with a
# gate's words as its own record's rules version digested them, and an index
# family of either digest is the gate's own.
S = "internal/shape/verdict_flags.go"
C = "internal/verify/classify.go"
D = "internal/verify/declared.go"
R = "internal/verify/required_beside.go"

m("VF-1 the written reading leaves flags out", S,
  "\tif list != RunnerTest || p.reading != nil && p.reading.written {\n",
  "\tif list != RunnerTest || p.reading != nil && p.reading.written && false {\n", "TestVF1d_|TestVF1c_")
m("VF-1 the list is looked up by the row's own name", S,
  "\tl, ok := verdictListOf(workName(name))\n", "\tl, ok := verdictListOf(name)\n", "TestVF1a_")
m("VF-1 nothing past cargo's -- is left out", S,
  "\t\t\tl = verdictList{work: l.work, words: l.dashWords}\n\t\t\tcontinue\n", "\t\t\tbreak\n", "TestVF1a_")
m("VF-1 words past go's -args are left out", S,
  "\t\tif slices.Contains(l.stop, t.text) {\n", "\t\tif false && slices.Contains(l.stop, t.text) {\n", "TestVF1b_")
m("VF-1 a flag's value is left out", S,
  "\t\tif free && p.verdictWord(&l, ws, n) {\n", "\t\tif p.verdictWord(&l, ws, n) {\n", "TestVF1b_")
m("VF-1 a reading that left a flag out is not marked", S,
  "\t\tp.reading.dropped = true\n", "\t\tp.reading.dropped = false\n", "TestVF1d_|TestVF1c_")
m("VF-1 a quoted or expanded flag is left out", S,
  "\tif !literalWord(p.toks, j) || t.glued || j+1 < len(p.toks) && p.toks[j+1].glued {\n",
  "\tif t.glued || j+1 < len(p.toks) && p.toks[j+1].glued {\n", "TestVF1b_")
m("VF-1 a flag the next token is glued to is left out", S,
  "\tif !literalWord(p.toks, j) || t.glued || j+1 < len(p.toks) && p.toks[j+1].glued {\n",
  "\tif !literalWord(p.toks, j) || t.glued {\n", "TestVF1b_")
m("VF-1 a boolean's value is read as an argument", S,
  "\tif !strings.Contains(t.text, \"=\") && (strings.EqualFold(next.text, \"true\") || strings.EqualFold(next.text, \"false\")) {\n",
  "\tif false && !strings.Contains(t.text, \"=\") && (strings.EqualFold(next.text, \"true\") || strings.EqualFold(next.text, \"false\")) {\n", "TestVF1b_")
m("VF-1 an optional value that is no flag is left in its flag's place", S,
  "\treturn !optional || literalWord(p.toks, ws[n+1]) && strings.HasPrefix(next.text, \"-\")\n",
  "\treturn !optional || literalWord(p.toks, ws[n+1])\n", "TestVF1b_")
m("VF-1 a number entry admits no number", S,
  "\t\treturn ok && n != \"\" && allDigits(n)\n", "\t\treturn ok && allDigits(n)\n", "TestVF1b_")
m("VF-1 a value entry admits any value", S,
  "\t\treturn ok && slices.Contains(strings.Split(e[at:], \"|\"), v)\n", "\t\treturn ok && v != \"\"\n", "TestVF1b_")
m("VF-1 a chars entry admits none of its chars", S,
  "\t\treturn ok && v != \"\" && strings.Trim(v, e[open+1:len(e)-1]) == \"\"\n",
  "\t\treturn ok && strings.Trim(v, e[open+1:len(e)-1]) == \"\"\n", "TestVF1b_")
m("VF-1 one listed letter makes a group a flag", S,
  "strings.Trim(rest, l.letters) == \"\", false\n", "strings.ContainsAny(rest, l.letters), false\n", "TestVF1b_")
m("VF-1 a run before 28 is read by 28's words", C,
  "\t\tif rules < shape.VerdictFlagsRulesVersion {\n\t\t\tg.ProjectID |= wordsBeforeBit\n",
  "\t\tif rules < 0 {\n\t\t\tg.ProjectID |= wordsBeforeBit\n", "TestVF2a_")
m("VF-1 the gate keeps no words as written", D,
  "\t\tg.before[*was] = true\n", "", "TestVF2a_|TestVF2b_")
m("VF-1 the gate keeps no words as 28 digests them", D,
  "\tg.words[*now] = true\n", "", "TestVF2a_")
m("VF-1 every run is read by 28's words", D,
  "\tif r.wordsBefore() {\n\t\treturn g.before\n", "\tif false {\n\t\treturn g.before\n", "TestVF2a_")
m("VF-1 every run is read by the words as written", D,
  "\tif r.wordsBefore() {\n\t\treturn g.before\n", "\tif true {\n\t\treturn g.before\n", "TestVF2a_")
m("VF-1 an index family is owned by 28's words alone", R,
  "(g.words[runner] || g.before[runner])", "g.words[runner]", "TestVF2b_")
