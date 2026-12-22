# CMP1: a lasting instruction comes back at a session's FIRST compaction.
# Claude Code writes a compaction's compact_boundary row only after its
# SessionStart hooks have run, so a compact start finds the file without this
# compaction's own row. The cut is the end of the file, keyed by the uuid of
# the last kept record; a last row with no assistant record and no typed line
# after it is this compaction's own and stays the cut (a client that writes
# its row first, an older store). A resume and the armed prompt keep the last
# row as the cut and judge a briefing given by the row's uuid or by any
# record the compaction removed (the window, which a record landing late
# cannot slip out of).
T = "internal/directive/typed.go"
CU = "internal/directive/cut.go"
G = "internal/directive/given.go"
C = "cmd/rashomon/continuity.go"

m("CMP-1 the compact start needs a row again", C,
  "\tif rd.Cut.UUID == \"\" || len(rd.Directives) == 0 {\n", "\tif !rd.Found || len(rd.Directives) == 0 {\n",
  "TestCMP1_AFirstCompactionBriefsBeforeItsRowExists")
m("CMP-1 the compact start counts the compaction before's briefing as given", C,
  "\tb, ok := owedFor(st, sessionID, rd.Cut, nil)\n", "\tb, ok := owedFor(st, sessionID, rd.Cut, rd.Window)\n",
  "TestCMP1_ASecondCompactionIsNotBriefedAsTheFirstWas")
m("CMP-1 the armed prompt judges a briefing by the row alone", C,
  "\tb, ok := owedFor(st, sessionID, rd.Boundary, rd.Window)\n", "\tb, ok := owedFor(st, sessionID, rd.Boundary, nil)\n",
  "TestCMP1_ARowWrittenAfterTheStartIsNotABriefingOwed|TestCMP1_ALateRecordBeforeTheRowIsStillInTheWindow")
m("CMP-1 the reading's cut is the last row", T,
  "Cut: e.cut, Window: e.window", "Cut: e.last, Window: e.window",
  "TestCMP1_AFirstCompactionBriefsBeforeItsRowExists|TestCMP1_ALaterCompactionIsNotCutAtTheRowBeforeIt")
m("CMP-1 a refused file reports a cut", T,
  "return nil, passEnd{last: p.last}, c, ErrNoMark", "return nil, p.endOf(end), c, ErrNoMark",
  "TestCMP1_AFileWithNoMarkHasNoCutAndNoWindow")
m("CMP-1 the cut falls back to the last row", CU,
  "\treturn Boundary{UUID: p.kept[len(p.kept)-1].uuid, Line: end}\n", "\treturn p.last\n",
  "TestCMP1_TheCutIsTheFilesEndKeyedByItsLastRecord|TestCMP1_ALaterCompactionIsNotCutAtTheRowBeforeIt")
m("CMP-1 the exception ignores what follows the row", CU,
  "\t\tif k := &p.kept[j]; k.agent || k.typed != 0 {\n", "\t\tif k := &p.kept[j]; false && (k.agent || k.typed != 0) {\n",
  "TestCMP1_ALaterCompactionIsNotCutAtTheRowBeforeIt|TestCMP1_TheCutIsTheFilesEndKeyedByItsLastRecord")
m("CMP-1 a summary after the row ends the exception", CU,
  "\t\tif k := &p.kept[j]; k.agent || k.typed != 0 {\n", "\t\tif k := &p.kept[j]; k.agent || k.typed != 0 || true {\n",
  "TestCMP1_ARowWithOnlyItsSummaryAfterIsTheCut|TestCMP1_TheCutIsTheFilesEndKeyedByItsLastRecord")
m("CMP-1 a typed line alone does not end the exception", CU,
  "\t\tif k := &p.kept[j]; k.agent || k.typed != 0 {\n", "\t\tif k := &p.kept[j]; k.agent {\n",
  "TestCMP1_TheCutIsTheFilesEndKeyedByItsLastRecord")
m("CMP-1 the window holds the compaction before's row", CU,
  "\t\tfrom = p.bounds[n-2] + 1\n", "\t\tfrom = p.bounds[n-2]\n",
  "TestCMP1_TheWindowIsWhatTheLastCompactionRemoved")
m("CMP-1 the window holds its own row", CU,
  "\tfor j := from; j < p.bounds[n-1]; j++ {\n", "\tfor j := from; j <= p.bounds[n-1]; j++ {\n",
  "TestCMP1_TheWindowIsWhatTheLastCompactionRemoved")
m("CMP-1 a uuid held twice stands in the window", CU,
  "\t\tif k := &p.kept[j]; !k.dup {\n", "\t\tif k := &p.kept[j]; true {\n",
  "TestCMP1_TheWindowIsWhatTheLastCompactionRemoved")
m("CMP-1 a briefing under a window uuid is not given", G,
  "k != key && !slices.Contains(window, k) {\n", "k != key && !slices.Contains(window[:0], k) {\n",
  "TestCMP1_GivenInReadsTheWindowAsWellAsTheKey|TestCMP1_ARowWrittenAfterTheStartIsNotABriefingOwed")
