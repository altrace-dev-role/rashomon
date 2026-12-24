# FR-31 (rules version 31): a runner's failing summary is read in any Bash
# call that does more than show text. It makes a runner's gate red and a
# delegate's not verified, and nothing else read there is kept.
G = "internal/gateout/gateout.go"
O = "internal/gateout/otherrun.go"
P = "internal/hook/post.go"
S = "internal/shape/shows_text.go"
D = "internal/verify/declared.go"
V = "internal/verify/other_run.go"
RW = "internal/recap/wrapped.go"
REP = "internal/report/testbending.go"
ACC = "TestFR31_AFailingSummaryInAnyWordsClearsThePass"
HOOK = "TestFR31_ACallInAnyWordsKeepsOnlyAFailingSummary"
OTHER = "TestFR31_OtherRunReadsOnlyWhatTheHookKeeps"
RUNS = "TestFR31_ALineThatMayRunSomething"

# gateout: the needles, jest's failing signature, and which record is one.
m("FR-31 ctest's Errors is no needle", O, '[]byte("rror")', '[]byte("error")', "TestFR31_EveryFailingLineHoldsANeedle")
m("FR-31 a killed run is no needle", O, '[]byte("Killed"), ', "", "TestFR31_EveryFailingLineHoldsANeedle")
m("FR-31 a cancelled run is no needle", O, ', []byte("cancelled")', "", "TestFR31_EveryFailingLineHoldsANeedle")
m("FR-31 a failing jest signs nothing", G, " || wrapper && matches(rows[i].failSig, line)", "", "TestFR31_AFailingJestSignsAWrappersOutput")
m("FR-31 a passing jest under npm needs a signature", G,
  "case len(rows[i].sig) > 0, wrapper && len(rows[i].failSig) > 0:", "case len(rows[i].sig) > 0, len(rows[i].failSig) > 0:",
  "TestFR31_AFailingJestSignsAWrappersOutput")
m("FR-31 a record before 31 is read as another run", O, "x.RulesVersion >= shape.AnyWordsRulesVersion", "true", OTHER)
m("FR-31 a pass is another run", O, 'x.GateOutput.Kind == "summary_fail" && ', "", OTHER)
m("FR-31 a gate's own run is another run", O, "\t\t!shape.GateRun(runner, masked, decl.Shape.VerbClass) &&\n", "", OTHER)

# hook: what is read, and what is kept.
m("FR-31 a call in unread words is never read", P, 'else if pl.ToolName == "Bash" && !rec.Backgrounded {', "else if false {", HOOK)
m("FR-31 a background launch's output is read", P, 'pl.ToolName == "Bash" && !rec.Backgrounded {', 'pl.ToolName == "Bash" {', HOOK)
m("FR-31 an old log shown is a run", P, " || shape.ShowsText(pl.ToolName, pl.ToolInput) {", " {", HOOK)
m("FR-31 a pass in unread words is kept", P, 'if out.Kind != "summary_fail" || !gateout.Runner(out.Parser)', "if !gateout.Runner(out.Parser)", HOOK)
m("FR-31 a longer run's log is a run", P, "!gateout.Runner(out.Parser) || longerThanCall(facts, pl.DurationMS) ||", "!gateout.Runner(out.Parser) ||", HOOK)
m("FR-31 an interruption's trace is a failure", P,
  " ||\n\t\ttracedInterrupt(out, facts, rec.Outcome == store.ExecInterrupted) {\n\t\treturn", " {\n\t\treturn", HOOK)

# shape: what only shows text.
m("FR-31 a substitution shows text", S, " || writesIn(toks, 0, len(toks)).substitution", "", RUNS)
m("FR-31 find -exec shows text", S, '"find": {"-exec", "-ok"}', '"find": {}', RUNS)
m("FR-31 awk's system shows text", S, 'strings.Contains(arg, "system") || ', "", RUNS)
AWK = "TestFR31_AwksAlternationIsNoPipe"
m("FR-31 awk's alternation is a pipe", S, "\t\tcase c == '/' && opens:\n", "\t\tcase false && c == '/' && opens:\n", AWK)
m("FR-31 awk's pipe shows text", S, "\t\tcase c == '|':\n\t\t\treturn true\n", "\t\tcase c == '|':\n\t\t\topens = false\n", AWK)
m("FR-31 awk's division opens a regex", S, "\t\tcase c == '/' && opens:\n", "\t\tcase c == '/' && (opens || true):\n", AWK)
m("FR-31 awk's string is read through as a regex", S, "\t\tcase '\"', '\\n':\n", "\t\tcase '\\n':\n", AWK)
m("FR-31 awk's regex runs past its line", S, "\t\tcase '\"', '\\n':\n", "\t\tcase '\"':\n", AWK)
m("FR-31 awk's comment ends in an escaped newline", S, "i < len(s) && s[i] == '\\n' {", "false && i < len(s) && s[i] == '\\n' {", AWK)
m("FR-31 awk's bracket ends at its first ]", S, 'end < 0 || strings.ContainsAny(s[from:from+1+end], "/\\"\\\\[\\n")', "end < 0", AWK)
m("FR-31 git -c shows text", S, '\t\tcase strings.HasPrefix(args[0], "-"):\n\t\t\treturn ""\n', '\t\tcase strings.HasPrefix(args[0], "-"):\n\t\t\targs = args[1:]\n', RUNS)

# shape, rules version 34: what a here-document, awk, sed, fd and bat may hold.
SHOWS = "TestFR31_ALineThatOnlyShowsText"
m("FR-31 a quoted here-document's body is run", S, "if _, expands := hereDocs(toks); expands &&", "if expands, _ := hereDocs(toks); expands &&", SHOWS)
m("FR-31 an unquoted here-document's body is text", S, "hereDocs(toks); expands && strings", "hereDocs(toks); false && expands && strings", RUNS)
m("FR-31 awk's || is a pipe", S, "case c == '|' && i+1 < len(s) && s[i+1] == '|':", "case false && c == '|' && i+1 < len(s) && s[i+1] == '|':", AWK)
m("FR-31 awk's string holds a pipe", S, "case c == '\"' && !divided:", "case false && c == '\"' && !divided:", AWK)
m("FR-31 awk's quote past a slash opens a string", S, "case c == '\"' && !divided:", "case c == '\"':", AWK)
m("FR-31 awk's slash in doubt is a division", S, "opens, divided = false, true", "opens, divided = false, false", AWK)
m("FR-31 awk's string runs past its line", S, "\t\tcase '\\n':\n\t\t\treturn -1\n", "", AWK)
m("FR-31 awk's string runs on at an escaped newline", S, 'if strings.HasPrefix(s[i+1:], "\\n") {', 'if false && strings.HasPrefix(s[i+1:], "\\n") {', AWK)
m("FR-31 awk's file names are read as its program", S, "awkStartsNothing(args[0])", 'awkStartsNothing(strings.Join(args, " "))', AWK)
m("FR-31 awk's -f past its program shows text", S, 'return strings.HasPrefix(arg, "-f") || strings.HasPrefix(arg, "--")\n', 'return strings.HasPrefix(arg, "--")\n', AWK)
m("FR-31 gawk is not awk", S, 'case "awk", "gawk", "mawk", "nawk":', 'case "awk":', AWK)
m("FR-31 sed -i shows text", S, "if rest[0] != 'e' {", "if false && rest[0] != 'e' {", RUNS)
m("FR-31 sed's e command shows text", S, "'g', 'G', 'x', '}':", "'g', 'G', 'x', 'e', '}':", RUNS)
m("FR-31 sed's e flag shows text", S, '"gpiI0123456789")', '"egpiI0123456789")', RUNS)
m("FR-31 a file past sed's -- is a flag", S, "\t\t\t\tflags = false\n", "\t\t\t\tflags = true\n", SHOWS)
m("FR-31 fd's -x in a cluster shows text", S, "strings.IndexByte(arg, refused[1]) > 0", "strings.IndexByte(arg, refused[1]) > len(arg)", RUNS)
m("FR-31 bat's pager shows text", S, '{"--pager"}', "{}", RUNS)

# verify: the red, the doubt, and what neither touches.
m("FR-31 another run binds no gate", D, "wrapper := other || shape.WrapperRun(", "wrapper := shape.WrapperRun(", ACC)
m("FR-31 another run leaves other gates unread", D, "if !c.wrapper || c.other {", "if !c.wrapper {", "TestFR31_AnotherRunnersFailureTouchesNoGate")
m("FR-31 a delegate's gate is never in doubt", V, "return g.delegate && c.failedRun", "return false && c.failedRun", ACC)
m("FR-31 a doubt at another location counts", V, ' && g.location != "" && c.Location == g.location', "", "TestFR31_ADoubtIsTheLastWordOnly")
m("FR-31 a wrapper's failure before 31 is a doubt", V, "e.RulesVersion >= shape.AnyWordsRulesVersion &&", "e.RulesVersion >= shape.AnyWordsRulesVersion-1 &&", "TestFR31_ADoubtIsTheLastWordOnly")
m("FR-31 a doubt outlives a later run", V, "if c == nil || s.LastRun != nil && s.LastRun.Seq > c.Seq {", "if c == nil {", "TestFR31_APassInUnreadWordsClearsNoFailure")
m("FR-31 a doubt before the last edit counts", V, "if s.LastWrite == nil || c.Seq < s.LastWrite.Seq {", "if s.LastWrite == nil {", "TestFR31_ADoubtIsTheLastWordOnly")

# recap and report: what the person reads.
m("FR-31 another command is called a wrapper", RW, "if g.LastRun != nil && g.LastRun.Other {", "if false {", ACC)
m("FR-31 a doubt has no line", RW, "\tcase verify.WrapDoubt:\n", "\tcase verify.WrapNone:\n", ACC)
m("FR-31 another run is not counted", REP, " &&\n\t\t\t!gateout.OtherRun(&d, rec, d.Shape.RunnerDigest, d.Shape.StatusMasked)", "", ACC)
