# W9 (audit 1), what is read from the user's tree and transcripts: regfile,
# gitindex, platform, spend, treestate and backtest.
#
# Run the sweep as a user other than root: TestWalkOrderAndSkippedFolders skips
# under root, so the two rows it alone judges would survive there.
F, G = "internal/regfile/fstat_unix.go", "internal/gitindex/gitindex.go"
D, S = "internal/platform/decode.go", "internal/platform/snapshot.go"
DG, B = "internal/platform/digests.go", "internal/platform/boundary.go"
SP, DI = "internal/spend/spend.go", "internal/spend/discover.go"
W, RP = "internal/treestate/walk.go", "internal/backtest/replay.go"
TIER, LINK = "TestW8C_ARecordIsItsTiersWriters", "TestW8C_ALinkOutOfTheRootIsNoFileOfIt"
SNAP, CLEAN = "TestW8_ASnapshotNamesNoPathOutsideTheRoot", "TestW8A4_CleanNameAllocatesNothing"
BOUND, ORDER = "TestWalkWithin_AFolderOverItsEntryBoundIsNoTable", "TestWalkOrderAndSkippedFolders"
FLUSH = "TestReplay_AFailedFlushEndsTheReplay"

m("W9 fstat reads a pipe as a regular file", F, "regular: kind == syscall.S_IFREG", "regular: kind != syscall.S_IFDIR", "TestSRR1_OpenRefusesANamedPipeAtOnce")
m("W9 fstat reads a pipe as a directory", F, "dir: kind == syscall.S_IFDIR", "dir: kind != syscall.S_IFREG", "TestSRR1_OpenDirRefusesANamedPipeAtOnce")
m("W9 the open's stat allocates again", F, "\tkind := st.Mode & syscall.S_IFMT\n", "\t_, _ = f.Stat()\n\tkind := st.Mode & syscall.S_IFMT\n", "TestW8_FstatReadsOnTheStack")
m("W9 an uncompressed index name has no bound", G, "if nul > maxPathV4 {", "if false && nul > maxPathV4 {", "TestW8A4_ANameV2HoldsIsBounded")
m("W9 an index name may enter .git", G, 'case "", ".", "..", ".git":', 'case "", ".", "..":', CLEAN)
m("W9 an index name may end in a slash", G, "for rest, more := name, true; more; {", "for rest, more := name, true; more && len(rest) > 0; {", CLEAN)
m("W9 a tier takes a record of any writer", D, 'if writer != "" && !writtenBy(c[7], writer) {', 'if false && writer != "" && !writtenBy(c[7], writer) {', TIER)
m("W9 a writer's name matches by prefix", D, " && extractor[len(name)] == '@'", "", TIER)
m("W9 the algorithmic tier names no writer", D, "\t\twriter = writerAlgorithmic\n", "", TIER)
m("W9 an unclean path is in the tree", DG, "return fs.ValidPath(rel) && filepath.IsLocal(filepath.FromSlash(rel))", "return filepath.IsLocal(filepath.FromSlash(rel))", SNAP + "|TestW8_NoDirectoryOutsideTheRootIsListed")
m("W9 a snapshot's digests may name a path outside", S, 'if bad := dg.outside(); bad != "" {', 'if bad := dg.outside(); bad != "" && false {', SNAP)
m("W9 a snapshot's fact may name a path outside", S, 'if f[2] != "" && !inTree(f[2]) {', 'if false && f[2] != "" && !inTree(f[2]) {', SNAP)
m("W9 a digest follows a link out of the root", DG, "rt.OpenFile(filepath.FromSlash(rel), ", "os.OpenFile(filepath.Join(rt.Name(), filepath.FromSlash(rel)), ", LINK)
m("W9 the cgo scan follows a link out of the root", B, "rootio.ReadRegular(rt, filepath.FromSlash(rel), maxSourceBytes)", "os.ReadFile(filepath.Join(rt.Name(), filepath.FromSlash(rel)))", LINK)
IMPORTS["W9 the cgo scan follows a link out of the root"] = (B, '\t"strings"\n\n\t"github.com/altrace-dev-role/rashomon/internal/rootio"\n)', '\t"strings"\n)')
m("W9 a large file is hashed in part", DG, "io.Copy(h, f)", "io.Copy(h, io.LimitReader(f, maxSourceBytes))", "TestW8C_AFileOverTheSourceCapIsHashedWhole")
m("W9 a gap that overflows is kept", SP, "if gap := cur - prev; gap >= 0 || cur < prev {", "if gap := cur - prev; true || gap >= 0 || cur < prev {", "TestW8A4_GapMS")
m("W9 a gap past a Duration wraps to warm", SP, "if gap > ttl5m.Milliseconds() {", "if time.Duration(gap)*time.Millisecond > ttl5m {", "TestW8A4_AGapPastADurationIsStillCold")
m("W9 a pipe is a subagent transcript", DI, "case kindFile:", "case kindFile, kindOther:", "TestW8A4_OnlyARegularFileIsASubagentTranscript")
m("W9 an unreadable transcript is not reported", DI, "\t\tcase kindUnreadable:\n\t\t\tunreadable = append(unreadable, p)\n", "", "TestW8A4_OnlyARegularFileIsASubagentTranscript")
m("W9 a folder's entries have no bound", W, "if len(all) > w.maxDir {", "if false && len(all) > w.maxDir {", BOUND)
m("W9 a folder is read on past the deadline", W, "\t\t\tif w.now().After(w.deadline) {\n\t\t\t\treturn nil, errStop\n\t\t\t}\n", "", "TestWalkWithin_ThePassedDeadlineEndsTheWalkWhereItIs")
m("W9 a stopped folder read is a skipped folder", W, 'if err == errStop || rel == "" || !w.tick() {', 'if rel == "" || !w.tick() {', BOUND)
m("W9 an unreadable folder is not recorded", W, "if !errors.Is(err, fs.ErrNotExist) {", "if false && !errors.Is(err, fs.ErrNotExist) {", ORDER)
m("W9 the walk loses its root case", W, '\t\t\tif rel == "" {\n', '\t\t\tif false && rel == "" {\n', ORDER)
m("W9 a failed history flush is passed over", RP, "if err := flush(h); err != nil {", "if err := flush(h); err != nil && false {", FLUSH)
m("W9 a failed prompt flush is passed over", RP, "if err := flush(p); err != nil {", "if err := flush(p); err != nil && false {", FLUSH)
