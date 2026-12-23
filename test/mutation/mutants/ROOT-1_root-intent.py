# ROOT-1: a briefing says what the person first asked for (LEARNING.md
# section 13; Slice 1 of the lane 1 sprint). The intent is the opening of
# the first typed line on the live chain (intentOf, opening), a Reading
# holds it only where the walk reached a root (ReadAt), Quotable puts it
# before the directives, and the briefing says it last, never drops it to
# fit, counts it withheld where the line law refuses it, and gives a
# directive typed in its words no line of its own (intentBefore,
# withIntent, intentLast). One break per rule; the kill row is the named
# test's.
I = "internal/directive/intent.go"
B = "internal/directive/briefing.go"
T = "internal/directive/typed.go"
C = "cmd/rashomon/continuity.go"
FIRST = "TestROOT1_TheIntentIsTheOpeningOfTheFirstTypedLine"
QUOTABLE = "TestROOT1_QuotableIsTheIntentThenTheDirectives"
LAST = "TestROOT1_TheBriefingSaysTheIntentLastAndNeverDropsIt"
COMPACT = "TestROOT1_ACompactStartSaysWhatThePersonFirstAskedFor"
RESUME = "TestROOT1_AResumePromptSaysWhatThePersonFirstAskedFor"

# Which line, and which of its words.
m("ROOT-1 the intent is the last typed line", I,
  "\t\tif t.Line < first.Line {\n", "\t\tif t.Line > first.Line {\n", FIRST)
m("ROOT-1 a first line with no clause is an intent with no words", I,
  "\tif said == \"\" {\n\t\treturn Directive{}, false\n\t}\n\treturn Directive{Kind: KindIntent,",
  "\tif false && said == \"\" {\n\t\treturn Directive{}, false\n\t}\n\treturn Directive{Kind: KindIntent,", FIRST)
m("ROOT-1 the opening is the first sentence alone", I,
  "\t\tfor _, c := range cs[1:] {\n", "\t\tfor _, c := range cs[:0] {\n", FIRST)
m("ROOT-1 the opening runs past a sentence the line law refuses", I,
  "\t\t\tif !keepsLineLaw(run) {\n", "\t\t\tif false && !keepsLineLaw(run) {\n", FIRST)
m("ROOT-1 a first sentence the line law refuses is no intent", I,
  "\t\tif at < 0 || !keepsLineLaw(said) {\n\t\t\treturn said\n", "\t\tif at < 0 || !keepsLineLaw(said) {\n\t\t\treturn \"\"\n", FIRST)
m("ROOT-1 a chain that ends before a root names an intent", T,
  "\tif c.End == EndRoot {\n\t\tr.Intent, _ = intentOf(ts)\n", "\tif c.End == EndRoot || true {\n\t\tr.Intent, _ = intentOf(ts)\n", FIRST)

# Quotable.
m("ROOT-1 Quotable leaves the intent out", I,
  "\treturn append([]Directive{r.Intent}, r.Directives...)\n", "\treturn r.Directives\n", QUOTABLE)
m("ROOT-1 Quotable puts the intent last", I,
  "\treturn append([]Directive{r.Intent}, r.Directives...)\n",
  "\treturn append(r.Directives[:len(r.Directives):len(r.Directives)], r.Intent)\n", QUOTABLE)
m("ROOT-1 Quotable adds an intent that was not found", I,
  "\tif r.Intent.Said == \"\" {\n", "\tif false && r.Intent.Said == \"\" {\n", QUOTABLE)

# The briefing.
m("ROOT-1 an intent stated after the compaction is said", I,
  "\t\tif d.Line > 0 && d.Line < line {\n", "\t\tif d.Line > 0 {\n", LAST)
m("ROOT-1 a directive typed in the intent's words has a line of its own", I,
  "\t\theld := intent.Said != \"\" && d.Line == intent.Line && strings.Contains(intent.Said, d.Said)\n",
  "\t\theld := false && intent.Said != \"\" && d.Line == intent.Line && strings.Contains(intent.Said, d.Said)\n", LAST)
m("ROOT-1 the intent's words typed on a later line have no line of their own", I,
  "\t\theld := intent.Said != \"\" && d.Line == intent.Line && strings.Contains(",
  "\t\theld := intent.Said != \"\" && strings.Contains(", LAST)
m("ROOT-1 the intent is quoted as a directive too", I,
  "\t\tif d.Kind != KindIntent && !held {\n", "\t\tif !held {\n", LAST)
m("ROOT-1 an intent the line law refuses is quoted", I,
  "\tcase !keepsLineLaw(intent.Said):\n", "\tcase false && !keepsLineLaw(intent.Said):\n", LAST)
m("ROOT-1 an intent the line law refuses is not counted withheld", I,
  "\t\treturn qs, withheld + 1\n", "\t\treturn qs, withheld\n", LAST)
m("ROOT-1 the line law lets every quote through", I,
  "func keepsLineLaw(w string) bool { return slot.NewSaid(w, \"\").Validate() == nil }",
  "func keepsLineLaw(w string) bool { return slot.NewSaid(w, \"\").Validate() == nil || true }", LAST)
m("ROOT-1 the intent is the first line dropped to fit", I,
  "\treturn append([]quote{{said: intent.Said, intent: true}}, qs...), withheld\n",
  "\treturn append(qs, quote{said: intent.Said, intent: true}), withheld\n", LAST)
m("ROOT-1 the briefing says the intent first", B,
  "\tfor i, q := range intentLast(qs) {\n", "\tfor i, q := range qs {\n", LAST)
m("ROOT-1 the briefing's quotes hold no intent", B,
  "\treturn withIntent(qs, withheld, intent)\n", "\treturn withIntent(qs, withheld, Directive{Line: intent.Line})\n", LAST)

# The two entries that brief.
m("ROOT-1 a compact start briefs the directives alone", C,
  "\tds := rd.Quotable()\n\tif rd.Cut.UUID == \"\" || len(ds) == 0 {\n",
  "\tds := rd.Directives\n\tif rd.Cut.UUID == \"\" || len(ds) == 0 {\n", COMPACT)
m("ROOT-1 a resume prompt briefs the directives alone", C,
  "\tds := rd.Quotable()\n\tif err != nil || !rd.Found || len(ds) == 0 {\n",
  "\tds := rd.Directives\n\tif err != nil || !rd.Found || len(ds) == 0 {\n", RESUME)
