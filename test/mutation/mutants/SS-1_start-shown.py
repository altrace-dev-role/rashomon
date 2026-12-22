# SS-1: a declaration says whether the hook saw where its line's runner would
# start (start_shown, call schema 12; rulings 129, 130 and 133): the hook
# records a runner kind for the line, and the line has no leading cd or pushd
# step, or each step is read and its directory, folded raw, is one this user
# could enter just before the line ran. On a class test line the key keeps a
# failed exit the runner's own; on a line of any other kind its absence, where
# the write condition held, reads a failed exit as not known unless the
# runner's own words say it failed. Each break removes one rule and names the
# tests that hold it.
#
# Not a break here, an equivalent mutant: dropping startShown's
# len(d.Leading) > maxLeadingCd test. A fold past maxLeadingCd steps is read
# as unread or displaces the runner (shape's leading fold), so the line has
# d.Unread set or no runner kind, and startShown is never asked or returns
# before the test; TestSS3_'s row one step past the bound reads false either
# way.
H = "internal/hook/handle.go"
W = "internal/hook/start_shown.go"
E = "internal/hook/enter_unix.go"
S = "internal/store/record.go"
C = "internal/verify/classify.go"
G = "internal/verify/gates.go"
D = "internal/disclose/disclose.go"
m("SS-1 the hook writes the key without the write condition", H,
  "decl.StartShown = shape.StartShownApplies(decl.Shape.RunnerKind) && startShown(p.CWD, dirs)", "decl.StartShown = startShown(p.CWD, dirs)",
  "TestSS3_")
m("SS-1 an unread fold shows the start", W,
  "\tif d.Unread != \"\" {\n\t\treturn false\n\t}\n", "",
  "TestSS3_")
m("SS-1 a line with no leading step hides the start", W,
  "\tif len(d.Leading) == 0 {\n\t\treturn true\n", "\tif len(d.Leading) == 0 {\n\t\treturn false\n",
  "TestSS3_")
m("SS-1 the fold is cleaned", W,
  "\t\t\tat = at + string(filepath.Separator) + step\n", "\t\t\tat = filepath.Join(at, step)\n",
  "TestSS3_")
m("SS-1 a directory this user cannot search is entered", E,
  "\t\t\treturn err == nil\n", "\t\t\treturn true\n",
  "TestSS3b_")
m("SS-1 a file is entered", E,
  "st.Mode&syscall.S_IFMT != syscall.S_IFDIR", "false",
  "TestSS3_")
m("SS-1 the bit is written false", S,
  "`json:\"start_shown,omitempty\"`", "`json:\"start_shown\"`",
  "TestSS2_")
m("SS-1 the bit is written under another key", S,
  "`json:\"start_shown,omitempty\"`", "`json:\"start_seen,omitempty\"`",
  "TestSS2_")
m("SS-1 the bit lands at another version", S,
  "const StartShownSchemaVersion = 12\n", "const StartShownSchemaVersion = 11\n",
  "TestSS2_|TestSS4_")
m("SS-1 the key keeps no runner's red", C,
  "\tif d.StartShown && !d.LocationUnread && exit != nil {\n\t\treturn true\n\t}\n", "",
  "TestSS4_|TestSS4d_")
m("SS-1 the key is read beside location_unread", C,
  "d.StartShown && !d.LocationUnread && exit != nil", "d.StartShown && exit != nil",
  "TestSS4_|TestBR1_")
m("SS-1 the key is read on a call with no exit code", C,
  "d.StartShown && !d.LocationUnread && exit != nil", "d.StartShown && !d.LocationUnread",
  "TestSS4_|TestBR1_")
m("SS-1 the runner's exit is read from the launch record, not the background end", C,
  "if exitIsRunners(d, e, g.Outcome, g.ExitCode) {", "if exitIsRunners(d, e, e.Outcome, e.ExitCode) {",
  "TestSS4d_")
m("SS-1 a record before 12 hides its start", C,
  "\treturn d.SchemaVersion >= store.StartShownSchemaVersion &&\n", "\treturn true &&\n",
  "TestSS4_")
m("SS-1 the key's absence is read without the write condition", C,
  "shape.StartShownApplies(d.Shape.RunnerKind) && *d.Shape.RunnerKind != shape.RunnerTest", "(d.Shape.RunnerKind == nil || *d.Shape.RunnerKind != shape.RunnerTest)",
  "TestSS4b_")
m("SS-1 a test line hides its start", C,
  "shape.StartShownApplies(d.Shape.RunnerKind) && *d.Shape.RunnerKind != shape.RunnerTest", "shape.StartShownApplies(d.Shape.RunnerKind)",
  "TestSS4_")
m("SS-1 a line with the key hides its start", C,
  "\t\t!d.StartShown && !d.LocationUnread &&\n", "\t\t!d.LocationUnread &&\n",
  "TestSS4_")
m("SS-1 an unread location hides the start", C,
  "\t\t!d.StartShown && !d.LocationUnread &&\n", "\t\t!d.StartShown &&\n",
  "TestSS4_")
m("SS-1 a rewritten line hides its start", C,
  "!d.LocationUnread &&\n\t\t(e.ExecutedDigest == \"\" || e.ExecutedDigest == d.Shape.Digest)\n", "!d.LocationUnread &&\n\t\ttrue\n",
  "TestSS4_")
m("SS-1 newRun writes no start bit", C,
  "\tif startHides(d, e) {\n\t\tg.MaskedByBits.b |= startHiddenBit\n\t}\n", "",
  "TestSS4_")
m("SS-1 the stage reads the start bit", C,
  "m.b &^ (runnersExitBit | startHiddenBit | stoppedBit | emptyDeniedBit)", "m.b &^ (runnersExitBit | stoppedBit | emptyDeniedBit)",
  "TestSS4_|TestSS4c_")
m("SS-1 a hidden start reads as before 12", G,
  "\tcase r.MaskedByBits.startHidden() && !failedByWord(r):\n\t\treturn ResultNoRun\n", "",
  "TestSS4_")
m("SS-1 the runner's own words do not keep the red", G,
  "case r.MaskedByBits.startHidden() && !failedByWord(r):", "case r.MaskedByBits.startHidden():",
  "TestSS4_")
m("SS-1 a failing summary is not the runner's word", G,
  "outSummaryFail || r.Output.Kind == outFailLine ||", "outFailLine ||",
  "TestSS4_")
m("SS-1 a fail line is not the runner's word", G,
  "outSummaryFail || r.Output.Kind == outFailLine ||", "outSummaryFail ||",
  "TestSS4_")
m("SS-1 a printed failing status is not the runner's word", G,
  "outFailLine ||\n\t\tr.FromPrinted && r.Output.Kind == outPrintedFail)\n", "outFailLine)\n",
  "TestSS4_")
m("SS-1 the inventory drops a kind", D,
  "lint, type check or scan line is shown", "lint or scan line is shown",
  "TestSS1_")
