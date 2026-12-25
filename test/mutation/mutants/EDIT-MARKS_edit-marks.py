# EDIT-MARKS the edit-marks producer (W-M3.7; issue 207): the post hook writes
# an Edit's and a MultiEdit's marks from a closed, versioned pattern table.
# Each break removes one rule of the ruling: an assertion pattern, the bare
# comparison that is no assertion, the comment that is no line, the word
# boundary, the sign of the delta, a MultiEdit's later edits, the path
# filters, the call itself, the failure event, the switch, the caps, and the
# one that matters for consent: a mark that carries bytes of the edit. Each
# names the test that holds it.
E = "internal/editmarks/editmarks.go"
T = "internal/editmarks/table.go"
H = "internal/hook/editmarks.go"
m("EDIT-MARKS testify's assert and require calls are no assertion", T,
  '"assert.", "require.",', '"assertx.", "requirex.",', "TestEM3_")
m("EDIT-MARKS a bare comparison is an assertion", T,
  '"assert.", "require.",', '"assert.", "require.", "if ",', "TestEM3_")
m("EDIT-MARKS a commented-out line is present", E,
  "		if c == ' ' || c == '\\t' {\n			return\n		}\n		s.lead = false",
  "		if c == ' ' || c == '\\t' || c == '/' || c == '#' {\n			return\n		}\n		s.lead = false", "TestEM4_|TestEM2_")
m("EDIT-MARKS SkipNow is no skip", T, '"t.Skip(", "t.Skipf(", "t.SkipNow(",', '"t.Skip(", "t.Skipf(",', "TestEM2_")
m("EDIT-MARKS a longer word is the mark", E,
  "		return !identByte(p[len(p)-1]) || len(rest) == 0 || !identByte(rest[0])\n", "		return true\n", "TestEM2_")
m("EDIT-MARKS TestMain is a test definition", E,
  '		return !(len(rest) >= len("Main(") && string(rest[:len("Main(")]) == "Main(")\n', "		return true\n", "TestEM1_")
m("EDIT-MARKS the old text counts as added", E,
  "	scan(body(in, from), l, -1, net)\n	scan(body(in, to), l, 1, net)\n",
  "	scan(body(in, from), l, 1, net)\n	scan(body(in, to), l, -1, net)\n", "TestEM1_|TestEM2_|TestACM36_")
m("EDIT-MARKS a net gain is a removal", E, "		if n > 0 {\n			m.Added[table[i].id] = n", "		if n < 0 {\n			m.Added[table[i].id] = n", "TestEM2_")
m("EDIT-MARKS a MultiEdit's later edits are not read", E, "				return readable\n			})", "				return false\n			})", "TestEM5_")
m("EDIT-MARKS Python is not read", "internal/graph/lang/marked.go", '	case hasSuffixFold(path, ".py"):', "	case false:", "TestEM1_|TestEM2_|TestMarkedOf")
m("EDIT-MARKS a source path is read", E,
  '	if !containsFold(p, "test") && !containsFold(p, "spec") && !containsFold(p, "e2e") {', "	if false {", "TestEM6_")
m("EDIT-MARKS a Write is read as an Edit", E,
  '	if tool != "Edit" && tool != "MultiEdit" {', '	if tool != "Edit" && tool != "MultiEdit" && tool != "Write" {', "TestEM6_")
m("EDIT-MARKS an escaped ASCII byte is not that byte", E, "			case r < utf8Self:", "			case r < 0:", "TestEM7_")
m("EDIT-MARKS the marks allocate for an edit that moves nothing", E,
  "	root := jsonscan.ValueSpan(input)\n", "	input = append([]byte(nil), input...)\n	root := jsonscan.ValueSpan(input)\n", "TestEM10_")
# The consent pin: a mark carries bytes of the edit. Two leaks, one in the
# producer (the new text as an id) and one in the hook (the file path as the
# basis); the pin fails against each.
m("EDIT-MARKS a mark carries the new text", E,
  "	return marksOf(&net)\n}",
  "	mk := marksOf(&net)\n	if mk != nil {\n		mk.Added[string(body(input, top[keyNew]))] = 1\n	}\n	return mk\n}", "TestEM9_")
m("EDIT-MARKS a mark carries the old text in its basis", E,
  "	return marksOf(&net)\n}",
  "	mk := marksOf(&net)\n	if mk != nil {\n		mk.Basis += string(body(input, top[keyOld]))\n	}\n	return mk\n}", "TestEM9_")
m("EDIT-MARKS the post never fills the marks", "internal/hook/post.go",
  "	fillEditMarks(&rec, p.st, pl.HookEventName, pl.ToolName, pl.CWD, pl.ToolInput)\n", "", "TestEM_PostWritesTheEditMarksOfAnEdit")
m("EDIT-MARKS a failure event has marks", H, "	if event == FailureEvent || len(input) == 0 {", "	if len(input) == 0 {", "TestEM_PostWritesNoMarksWhereThereAreNone")
m("EDIT-MARKS the switch is read the wrong way round", H, "	case cfg.EditMarksOn():", "	case !cfg.EditMarksOn():",
  "TestEM_OnlyTheKeyAtOnKeepsTheMarks|TestEM_TheDefaultWritesNoMarks")
m("EDIT-MARKS a config that does not read says switched_off", H,
  "	if err != nil {\n		return\n	}\n	switch {",
  "	if err != nil {\n		reason := store.WithheldSwitchedOff\n		rec.EditMarksWithheld = &reason\n		return\n	}\n	switch {",
  "TestEM_TheDefaultWritesNoMarks")
m("EDIT-MARKS the switch is on by default", "internal/store/config.go",
  "func (c Config) EditMarksOn() bool { return c.EditMarks == SwitchOn }",
  'func (c Config) EditMarksOn() bool { return c.EditMarks == SwitchOn || c.EditMarks == "" }',
  "TestEM_ConfigEditMarksSwitch|TestEM_TheDefaultWritesNoMarks|TestEM_TheSameEditWithTheKeyAbsentLeavesTheFoldSilent")
m("EDIT-MARKS any value but on is on", "internal/store/config.go",
  "func (c Config) EditMarksOn() bool { return c.EditMarks == SwitchOn }",
  'func (c Config) EditMarksOn() bool { return c.EditMarks != "" }',
  "TestEM_ConfigEditMarksSwitch|TestEM_OnlyTheKeyAtOnKeepsTheMarks")
m("EDIT-MARKS a switch the person set says nothing", "internal/store/config.go",
  "func (c Config) EditMarksSwitchedOff() bool { return steerSwitchOff(c.EditMarks) }",
  "func (c Config) EditMarksSwitchedOff() bool { return false }",
  "TestEM_ConfigEditMarksSwitch|TestEM_OnlyTheKeyAtOnKeepsTheMarks")
# Version 2 (PF-PG12 part B): a suppression past the head and in a source file,
# a Write against the file it replaced, and the generated header.
W = "internal/editmarks/wide.go"
m("EDIT-MARKS a suppression past the first window is not read", W,
  "	s.search(wideBytes - wideAhead)\n", "", "TestEM13_")
m("EDIT-MARKS a word cut by the window's end is lost", W,
  "	w.from = wideBack\n", "	w.from = wideBack + wideAhead\n", "TestEM13_")
m("EDIT-MARKS a line counts a suppression twice", W,
  "				s.wide.hit |= 1 << k\n", "", "TestEM12_")
m("EDIT-MARKS a suppression needs no comment before it", W,
  "&& s.wide.opened(r.open, before) &&", "&& (true || s.wide.opened(r.open, before)) &&", "TestEM12_")
m("EDIT-MARKS a name that a call would skip is a skip", E,
  '		return len(rest) == 0 || !strings.ContainsRune("=.,+-*/|&?:", rune(rest[0]))\n',
  '		return len(rest) == 0 || !strings.ContainsRune("", rune(rest[0]))\n', "TestEM15_")
m("EDIT-MARKS a Write is not read against the file it replaced", E,
  "			net[i] -= before[table[i].id]\n", "			net[i] -= 0 * before[table[i].id]\n", "TestEM14_|TestEM_AWriteIsReadAgainstTheFileItReplaced")
m("EDIT-MARKS a Write over an unread file claims a delta", E,
  "	basis := BasisWriteUnread\n", "	basis := BasisWrite\n", "TestEM14_|TestEM_AWriteOverAFileNobodyCountedSaysSo")
m("EDIT-MARKS a Write's file is not read before it", "internal/hook/handle.go",
  "marksBefore(h.st, p.ToolName, p.CWD, declared)\n", "marksBefore(h.st, \"\", p.CWD, declared)\n",
  "TestEM_AWriteIsReadAgainstTheFileItReplaced")
m("EDIT-MARKS a Write reads another call's counts", H,
  " && d.ToolUseID == toolUseID {\n", " {\n", "TestEM_AWriteReadsItsOwnDeclaration")
m("EDIT-MARKS a file that is not there yet is an unread one", H,
  "	case errors.Is(err, fs.ErrNotExist):\n", "	case false && errors.Is(err, fs.ErrNotExist):\n", "TestEM_AWriteOfANewFile")
m("EDIT-MARKS a file over the cap is only unreadable", H,
  "	case errors.Is(err, regfile.ErrOverCap):\n", "	case false && errors.Is(err, regfile.ErrOverCap):\n",
  "TestEM_AWriteOverAFileNobodyCountedSaysSo")
m("EDIT-MARKS a generated header is not looked for", H,
  "	return err == nil && editmarks.Generated(head)\n", "	return false && err == nil && editmarks.Generated(head)\n",
  "TestEM_AGeneratedFilesHeaderIsMarked")
m("EDIT-MARKS a generated header is looked for past 1 KiB", H,
  "	generatedHeadBytes = 1024\n", "	generatedHeadBytes = 4096\n", "TestEM_AGeneratedFilesHeaderIsMarked")
# The join the fold needs: the declaration's file_path, which only record scope
# v5 keeps. A hook that wrote the mark on a declaration without it would pass
# every unit test above and say nothing on a real session.
m("EDIT-MARKS a v5 declaration loses its file path", "internal/store/scope.go",
  "func GateDeclaration(d *Declaration, scope string) {\n	if scope == RecordScopeV5 {", "func GateDeclaration(d *Declaration, scope string) {\n	if false {",
  "TestEM_ARealEditSpeaksInTheFoldAtV5")
m("EDIT-MARKS a v4 declaration keeps its file path", "internal/store/scope.go",
  "func GateDeclaration(d *Declaration, scope string) {\n	if scope == RecordScopeV5 {", "func GateDeclaration(d *Declaration, scope string) {\n	if true {",
  "TestEM_AtV4TheMarksAreKeptAndTheFoldReadsNone")
m("EDIT-MARKS marks over the caps are written", "internal/store/limits.go",
  "	if x.EditMarks != nil && !editMarksFit(x.EditMarks) {", "	if false {", "TestEM_ExecutionEditMarksCapAtNAndNPlusOne")
m("EDIT-MARKS the id cap is one too wide", "internal/store/limits.go",
  "			if len(id) > MaxEditMarkIDBytes {", "			if len(id) > MaxEditMarkIDBytes+1 {", "TestEM_ExecutionEditMarksCapAtNAndNPlusOne")
