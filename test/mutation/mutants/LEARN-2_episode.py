# LEARN-2 (transcript learning PR 2, docs/autosteer/LEARNING.md section 3):
# episodes are found in a session's trace steps by pure functions that name no
# agent, language or tool; a key is a kind, a kind of act, a scope and a
# fingerprint of the failure's own sentence.
D = "internal/episode/detect.go"
F = "internal/episode/fingerprint.go"
C = "internal/episode/command.go"
S = "internal/episode/session.go"
T = "internal/trace/claudecode/claudecode.go"

# The detectors.
m("LEARN-2 a subagent's act is the session's", D,
  "\t\ta := &s.acts[i]\n\t\tif a.side {\n\t\t\tcontinue\n\t\t}\n\t\tif a.passed() {\n",
  "\t\ta := &s.acts[i]\n\t\tif a.passed() {\n", "TestDetect_NoEpisodeForAOneOff|TestActFailure_ARun")
m("LEARN-2 a run's later failures are not evidence", D,
  "\t\t\t\tout[e].Evidence = append(out[e].Evidence, a.end)\n", "", "TestActFailure_ARun")
m("LEARN-2 an unresolved run ends at its first failure", D,
  "\t\t\t\tif out[e].Resolution == nil {\n", "\t\t\t\tif out[e].Resolution == nil && false {\n", "TestActFailure_ARun")
m("LEARN-2 a regression needs no edit", D,
  "\t\t\treturn edited\n", "\t\t\treturn edited || true\n", "TestCheckRegression_")
m("LEARN-2 a command of the same kind is the same check", D,
  "\t\tif !p.side && p.passed() && strings.TrimSpace(p.call.Command) == cmd {\n",
  "\t\tif !p.side && p.passed() && p.sig == a.sig && cmd != \"\\x00\" {\n", "TestCheckRegression_")
m("LEARN-2 the resolution's words are not read", D,
  "\t\tr.Added, r.Removed = wordDelta(fields(failed), fields(passed))\n", "", "TestActFailure_ResolutionWords")
m("LEARN-2 an interrupt with no act since counts", D,
  "\t\tif l.after < 0 || !acted {\n", "\t\tif l.after < 0 || !acted && false {\n", "TestTerraform_")
m("LEARN-2 an unmarked line counts as pushback", D,
  "l.sig == trace.SignalNone && l.orig == trace.OriginPerson && pushback != nil",
  "l.sig == trace.SignalNone && pushback != nil", "TestCorrection_OnlyThePerson")
m("LEARN-2 an edit in another file reads as a revert", D,
  "\t\t\t\tif samePath(p.c.Path, c.Path) && p.c.Old != \"\"", "\t\t\t\tif !samePath(p.c.Path, c.Path) && p.c.Old != \"\"", "TestTerraform_")
m("LEARN-2 a path written two ways is two files", D,
  "\treturn path.Clean(filepath.ToSlash(a)) == path.Clean(filepath.ToSlash(b))\n", "\treturn a == b && path.Clean(filepath.ToSlash(a)) != \"\"\n", "TestSelfRevert_")
m("LEARN-2 an edit undoing two is two reverts", D,
  "\t\t\t\t\tbreak undo\n", "\t\t\t\t\tif false {\n\t\t\t\t\t\tbreak undo\n\t\t\t\t\t}\n", "TestSelfRevert_")
m("LEARN-2 two short outputs are the same failure", D,
  "\treturn fp != \"\" || strings.TrimSpace(c.result.Output) == strings.TrimSpace(a.result.Output)\n",
  "\treturn true\n", "TestRetryLoop_ShortOutputs")
m("LEARN-2 a subagent's act lengthens a run", D,
  "\tif c.side || !c.failed() || c.call.Tool != a.call.Tool", "\tif !c.failed() || c.call.Tool != a.call.Tool", "TestRetryLoop_ShortOutputs")
m("LEARN-2 one identical retry is a loop", D,
  "\t\tif j-i >= 3 {\n", "\t\tif j-i >= 2 {\n", "TestRetryLoop_")

# The run identities and the person's credit (review rounds on #382).
m("LEARN-2 a regression reads as a plain failure", D,
  "\t\tcheck := s.regressed(i)\n", "\t\tcheck := false && s.regressed(i)\n", "TestTypeScript_|TestCheckRegression_")
m("LEARN-2 a one-off failure is an episode", D,
  "\t\t} else if s.next(i, func(c *act) bool { return in(r, c) }) < 0 {\n",
  "\t\t} else if s.next(i, func(c *act) bool { return in(r, c) }) < -1 {\n", "TestDetect_NoEpisodeForAOneOff")
m("LEARN-2 two checks of one kind share a run", D,
  "\t\tif r.check {\n\t\t\treturn sameCheck(r.first, c)\n", "\t\tif false {\n\t\t\treturn sameCheck(r.first, c)\n", "TestCheckRegression_TwoChecks")
m("LEARN-2 another scope is the same kind of act", S,
  "\t\treturn a.scope == c.scope\n", "\t\treturn true\n", "TestActFailure_ARun|TestActFailure_ASwitched")
m("LEARN-2 a narrowed rerun is another act", S,
  "\treturn within(a.paths, c.paths) || within(c.paths, a.paths)\n", "\treturn within(a.paths, c.paths) && within(c.paths, a.paths)\n", "TestActFailure_ANarrowedRerun")
m("LEARN-2 a switched target is a rerun", S,
  "\t\tif !slices.ContainsFunc(y, func(q string) bool { return p == q || strings.HasPrefix(p, q+\"/\") }) {\n",
  "\t\tif !slices.ContainsFunc(y, func(q string) bool { return p == q || strings.HasPrefix(p, q+\"/\") }) && false {\n", "TestActFailure_ASwitched")
m("LEARN-2 a file is inside its sibling", S,
  "return p == q || strings.HasPrefix(p, q+\"/\")", "return p == q || strings.HasPrefix(p, path.Dir(q)+\"/\")", "TestActFailure_ASwitched")
m("LEARN-2 a queued prompt marks the session", D,
  "\t\treturn l.orig == trace.OriginPeer || l.orig == trace.OriginPerson && !l.queued\n",
  "\t\treturn l.orig == trace.OriginPeer || l.orig == trace.OriginPerson\n", "TestCorrection_OnlyThePerson")
m("LEARN-2 any line spends the person's credit", D,
  "\t\tif l.side || l.sig == trace.SignalNone && !speaks(l.orig, marked) {\n", "\t\tif l.side || marked && false {\n", "TestCorrection_OnlyThePerson")
m("LEARN-2 a subagent's line is the person's", D,
  "\t\tif l.side || l.sig == trace.SignalNone && !speaks(l.orig, marked) {\n",
  "\t\tif l.sig == trace.SignalNone && !speaks(l.orig, marked) {\n", "TestCorrection_OnlyThePerson")
m("LEARN-2 an unmarked line never spends credit", D,
  "\treturn o == trace.OriginPerson || o == trace.OriginUnknown && !marked\n", "\treturn o == trace.OriginPerson\n", "TestCorrection_OnlyThePerson")
m("LEARN-2 an unmarked line spends credit in a marked session", D,
  "\treturn o == trace.OriginPerson || o == trace.OriginUnknown && !marked\n", "\treturn o == trace.OriginPerson || o == trace.OriginUnknown\n", "TestCorrection_OnlyThePerson")
m("LEARN-2 a delivered queued prompt is read twice", D,
  "\t\t\tcase pending[t] > 0:\n", "\t\t\tcase pending[t] > 9:\n", "TestCorrection_AQueuedPrompt")
m("LEARN-2 a queued prompt waits forever", D,
  "\t\t\tdefault:\n\t\t\t\tclear(pending)\n", "\t\t\tdefault:\n", "TestCorrection_AQueuedPrompt")

# The fingerprint.
m("LEARN-2 a line a passing run prints is picked", F,
  "\t\tif _, ok := seen[t]; ok {\n", "\t\tif _, ok := seen[t]; ok && false {\n", "TestFingerprint_BaselineAndTies")
m("LEARN-2 a tie goes to the earlier line", F,
  "\t\tif n < minFixed || min(n, rankCap) < most {\n", "\t\tif n < minFixed || min(n, rankCap) <= most {\n", "TestFingerprint_BaselineAndTies")
m("LEARN-2 a two-word line is too short", F,
  "const minFixed = 2\n", "const minFixed = 3\n", "TestFingerprint_BaselineAndTies")
m("LEARN-2 a hex id is a fixed word", F,
  "\tif len(w) >= 8 && strings.Trim(", "\tif len(w) >= 800 && strings.Trim(", "TestFingerprint_StableAcrossWhatVaries")
m("LEARN-2 decoration is a word", F,
  "\t\t\tcontinue // punctuation or a rule of symbols: decoration, not a word\n",
  "\t\t\t// punctuation or a rule of symbols: decoration, not a word\n", "TestPython_")

# The command, the scope and the paths.
m("LEARN-2 a wrapper is the program", C,
  "\t\tcase wrapper(path.Base(words[0])):\n", "\t\tcase false:\n", "TestCommandSig")
m("LEARN-2 the verb has no cap", C,
  "\t\t\tif !wordShaped(w) || len(verbs) == 2 {\n", "\t\t\tif !wordShaped(w) || len(verbs) == 3 {\n", "TestCommandSig")
m("LEARN-2 a wrapper's flag value is the program", C,
  "\t\tcase valueFlag(wrapper, w) && len(words) > 1:\n", "\t\tcase false:\n", "TestCommandSig")
m("LEARN-2 a word of duration letters is a number", C,
  "\tif w == \"\" || w[0] < '0' || w[0] > '9' {\n", "\tif w == \"\" {\n", "TestIsNumber")
m("LEARN-2 a long flag's value is the program", C,
  "\t\t\t\"--user\", \"--group\",", "\t\t\t\"--usr\", \"--group\",", "TestCommandSig")
m("LEARN-2 a subshell's parenthesis is the program", C,
  "\t\twords[0] = strings.TrimLeft(words[0], \"(\")\n", "\t\twords[0] = strings.TrimLeft(words[0], \"\")\n", "TestCommandSig")
m("LEARN-2 a loop header is the program", C,
  "\t\twords := unwrap(grammar(fields(seg)))\n", "\t\twords := unwrap(fields(seg))\n", "TestCommandSig")
m("LEARN-2 a part of a file is another path", C,
  "\t\t\tif i := strings.Index(w, \"::\"); i > 0 {\n", "\t\t\tif i := strings.Index(w, \"::\"); i > 0 && false {\n", "TestActFailure_ARerunNarrowed")
m("LEARN-2 a pattern below a directory is another path", C,
  "\t\t\tw = strings.TrimSuffix(w, \"/...\")\n", "", "TestActFailure_ARerunNarrowed")
m("LEARN-2 a quoted message is a path", C,
  "\t\t\tif strings.ContainsFunc(w, unicode.IsSpace) {\n", "\t\t\tif false {\n", "TestCorrection_AQuotedMessage")
m("LEARN-2 a setup segment is the program", C,
  "\t\tif len(words) == 0 || setup(words[0]) {\n", "\t\tif len(words) == 0 {\n", "TestCommandSig")
m("LEARN-2 a scope runs deeper than three levels", S,
  "const maxScopeDepth = 3\n", "const maxScopeDepth = 4\n", "TestScopeOf")
m("LEARN-2 the root itself is a path in scope", S,
  "\t\tif ok && r != \".\" && !seen[r] {\n", "\t\tif ok && !seen[r] {\n", "TestCommandPaths")

# The verb, the paths a command names, and the line a fingerprint reads.
m("LEARN-2 a flag's value is a verb word", C,
  "\t\t\t\tif len(verbs) > 0 {\n\t\t\t\t\tbreak\n", "\t\t\t\tif len(verbs) > 9 {\n\t\t\t\t\tbreak\n", "TestCommandSig")
m("LEARN-2 a leading flag's number ends the verb", C,
  "\t\t\tif flag && isNumber(w) {\n", "\t\t\tif flag && isNumber(w) && false {\n", "TestCommandSig")
m("LEARN-2 a URL is a path", C,
  "if strings.Contains(w, \"://\") || strings.Contains(w, \"@\") {", "if false || strings.Contains(w, \"@\") {", "TestPathWords")
m("LEARN-2 an address is a path", C,
  "if strings.Contains(w, \"://\") || strings.Contains(w, \"@\") {", "if strings.Contains(w, \"://\") || false {", "TestPathWords")
m("LEARN-2 a redirection's target is a path", C,
  "\t\t\t\ttarget = glued == \"\"\n", "\t\t\t\ttarget = glued == \"\" && false\n", "TestPathWords")
m("LEARN-2 a target glued to its redirection is a path", C,
  "\t\t\tif op, glued := redirection(w); op {\n", "\t\t\tif op, glued := redirection(w); op && glued == \"\" {\n", "TestPathWords")
m("LEARN-2 a here-document's body is words", C,
  "\t\t\topen = true\n", "\t\t\topen = false\n", "TestPathWords")
m("LEARN-2 pushd moves nowhere", C,
  "(g[0] == \"cd\" || g[0] == \"pushd\")", "(g[0] == \"cd\" || g[0] == \"pushd\\x00\")", "TestPathWords")
m("LEARN-2 an absolute cd is joined", C,
  "\t\t\t\tdir = to\n", "\t\t\t\tdir = path.Join(dir, to)\n", "TestPathWords")
m("LEARN-2 a relative cd replaces the directory", C,
  "\t\t\t\tdir = path.Join(filepath.ToSlash(dir), filepath.ToSlash(to))\n", "\t\t\t\tdir = filepath.ToSlash(to)\n", "TestPathWords")
m("LEARN-2 a cd to an unknown place is read in the old one", C,
  "\t\t\tif to == \"\" || strings.HasPrefix(to, \"~\") || strings.ContainsAny(to, \"$`\") {\n",
  "\t\t\tif to == \"\" {\n", "TestPathWords")
m("LEARN-2 an anchored word needs evidence", S,
  "\tif anchored(w.word) {\n\t\treturn true\n", "\tif anchored(w.word) && false {\n\t\treturn true\n", "TestCommandPaths")
m("LEARN-2 a word with a slash needs no evidence", S,
  "\t\treturn ok && ev.dirs[r]\n", "\t\treturn ok || ev.dirs[r]\n", "TestCommandPaths")
m("LEARN-2 a bare file name needs no evidence", S,
  "\treturn ok && ev.files[r]\n", "\treturn ok || ev.files[r]\n", "TestCommandPaths")
m("LEARN-2 a file a call names is no evidence", S,
  "\t\t\t\tev.files[r], ev.dirs[r] = true, true\n", "\t\t\t\tev.files[r], ev.dirs[r] = false, true\n", "TestCommandPaths")
m("LEARN-2 a directory above a named file is no evidence", S,
  "\t\t\tev.dirs[d] = true\n", "\t\t\tev.dirs[d] = false\n", "TestCommandPaths")
m("LEARN-2 an anchored command word is no evidence", S,
  "\t\t\tif r, ok := s.under(w.dir, w.word); ok && anchored(w.word) {\n",
  "\t\t\tif r, ok := s.under(w.dir, w.word); ok && anchored(w.word) && false {\n", "TestCommandPaths")
m("LEARN-2 the step's working directory is not read", S,
  "\t\t\t\tcwd: st.Cwd, at: st.At,", "\t\t\t\tcwd: \"\", at: st.At,", "TestCommandPaths")
m("LEARN-2 a call's relative path is read at the root", S,
  "\t\tadd(s.under(a.cwd, p))\n", "\t\tadd(s.under(\"\", p))\n", "TestCommandPaths")
m("LEARN-2 a name with two leading dots is outside", S,
  "\treturn r == \"..\" || strings.HasPrefix(r, \"../\")\n", "\treturn strings.HasPrefix(r, \"..\")\n", "TestRel")
m("LEARN-2 a colour code is a word", F,
  "\t\tcase i+1 < len(s) && s[i+1] == '[':\n", "\t\tcase i+1 < len(s) && s[i+1] == '[' && false:\n", "TestFingerprint_AsTheTerminalShowsIt")
m("LEARN-2 a window title is a word", F,
  "\t\tcase i+1 < len(s) && s[i+1] == ']':\n", "\t\tcase i+1 < len(s) && s[i+1] == ']' && false:\n", "TestFingerprint_AsTheTerminalShowsIt")
m("LEARN-2 a redrawn line is every drawing", F,
  "\t\tif j := strings.LastIndexByte(l, '\\r'); j >= 0 {\n", "\t\tif j := strings.LastIndexByte(l, '\\r'); j >= 0 && false {\n", "TestFingerprint_AsTheTerminalShowsIt")
m("LEARN-2 a CRLF line is empty", F,
  "\t\tl = strings.TrimSuffix(l, \"\\r\")\n", "\t\tl = strings.TrimSuffix(l, \"\\x00\")\n", "TestFingerprint_AsTheTerminalShowsIt")
m("LEARN-2 a longer line ranks higher", F,
  "const rankCap = 6\n", "const rankCap = 60\n", "TestFingerprint_AsTheTerminalShowsIt")

# The adapter's content fields.
m("LEARN-2 a call's content is not read", T,
  "\t\t\tif content {\n\t\t\t\tfill(s.Call)\n\t\t\t}\n", "", "TestReadContent_Calls")
m("LEARN-2 a result's output is not read", T,
  "\tif content {\n\t\tr.Output, _, _ = report.ResultClass(b.IsError, b.Content)\n\t}\n", "", "TestReadContent_Outputs")
