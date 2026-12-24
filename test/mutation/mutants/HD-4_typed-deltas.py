# HD-4 (PF-HD4, PF-HD17): what resolved a mistake is typed as one of a closed
# list of deltas or refusals (internal/episode/delta.go), a refused one holds
# no value and makes no lesson (LRN-4), a narrower test run is no fix (LRN-5),
# a value passes the slot check (LRN-18), and a shared cache's path is never
# suggested (LRN-35).
E = "internal/episode/delta.go"
L = "internal/learn/delta.go"
BARRED = "r.Delta != nil && !r.Delta.Learnable() && g.barred[sig] == nil {"
LRN4 = "TestLRN4_RefusedDeltasNeverBecomeFacts"

m("HD-4 a refused delta keeps its value", E,
  "\tif d.Refusal != \"\" {\n\t\td.Value = \"\"\n", "\tif d.Refusal != \"\" {\n", LRN4)
m("HD-4 a refused delta is a candidate", L,
  BARRED, "r.Delta != nil && r.Delta.Refusal == \"\" && !r.Delta.Learnable() && g.barred[sig] == nil {", LRN4)
m("HD-4 a kind that is never learned is a candidate", L,
  BARRED, "r.Delta != nil && r.Delta.Refusal != \"\" && !r.Delta.Learnable() && g.barred[sig] == nil {", LRN4)
m("HD-4 a line no mark says was typed is the person", E,
  "\t\t// A line no mark says the person typed is no evidence of them (LRN-4).\n\t\treturn Delta{Refusal: RefusalUnclassified}\n",
  "\t\treturn Delta{Kind: DeltaNeedsHuman}\n", LRN4)
m("HD-4 a narrower test run is a fix", E,
  "test && narrows(c)", "false && test && narrows(c)", "TestLRN5_FailingTestThenNarrowerRunIsNotLearned")
m("HD-4 a shared cache's path is suggested", L,
  "\treturn strings.EqualFold(strings.TrimSpace(varName), \"GOMODCACHE\")\n",
  "\treturn false && strings.EqualFold(strings.TrimSpace(varName), \"GOMODCACHE\")\n",
  "TestLRN35_SharedCachePathIsNeverSuggested")
m("HD-4 a digest passes as a runner", E,
  "\tdigests := kind == DeltaCwdRel || kind == DeltaEnvPath\n",
  "\tdigests := true || kind == DeltaCwdRel || kind == DeltaEnvPath\n", "TestLRN18_SlotsRejectSecretsAndTags")
m("HD-4 a script's interpreter is a fact", E,
  "\t\tif h.generic(c.words) {\n", "\t\tif false && h.generic(c.words) {\n", LRN4)
