# WR-2 (issue 383, ask 4): a Stop whose tests may have run in a script no
# gate reads says how to declare that script as a gate, and says it on no
# turn that launched none and in no project whose spec declares a gate.
L = "internal/verify/lastlaunch.go"
V = "internal/verify/stop.go"
W = "internal/recap/wrapped.go"
E = "internal/recap/endline.go"
D = "internal/recap/done.go"
R = "internal/recap/value.go"
LAST = "TestWR2_TheLastLaunchAfterTheLastEdit"
LINES = "TestWR2_TheDeclareLines"

m("WR-2 a script before the last edit is named", L, "c.Seq > edited && ", "c.Seq > edited-edited && ", LAST)
m("WR-2 a document's edit takes the script back", L, "w.Seq <= at && Relevant(w.Class)", "w.Seq <= at", LAST)
m("WR-2 a script past the point is named", L, "s <= at && c.Seq", "s >= 0 && c.Seq", LAST)
m("WR-2 a program that launches nothing is named", L, " && unreadCandidate(c)", "", LAST)
m("WR-2 the no-gate row names no script", V, "v.Launched = lastLaunch(", "_ = lastLaunch(", LAST)
m("WR-2 a script is named beside a gate that stands", V,
  "snap.Recording == Complete && (v.Summary.Row == RowNoGate || v.Done != nil && v.Done.Summary.Row == RowNoGate)",
  "snap.Recording == Complete", LAST)
m("WR-2 the lines print under an untrusted spec", W, "len(v.Untrusted) > 0 || len(v.Unbound) > 0 || slices", "len(v.Unbound) > 0 || slices", LINES)
m("WR-2 the lines print under an edited spec", W, "len(v.Untrusted) > 0 || len(v.Unbound) > 0 || slices", "len(v.Untrusted) > 0 || slices", LINES)
m("WR-2 the lines print beside a declared gate", W, "return strings.HasPrefix(g.Gate, specPrefix)", "return false && strings.HasPrefix(g.Gate, specPrefix)", LINES)
m("WR-2 the lines name call 0", W, "if v.Launched > 0 {", "if v.Launched >= 0 {", LINES)
m("WR-2 a printed status still asks for a gate", W, "g != nil && wrap(g) == verify.WrapUnread && !printedStatus(g.LastRun)", "g != nil && wrap(g) == verify.WrapUnread", LINES)
m("WR-2 a bound run still asks for a gate", W, "g != nil && wrap(g) == verify.WrapUnread && ", "g != nil && ", LINES)
m("WR-2 a pending gate's line has no lines", W, "\tif pendingLine(v) {\n\t\tv = *v.PendingView\n\t}\n\tif len(v.Untrusted)", "\tif len(v.Untrusted)", LINES)
m("WR-2 the value line drops the lines", R, "untrustedLine(v) + declareLines(v)", "untrustedLine(v)", LINES)
m("WR-2 the done flag drops the lines", D, " + declareLines(v)", "", LINES)
m("WR-2 the end line's flag drops the lines", E, "ignoredLine(dv), declareLines(dv), ", 'ignoredLine(dv), "", ', LINES)
m("WR-2 the end line's state drops the lines", E, "p.Declare, p.Confirmed = declareLines(v), ", 'p.Declare, p.Confirmed = "", ', LINES)
