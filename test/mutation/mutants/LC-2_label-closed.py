# LC-2: `rashomon learn label --closed` labels each closed session of the
# project that a lesson's line is in (Slice 2 item 2 of the lane 1 sprint,
# the sweep). The store holds every project's sessions, and a mined lesson
# has one id in two projects that made the same mistake, so the sweep takes
# only the sessions whose lines name this project (learn.OfProject). A
# session still open is left and counted; one whose rows the ledger holds is
# counted and not printed. One break per rule; the kill row is the named
# test's.
C = "cmd/rashomon/learn_closed.go"
N = "cmd/rashomon/learn.go"
G = "internal/learn/given.go"
EACH = "TestLC2_LearnLabelClosedLabelsEachClosedSessionAndLeavesAnOpenOne"
OURS = "TestLC2_LearnLabelClosedLabelsOnlyThisProjectsSessions"
GRAPH = "TestLC2_LearnLabelClosedLabelsAGraphRecordOnceItsSessionIsClosed"
LINES = "TestLC2_OfProjectKeepsTheLinesThatNameTheProject"
UNREAD = "TestLC2_LearnLabelClosedNamesASessionItCouldNotReadAndGoesOn"

# The verb.
m("LC-2 --closed is read as a session id", N,
  "\t\tif rest[0] == \"--closed\" {\n", "\t\tif rest[0] == \"--all-closed\" {\n", EACH)

# Which sessions: this project's, with a lesson's line, closed.
m("LC-2 the sweep takes every project's lines", C,
  "\tmine := learn.OfProject(lines, project)\n", "\tmine := lines\n", OURS)
m("LC-2 a session with no line of this project is labeled", C,
  "\tif len(given) == 0 && len(learn.ShownAt(mine)) == 0 {\n",
  "\tif false && len(given) == 0 && len(learn.ShownAt(mine)) == 0 {\n", OURS)
m("LC-2 a session still open is labeled", C,
  "\tif !pairClosed(run, steps, now) {\n", "\tif false && !pairClosed(run, steps, now) {\n", GRAPH)

# What a session counts as, and whether it is printed.
m("LC-2 a session labeled now is not counted labeled", C,
  "\tcase wrote+pairs > 0:\n", "\tcase wrote+pairs > 1<<30:\n", EACH)
m("LC-2 a graph record's row does not count as labeled", C,
  "\tcase wrote+pairs > 0:\n", "\tcase wrote*0+pairs > 0:\n", GRAPH)
m("LC-2 a session labeled before is printed again", C,
  "\tcase had:\n\t\tc.before++\n\t\treturn nil\n", "\tcase had:\n\t\tc.before++\n", EACH)
m("LC-2 a session labeled before is counted as one with no row", C,
  "\tcase had:\n", "\tcase false && had:\n", EACH)
m("LC-2 a session's pair rows do not say it was labeled", C,
  "\t\tif r.SessionID == session {\n", "\t\tif false && r.SessionID == session {\n", EACH)
m("LC-2 a session's graph labels do not say it was labeled", C,
  "\t\tif l.Labeled(learn.FoldID(g.ID), session) {\n",
  "\t\tif false && l.Labeled(learn.FoldID(g.ID), session) {\n", GRAPH)

# learn.OfProject.
m("LC-2 OfProject keeps a line of another project", G,
  "\t\tif project == \"\" || jsonscan.Top(b, projectKeys(), sp[:]) != nil || spanText(b, sp[0]) != project {\n",
  "\t\tif project == \"\" || jsonscan.Top(b, projectKeys(), sp[:]) != nil {\n", LINES)
m("LC-2 OfProject with no project keeps the lines that name none", G,
  "\t\tif project == \"\" || jsonscan.Top(b, projectKeys(), sp[:]) != nil || spanText(b, sp[0]) != project {\n",
  "\t\tif jsonscan.Top(b, projectKeys(), sp[:]) != nil || spanText(b, sp[0]) != project {\n", LINES)
m("LC-2 OfProject reads the project of no line", G,
  "jsonscan.Top(b, projectKeys(), sp[:]) != nil || spanText(b, sp[0]) != project {",
  "(false && jsonscan.Top(b, projectKeys(), sp[:]) != nil) || spanText(b, sp[0]) != project {", LINES)

# A session the sweep could not read is named, counted, and not the end of
# the sweep.
m("LC-2 a steer log that did not read is passed over unnamed", C,
  "\tlines, _, err := st.ReadSteer(name)\n\tif err != nil {\n", "\tlines, _, err := st.ReadSteer(name)\n\tif false && err != nil {\n", UNREAD)
m("LC-2 a record that did not read is labeled", C,
  "\trun, err := st.ReadRunDir(name)\n\tif err != nil {\n", "\trun, err := st.ReadRunDir(name)\n\tif false && err != nil {\n", UNREAD)
m("LC-2 the sweep does not say how many sessions it could not read", C,
  "\tif c.unread > 0 {\n", "\tif false && c.unread > 0 {\n", UNREAD)
