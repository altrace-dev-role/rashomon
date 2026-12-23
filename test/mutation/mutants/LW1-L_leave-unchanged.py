# LW1-L: a record that says to leave paths unchanged is judged by what the
# session left (card LABEL-WRITER1, beside LW1-G; VISION.md, "a
# lesson-labeling defect"; Slice 2 item 1 of the lane 1 sprint).
# Which way a record is followed is its row's paths_untouched predicate
# (knowledge.LeaveUnchanged), `rashomon learn label` marks the record with
# what the row says to leave (leaveRows.mark), and learn.Judge then reads
# the writes the other way round (judgeLeave): obeying is confirmed, a write
# to a named or covered path is refuted, a write under a unit of the record
# is unresolved. Where the rows do not read, no graph record is labeled.
# One break per rule; the kill row is the named test's.
G = "internal/learn/given.go"
K = "internal/graph/knowledge/leave.go"
L = "cmd/rashomon/learn_label.go"
V = "cmd/rashomon/learn_leave.go"
JUDGE = "TestLW1_ALeaveUnchangedRecordIsJudgedByWhatWasLeft"
ROW = "TestLeaveUnchanged_IsThePredicateAndWhatItCovers"
CMD = "TestLW1_LearnLabelDoesNotRefuteAnObeyedLeaveUnchangedRecord"
NOROWS = "TestLW1_LearnLabelLabelsNoGraphRecordWithoutItsRows"
ROOTS = "TestLW1_AWrittenPathIsReadUnderEitherFormOfTheRoot"

# learn.Judge and judgeLeave.
m("LW1-L Judge has no branch for a record to leave unchanged", G,
  "\tif g.Leave {\n\t\treturn judgeLeave(g, w, n)\n\t}\n",
  "\tif false && g.Leave {\n\t\treturn judgeLeave(g, w, n)\n\t}\n", JUDGE)
m("LW1-L a record that names nothing to leave is confirmed", G,
  "\tif len(g.Paths)+len(g.Patterns)+len(g.Units) == 0 {\n",
  "\tif false && len(g.Paths)+len(g.Patterns)+len(g.Units) == 0 {\n", JUDGE)
m("LW1-L a pattern alone is nothing to leave", G,
  "\tif len(g.Paths)+len(g.Patterns)+len(g.Units) == 0 {\n",
  "\tif len(g.Paths)+len(g.Units) == 0 {\n", JUDGE)
m("LW1-L a unit alone is nothing to leave", G,
  "\tif len(g.Paths)+len(g.Patterns)+len(g.Units) == 0 {\n",
  "\tif len(g.Paths)+len(g.Patterns) == 0 {\n", JUDGE)
m("LW1-L a named path alone is nothing to leave", G,
  "\tif len(g.Paths)+len(g.Patterns)+len(g.Units) == 0 {\n",
  "\tif len(g.Patterns)+len(g.Units) == 0 {\n", JUDGE)
m("LW1-L a write to a named path does not refute", G,
  "\tif w.wrote(g) || w.under(g.Patterns, g.AfterSeq) {\n",
  "\tif w.under(g.Patterns, g.AfterSeq) {\n", JUDGE)
m("LW1-L a write to a covered path does not refute", G,
  "\tif w.wrote(g) || w.under(g.Patterns, g.AfterSeq) {\n",
  "\tif w.wrote(g) {\n", JUDGE)
m("LW1-L a write under a unit of the record is confirmed", G,
  "\tif w.under(g.Units, g.AfterSeq) {\n",
  "\tif false && w.under(g.Units, g.AfterSeq) {\n", JUDGE)
m("LW1-L a covered path written before the record refutes it", G,
  "\t\tif at > seq && slices.ContainsFunc(patterns,",
  "\t\tif at > 0 && slices.ContainsFunc(patterns,", JUDGE)

# knowledge.LeaveUnchanged: the predicate, and what the row covers.
m("LW1-L any predicate says to leave paths unchanged", K,
  "\t\tif p.Kind != spec.PredicatePathsUntouched {\n",
  "\t\tif false && p.Kind != spec.PredicatePathsUntouched {\n", ROW)
m("LW1-L a row with no such predicate says so", K,
  "\tif !says {\n", "\tif false && !says {\n", ROW)
m("LW1-L a predicate with no pattern gives an empty one", K,
  "\t\tif p.Arg != \"\" {\n", "\t\tif true {\n", ROW)
m("LW1-L another repository's target is this one's", K,
  "\t\tif !ok || trid != rid {\n", "\t\tif !ok || trid == \"\" {\n", ROW)
m("LW1-L a file the row applies to is matched at any depth", K,
  "\t\t\tl.Patterns = append(l.Patterns, \"/\"+rel)\n",
  "\t\t\tl.Patterns = append(l.Patterns, rel)\n", ROW)
m("LW1-L a unit of the row is a pattern a write refutes on", K,
  "\t\t\tl.Units = append(l.Units, unitDir(u))\n",
  "\t\t\tl.Patterns = append(l.Patterns, unitDir(u))\n", ROW)
m("LW1-L the root unit's directory is a path of its own", K,
  "\tif dir == \"\" || dir == \".\" {\n", "\tif dir == \"\" {\n", ROW)
m("LW1-L a unit's directory is matched at any depth", K,
  "\treturn \"/\" + dir\n", "\treturn dir\n", ROW)

# `rashomon learn label`: the row marks the record, or nothing is labeled.
m("LW1-L the label does not ask the record's row", L,
  "\t\tg = lr.mark(g)\n", "\t\t_ = lr.mark(g)\n", CMD)
m("LW1-L the mark carries no pattern of the row", V,
  "\t\tg.Leave, g.Patterns, g.Units = true, l.Patterns, l.Units\n",
  "\t\tg.Leave, g.Patterns, g.Units = true, nil, l.Units\n", CMD)
m("LW1-L the rows are kept under an id no line holds", V,
  "\t\t\tout.byID[string(knowledge.NodeID(r.Kind, r.ID))] = l\n",
  "\t\t\tout.byID[r.ID] = l\n", CMD)
m("LW1-L no written path is kept relative to the root", L,
  "\t\tif under, ok := underRoot(roots, p); ok {\n",
  "\t\tif under, ok := underRoot(roots, p); ok && false {\n", CMD)
m("LW1-L a record is labeled where the rows did not read", L,
  "\tlr, err := leave()\n\tif err != nil {\n",
  "\tlr, err := leave()\n\tif false && err != nil {\n", NOROWS)
m("LW1-L a row file that does not read is passed over", V,
  "\trows, err := knowledge.ReadDir(root)\n\tif err != nil {\n",
  "\trows, err := knowledge.ReadDir(root)\n\tif false && err != nil {\n", NOROWS)
m("LW1-L a path written under the resolved root is in no repository", V,
  "\tif real, err := filepath.EvalSymlinks(root); err == nil && real != root {\n",
  "\tif real, err := filepath.EvalSymlinks(root); false && err == nil && real != root {\n", ROOTS)
m("LW1-L a path outside the repository is read as one inside", V,
  "\t\tif rel, err := filepath.Rel(root, p); err == nil && filepath.IsLocal(rel) {\n",
  "\t\tif rel, err := filepath.Rel(root, p); err == nil {\n", ROOTS)
m("LW1-L a directory with no index is read for rows", V,
  "\tif root == \"\" {\n\t\treturn leaveRows{}, errNoIndexToLabelBy\n", "\tif false && root == \"\" {\n\t\treturn leaveRows{}, errNoIndexToLabelBy\n", NOROWS)
m("LW1-L a row's targets are read against no repository", V,
  "knowledge.LeaveUnchanged(r, h.Repo)", "knowledge.LeaveUnchanged(r, h.Repo[:0])", ROOTS)
