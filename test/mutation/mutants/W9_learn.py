# W9 (audit 1), internal/learn: the guardrails' margins, which lessons are
# armed and counted, and the caps of the ledger's state files.
GR, TR, LG = "internal/learn/guardrails.go", "internal/learn/trigger.go", "internal/learn/ledger.go"
ARMED, TRIM = "TestHD6_ArmedWithNoEpochReadsALineUnderAnyKeyOfTheLesson", "TestHD6_ATrimmedLabelFileIsCountedAgainBeforeItIsSigned"
CAP = "TestHD6_AStateFileOverTheCapIsRefusedBySize"

m("W9 a harm at its margin is breached", GR, "case g.Harm > sp.Margin+guardTolerance:", "case g.Harm > sp.Margin:", "TestNonInferiority_AHarmAtTheMarginIsNotPastItAndOnePastItIs")
m("W9 a zero holdout mean is not measured", GR, "case h == 0 && t > 0:", "case false && h == 0 && t > 0:", "TestNonInferiority_AZeroHoldoutMeanIsMeasured")
m("W9 an unread epoch re-arms every lesson", TR, 'if epoch != "" {', 'if true || epoch != "" {', ARMED)
m("W9 a lesson is disarmed by a longer id", TR, "BaseID(key) == id", "strings.HasPrefix(key, id)", ARMED)
m("W9 keyed lessons count against the prompt's few", "internal/learn/deliver.go", "if a.Lessons[i].Key == nil {", "if true || a.Lessons[i].Key == nil {", "TestHD6_KeyedLessonsDoNotCountAgainstThePromptsFew")
m("W9 a trimmed label file is signed uncounted", LG, "\tif trimmed {", "\tif false && trimmed {", TRIM)
m("W9 the append does not say it trimmed", "internal/learn/kept.go", "return err == nil, err", "return false, err", TRIM)
m("W9 a plain mine reports a mode kept", "internal/learn/mine.go", 'modeOpt != "" && l.otherMode(', "l.otherMode(", "TestHD6_MineCountsALessonThatKeepsAnotherModeThanAsked")
m("W9 a state file is read past its cap", LG, "filepath.Join(l.dir, name), verbStateMax)", "filepath.Join(l.dir, name), verbStateMax<<1)", CAP)
m("W9 a save waits on a pipe at a state file", "internal/learn/lock.go", "regfile.ReadCapped(path, int64(len(b)))", "os.ReadFile(path)", "TestHD6_UnchangedDoesNotReadANamedPipe")
