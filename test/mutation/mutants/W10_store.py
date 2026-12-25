# W10 (Wave IX-B), what the store, the hooks' small files and recap.json do
# when another process, or a named pipe, is there first.
#
# A run eviction cannot read or list has its rows already (REC-32, Q62). The
# rows here are the runs and files that are gone since the listing.
E, EV, RD = "internal/store/evict.go", "internal/store/evidence.go", "internal/store/read.go"
SA, SN = "internal/store/stalearm.go", "internal/store/specnone.go"
SS, TS = "internal/store/store.go", "internal/store/treestate.go"
RF, W, R = "internal/regfile/regfile.go", "internal/treestate/walk.go", "internal/recap/state.go"
ST, DE, EJ = "internal/steer/evidence.go", "internal/steer/decide.go", "internal/steer/evidence_json.go"
NOTE, PIPE = "TestW94_ACallersNoteNeverReadsAbsent", "TestW94_AFIFOAtASmallFileEndsTheWriteAtOnce"
OWN, SIZED = "TestW94_RegularChecksACallersOwnOpen", "TestW94_AFileGoneSinceTheListingIsNotSized"
FILL, CAP = "TestW94_AMarkerThatCannotBeFilledIsTakenAway", "TestW9_ASmallFileOverItsCapIsRefused"
MERGE, STALE = "TestW94_AMergeCarriesEveryMap", "TestW94_AStopKeepsWhatAnotherSessionWroteSinceItsRead"
LATER = "TestW9_AMergeKeepsTheLaterEvaluation"
OPEN = "os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY|noWait, fileMode)"
ARM = "os.OpenFile(filepath.Join(s.RunDir(sessionID), FileStaleArmed), os.O_CREATE|os.O_WRONLY|noWait, fileMode)"

# Gone since the listing.
m("W10 a run gone since the listing fails the eviction", E, "\t\tc, err := sizeRun(filepath.Join(runsDir, e.Name()))\n\t\tif errors.Is(err, fs.ErrNotExist) {", "\t\tc, err := sizeRun(filepath.Join(runsDir, e.Name()))\n\t\tif false && errors.Is(err, fs.ErrNotExist) {", "TestW9_ARunGoneSinceTheListingIsNoErrorToEvict")
m("W10 a file gone since the listing leaves its run unsized", E, "\t\tinfo, err := f.Info()\n\t\tif errors.Is(err, fs.ErrNotExist) {", "\t\tinfo, err := f.Info()\n\t\tif false && errors.Is(err, fs.ErrNotExist) {", SIZED)
m("W10 a run whose files are all gone is the oldest", E, "if c.mtime.IsZero() {", "if len(files) == 0 {", SIZED)
m("W10 a run gone since the listing fails the list of runs", RD, "\t\tinfo, err := e.Info()\n\t\tif errors.Is(err, fs.ErrNotExist) {", "\t\tinfo, err := e.Info()\n\t\tif false && errors.Is(err, fs.ErrNotExist) {", "TestW94_ARunGoneSinceTheListingIsLeftOut")

# The channel's evidence and a line's record form.
m("W10 a marker that could not be filled is left", EV, "\t_ = os.Remove(f.Name())\n", "", FILL)
m("W10 a marker's failed write is not seen", EV, "werr == nil && cerr == nil", "(werr == nil || true) && cerr == nil", FILL)
m("W10 a marker over its cap still names a version", EV, "err != nil || len(b) > maxEvidenceMarker", "err != nil", CAP)
m("W10 a line in its record form is judged by the transcript", ST, " || out[nkRecordForm].Kind == jsonscan.True", "", NOTE)
m("W10 a record's own form is not said on its line", DE, "\t\t\tl.RecordForm = true\n", "", NOTE)
m("W10 the evidence reader asks for another key", EJ, '"absent_streak", "record_form"}', '"absent_streak", "recordform"}', NOTE)

# A named pipe, or too much, at a small file's name.
m("W10 a stale mark is written to a pipe", SA, "onlyRegular(" + ARM + ")", ARM, PIPE)
m("W10 a stale mark's open waits on a pipe", SA, "|noWait", "", PIPE)
m("W10 a no-spec mark is written to a pipe", SN, "onlyRegular(" + OPEN + ")", OPEN, PIPE)
m("W10 a small file's open waits on a pipe", SS, "os.O_CREATE|os.O_TRUNC|os.O_WRONLY|noWait", "os.O_CREATE|os.O_TRUNC|os.O_WRONLY", PIPE)
m("W10 a table is read past its cap", TS, "name), limit)", "name), 1<<62)", CAP)
m("W10 a table's read waits on a pipe", TS, "regfile.ReadCapped(filepath.Join(s.RunDir(sessionID), name), limit)", "os.ReadFile(filepath.Join(s.RunDir(sessionID), name))", "TestW9_ANamedPipeAtASmallFileIsRefusedAtOnce")
IMPORTS["W10 a table's read waits on a pipe"] = (TS, '\t"strings"\n\n\t"github.com/altrace-dev-role/rashomon/internal/regfile"\n)', '\t"strings"\n)')
m("W10 a caller's open of anything is a regular file", RF, "if err != nil || st.regular {", "if err != nil || st.regular || true {", OWN)
m("W10 a refused open is left open", RF, 'return unlessRefused(f, &fs.PathError{Op: "open", Path: f.Name(), Err: ErrNotRegular})', 'return nil, &fs.PathError{Op: "open", Path: f.Name(), Err: ErrNotRegular}', OWN)
m("W10 a folder's listing waits on a pipe in its place", W, "regfile.OpenDir(path)", "os.Open(path)", "TestW94_AFIFOInAFoldersPlaceEndsItsListingAtOnce")
IMPORTS["W10 a folder's listing waits on a pipe in its place"] = (W, '\t"time"\n\n\t"github.com/altrace-dev-role/rashomon/internal/regfile"\n)', '\t"time"\n)')

# recap.json, replaced since it was read.
m("W10 a Stop writes back the state it read", R, "\t\ts = s.merged(path, current)\n", "", STALE)
m("W10 a state forgets the file it was read from", R, "s.base = &baseFile{info: fi}", "_ = fi", STALE)
m("W10 an older evaluation replaces a later one", R, "if s.evaluated && s.LastEvaluatedAtUnixMS >= disk.LastEvaluatedAtUnixMS {", "if s.evaluated {", LATER)
m("W10 an evaluation of the same millisecond is dropped", R, "s.LastEvaluatedAtUnixMS >= disk.LastEvaluatedAtUnixMS", "s.LastEvaluatedAtUnixMS > disk.LastEvaluatedAtUnixMS", LATER)
m("W10 a failure of no session puts back its stale claims", R, 'if current == "" {\n\t\treturn disk\n\t}', 'if current == "" {\n\t\treturn s\n\t}', "TestW94_AFailureOverAReplacedFileKeepsTheClaims")
m("W10 a merge leaves out when a session was seen", R, "\tdisk.Seen = carry(disk.Seen, s.Seen, current)\n", "", MERGE)
m("W10 a merge keeps an entry the claim dropped", R, "\t\tdelete(to, id)\n", "", MERGE)

# NEW_TEST needed, so no row: writeState's second look (`tries < mergeTries &&
# s.base.replaced(path)` behind `false &&`) survives. It needs a seam that
# replaces the file between stageState and the rename.
