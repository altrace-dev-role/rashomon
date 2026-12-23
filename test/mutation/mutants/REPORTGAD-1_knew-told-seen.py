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
