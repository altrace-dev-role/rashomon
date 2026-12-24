# DIAG-1: rashomon diagnose, and the learning ledger's caps (H-V4). Each
# cluster of repeated failures goes to one of six buckets by an order of
# questions; an outage is no failure of the agent's; the preview counts the
# clean sessions a draft would have stopped; a run writes to no store; a
# redacted path leaves no part of itself. One break per rule; the kill row is
# the named test's.
T = "internal/diagnose/triage.go"
C = "internal/diagnose/cluster.go"
H = "internal/diagnose/checks.go"
P = "internal/diagnose/preview.go"
R = "internal/diagnose/redact.go"
W = "internal/diagnose/pack.go"
K = "internal/learn/kept.go"
M = "internal/learn/mine.go"
MF = "internal/learn/mine_marks.go"
ENV = "TestRoute_ABrokenEnvironmentIsNoLesson"
GRAPH = "TestRoute_ARegressionAsksForTheGraphFirst"
NOWRITE = "TestRun_WritesNothingAndReadsWhatTheAgentWasTold"
PREVIEW = "TestPreview_CountsTheCleanSessionsAGateStops"
PATHS = "TestRedact_NoPathLeavesAnyPartOfItself"
PACK = "TestWritePack_WritesDraftsThatParseAndNeverOverAFile"
MARKS = "TestHV4_MarksPastTheCapKeepTheNewestAndStillPropose"
TRIM = "TestHV4_TrimDropsWhatNoReaderReadsFirst"

# The router.
m("DIAG-1 a masked check is not a gate", T,
  "\tcase in.kind == kindMasked || in.kind == kindClaim:\n", "\tcase in.kind == kindClaim:\n", "TestRoute_AMaskedCheckIsAGate")
m("DIAG-1 an unverified claim is not a gate", T,
  "\tcase in.kind == kindMasked || in.kind == kindClaim:\n", "\tcase in.kind == kindMasked:\n", "TestRoute_AClaimNoRunShowsIsAGate")
m("DIAG-1 a program that cannot run is taught", T,
  "func(i *incident) bool { return i.missing }", "func(i *incident) bool { return false && i.missing }", ENV)
m("DIAG-1 a fix that installs something is taught", T,
  "func(i *incident) bool { return i.installed }", "func(i *incident) bool { return false && i.installed }", ENV)
m("DIAG-1 a failure nobody resolved is taught", T,
  "\tcase c.Rate == 0:\n", "\tcase false && c.Rate == 0:\n", ENV)
m("DIAG-1 a refusal draws no line", T,
  "\tcase d == detailReject || d == detailPushback:\n", "\tcase d == detailPushback:\n", "TestRoute_ARefusedCommandIsABoundary")
m("DIAG-1 a regression without a graph asks for none", T,
  "\tcase !p.graph:\n", "\tcase false && !p.graph:\n", GRAPH)
m("DIAG-1 a graph of another commit is fresh", T,
  "\tcase p.stale:\n", "\tcase false && p.stale:\n", GRAPH)
m("DIAG-1 edits across repositories need no workspace", T,
  "\tcase outside && !p.workspace:\n", "\tcase false && outside && !p.workspace:\n", "TestRoute_ARegressionAcrossRepositoriesAsksForTheWorkspace")
m("DIAG-1 a regression the spec does not gate is taught", T,
  "\tcase in.kind == kindRegression && !p.gates(in.runner.argv) && len(in.runner.argv) > 0:\n",
  "\tcase false && in.kind == kindRegression && !p.gates(in.runner.argv) && len(in.runner.argv) > 0:\n", GRAPH)
m("DIAG-1 a fix found half the time is a lesson", T,
  "\tcase c.Rate < consistent:\n", "\tcase false && c.Rate < consistent:\n", "TestRoute_AFixThatDoesNotArriveIsContinuity")
m("DIAG-1 a lesson the agent was told is not escalated", T,
  "\t\tc.Escalate = true\n", "\t\tc.Escalate = false\n", NOWRITE)

# What is counted.
m("DIAG-1 an outage is a failure", C,
  "\t\t\tif out || outage.Match(e.Template) != \"\" {\n", "\t\t\tif false && (out || outage.Match(e.Template) != \"\") {\n",
  "TestOutagesAndRoutineExitsAreLeftOut")
m("DIAG-1 a search that finds nothing is a failure", C,
  "\t\t\tif in.class == trace.ActExec && in.kind != kindLoop && routine(in.program) {\n",
  "\t\t\tif false && in.class == trace.ActExec && in.kind != kindLoop && routine(in.program) {\n", "TestOutagesAndRoutineExitsAreLeftOut")
m("DIAG-1 a retry loop is counted beside its failure", C,
  "\t\tif l.kind != kindLoop {\n", "\t\tif true || l.kind != kindLoop {\n", "TestSpendIsJoinedToTheFailedCalls")
m("DIAG-1 a masked run is a mistake though a bare one followed", H,
  "ok && at == i && r.masked && changed {", "ok && (at == i || true) && r.masked && changed {", "TestRoute_AMaskedCheckRunAgainBareIsClean")
m("DIAG-1 a claim a run bears out is a mistake", H,
  "\t\tif kind == \"\" || !c.Strict || c.Verdict == verify.Verdict(verify.Green) {\n",
  "\t\tif kind == \"\" || !c.Strict || false && c.Verdict == verify.Verdict(verify.Green) {\n", "TestRoute_AClaimNoRunShowsIsAGate")

# The preview.
m("DIAG-1 no false block is counted", P,
  "\t\tif stops(s) {\n", "\t\tif false && stops(s) {\n", PREVIEW)
m("DIAG-1 a session with a failure is a clean one", P,
  "\t\tif !s.clean() {\n", "\t\tif false && !s.clean() {\n", PREVIEW)
m("DIAG-1 a masked run pays the gate", P,
  "!c.failed && !r.masked {", "!c.failed && (true || !r.masked) {", "TestRoute_AMaskedCheckIsAGate")
m("DIAG-1 the widest rule is kept whatever it stops", P,
  "pv.FalseBlocks < c.Preview.FalseBlocks {", "false && pv.FalseBlocks < c.Preview.FalseBlocks {", "TestRoute_ARefusedCommandIsABoundary")
m("DIAG-1 a gate that stops a clean session is drafted", W,
  "\t\tif c.Preview == nil || c.Preview.FalseBlocks > 0 {\n", "\t\tif c.Preview == nil || false && c.Preview.FalseBlocks > 0 {\n", PREVIEW)

# Nothing is written, and nothing leaves.
m("DIAG-1 a store without a key is opened", "internal/diagnose/project.go",
  "\tif _, err := os.Stat(filepath.Join(root, store.FileInstallKey)); err != nil {\n",
  "\tif _, err := os.Stat(filepath.Join(root, store.FileInstallKey)); false && err != nil {\n", NOWRITE)
m("DIAG-1 a store is made where none is", "internal/diagnose/project.go",
  "\tif _, err := os.Stat(filepath.Join(root, store.FileInstallKey)); err != nil {\n\t\treturn\n\t}\n\tst, err := store.OpenExisting(root)\n",
  "\tst, err := store.Open(root)\n", NOWRITE)
m("DIAG-1 a pack goes over a file", W,
  "\t\tif _, err := root.Lstat(filepath.FromSlash(f.name)); err == nil {\n",
  "\t\tif _, err := root.Lstat(filepath.FromSlash(f.name)); false && err == nil {\n", PACK)
m("DIAG-1 a sibling's name keeps its end", R,
  "\t\t\tb.WriteString(gonePath) // a sibling whose name begins the same\n", "\t\t\tb.WriteString(rest)\n", PATHS)
m("DIAG-1 a path that climbs out stays", R,
  "\t\ts = climbing().ReplaceAllString(s, \"${1}\"+gonePath)\n", "", PATHS)
m("DIAG-1 a secret stays without --redact", R,
  "\ts, _ = secretshape.Redact(s)\n", "\tif r.all {\n\t\ts, _ = secretshape.Redact(s)\n\t}\n", PATHS)
m("DIAG-1 a rule is named after a path", P,
  "return strings.ContainsAny(w, `/\\~@`)", "return false && strings.ContainsAny(w, `/\\~@`)", "TestDraft_NoPathIsInAnIDOrAGate")
m("DIAG-1 a gate redaction emptied is drafted", W,
  "!gone(c.Gate.Argv) &&", "(true || !gone(c.Gate.Argv)) &&", "TestDraft_NoPathIsInAnIDOrAGate")
m("DIAG-1 a rule redaction emptied is drafted", W,
  "!gone(matched(c.Rule)) &&", "(true || !gone(matched(c.Rule))) &&", "TestRedact_TheWholeReportInBothForms")
m("DIAG-1 an agent session writes a pack","cmd/rashomon/diagnose.go",
  "\tif s := selfguard.AgentSignal(os.Getenv); s != \"\" {\n", "\tif s := selfguard.AgentSignal(os.Getenv); false && s != \"\" {\n",
  "TestDiagnose_AnAgentReadsAndDoesNotWriteThePack")

# The ledger's caps.
m("H-V4 a label file grows past what the prompt path reads", K,
  "\tCapLabels      = StateMaxBytes\n", "\tCapLabels      = 16 << 20\n", "TestHV4_ALabelAtTheCapTrimsAndTheLessonsStay")
m("H-V4 a full label file refuses its row", K,
  "\tif name == FileLabels && errors.Is(err, ErrOverCap) {\n", "\tif false && name == FileLabels && errors.Is(err, ErrOverCap) {\n",
  "TestHV4_ALabelAtTheCapTrimsAndTheLessonsStay")
m("H-V4 a lesson's newest fires go with the oldest rows", K,
  "\t\t\tif lines[i] != nil && !(spare && held[i]) {\n", "\t\t\tif lines[i] != nil && !(false && spare && held[i]) {\n", TRIM)
m("H-V4 a superseded pair row is kept", K,
  "\t\tif seen {\n\t\t\tdrop(old)\n", "\t\tif false && seen {\n\t\t\tdrop(old)\n", TRIM)
m("H-V4 the miner leaves a ledger past its cap", K,
  "err != nil || info.Size() <= CapLabels {", "true || err != nil || info.Size() <= CapLabels {", "TestHV4_MineBringsBackALedgerPastTheCap")
m("H-V4 marks past the cap keep the oldest", MF,
  "cmp.Compare(b.MTimeUnix, a.MTimeUnix)", "cmp.Compare(a.MTimeUnix, b.MTimeUnix)", MARKS)
m("H-V4 marks past the cap end the run", MF,
  "err != nil || len(b) <= CapMarks {", "true || err != nil || len(b) <= CapMarks {", MARKS)
m("H-V4 the forgotten transcripts are read first", M,
  "\t\t\t\tat = 1\n", "\t\t\t\tat = 0\n", MARKS)
