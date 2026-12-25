# W9 (audit 1), internal/store: whose event a run's record is, the reads that
# refuse a named pipe or a file over its cap, and the caps the writers keep.
O, R, C = "internal/store/ownevent.go", "internal/store/regular_open.go", "internal/store/config.go"
I, H = "internal/store/install_record.go", "internal/store/harnesscounts.go"
OWN = "if h.Seq == nil || run.Dir != \"\" && segment(h.SessionID) != run.Dir {"
CALL = "\tif err := ownEvent(run, &rec.EventHeader); err != nil {\n\t\treturn err\n\t}\n"
SKIP = "TestREC_AnEventOfAnotherSessionIsSkipped"

m("W9 an event with no seq is read as the run's", O, OWN, "if run.Dir != \"\" && segment(h.SessionID) != run.Dir {", SKIP)
m("W9 an event of another session is read as the run's", O, OWN, "if h.Seq == nil {", SKIP)
m("W9 a digested run directory disowns its own events", O, "segment(h.SessionID) != run.Dir", "h.SessionID != run.Dir", "TestREC_AnEventUnderADigestedDirectoryIsItsRuns")
m("W9 an after-hit is read whoever wrote it", "internal/store/afterhit.go", CALL, "", SKIP)
m("W9 a then-check is read whoever wrote it", "internal/store/thencheck.go", CALL, "", SKIP)
m("W9 a unit-brief miss is read whoever wrote it", "internal/store/unitbriefmiss.go", CALL, "", SKIP)
m("W9 an outcome join is read whoever wrote it", "internal/store/outcomejoin.go", CALL, "", SKIP)
m("W9 a line reader waits on a named pipe", R, "f, err := regfile.Open(path)", "f, err := os.Open(path)", "TestSRR1_AFIFOSpillEndsTheRunReadAtOnce|TestSRR1_AFIFOSteerOrGapLogEndsItsReadAtOnce")
m("W9 a pipe at the seq counter is recovered from", R, "\tif errors.Is(err, regfile.ErrNotRegular) {\n\t\treturn 0, err\n\t}\n", "", "TestSRR1_AFIFOSeqFailsTheAppendAtOnce")
m("W9 a store open waits on a pipe at install.json", R, "regfile.ReadCapped(path, maxInstallRecordBytes)", "os.ReadFile(path)", "TestSRR1_AFIFOInstallFileEndsItsReadAtOnce")
m("W9 install.json is written over its own read cap", I, "if len(encoded)+1 > maxInstallRecordBytes {", "if false && len(encoded)+1 > maxInstallRecordBytes {", "TestSRR1_AnInstallFileOverItsCapIsRefused")
m("W9 a config is written over its own read cap", C, "if len(b)+1 > maxConfigBytes {", "if false && len(b)+1 > maxConfigBytes {", "TestSTC1_AConfigOverItsSizeIsNotWritten")
m("W9 a config key in another case is kept beside its switch", C, "strings.EqualFold(k, own)", "strings.Compare(k, own) == 0", "TestSTC1_AKeyInAnotherCaseIsNotKeptBesideItsSwitch")
m("W9 the harness counts wait on a named pipe", H, "regfile.ReadCapped(path, maxHarnessCountsBytes)", "os.ReadFile(path)", "TestW7C3_L3_ANamedPipeAtTheHarnessCountsIsNotWaitedOn")
