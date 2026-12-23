# VF-1 (rules version 28, verdict flags): a test runner's words leave out a
# flag that changes no verdict, so `pytest -q` and `pytest` digest as one
# runner, and keep every word that may change it; a run is compared with a
# gate's words as its own record's rules version digested them, and an index
# family of either digest is the gate's own. The declaration is the current
# reading's runner group, its digest of that group's first run as written; a
# family learned as written is the run's alias, which requires its row and
# seeds the new key's index entry.
S = "internal/shape/verdict_flags.go"
M = "internal/shape/masked.go"
MS = "internal/shape/masked_simple.go"
C = "internal/verify/classify.go"
D = "internal/verify/declared.go"
R = "internal/verify/required_beside.go"
SH = "internal/shape/shape.go"
A = "internal/verify/alias.go"
I = "internal/verify/index.go"
T = "internal/report/timeline.go"
V = "internal/shape/verb.go"
RN = "internal/shape/runner.go"

m("VF-1 the written reading leaves flags out", S,
  "\tif list != RunnerTest || p.reading != nil && p.reading.written {\n",
  "\tif list != RunnerTest || p.reading != nil && p.reading.written && false {\n", "TestVF1d_|TestVF1c_")
m("VF-1 the list is looked up by the row's own name", S,
  "\tl, ok := verdictListOf(workName(name))\n", "\tl, ok := verdictListOf(name)\n", "TestVF1a_")
m("VF-1 nothing past cargo's -- is left out", S,
  "\t\t\tl = verdictList{row: l.row, words: l.dashWords}\n\t\t\tcontinue\n", "\t\t\tbreak\n", "TestVF1a_")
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
m("VF-1 a bare first -- stays", S,
  "\tif dash >= 0 && len(drop)-before == len(ws)-dash-1 {\n",
  "\tif false && dash >= 0 && len(drop)-before == len(ws)-dash-1 {\n", "TestVF1a_")
m("VF-1 a first -- is left out with a word past it kept", S,
  "\tif dash >= 0 && len(drop)-before == len(ws)-dash-1 {\n",
  "\tif dash >= 0 && len(drop)-before >= 0 {\n", "TestVF1b_")
m("VF-1 a first -- glued to its neighbour is left out", S,
  "\t\tif !p.toks[j].glued && (j+1 == len(p.toks) || !p.toks[j+1].glued) {\n", "\t\tif true {\n", "TestVF1b_")
m("VF-1 the words left out before a first -- count past it", S,
  "\t\t\tdash, before = n, len(drop)\n", "\t\t\tdash, before = n, 0\n", "TestVF1a_")
m("VF-1 npm's own words before its -- are not read", S,
  "\t\twords: []string{\"-s\", \"--silent\", \"-q\", \"--quiet\", \"-d\", \"--verbose\", \"--dd\", \"--ddd\",\n",
  "\t\twords: []string{\"-q\", \"--quiet\", \"-d\", \"--verbose\", \"--dd\", \"--ddd\",\n", "TestVF1a_")
m("VF-1 npm's --run past its -- takes no value", S,
  "\t\tdashWords: []string{\"--run?\", \"--silent?\"", "\t\tdashWords: []string{\"--run\", \"--silent?\"", "TestVF1b_")
m("VF-1 yarn's script words are not read", S,
  "{row: testRowYarnTest,\n", "{row: testRowNpmTest,\n", "TestVF1a_")
m("VF-1 yarn's words are read past its --", S,
  "{row: testRowYarnTest,\n", "{row: testRowYarnTest, dashWords: []string{\"--run?\"},\n", "TestVF1b_")
m("VF-1 pnpm's script words are not read", S,
  "{row: testRowPnpmTest,\n", "{row: testRowNpmTest,\n", "TestVF1a_")
m("VF-1 a row constant is one place off", RN,
  "\ttestRowGoTest          = 9\n", "\ttestRowGoTest          = 10\n", "TestVF1g_")
m("VF-1 a verdict list changes with no new RulesVersion", S,
  "words: []string{\"--nologo\"}},", "words: []string{\"--nologo\", \"--blame\"}},", "TestRulesVersion_FlagTables")
m("VF-1 a digest as written is read by 28's words", C,
  "\tif written {\n\t\tg.ProjectID = wordsWrittenBit\n",
  "\tif written && false {\n\t\tg.ProjectID = wordsWrittenBit\n", "TestVF2a_")
m("VF-1 a declaration is read by its record's rules version", C,
  "\treturn d.Shape.StatusMasked, d.Shape.RunnerDigest, d.Shape.RunnerKind, d.SchemaVersion, true\n",
  "\treturn d.Shape.StatusMasked, d.Shape.RunnerDigest, d.Shape.RunnerKind, d.SchemaVersion, d.RulesVersion < shape.VerdictFlagsRulesVersion\n",
  "TestVF2c_")
m("VF-1 the declaration keeps the current reading's runner", SH,
  "\ts.RunnerDigest = declared\n", "\t_ = declared\n", "TestVF1f_|TestVF2c_")
m("VF-1 the declaration's after_run is the reading's as written", SH,
  "\ts.RunnerDigest = declared\n",
  "\ts.RunnerDigest = declared\n\tw, _, _, _, _ := deriveLine(toolName, toolInput, key, true)\n\ts.AfterRun = w.AfterRun\n",
  "TestVF4b_")
m("VF-1 the digest as written is another group's", M,
  "p.writtenDigest(reach, key, d)", "p.writtenDigest(0, key, d)", "TestVF4c_")
m("VF-1 a group keeps no words as written", MS,
  "\t\tif len(drop) > 0 {\n\t\t\tp.runners[g].written", "\t\tif false {\n\t\t\tp.runners[g].written", "TestVF1f_")
m("VF-1 the digest's read keeps no runner as written", T,
  "\t\t\t\trun.WrittenRunner[d.ToolUseID] = w\n", "", "TestVF3i_")
m("VF-1 an alias names no location", A,
  '*w+"@"+r.Location', '*w+"@"', "TestVF3a_")
m("VF-1 an alias the index requires does not require the row", A,
  "\t\tif idx.Required(a, nowMS) {\n", "\t\tif false && idx.Required(a, nowMS) {\n", "TestVF3a_")
m("VF-1 a session across the bump counts twice", I,
  "\t\t\t\tif o.LastSession != sessionID {\n", "\t\t\t\tif true {\n", "TestVF3b_")
m("VF-1 the last alias read wins", I,
  "e.Sessions, e.FirstSeen = max(e.Sessions, n), min(e.FirstSeen, o.FirstSeen)\n",
  "e.Sessions, e.FirstSeen = n, o.FirstSeen\n", "TestVF3d_")
m("VF-1 a new family reads no alias", I,
  "\t\t\tfor _, a := range aliases[family] {\n", "\t\t\tfor _, a := range aliases[\"\"] {\n", "TestVF3c_")
m("VF-1 the gate keeps no words as written", D,
  "\t\tg.written[*was] = true\n", "", "TestVF2a_|TestVF2b_")
m("VF-1 the gate keeps no words as 28 digests them", D,
  "\tg.words[*now] = true\n", "", "TestVF2a_")
m("VF-1 every run is read by 28's words", D,
  "\tif r.wordsWritten() {\n\t\treturn g.written\n", "\tif false {\n\t\treturn g.written\n", "TestVF2a_")
m("VF-1 every run is read by the words as written", D,
  "\tif r.wordsWritten() {\n\t\treturn g.written\n", "\tif true {\n\t\treturn g.written\n", "TestVF2a_")
m("VF-1 an index family is owned by 28's words alone", R,
  "(g.words[runner] || g.written[runner])", "g.words[runner]", "TestVF2b_")
m("VF-1 an npm line that runs no test is a run", V,
  "\t\"npm\":     scriptNotARun,\n", "", "TestTestClassRefusesWhatDoesNotRunTests|TestVF5_")
m("VF-1 swift's skip-build changes no verdict", S,
  '"--very-verbose", "--vv", ',
  '"--very-verbose", "--vv", "--skip-build", ', "TestVF1b_")
