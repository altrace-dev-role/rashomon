# CRIT-5: --redact keeps no part of a path, the secret screen reads a base64
# value whole and an assignment's value with its key, and a paused store is
# neither written nor spoken for.
D = "internal/report/redact.go"
PATHS = "TestCRIT5_ADottedParentLeavesNoPartOfAPath"
m("CRIT-5 a transcript's path keeps its tail", D, "\t\t\tt.Path = redactPath(t.Path, key)\n",
  "\t\t\tt.Path = redactPath(t.Path, key) + t.Path[strings.LastIndex(t.Path, \".\")+1:]\n", PATHS)
m("CRIT-5 a value with a separator keeps a suffix", D,
  "\tif h == \"\" || len(key) == 0 || strings.ContainsAny(h, `/\\`) {\n", "\tif h == \"\" || len(key) == 0 {\n", PATHS)
m("CRIT-5 a chain keeps its transcript's path", D, "\t\tch.TranscriptPath = redactPath(chain.TranscriptPath, key)\n", "", PATHS)
m("CRIT-5 a spec keeps its path", D, "\t\tsp.Path = redactPath(sp.Path, key)\n", "", PATHS)
m("CRIT-5 a row of what was known keeps its paths", "internal/report/gad.go",
  "\t\t\tk.Paths[i] = redactPath(p, key)\n", "\t\t\tk.Paths[i] = p\n", PATHS)
m("CRIT-5 why keeps the path slot", "internal/report/why.go",
  "\t\t\ts.Value = redactPath(s.Value, key)\n", "\t\t\ts.Value = strings.TrimSpace(s.Value)\n", PATHS)
IMPORTS["CRIT-5 why keeps the path slot"] = ("internal/report/why.go", "\t\"slices\"\n", "\t\"slices\"\n\t\"strings\"\n")

S = "internal/secretshape/redact.go"
KEY = "TestCRIT5_ABase64KeyIsScreenedWhole"
m("CRIT-5 a base64 key is asked about in pieces alone", S, "\treturn slashedKey(tok)\n", "\treturn false && slashedKey(tok)\n", KEY)
m("CRIT-5 a path of names reads as a key", S,
  "len(run) >= entropyMinRun && 2*unwordly(run) >= len(run) && ", "len(run) >= entropyMinRun && ", KEY)
VAL = "TestCRIT5_AnAssignmentsValueGoesWithItsKey"
m("CRIT-5 the value after := is kept", S, "strings.HasPrefix(op, \":=\") || ", "", VAL)
m("CRIT-5 the value after => is kept", S, " || strings.HasPrefix(op, \"=>\") {", " {", VAL)

T = "cmd/rashomon/recap_turn.go"
STOP = "TestCRIT5_APausedStopWritesAndSaysNothing"
m("CRIT-5 a paused Stop is judged", T, "\tif recapPaused(root) {\n", "\tif recapPaused(root) && pending {\n", STOP)
m("CRIT-5 a pause mark that does not read is no pause", T,
  "\treturn paused || err != nil && store.MarkerUnreadable(root)\n", "\treturn paused && err == nil\n", STOP)
m("CRIT-5 an index that did not read is written over", "cmd/rashomon/recap_stop.go",
  "\t\tif path != \"\" && unread == nil {\n", "\t\tif path != \"\" && (unread == nil || true) {\n", "TestCRIT5_AStopLeavesAnIndexItCouldNotRead")
