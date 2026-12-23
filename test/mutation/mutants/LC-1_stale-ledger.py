# LC-1: a ledger that changed on disk since a command read it is not written
# over (Slice 2 item 2 of the lane 1 sprint, part 1). Each ledger keeps a
# stamp of the state it read or last wrote (stamp, note). Save compares it
# with the disk and refuses with ErrStale: an approval or a withdrawal is of
# the text a person was shown. A label append first takes the state on disk
# (current), so a withdrawal saved in another terminal is kept; it refuses
# where it holds an unsaved change of its own, and where the disk does not
# check against its manifest, since its save would sign a write this package
# did not make. One break per rule; the kill row is the named test's.
L = "internal/learn/ledger.go"
S = "internal/learn/stale.go"
A = "internal/learn/labelappend.go"
KEEPS = "TestLC1_ALabelKeepsAWithdrawalSavedSinceItsLedgerWasRead"
SAVE = "TestLC1_ASaveOverALedgerChangedSinceItWasReadWritesNothing"
UNSAVED = "TestLC1_AnAppendOverAChangedLedgerDropsNoUnsavedChange"
FORGED = "TestLC1_AnAppendDoesNotSignAWriteItDidNotMake"
HELD = "TestLC1_AnAppendSavesWhatItsLedgerHoldsUnsaved"
MANIFEST = "TestLC1_ASaveDoesNotSignOverAManifestItDidNotWrite"

# Save: compare, then write.
m("LC-1 Save writes over a ledger that changed since it was read", L,
  "\tif stamp(files, sum) != l.seen {\n", "\tif false && stamp(files, sum) != l.seen {\n", SAVE)
m("LC-1 a write does not note the state it wrote", L,
  "\tl.note(files, []byte(sum))\n\treturn nil\n", "\treturn nil\n", SAVE)

# The stamp: the three files and the manifest.
m("LC-1 the stamp is the manifest alone", S,
  "\treturn sign(nil, files) + \" \" + string(sum)\n", "\treturn string(sum)\n", FORGED)
m("LC-1 the stamp leaves the manifest out", S,
  "\treturn sign(nil, files) + \" \" + string(sum)\n", "\treturn sign(nil, files)\n", MANIFEST)

# A label append takes the state on disk first.
m("LC-1 AppendLabel saves the lessons as it first read them", L,
  "\tif err := l.current(); err != nil {\n\t\treturn err\n\t}\n\tif l.index(lb.LessonID) < 0",
  "\tif l.index(lb.LessonID) < 0", KEEPS)
m("LC-1 AppendLabelV3 saves the lessons as it first read them", A,
  "\tif err := l.current(); err != nil {\n\t\treturn err\n\t}\n\tlines := make([][]byte, len(rows))\n",
  "\tlines := make([][]byte, len(rows))\n", KEEPS)
m("LC-1 an append with an unsaved change is refused on an unchanged disk", S,
  "\tif stamp(files, sum) == l.seen {\n", "\tif false && stamp(files, sum) == l.seen {\n", HELD)
m("LC-1 an append over a changed disk drops its unsaved change", S,
  "\tif l.held() != l.base {\n", "\tif false && l.held() != l.base {\n", UNSAVED)
m("LC-1 an append signs a state that does not check", S,
  "\tif next.Quarantined {\n", "\tif false && next.Quarantined {\n", FORGED)
