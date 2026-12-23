# CAP8: the continuity briefing holds eight quotes under its header, inside the
# byte cap it had at five, with a binding and a template for each line count.
B = "internal/directive/briefing.go"
V = "internal/steer/render/validate.go"
C = "internal/steer/render/continuity.go"
SIX = "TestCSL1_SixInvariantsAndTheOpeningIntentAllRender"
EACH = "TestCSL1_EveryLineCountHasItsTemplate"

m("CAP8 the briefing holds five quotes", B, "const MaxLines = 8\n", "const MaxLines = 5\n", SIX + "|" + EACH)
m("CAP8 the eighth quote is the seventh again", B, "Said8: s[7]}", "Said8: s[6]}", EACH)
m("CAP8 seven quotes lose the seventh's words", B,
  "\t\t\tSaid6: s[5], Said7: s[6]}\n\t}\n", "\t\t\tSaid6: s[5], Said7: s[5]}\n\t}\n", SIX + "|" + EACH)
m("CAP8 a briefing holds a ninth line", V,
  "const maxBriefingLines = 9\n", "const maxBriefingLines = 10\n", "TestSTR12b_LineFeedOnlyBetweenBriefingLines")
m("CAP8 a briefing refuses its eighth line", V,
  "const maxBriefingLines = 9\n", "const maxBriefingLines = 8\n", "TestSTR12b_LineFeedOnlyBetweenBriefingLines|" + EACH)
m("CAP8 seven quotes have no template", C,
  "reflect.TypeOf(ContinuitySaid7Binding{})}: {", "reflect.TypeOf(struct{ ContinuitySaid7Binding }{})}: {", SIX + "|" + EACH)
