# B6: SessionWindow closed the window at the first end record, so a session
# resumed under the same id after it lost the resumed run's sandbox events and
# printed no open-window caveat, and a start/end/start/end run counted the gap
# between its two runs -- another session's traffic on a shared trail -- as
# its own. The window is now built from start-to-end stretches, and the gaps
# between them are filtered out of the trail.
m("B6 an event inside a window's gap is counted as the session's", "internal/nono/nono.go",
  "\t\tif at.After(g.Start) && at.Before(g.End) {",
  "\t\tif false && at.After(g.Start) && at.Before(g.End) {",
  "TestRead_AnEventInsideAGapIsInherited|TestNono_TheGapBetweenTwoRunsIsNotTheSessions")
m("B6 an event at a stretch's own end is counted as the gap's", "internal/nono/nono.go",
  "\t\tif at.After(g.Start) && at.Before(g.End) {",
  "\t\tif !at.Before(g.Start) && !at.After(g.End) {",
  "TestRead_AnEventInsideAGapIsInherited|TestNono_TheGapBetweenTwoRunsIsNotTheSessions")
m("B6 a start after an end does not reopen the window", "internal/report/report.go",
  "\t\t\tif !open {\n\t\t\t\tfrom, open = at, true",
  "\t\t\tif !open && len(stretches) == 0 {\n\t\t\t\tfrom, open = at, true",
  "TestSessionWindow_IsBuiltFromStartToEndStretches|TestNono_AResumedSessionWithNoLaterEndKeepsItsWindowOpen")
m("B6 a second start before any end restarts the stretch", "internal/report/report.go",
  "\t\t\tif !open {\n\t\t\t\tfrom, open = at, true",
  "\t\t\tif true {\n\t\t\t\tfrom, open = at, true",
  "TestSessionWindow_IsBuiltFromStartToEndStretches")
m("B6 a last start with no end does not leave the window open", "internal/report/report.go",
  "\tcase open:\n\t\tstretches = append(stretches, nono.Window{Start: from})",
  "\tcase false:\n\t\tstretches = append(stretches, nono.Window{Start: from})",
  "TestSessionWindow_IsBuiltFromStartToEndStretches|TestNono_AResumedSessionWithNoLaterEndKeepsItsWindowOpen")
m("B6 the gaps between stretches are not recorded", "internal/report/report.go",
  "gap.Start.Before(gap.End) {",
  "gap.Start.Before(gap.End) && false {",
  "TestSessionWindow_IsBuiltFromStartToEndStretches|TestNono_TheGapBetweenTwoRunsIsNotTheSessions")
m("B6 coverage records are read in file order, not time order", "internal/report/report.go",
  "cmp.Compare(a.RecordedAtMS, b.RecordedAtMS)",
  "cmp.Compare(0, 0)",
  "TestSessionWindow_IsBuiltFromStartToEndStretches")
m("B6 an end with no open stretch is dropped", "internal/report/report.go",
  "\t\t\t\tstretches[len(stretches)-1].End = at\n",
  "\t\t\t\t_ = at\n",
  "TestSessionWindow_IsBuiltFromStartToEndStretches")
m("B6 an end with no start before it is not anchored on the earliest record", "internal/report/report.go",
  "\t\t\t\tstretches = append(stretches, nono.Window{Start: first, End: at})\n",
  "\t\t\t\t_ = first\n",
  "TestSessionWindow_IsBuiltFromStartToEndStretches")
