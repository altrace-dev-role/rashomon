# XRAY-1 (two-week sprint, S4, S10, S18): the X-Ray reads the sessions of every
# agent there is a reader for, from a repository nobody has set up. Each row
# takes out one thing that keeps a figure on the page from being quietly wrong:
# whose session it is, whose failure it was, what is unknown, what was counted
# twice.
X, RD = "internal/xray/", "internal/trace/readers/readers.go"
m("XRAY-1 a session's own directory does not decide whose it is", X + "discover.go",
  "\tcase cwd != \"\":\n\t\treturn in(cwd)\n", "",
  "TestTheSessionsOfEveryAgentAreRead")
m("XRAY-1 a path a session touched ties it to nothing", X + "discover.go",
  "if touched = in(p); touched != \"\" {", "if _ = in(p); touched != \"\" {",
  "TestTheSessionsOfEveryAgentAreRead")
m("XRAY-1 an agent's own folder for a repository says nothing", X + "discover.go",
  "case touched == \"\" && own:", "case false && own:",
  "TestTheSessionsOfEveryAgentAreRead")
m("XRAY-1 a linked worktree's sessions are not the repository's", X + "discover.go",
  "out = append(out, filepath.Dir(p))", "_ = filepath.Dir(p)",
  "TestDiscoverReadsTheSessionsOfLinkedWorktrees")
m("XRAY-1 every transcript named by hand is the first agent's", X + "discover.go",
  "func(trace.Step) bool { found = true; return true }) == nil && found {", "func(trace.Step) bool { found = true; return true }) == nil && (found || true) {",
  "TestAFolderOfTranscriptsIsReadByWhatEachHolds")
m("XRAY-1 a reader's panic is no error of its session", X + "discover.go",
  "}, func(err error) { errs[i] = err })", "}, func(error) {})",
  "TestASessionThatBreaksAReaderCostsThatSession")
m("XRAY-1 a session that did not read is not counted", X + "model.go",
  "\t\t\tunread++\n", "",
  "TestASessionThatBreaksAReaderCostsThatSession")
m("XRAY-1 a resumed session's compactions are counted again", X + "amnesia.go",
  "if !c.At.IsZero() && seen[k] {", "if false && seen[k] {",
  "TestACompactionIsCountedOnce")
m("XRAY-1 two compactions with no stamp are one", X + "amnesia.go",
  "if !c.At.IsZero() && seen[k] {", "if seen[k] {",
  "TestACompactionIsCountedOnce")
m("XRAY-1 an external tool's failures are not counted", X + "mistakes.go",
  "\t\tm.External += len(s.External)\n", "",
  "TestAnExternalToolsFailuresAreCountedApart")
m("XRAY-1 an external tool's failures are the agent's", X + "session.go",
  "s.Episodes, s.External = episode.Split(", "s.External, s.Episodes = episode.Split(",
  "TestAnExternalFailureOfASessionIsKeptApart")
m("XRAY-1 an unknown count of dependents reads as none", X + "hotspots.go",
  "if d.Known(u) {", "if len(d.Callers) > 0 {",
  "TestDependentsAreUnknownInALanguageWithNoCalls")
m("XRAY-1 a graph read off the source passes as proven", X + "graph.go",
  "case all == 0 || proven == 0:", "case all == 0:",
  "TestAGoRepositoryWithNoIndexIsReadFromItsSource")
m("XRAY-1 no session is a failure", X + "command.go",
  "\tif m.Sessions == 0 {\n", "\tif false {\n",
  "TestNoSessionIsNoFailure")
m("XRAY-1 an agent's folder is any whose name begins the same", RD,
  "strings.HasPrefix(at, name+\"-\")", "strings.HasPrefix(at, name)",
  "TestReaders_AFolderNamesTheDirectoryItIsFor")
m("XRAY-1 Codex's event of a compaction is a second one", "internal/trace/codex/compaction.go",
  "|| rec.Type != \"compacted\" {", "|| rec.Type != \"compacted\" && rec.Type != \"event_msg\" {",
  "TestCodexCompactions")
m("GAD-1 a second package says what G, A and D are", "enterprise/gad/gad.go",
  "\tKindD = gad.KindD\n", "\tKindD = Kind(\"D\")\n",
  "TestGAD_OneVocabulary")
