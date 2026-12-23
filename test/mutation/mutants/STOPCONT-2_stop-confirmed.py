# STOPCONT-2 (S17): the Stop that ends a turn a Stop continued says which
# check has passed since, and says it on no other turn. The seq the first Stop
# stood at is recap.json's, the line internal/recap's, and the reading
# cmd/rashomon's; each row drops one condition.
L = "internal/recap/confirmed.go"
E = "internal/recap/endline.go"
R = "internal/recap/state.go"
C = "cmd/rashomon/stop_continue.go"
T = "cmd/rashomon/recap_turn.go"
LINE = "TestStopConfirmed_TheLine"
SEQ = "TestStopConfirmed_TheContinuedStopsSeqIsTheTurns"
PASS = "TestStopConfirmed_ThePassAfterTheContinueIsNamed"
ONLY = "TestStopConfirmed_OnlyATurnThisBinaryContinued"

# The line.
m("STOPCONT-2 a turn no Stop continued is confirmed", L, "at == 0 || v.Summary.Row", "v.Summary.Row", LINE)
m("STOPCONT-2 a turn with findings is confirmed", L, "v.Summary.Row != verify.RowVerified || ", "", LINE)
m("STOPCONT-2 a pass that ran less than the failure is confirmed", L, " || v.Summary.Narrowed != nil", "", LINE)
m("STOPCONT-2 a pass from before the continue is confirmed", L, " && r.Seq > at &&", " && r.Seq > 0 &&", LINE)
m("STOPCONT-2 a run with other arguments is confirmed", L, " && !r.OtherArgs", "", LINE)
m("STOPCONT-2 the earliest pass is named", L, "r.Seq > last.LastGreen.Seq", "r.Seq < last.LastGreen.Seq", LINE)
m("STOPCONT-2 a long name passes the margin", L, "if columns(s) > lineColumns {", "if false {", LINE)
m("STOPCONT-2 the end line drops the confirmation", E, " + p.StateOwed + p.Confirmed)", " + p.StateOwed)", LINE)

# The seq.
m("STOPCONT-2 another prompt's mark answers", L, "err != nil || s.Continued[sessionID] != promptID", "err != nil", SEQ)
m("STOPCONT-2 the seq outlives its mark", R, "\t\tdelete(s.ContinuedAt, sessionID)\n", "",
  "TestStopContinue_TheSecondStopOfAContinuedTurnMaySpeak")
m("STOPCONT-2 the continue keeps no seq", R, "DoneMarks{Continued: true, At: at}", "DoneMarks{Continued: true}", SEQ)

# The wiring.
m("STOPCONT-2 the continue keeps the seq of no Stop", T, "now, stop.view.Snap.Point.Seq, stop.owed", "now, 0, stop.owed", PASS)
m("STOPCONT-2 the end line is not told of the continue", T,
  "\tstop.continuedAt = stop.continuedSince(root, payload, d.PromptID)\n", "", PASS)
m("STOPCONT-2 a Stop the payload does not mark is confirmed", C, "!s.stops || !p.StopHookActive || s.view", "!s.stops || s.view", ONLY)
