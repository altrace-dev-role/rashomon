# W10C (Wave X-C, review 2), the lines that exit 0 with their last command not
# run or run elsewhere: which stages a `||` may have skipped (guarded.go), which
# lines end a commit, push or pull request window (boundaryAt), and the order
# rules' After (rules_order.go).
G, L = "internal/shape/guarded.go", "internal/shape/leading.go"
W, OR = "internal/verify/windows.go", "internal/verify/rules_order.go"
LIST, LINE = "TestPG13_GuardedIsPastAnOrOfItsList", "TestPG13_ABoundaryIsTheLinesOwnLastCommand"
MOVES, VERB = "TestPG13_ALineThatMovesOnEndsNoWindow", "TestPG13_GitVerbPassesEveryValueOption"

# The walk.
m("W10C a stage past a || is not guarded", G, "case g.toks[e].text == \"||\":\n\t\tg.now = true", "case g.toks[e].text == \"||\":\n\t\tg.now = g.in", LIST)
m("W10C a new list is still past the ||", G, "g.toks[e].text == \"&\":\n\t\tg.now = g.in", "g.toks[e].text == \"&\":\n\t\tg.now = g.now || g.in", LIST)
m("W10C a group past a || is not guarded", G, "\tg.in = g.now\n", "", LIST)
m("W10C a || inside a closed group guards what follows", G, "g.in, g.now = level.in, level.now", "g.in = level.in", LIST)
m("W10C a || inside [[ ]] guards what follows", G, "bareWord(g.toks[from], \"[[\") {", "false && bareWord(g.toks[from], \"[[\") {", LIST)
m("W10C a stage past a case is read as if none were lost", G, "case \"case\":\n\t\t\tg.lost = true", "case \"case\":\n\t\t\tg.lost = false", LIST)
m("W10C a brace closes a paren", G, "if level.closer != closer {", "if false && level.closer != closer {", LIST)
m("W10C a brace past a stage's first word opens nothing", G, "case bareWord(t, \"{\"):", "case false && bareWord(t, \"{\"):", LIST)
m("W10C a keyword that ends its line runs into the next", G, "g.toks[from].nlBefore {\n\t\tg.pos, g.now", "g.toks[from].nlBefore && false {\n\t\tg.pos, g.now", LIST)
m("W10C a line past a close is still past the ||", G, "g.pos, g.now = from, g.in", "g.pos = from", LIST)

# boundaryAt.
m("W10C a commit a || may have skipped ends a window", W, "c.Hidden || c.Guarded || ", "c.Hidden || ", LINE)
m("W10C a commit whose status is hidden ends a window", W, "c.Hidden || c.Guarded || ", "c.Guarded || ", LINE)
m("W10C a commit past an exit ends a window", W, "slices.ContainsFunc(before, endsLine) || ", "false && slices.ContainsFunc(before, endsLine) || ", LINE)
m("W10C a commit's help ends a window", W, " || slices.ContainsFunc(c.Words, asksHelp)", "", LINE)
m("W10C a dry run ends a window", W, "slices.ContainsFunc(c.Words, dryRun) || ", "", LINE)
m("W10C a reported commit ends a window", W, " && !slices.ContainsFunc(words, commitReports)", "", LINE)
m("W10C a push's dry cluster ends a window", W, " && !slices.ContainsFunc(words, dryCluster)", "", LINE)
m("W10C a pull request in the browser ends a window", W, " &&\n\t\t\t!slices.ContainsFunc(words, opensBrowser)", "", LINE)

# Its words, one row each.
m("W10C an exit ends no line", W, "case \"exit\", \"exec\",", "case \"exec\",", LINE)
m("W10C an exec ends no line", W, "case \"exit\", \"exec\",", "case \"exit\",", LINE)
m("W10C a return ends no line", W, "\"return\", \"eval\", \"trap\":", "\"eval\", \"trap\":", LINE)
m("W10C an eval ends no line", W, "\"return\", \"eval\", \"trap\":", "\"return\", \"trap\":", LINE)
m("W10C a trap ends no line", W, "\"return\", \"eval\", \"trap\":", "\"return\", \"eval\":", LINE)
m("W10C a builtin exit ends no line", W, "words[0] == \"builtin\" || ", "", LINE)
m("W10C a command exec ends no line", W, " || words[0] == \"command\"", "", LINE)
m("W10C an option of command hides what it runs", W, "for len(words) > 0 && strings.HasPrefix(words[0], \"-\") {", "for false && len(words) > 0 {", LINE)
m("W10C -h asks no help", W, "w == \"--help\" || w == \"-h\"", "w == \"--help\"", LINE)
m("W10C --help asks no help", W, "w == \"--help\" || w == \"-h\"", "w == \"-h\"", LINE)
m("W10C n past a cluster's start is no dry run", W, "strings.Contains(w, \"n\")", "w[1] == 'n'", LINE)
m("W10C --web opens no browser", W, "if w == \"--web\" || ", "if ", LINE)
m("W10C a cluster's w opens no browser", W, "strings.HasPrefix(strings.TrimLeft(cluster, \"def\"), \"w\")", "cluster == \"w\"", LINE)
m("W10C a base's w opens the browser", W, "strings.HasPrefix(strings.TrimLeft(cluster, \"def\"), \"w\")", "strings.HasPrefix(cluster, \"w\")", LINE)
m("W10C an option cut short is another", W, "len(name) >= len(least) && strings.HasPrefix(long, name)", "len(name) >= len(least) && long == name", LINE)
m("W10C an option's value is part of its name", W, "name, _, _ := strings.Cut(w, \"=\")", "name := w", LINE)
m("W10C any start of an option is the option", W, "len(name) >= len(least) && ", "", LINE)
m("W10C --null reports no commit", W, " || abbreviates(w, \"--null\", \"--nu\")", "", LINE)
m("W10C --porcelain reports no commit", W, " || abbreviates(w, \"--porcelain\", \"--por\")", "", LINE)
m("W10C --long reports no commit", W, "abbreviates(w, \"--long\", \"--l\") || ", "", LINE)
m("W10C --short reports no commit", W, "abbreviates(w, \"--short\", \"--sh\") || ", "", LINE)
m("W10C -z reports no commit", W, "return at > 0 && w[at] == 'z'", "return false && w[at] == 'z'", LINE)
m("W10C a z in a glued message reports a commit", W, "strings.IndexAny(w, \"zmFcCtSu\")", "strings.IndexByte(w, 'z')", LINE)

# Another repository.
m("W10C a line that moves on ends a window", W, "root == \"\" || !movesOn(line, cmds)", "root == \"\" || true", MOVES)
m("W10C with no root a line that moves on ends none", W, "root == \"\" || !movesOn(line, cmds)", "!movesOn(line, cmds)", MOVES)
m("W10C a cd past the leading run moves nowhere", W, "slices.ContainsFunc(c.Words, changesDir) || ", "", MOVES)
m("W10C a git that names its directory moves nowhere", W, "slices.ContainsFunc(c.Words, changesDir) || namesDir(c.Words)", "slices.ContainsFunc(c.Words, changesDir)", MOVES)
m("W10C a leading cd moves on", W, "rest := cmds[min(cds, len(cmds)):]", "rest := cmds[min(cds, 0):]", MOVES)
m("W10C a -C before the commit is the commit's", W, "if gitC && len(rest) == 1 {", "if gitC {", MOVES)
m("W10C a -C the hook read moves on", W, "if gitC && len(rest) == 1 {", "if false && gitC {", MOVES)
m("W10C a commit's own -C names a directory", W, "slices.ContainsFunc(words[:verb], func", "slices.ContainsFunc(words, func", MOVES)
m("W10C a -C the hook did not read is read", L, "return len(dirs), dir != \"\"", "return len(dirs), dir != \"\" || strings.HasPrefix(line, \"git -C\")", MOVES)
m("W10C a bare --exec-path runs the verb after it", W, "case w == \"--exec-path\":\n\t\t\treturn 0\n", "", VERB)

# The order rules' After.
m("W10C an after a || may have skipped is a green after", OR, "if c.Hidden || c.Guarded {", "if c.Hidden {", "TestW8_AnAfterThatIsNoRunnerHidesItsStatusTheSame")
