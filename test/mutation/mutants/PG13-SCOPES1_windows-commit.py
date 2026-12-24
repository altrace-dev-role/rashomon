# PG13-SCOPES1 (PF-PG13, PF-PG7): a subagent's rows read its own calls, a
# commit's window starts after the boundary before it, a red outside the window
# owes it nothing, window rows read unknown where the session's do, and the note
# before a commit names the commit and skips a dry run. One break per promise;
# each row names the test that holds it.
W = "internal/verify/ledger_window.go"

m("PG13-SCOPES1 a subagent answers for another's calls", W,
  "\treturn agent == \"\" || id != nil && *id == agent\n",
  "\treturn agent == \"\" || id != nil && *id != \"\"\n",
  "TestPG13_SubtaskWindowFiltersAgent")
m("PG13-SCOPES1 the window starts at the session's first call", "internal/verify/windows.go",
  "\t\tif s := run.Declarations[i].Seq; s > since && s < w.From {\n",
  "\t\tif s := run.Declarations[i].Seq; s > 0 && s < w.From {\n",
  "TestPG13_CommitWindowStartsAfterSince")
m("PG13-SCOPES1 a red before the window owes it a watched row", W,
  "ok && r.red.Seq >= w.From && r.red.Seq <= w.To && byAgent(",
  "ok && r.red.Seq <= w.To && byAgent(",
  "TestPG7_WatchedScopedToWindow")
m("PG13-SCOPES1 window rows are decided over an incomplete record", W,
  "\t\tundecided := snap.Recording != Complete || Rank(g.State) < 0 || !known\n",
  "\t\tundecided := Rank(g.State) < 0 || !known\n",
  "TestPG13_ScopeRowsUnknownWhenIncomplete")
m("PG13-SCOPES1 the note before a commit names a push", "internal/verify/prgate.go",
  "\t\tkind, words = \"commit\", \"this commit\"\n",
  "\t\tkind, words = \"push\", \"this push\"\n",
  "TestPG13_AtBoundaryCommitPoint")
m("PG13-SCOPES1 a dry run is a commit", "cmd/rashomon/pretool_pr.go",
  "\t\tif w == \"--dry-run\" {\n\t\t\treturn false\n\t\t}\n",
  "\t\tif w == \"--never\" {\n\t\t\treturn false\n\t\t}\n",
  "TestPRGate_CommitBoundaryCall")
