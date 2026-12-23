# SG-1 subtask-gate before a push or a pull request command: the guard every
# other PreToolUse stops at, which command is one of the two, the failure or
# the gate the note names, and that nothing prints where no note may go.
C = "cmd/rashomon/pretool_steer.go"
V = "internal/verify/retry.go"
O = "internal/verify/opengate.go"
T = "internal/steer/render/render_subtask.go"
D = "internal/steer/decide.go"

m("SG-1 a line that recovered is still failing", V,
  "\t\tif last.passed || answers(last.class) || slices.ContainsFunc(runs[at+1:], last.same) {\n",
  "\t\tif last.passed || answers(last.class) {\n", "TestSG1_UnrecoveredIsEachLineStillFailing")
m("SG-1 a grep that matched nothing is failed work", V,
  "last.passed || answers(last.class) ||", "last.passed ||", "TestSG1_UnrecoveredIsEachLineStillFailing")
m("SG-1 an advisory gate is open", O,
  "if !g.Required || g.State != state ||", "if g.State != state ||", "TestSG1b_OpenGateIsTheWorstRequiredGate")
m("SG-1 an incomplete record's gate is judged", O,
  "\tif v.Snap.Recording != Complete {\n", "\tif false && v.Snap.Recording != Complete {\n",
  "TestSG1b_OpenGateIsTheWorstRequiredGate")
m("SG-1 a gate with no edit is open after the last edit", O,
  "g.State != state || state != Red && g.LastWrite == nil {", "g.State != state {",
  "TestSG1b_OpenGateIsTheWorstRequiredGate")
m("SG-1 a red gate comes last", O,
  "[...]State{Red, Stale, Absent}", "[...]State{Absent, Stale, Red}", "TestSG1b_OpenGateIsTheWorstRequiredGate")
m("SG-1 a pull request note says push", T,
  "before this pull request command, \"", "before this push command, \"", "TestSG1d_SubtaskTextsWhole")
m("SG-1 every tool's input is scanned", C,
  "\tif payload == nil || string(payload.Value(hookio.ToolName)) != `\"Bash\"` {\n", "\tif payload == nil {\n",
  "TestSG1e_AnyOtherCallCostsOneScan")
m("SG-1 every Bash call is read", C,
  "\tif captureErr != nil || !mayHandOff(payload) {\n", "\tif captureErr != nil {\n", "TestSG1e_AnyOtherCallCostsOneScan")
m("SG-1 a dry run is a push", C,
  "args[0] == \"push\" && !holdsAny(args[1:], \"--dry-run\", \"-n\") {", "args[0] == \"push\" {",
  "TestSG1f_TheKindIsTheCommandsOwn")
m("SG-1 a draft is a pull request", C,
  "\t\t\t\t!holdsAny(args[2:], \"--draft\", \"-d\", \"--draft=true\", \"--dry-run\") {\n",
  "\t\t\t\t!holdsAny(args[2:], \"--dry-run\") {\n", "TestSG1f_TheKindIsTheCommandsOwn")
m("SG-1 an option's value is the subcommand", C,
  "\t\tif slices.Contains(valued, args[0]) && len(args) > 1 {\n",
  "\t\tif false && slices.Contains(valued, args[0]) && len(args) > 1 {\n", "TestSG1f_TheKindIsTheCommandsOwn")
m("SG-1 the failure's script is not read", C,
  "\tif hook.PromptRecordScope(st) == store.RecordScopeV5 {\n",
  "\tif false && hook.PromptRecordScope(st) == store.RecordScopeV5 {\n", "TestSG1g_APushOverAFailureIsToldOnce")
m("SG-1 the note is made and not printed", C,
  "h, st, id, time.Now()); len(b) > 0 {", "h, st, id, time.Now()); len(b) > 0 && false {",
  "TestSG1g_APushOverAFailureIsToldOnce")
m("SG-1 no gate is read before a push", C,
  "\t\tf, ok = openGate(run, sp, st, h, kind, now)\n",
  "\t\tif false {\n\t\t\tf, ok = openGate(run, sp, st, h, kind, now)\n\t\t}\n", "TestSG1h_AGateNotGreenIsToldBeforeAPush")
m("SG-1 a handoff note is held back by the window", D,
  "\t\tcase handoffBoundary(p.f):\n", "\t\tcase false && handoffBoundary(p.f):\n",
  "TestSG1i_HandoffBoundaryDeliversPastWindowCap")
