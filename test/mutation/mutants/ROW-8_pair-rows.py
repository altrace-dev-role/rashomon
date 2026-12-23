# ROW-8: the writer of a pair's label rows (row 8 of LEARNING.md section 16;
# sections 7.1 to 7.3; Slice 1 of the lane 1 sprint). A version 3 row is a
# pair's label so far: it moves no tally (tallies), it is appended signed and
# only whole (AppendLabelV3), and a label row of either version is checked
# for a secret word by word (screenWords). PairRows makes the rows of one
# session: the arm is the first line's, every seq is the record's, a row is
# made where the label moves up or the pair closes, and a pair that cannot
# be labeled is named with why. ShownAt reads the steer lines, SessionClosed
# is section 7.1's rule, and the command joins the steps to the record's
# seqs. One break per rule; the kill row is the named test's.
#
# Not a row: labHeld's proven clause. The proven share is inside the
# probation share of one hash (holdoutProven 10 <= holdoutProbation 50,
# internal/learn/trigger.go), so dropping it changes no answer.
L = "internal/learn/ledger.go"
A = "internal/learn/labelappend.go"
P = "internal/learn/pairs.go"
CP = "cmd/rashomon/learn_pairs.go"
TALLY = "TestROW8_APairsRowsMoveNoTier"
WORDS = "TestROW8_ALabelRowIsCheckedWordByWord"
SIGNED = "TestROW8_APairsRowsAreAppendedSigned"
REF = "TestROW8_AppendLabelV3Refuses"
FIRST = "TestROW8_APairsFirstRowIsItsTrigger"
MOVES = "TestROW8_ARowIsAppendedOnlyWhereTheLabelMovesOrThePairCloses"
NAMED = "TestROW8_APairThatCannotBeLabeledIsNamed"
SHOWN = "TestROW8_ShownAtReadsTheLinesOfATrigger"
CLOSES = "TestROW8_ASessionClosesAtItsEndOrAfterADayIdle"
CMD = "TestROW8_LearnLabelWritesThePairsRows"
STEPS = "TestROW8_APairsStepsAreTheMainAgentsTranscript"
SEQS = "TestROW8_AStepsSeqIsTheFirstTheRecordHoldsOfItsCall"

# The tally, and the word-by-word check of a version 1 row.
m("ROW-8 a pair's row is counted as a fire", L,
  "\t\tif decode(line, &lb) != nil || lb.LessonID == \"\" || lb.V > 1 {\n",
  "\t\tif decode(line, &lb) != nil || lb.LessonID == \"\" {\n", TALLY)
m("ROW-8 a label row is checked as the line it is written as", L,
  "\twords := func([]byte) error { return screenWords(lb.LessonID, lb.SessionID, string(lb.Label), lb.Basis) }\n",
  "\twords := func(b []byte) error { return screen(b) }\n", WORDS)
m("ROW-8 a label row's basis is not checked", L,
  "screenWords(lb.LessonID, lb.SessionID, string(lb.Label), lb.Basis) }\n",
  "screenWords(lb.LessonID, lb.SessionID, string(lb.Label)) }\n", WORDS)
m("ROW-8 a label row's session id is not checked", L,
  "screenWords(lb.LessonID, lb.SessionID, string(lb.Label), lb.Basis) }\n",
  "screenWords(lb.LessonID, string(lb.Label), lb.Basis) }\n", WORDS)

# AppendLabelV3: what it refuses, and that what it writes is signed.
m("ROW-8 a read-only ledger appends a pair's row", A,
  "\tif l.readOnly {\n", "\tif false && l.readOnly {\n", REF)
m("ROW-8 a row of a lesson the ledger does not hold is appended", A,
  "\t\tif l.index(r.LessonID) < 0 {\n", "\t\tif false && l.index(r.LessonID) < 0 {\n", REF)
m("ROW-8 a pair row's session id is not checked", A,
  "screenWords(r.LessonID, r.SessionID, string(r.Label), r.Rule, r.Arm, r.Mode)",
  "screenWords(r.LessonID, string(r.Label), r.Rule, r.Arm, r.Mode)", REF)
m("ROW-8 a row Line would not write is appended", A,
  "\t\tb, err := r.Line()\n\t\tif err != nil {\n", "\t\tb, err := r.Line()\n\t\tif false && err != nil {\n", REF)
m("ROW-8 a pair's rows are left unsigned", A,
  "\tif err := l.write(); err != nil {\n\t\treturn err\n\t}\n\treturn failed\n", "\treturn failed\n", SIGNED)
m("ROW-8 the ledger in memory does not hold the rows it appended", A,
  "\t\tl.rows = append(l.rows, r)\n", "", SIGNED)
m("ROW-8 the index does not hold a pair it appended", A,
  "\t\tl.labels.add(Label{LessonID: r.LessonID, SessionID: r.SessionID, AtUnixMS: r.AtUnixMS, Label: r.Label})\n", "", SIGNED)

# PairRows: which lessons make a pair, and the lab arm.
m("ROW-8 a lesson with no key makes a pair", P,
  "\t\tif i < 0 || lessons[i].Key == nil {\n", "\t\tif i < 0 {\n", FIRST)
m("ROW-8 a session of the lab arm gets its pairs' rows", P,
  "\t\tif lab {\n", "\t\tif false && lab {\n", NAMED)
m("ROW-8 a line that says the steer arm was off is not asked", P,
  "return sh.SteerOff || labHeld(lessons, sh, s.ID) })\n", "return labHeld(lessons, sh, s.ID) })\n", NAMED)
m("ROW-8 a line the lab arm withheld does not say so", P,
  "return sh.SteerOff || labHeld(lessons, sh, s.ID) })\n", "return sh.SteerOff })\n", NAMED)
m("ROW-8 a given note is asked for the lab arm's draw", P,
  "\tif !sh.Held {\n", "\tif false && !sh.Held {\n", FIRST)
m("ROW-8 a held-back line of a lesson with no pair is a pair's own", P,
  "i >= 0 && lessons[i].Key == nil {\n\t\treturn true\n", "i >= 0 && lessons[i].Key == nil {\n\t\treturn false\n", NAMED)
m("ROW-8 the draw is asked at the proven tier alone", P,
  "\treturn !HeldBack(Lesson{ID: id, Tier: TierProbation}, session) && !HeldBack(Lesson{ID: id, Tier: TierProven}, session)\n",
  "\treturn !HeldBack(Lesson{ID: id, Tier: TierProven}, session)\n", FIRST)

# pairRow: the trigger, when a row is made, and what it holds.
m("ROW-8 the pair's trigger is its last line", P,
  "\tfirst := slices.MinFunc(lines,", "\tfirst := slices.MaxFunc(lines,", MOVES)
m("ROW-8 a line with no seq places a trigger", P,
  "\tif first.AfterSeq <= 0 || trigger < 0 || trigger >= len(s.Steps) {\n",
  "\tif trigger < 0 || trigger >= len(s.Steps) {\n", NAMED)
m("ROW-8 a trigger no step holds is labeled", P,
  "\tif first.AfterSeq <= 0 || trigger < 0 || trigger >= len(s.Steps) {\n",
  "\tif first.AfterSeq <= 0 || trigger >= len(s.Steps) {\n", NAMED)
m("ROW-8 a kind with no rule is dropped unnamed", P,
  "\t\treturn row, WhyNoRule\n", "\t\treturn row, \"\"\n", NAMED)
m("ROW-8 a row is written where nothing moved", P,
  "; !v.Moved && !closes {\n", "; false && !v.Moved && !closes {\n", MOVES)
m("ROW-8 a closed pair is closed again", P,
  "\tif closes := s.Closed && !(had && prev.Closed);", "\tif closes := s.Closed && !(false && had && prev.Closed);", MOVES)
m("ROW-8 a session's end closes no pair", P,
  "\tif closes := s.Closed && !(had && prev.Closed);", "\tif closes := false && s.Closed && !(had && prev.Closed);", MOVES)
m("ROW-8 a held-back pair is the treated arm", P,
  "\tif first.Held {\n", "\tif false && first.Held {\n", FIRST)
m("ROW-8 a corrective lesson's row is preventive", P,
  "\tif ls.Mode == ModeCorrective {\n", "\tif false && ls.Mode == ModeCorrective {\n", FIRST)
m("ROW-8 the row holds the first line's seq alone", P,
  "\tfor _, sh := range lines {\n", "\tfor _, sh := range lines[:1] {\n", MOVES)
m("ROW-8 the evidence is a step's place, not its seq", P,
  "\trow.EvidenceSeq = int(s.seqAt(v.EvidenceSeq))\n", "\trow.EvidenceSeq = v.EvidenceSeq\n", FIRST)
m("ROW-8 the row's seq is its trigger's", P,
  "\trow.Seq = s.seqAt(len(s.Steps) - 1)\n", "\trow.Seq = first.AfterSeq\n", FIRST)
m("ROW-8 the trigger is a step's place, not its seq", P,
  "\t\tTriggerSeq: int(first.AfterSeq), Closed: s.Closed})\n", "\t\tTriggerSeq: trigger, Closed: s.Closed})\n", FIRST)
m("ROW-8 a step with no seq gives the row none", P,
  "\t\tif s.Seqs[i] > 0 {\n", "\t\tif s.Seqs[i] >= 0 {\n", FIRST)

# latestRow: the pair's own rows, the later of two of one label.
m("ROW-8 another session's row is this pair's", P,
  "\t\tif r.V != 3 || r.LessonID != lesson || r.SessionID != session {\n",
  "\t\tif r.V != 3 || r.LessonID != lesson {\n", MOVES)
m("ROW-8 another lesson's row is this pair's", P,
  "\t\tif r.V != 3 || r.LessonID != lesson || r.SessionID != session {\n",
  "\t\tif r.V != 3 || r.SessionID != session {\n", MOVES)
m("ROW-8 of two rows of one label the earlier is the pair's", P,
  "\t\tif !had || rank(r.Label) >= rank(last.Label) {\n", "\t\tif !had || rank(r.Label) > rank(last.Label) {\n", MOVES)

# ShownAt: which lines gave a lesson at a trigger, and the session's arm.
m("ROW-8 a delivered line of another pattern is a lesson's", P,
  "\t\tif !fact || !held && spanText(b, sp[skState]) != string(steer.LineStateDelivered) {\n",
  "\t\tif !held && spanText(b, sp[skState]) != string(steer.LineStateDelivered) {\n", SHOWN)
m("ROW-8 a line the budget withheld is a lesson shown", P,
  "\t\tif !fact || !held && spanText(b, sp[skState]) != string(steer.LineStateDelivered) {\n",
  "\t\tif !fact {\n", SHOWN)
m("ROW-8 no line is one an arm withheld", P,
  "\t\theld := fact && spanText(", "\t\theld := false && fact && spanText(", SHOWN)
m("ROW-8 a line with no after_seq places a trigger", P,
  "\t\tif !ok || key == \"\" {\n", "\t\tif false && !ok || key == \"\" {\n", SHOWN)
m("ROW-8 the session's arm is on no line", P,
  "\t\tout[i].SteerOff = lab\n", "\t\tout[i].SteerOff = false && lab\n", SHOWN)
m("ROW-8 a pair's own held-back line says the lab arm ran", P,
  "\t\tif !held && spanText(b, sp[skArm]) == string(steer.ArmOff) {\n",
  "\t\tif spanText(b, sp[skArm]) == string(steer.ArmOff) {\n", SHOWN)
m("ROW-8 a line an arm withheld is read as given", P,
  "AfterSeq: seq, Held: held})\n", "AfterSeq: seq, Held: false && held})\n", SHOWN)

# SessionClosed: section 7.1.
m("ROW-8 an end before the last act closes the session", P,
  "\tif !ended.IsZero() && !ended.Before(last) {\n", "\tif !ended.IsZero() {\n", CLOSES)
m("ROW-8 an end at the last act closes nothing", P,
  "\tif !ended.IsZero() && !ended.Before(last) {\n", "\tif !ended.IsZero() && ended.After(last) {\n", CLOSES)
m("ROW-8 a day idle closes nothing", P,
  "\treturn !last.IsZero() && now.Sub(last) >= IdleClose\n", "\treturn false\n", CLOSES)
m("ROW-8 a session with no act is closed", P,
  "\treturn !last.IsZero() && now.Sub(last) >= IdleClose\n", "\treturn now.Sub(last) >= IdleClose\n", CLOSES)

# The command: the record's seqs, the session's end, and the append.
m("ROW-8 a call has no seq of the record", CP,
  "\t\t\tseqs[i] = declared[s.Call.ID]\n", "\t\t\tseqs[i] = declared[s.Call.ID] * 0\n", CMD)
m("ROW-8 a result has no seq of the record", CP,
  "\t\t\tseqs[i] = executed[s.Result.CallID]\n", "\t\t\tseqs[i] = executed[s.Result.CallID] * 0\n", CMD)
m("ROW-8 a recorded end closes no session", CP,
  "\t\t\tended = max(ended, c.RecordedAtMS)\n", "\t\t\tended = 0 * max(ended, c.RecordedAtMS)\n", CMD)
m("ROW-8 the verb appends no row of a pair", CP,
  "\tif err := l.AppendLabelV3(rows...); err != nil {\n", "\tif err := l.AppendLabelV3(); err != nil {\n", CMD)

# What the verb reads a pair from: the main agent's transcript, the first
# seq the record holds of a call, and no seq past the ones a session has.
m("ROW-8 a session with fewer seqs than steps is read past them", P,
  "\tfor i = min(i, len(s.Seqs)-1); i >= 0; i-- {\n", "\tfor ; i >= 0; i-- {\n", FIRST)
m("ROW-8 a subagent's transcript is the session's", CP,
  "d.AgentID == nil && d.TranscriptPath != \"\"", "d.TranscriptPath != \"\"", STEPS)
m("ROW-8 a record that names no transcript is opened at no path", CP,
  "\tif path == \"\" {\n\t\treturn nil, errNoTranscript\n", "\tif false && path == \"\" {\n\t\treturn nil, errNoTranscript\n", STEPS)
m("ROW-8 a call's seq is its last declaration's", CP,
  "d.ToolUseID != \"\" && declared[d.ToolUseID] == 0 {", "d.ToolUseID != \"\" {", SEQS)
m("ROW-8 a result's seq is its last execution's", CP,
  "x.Seq != nil && executed[x.ToolUseID] == 0 {", "x.Seq != nil {", SEQS)
