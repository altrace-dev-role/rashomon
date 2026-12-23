# CSL-2: a goal and six standing rules survive every compaction. The briefing
# holds eight lines, in the briefing's own count, the renderer's check and the
# mirror's; a preflight keeps its six.
R = "internal/directive/briefing.go"
V = "internal/steer/render/validate.go"
N = "internal/steer/render/render.go"

m("CSL-2 the briefing holds five lines", R,
  "const MaxLines = 8", "const MaxLines = 5", "TestCSL2_")
m("CSL-2 the briefing holds seven lines", R,
  "const MaxLines = 8", "const MaxLines = 7", "TestCSL2_")
m("CSL-2 the continuity check holds a preflight's lines", V,
  "maxContinuityLines = 9", "maxContinuityLines = 6", "TestCSL2_")
m("CSL-2 the continuity check holds a tenth line", V,
  "maxContinuityLines = 9", "maxContinuityLines = 10", "TestCSL2_")
m("CSL-2 a preflight may hold the briefing's lines", V,
  "return validateLines(s, maxBriefingLines)", "return validateLines(s, maxContinuityLines)", "TestCSL2_")
m("CSL-2 the renderer holds a briefing to a preflight's lines", N,
  "\t\tcheck = ValidateContinuity\n", "\t\tcheck = ValidateBriefing\n", "TestCSL2_")
