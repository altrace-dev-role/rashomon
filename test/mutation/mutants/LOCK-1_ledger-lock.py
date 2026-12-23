# LOCK-1: the ledger's lock, and what a learn command that was stopped
# mid-write leaves (Slice 2 item 2 of the lane 1 sprint, the held part). A
# write holds the lock of the project's ledger (learn.FileLock, a file of
# its own) from the read it depends on to its save: Save, a fire's row and a
# pair's rows. A read of a state that checks takes none. A state that does
# not check may be rows at the end of labels.ndjson that no save signed: a
# writable Open takes the lock, reads again, cuts them and counts them
# (settle), and a read-only one reads the state without them and writes
# nothing (signed). Anything a save did sign and that was then written is
# quarantined as before. A save leaves a file that already holds its bytes
# as it is, so a label that moves no tier replaces the manifest alone.
# One break per rule; the kill row is the named test's.
#
# Not rows: settle's second read of the state (no one-line break gives the
# first read back), and lock's release.
K = "internal/learn/lock.go"
L = "internal/learn/ledger.go"
A = "internal/learn/labelappend.go"
C = "cmd/rashomon/learn.go"
CUT = "TestLOCK1_ARowNoSaveSignedIsCutAndQuarantinesNothing"
TAMPER = "TestLOCK1_AWriteToASignedPartStillQuarantines"
RO = "TestLOCK1_AReadOnlyLedgerReadsTheSignedStateAndWritesNothing"
WAITS = "TestLOCK1_AWriteWaitsForTheLock"
BUDGET = "TestLOCK1_ALockHeldPastTheBudgetRefusesAndWritesNothing"
READ = "TestLOCK1_AReadTakesNoLock"
OPEN = "TestLOCK1_AnOpenWaitsForACommandBetweenItsAppendAndItsSave"
SAME = "TestLOCK1_ASaveThatChangesNoLessonReplacesOnlyTheManifest"
OWN = "TestLOCK1_TheLockFileIsTheProjectsOwn"
SAYS = "TestLOCK1_ALearnVerbSaysTheRowsItDropped"
LOCKS = "\trelease, err := l.lock()\n\tif err != nil {\n\t\treturn err\n\t}\n\tdefer release()\n"

# The lock: who takes it, and on which file.
m("LOCK-1 Save takes no lock", L,
  LOCKS + "\tfiles, sum, err := l.readState()\n", "\tfiles, sum, err := l.readState()\n", WAITS)
m("LOCK-1 a fire's row is appended under no lock", L,
  LOCKS + "\tif err := l.current(); err != nil {\n", "\tif err := l.current(); err != nil {\n", BUDGET)
m("LOCK-1 a pair's rows are appended under no lock", A, LOCKS, "", WAITS)
m("LOCK-1 an append of no rows takes the lock", A,
  "\tif len(rows) == 0 {\n\t\treturn nil\n\t}\n", "", READ)
m("LOCK-1 the lock is on another file than the one named", K,
  "\treturn store.LockPath(filepath.Join(l.dir, FileLock))\n",
  "\treturn store.LockPath(filepath.Join(l.dir, FileLock+\"2\"))\n", WAITS)
m("LOCK-1 the lock file's folder is not made", K,
  "\tif err := os.MkdirAll(l.dir, 0o700); err != nil {\n\t\treturn nil, err\n\t}\n\treturn store.LockPath(",
  "\treturn store.LockPath(", OWN)
m("LOCK-1 the lock file is not the project's own", L,
  "\t\tfiles = append(files, FileLock)\n", "", OWN)
m("LOCK-1 an Open of a state that does not check waits for no one", K,
  "\trelease, err := l.lock()\n\tif err != nil {\n\t\treturn l, err\n\t}\n\tdefer release()\n", "", OPEN)

# The rows no save signed: found, cut, counted.
m("LOCK-1 the tail is left in the file", K,
  "; ok && t.cut(filepath.Join(l.dir, FileLabels)) == nil {\n", "; ok {\n", CUT)
m("LOCK-1 the rows cut are not counted", K,
  "\t\tfiles, next.Unsigned = t.without(files), t.rows\n",
  "\t\tfiles, next.Unsigned = t.without(files), 0\n", CUT)
m("LOCK-1 the state is read with the tail it cut", K,
  "\t\tfiles, next.Unsigned = t.without(files), t.rows\n",
  "\t\tnext.Unsigned = t.rows\n", CUT)
m("LOCK-1 a state signed with no labels file has no tail", K,
  "\tif checks(\"-\") {\n", "\tif false && checks(\"-\") {\n", CUT)
m("LOCK-1 no cut that ends a row is tried", K,
  "\t\tif checks(hex.EncodeToString(h.Sum(nil))) {\n",
  "\t\tif false && checks(hex.EncodeToString(h.Sum(nil))) {\n", CUT)
m("LOCK-1 a row's line break is no part of the signed rows", K,
  "\t\th.Write(labels[start : start+end+1])\n", "\t\th.Write(labels[start : start+end])\n", CUT)
m("LOCK-1 a row cut short is not counted", K,
  "\tif len(b) > 0 && b[len(b)-1] != '\\n' {\n", "\tif false && len(b) > 0 && b[len(b)-1] != '\\n' {\n", CUT)
m("LOCK-1 a file the state signed none of is read as empty", K,
  "\tif t.absent {\n\t\tdelete(out, FileLabels)\n", "\tif false && t.absent {\n\t\tdelete(out, FileLabels)\n", CUT)
m("LOCK-1 a file the state signed none of is emptied, not removed", K,
  "\tif t.absent {\n\t\treturn os.Remove(path)\n", "\tif false && t.absent {\n\t\treturn os.Remove(path)\n", CUT)

# What is not a tail is still a write to the state.
m("LOCK-1 a tail is cut on the word of a manifest signed under no key", K,
  "\tif len(key) == 0 {\n\t\treturn tail{}, false\n\t}\n", "", TAMPER)
m("LOCK-1 the file a link names is cut", K,
  "err != nil || !fi.Mode().IsRegular() {\n", "err != nil || false && !fi.Mode().IsRegular() {\n", TAMPER)
m("LOCK-1 a quarantine's time is not kept", K,
  "\tnext.file.QuarantinedAtUnixMS = now.UnixMilli()\n", "", TAMPER)
m("LOCK-1 a quarantine is not written back", K,
  "\treturn next, next.write()\n", "\treturn next, nil\n", TAMPER)

# A read-only ledger.
m("LOCK-1 a read-only ledger reads rows no save signed as a quarantine", L,
  "\t\treturn l.signed(files, sum)\n", "\t\treturn l, nil\n", RO)
m("LOCK-1 the ledger of the signed state can save", K,
  "\tnext.readOnly, next.Unsigned = true, t.rows\n", "\tnext.readOnly, next.Unsigned = false, t.rows\n", RO)
m("LOCK-1 a read-only ledger does not count the rows it left out", K,
  "\tnext.readOnly, next.Unsigned = true, t.rows\n", "\tnext.readOnly, next.Unsigned = true, 0\n", RO)

# A save leaves a file that holds its bytes.
m("LOCK-1 a save replaces a file that already holds its bytes", L,
  "\t\tif unchanged(filepath.Join(l.dir, name), b) {\n\t\t\tcontinue\n\t\t}\n", "", SAME)
m("LOCK-1 a save leaves a file whose bytes changed", K,
  "\treturn err == nil && bytes.Equal(old, b)\n", "\treturn err == nil && len(old) >= 0\n", SAME)

# The verb says what was dropped.
m("LOCK-1 the verb says nothing of the rows it dropped", C,
  "\tif err == nil && l.Unsigned > 0 {\n", "\tif err == nil && false && l.Unsigned > 0 {\n", SAYS)

# SV-1's row on OpenReadOnly moves with the line it breaks (SV-1_status_verbs.py).

# The inventory names the lock file and what an unsigned row comes to
# (internal/disclose): a file under learn/ with no row is a kept file nobody
# was told of, and one new since screen 9 has an entry in the update block.
m("LOCK-1 the lock file has no inventory row", "internal/disclose/learn.go",
  "\t\tproject(learn.FileLock, ", "\t\tproject(\"lock-of-no-such-name\", ",
  "TestTRU23_LearnPathsAreInTheInventory")
m("LOCK-1 the lock file has no entry in the update block", "internal/disclose/updateblock.go",
  "\t{Kind: KindFile, Key: \"learn/*/.lock\", First: 21, Class: UpdateOwnState,",
  "\t{Kind: KindFile, Key: \"learn/*/lock\", First: 21, Class: UpdateOwnState,",
  "TestUPD5_EachItemNewSinceScreen9HasAnEntry")
m("LOCK-1 the manifest's row still says every unsigned write quarantines", "internal/disclose/learn.go",
  "; label rows a stopped command left after the last signed save are dropped and named instead\",", "\",",
  "TestLOCK1_TheInventorySaysWhatAnUnsignedRowComesTo")
