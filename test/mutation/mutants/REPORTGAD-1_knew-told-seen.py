# REPORTGAD-1 (two-week sprint, S5, W-M7.3): `rashomon report` reads what the
# project knew, what the agent was told and what was seen beside each other. A
# row here takes out one thing that would lay a break on the agent that is not
# its own, or credit it with restraint nobody saw.
REC, RG, RP = "internal/gad/join/record.go", "cmd/rashomon/report_gad.go", "internal/report/gad.go"
m("REPORTGAD-1 a write that failed is a write", REC,
  "\t\t\tif landed {\n\t\t\t\tout = append(out, file{p, gad.Wrote})\n\t\t\t}\n", "\t\t\tout = append(out, file{p, gad.Wrote})\n",
  "TestRecord_ActsTouchTheRowsTheyAreAbout")
m("REPORTGAD-1 a line's own write targets are not writes", REC,
  "for _, p := range d.WrittenPaths {", "for _, p := range d.WrittenPaths[:0] {",
  "TestRecord_ActsTouchTheRowsTheyAreAbout")
m("REPORTGAD-1 a forbidden command leaves no act", REC,
  "for _, seq := range v.Seqs {", "for _, seq := range v.Seqs[:0] {",
  "TestRecord_ActsTouchTheRowsTheyAreAbout")
m("REPORTGAD-1 a call that names less than it did leaves the list whole", REC,
  "s.Short = s.Short || unnamed(d)", "_ = unnamed(d)",
  "TestRecord_ACallThatNamesLessThanItDidMakesTheListShort")
m("REPORTGAD-1 a file outside the root was not touched", REC,
  "\t\t\t\ts.Short = true\n", "",
  "TestRecord_ACallThatNamesLessThanItDidMakesTheListShort")
m("REPORTGAD-1 a rule not judged was kept", REC,
  "s.Short = s.Short || v.Verdict != verify.NoRecordedViolation && v.Verdict != verify.Violation\n", "\n",
  "TestRecord_ACallThatNamesLessThanItDidMakesTheListShort")
m("REPORTGAD-1 a compaction with no time is before every break", REC,
  "if !c.At.IsZero() {", "if true || c.At.IsZero() {",
  "TestRecord_ACompactionIsPlacedByItsTime")
m("REPORTGAD-1 the agent still had what a compaction cut", RG,
  "Losses: s.Losses, ", "",
  "TestREPORTGAD_AContradictionIsReadWithWhatTheAgentHadBeenTold")
m("REPORTGAD-1 nothing to judge reads as nothing broken", RP,
  "if r.Observations == 0 {", "if false && r.Observations == 0 {",
  "TestREPORTGAD_NothingToJudgeIsSaid")
m("REPORTGAD-1 --redact keeps a rule's words", RP,
  "word(k.Source), word(k.Claim)", "word(k.Source), k.Claim",
  "TestRedact_EveryDeclaredHostFieldIsDigested")
# The text names a learned gate by its family (labelGAD): the two hashes of
# its key depend on where the project sits, and a text that printed them
# differed between two replays of one session. Each row leaves the hashes in
# one place the text prints them, takes a rule's own words for a key, or
# labels the report the JSON is made from.
LB = "TestGADText_ALearnedGateIsNamedByItsFamily"
m("REPORTGAD-1 the text prints a learned gate's hashes", RP,
  "_ = labelGAD(r).Text(&t)", "_ = r.Text(&t)", LB)
m("REPORTGAD-1 a group is named by a learned gate's whole key", RP,
  "\t\tg.Key = row(g.Key)\n", "", LB)
m("REPORTGAD-1 a learned gate's claim keeps its hashes", RP,
  "k.ID, k.Claim = row(k.ID), gateLabel(k.Claim)", "k.ID = row(k.ID)", LB)
m("REPORTGAD-1 a row given is named by a learned gate's whole key", RP,
  "k.ID, k.Claim = row(k.ID), gateLabel(k.Claim)", "k.Claim = gateLabel(k.Claim)", LB)
m("REPORTGAD-1 what was seen of a learned gate keeps its hashes", RP,
  "f.D[i].Subject = gateLabel(f.D[i].Subject)", "_ = gateLabel(f.D[i].Subject)", LB)
m("REPORTGAD-1 a rule's own words are cut like a gate's key", RP,
  "\t\tif k.Kind == \"gate\" {", "\t\tif true || k.Kind == \"gate\" {", LB)
m("REPORTGAD-1 what a rule was seen on is cut like a gate's key", RP,
  "if f.D[i].Kind == gad.ObsGate {", "if true || f.D[i].Kind == gad.ObsGate {", LB)
m("REPORTGAD-1 labelling the text cuts the keys of the report the JSON is made from", RP,
  "\t\t\tf.D = slices.Clone(f.D)\n", "", LB)

