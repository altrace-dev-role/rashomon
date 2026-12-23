# DRIFT-1: the session's objective-drift counter (PLAN.md AD18; Slice 2
# item 4 of the lane 1 sprint). session.DriftOf counts where a session wrote
# against the places its prompts' graph briefs named: each act inside,
# outside, unjudged (before any place) or withheld, and the run of outside
# acts in a row, which an inside write, a new prompt and a plan_check record
# end. Only the prompt's brief names a place. One break per rule; the kill
# row is the named test's.
D = "internal/graph/session/drift.go"
RUN = "TestDRIFT1_ARunIsActsInARowThatWriteOnlyOutsideTheNamedPlaces"
ENDS = "TestDRIFT1_APromptOrAPlanEndsTheRun"
APART = "TestDRIFT1_AWriteTheRecordCannotPlaceIsCountedApart"
REAL = "TestDRIFT1_RecordedSessionsCountEveryWriteOnce"

# The order of the events.
m("DRIFT-1 the events are read in the order given", D,
  "\tfor _, ev := range sortedCopy(evs) {\n", "\tfor _, ev := range evs {\n", RUN)

# What ends a run.
m("DRIFT-1 a new prompt does not end the run", D,
  "\t\tw.d.Prompts++\n\t\tw.d.Run, w.d.RunSince = 0, 0\n", "\t\tw.d.Prompts++\n", ENDS)
m("DRIFT-1 every line of a prompt is a new prompt", D,
  "\tif ev.PromptID != \"\" && !w.prompts[ev.PromptID] {\n", "\tif ev.PromptID != \"\" {\n", ENDS)
m("DRIFT-1 a plan that landed does not end the run", D,
  "\t\tw.d.Plans++\n\t\tw.d.Run, w.d.RunSince = 0, 0\n", "\t\tw.d.Plans++\n", ENDS)
m("DRIFT-1 an inside write does not end the run", D,
  "\t\tw.d.Inside++\n\t\tw.d.Run, w.d.RunSince = 0, 0\n", "\t\tw.d.Inside++\n", RUN)

# Which lines name a place.
m("DRIFT-1 the brief's key is not the writer's", D,
  "const promptBriefKey = \"graph\"\n", "const promptBriefKey = \"graphx\"\n", REAL)
m("DRIFT-1 any keyed line names places", D,
  "\tif ev.Key == promptBriefKey {\n", "\tif ev.Key != \"\" {\n", ENDS)
m("DRIFT-1 a unit a brief opens is no place", D,
  "if (r.Pred == steer.PredOpenedUnit || r.Pred == steer.PredEditedOrVerified) &&",
  "if (r.Pred == steer.PredEditedOrVerified) &&", RUN)
m("DRIFT-1 a file a brief names to edit or verify is no place", D,
  "if (r.Pred == steer.PredOpenedUnit || r.Pred == steer.PredEditedOrVerified) &&",
  "if (r.Pred == steer.PredOpenedUnit) &&", RUN)
m("DRIFT-1 any predicate of the brief names a place", D,
  "if (r.Pred == steer.PredOpenedUnit || r.Pred == steer.PredEditedOrVerified) &&",
  "if (r.Pred == steer.PredOpenedUnit || r.Pred == steer.PredEditedOrVerified || r.Pred != \"\") &&", ENDS)
m("DRIFT-1 a place named twice is two places", D,
  " && !slices.Contains(w.places, r.Arg) {\n", " && r.Arg != \"\\x00\" {\n", ENDS)

# What an act is, and the count it is in.
m("DRIFT-1 an execution's writes are acts", D,
  "\tif ev.Type != store.TypeDeclaration || len(ev.Wrote) == 0",
  "\tif false && ev.Type != store.TypeDeclaration || len(ev.Wrote) == 0", APART)
m("DRIFT-1 a write outside the project is no act", D,
  "len(ev.Wrote) == 0 && !ev.WroteWithheld && !ev.WroteOutside {\n",
  "len(ev.Wrote) == 0 && !ev.WroteWithheld {\n", APART)
m("DRIFT-1 a withheld write that names no path is no act", D,
  "len(ev.Wrote) == 0 && !ev.WroteWithheld && !ev.WroteOutside {\n",
  "len(ev.Wrote) == 0 && !ev.WroteOutside {\n", APART)
m("DRIFT-1 a withheld write is judged", D,
  "\tcase ev.WroteWithheld:\n", "\tcase false && ev.WroteWithheld:\n", APART)
m("DRIFT-1 a write before any place is named is outside", D,
  "\tcase len(w.places) == 0:\n", "\tcase false && len(w.places) == 0:\n", APART)

# The run and the longest.
m("DRIFT-1 a run's first seq is its last act's", D,
  "\t\tif w.d.Run++; w.d.Run == 1 {\n", "\t\tif w.d.Run++; w.d.Run >= 1 {\n", RUN)
m("DRIFT-1 the longest run stays at the first", D,
  "\t\tif w.d.Run > w.d.Longest {\n", "\t\tif w.d.Run > w.d.Longest && w.d.Longest == 0 {\n", RUN)
m("DRIFT-1 of two runs of one length the last is the longest", D,
  "\t\tif w.d.Run > w.d.Longest {\n", "\t\tif w.d.Run >= w.d.Longest {\n", RUN)

# Under a place.
m("DRIFT-1 the root unit holds the whole tree", D,
  "\t\t\treturn !strings.Contains(p, \"/\")\n", "\t\t\treturn true\n", RUN)
m("DRIFT-1 a place holds every path its name starts", D,
  "\t\treturn p == a || strings.HasPrefix(p, a+\"/\")\n", "\t\treturn p == a || strings.HasPrefix(p, a)\n", RUN)
m("DRIFT-1 a place does not hold the path that is its name", D,
  "\t\treturn p == a || strings.HasPrefix(p, a+\"/\")\n", "\t\treturn strings.HasPrefix(p, a+\"/\")\n", RUN)
