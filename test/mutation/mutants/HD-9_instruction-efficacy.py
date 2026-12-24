# HD-9 (PF-HD9; LRN-26, LRN-27): a load of instructions is recorded with its
# path and digest only where the person agreed to content, and learn efficacy
# says a file was loaded, or was not, only where the record shows it.
E = "internal/learn/efficacy.go"
G = "internal/store/instructions.go"
P = "cmd/rashomon/probe_instructions.go"
LRN26 = "TestLRN26_InstructionsLoadedIsRecordedSilently"
VERDICTS = "TestLRN27_EfficacyVerdictsAndWording"

m("HD-9 a path is kept without consent", G,
  "\tif scope != RecordScopeV5 {\n", "\tif false && scope != RecordScopeV5 {\n", LRN26)
m("HD-9 any event is a load", P,
  "event != eventInstructionsLoaded || ", "false && event != eventInstructionsLoaded || ", LRN26)
m("HD-9 a paused machine records a load", P,
  " || pausedNow() {", " || false && pausedNow() {", LRN26)
m("HD-9 the whole file is hashed", P,
  "io.LimitReader(f, instructionsHashed)", "io.LimitReader(f, 2*instructionsHashed)", LRN26)
m("HD-9 no load recorded and no violation is a verdict", E,
  "\tcase withLoads == 0:\n", "\tcase false && withLoads == 0:\n", VERDICTS)
m("HD-9 a run with no load from the start is read as whole", E,
  "\tif open || !started {\n", "\tif open || false && !started {\n", VERDICTS)
m("HD-9 a withheld path is another file's", E,
  "\t\tif in.FilePath == nil {\n\t\t\topen = true\n", "\t\tif in.FilePath == nil {\n\t\t\topen = open || false\n", VERDICTS)
m("HD-9 a load beside the call is ordered", E,
  "\tcase lazy && gap.Abs() <= lazyLoadGuard:\n", "\tcase false && lazy && gap.Abs() <= lazyLoadGuard:\n", VERDICTS)
m("HD-9 a load on demand for no named agent is the caller's", E,
  "in.AgentID == nil && (lazy || call.AgentID != nil):", "in.AgentID == nil && (false && lazy || call.AgentID != nil):", VERDICTS)
m("HD-9 another subagent's load is the caller's", E,
  "\tcase in.AgentID != nil && (", "\tcase false && in.AgentID != nil && (", VERDICTS)
m("HD-9 the wording judges the file", E,
  "return \"violated with a file that states it loaded\"", "return \"ignored with a file that states it loaded\"",
  "TestLRN27_VocabularyForbidsJudgmentWords")
