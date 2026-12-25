# W11 (Wave XI, audit 2): what `rashomon diagnose` and `rashomon why --redact`
# print, what a diagnosis counts of its window and its compactions, and the two
# hook reads whose bound was off by a listing and by a byte. One break per
# finding at the least; W11-A2-L3 is another branch's.
P, H = "internal/diagnose/preview.go", "internal/diagnose/checks.go"
J, D = "internal/diagnose/project.go", "internal/diagnose/diagnose.go"
S, T = "internal/diagnose/session.go", "internal/diagnose/render.go"
W, B = "internal/report/why.go", "internal/brief/walk.go"
SIGN, TYPED = "TestRoute_ARefusalWhoseNameOpensWithASignIsABoundary", "TestMask_ACheckTypedPropertyIsInNoGateIDTitleOrPack"
KEY, BYTE = "TestRP2zm_RedactWhyDigestsAPathInTheKey", "TestText_APathPutsNoControlByteOnTheTerminal"
BARE, PULL = "TestW11_ABareRootPastTheWalksCapIsNotListed", "TestFinding_NamesOnlyThePullRequestTheCommitWentTo"
CUT, TOLD = "TestRoute_AFailureIsLaidToTheCompactionThatDroppedARule", "TestExposed_CountsTheWindowAlone"
SPEC = "TestRun_AMalformedSpecIsNoneAndSaidSo"

# H1, H2, H3: a crash, and what a shared form names.
m("W11 an id's last byte is read before its length", P, "case len(b) > len(head) && b[len(b)-1] != '-':", "case b[len(b)-1] != '-' && len(b) > len(head):", SIGN)
m("W11 a gate is drafted of a typed property", P, "\tif hidden {\n\t\treturn\n\t}\n", "", TYPED)
m("W11 a gate not drafted is not explained", P, "\tcase hidden:\n", "\tcase false && hidden:\n", TYPED)
m("W11 a masked check is titled as it was typed", H, "program: r.shown(), runner: r,", "program: name, runner: r,", TYPED)
m("W11 why --redact keeps the line's key", W, "\t\tout.Key = redactGateKey(v.Key, key)\n", "", KEY + "|TestRP2zm_RedactWhyDigestsAGateId")
m("W11 why --redact digests a lesson's id", W, 'if v.Source.Kind != "lesson" {', "if true {", KEY)

# M1, M2: a terminal, and a folder's name.
m("W11 a cluster's folder reaches the terminal as it is", T, "line(c.Where, 300)", "c.Where", BYTE)
m("W11 a rule's paths reach the terminal as they are", T, 'line(strings.Join(c.Rule.Paths, ", "), 300)', 'strings.Join(c.Rule.Paths, ", ")', BYTE)
m("W11 a repository's name reaches the terminal as it is", T, "line(r.Repo, 300)", "r.Repo", BYTE)
m("W11 a warning reaches the terminal as it is", T, '"Warning: %s\\n", line(s, 300)', '"Warning: %s\\n", s', BYTE)
m("W11 a gate's words reach the terminal as they are", T, "line(join(c.Gate.Argv), 300)", "join(c.Gate.Argv)", BYTE)
m("W11 a rule's words reach the terminal as they are", T, "line(join(c.Rule.Command.Argv), 300)", "join(c.Rule.Command.Argv)", BYTE)
m("W11 an origin that is a folder is named by its path", J, 'if isLocalOrigin(p.repo) || baseline.OriginIsLocal(root) {', 'if false && (isLocalOrigin(p.repo) || baseline.OriginIsLocal(root)) {', "TestRepo_ALocalOriginIsADigest")
m("W11 an interrupt is pinned on a subagent call", "internal/episode/session.go", "\t\t\tif !st.Sidechain {\n\t\t\t\tlastMain = len(s.acts)\n\t\t\t}\n", "\t\t\tlastMain = len(s.acts)\n", "TestW11_AnInterruptFollowsTheMainCallNotASubagents")

# M3, L2: the two hook reads.
m("W11 a bare root is listed whole", B, "\tentries, ok := listed(root)\n\tif !ok {\n", "\tentries, err := os.ReadDir(root)\n\tif err != nil {\n", BARE)
m("W11 a root of as many entries as the walk reads is not listed", B, "for len(out) <= MaxWalkEntries {", "for len(out) < MaxWalkEntries {", BARE)
m("W11 the end of a listing is a failure of it", B, "return out, errors.Is(err, io.EOF)", "return out, false && errors.Is(err, io.EOF)", BARE)
m("W11 a boundary that begins the tail is cut", "internal/directive/boundary.go", "fi.Size()-TailBytes-1", "fi.Size()-TailBytes", "TestW11_ABoundaryThatBeginsTheTailIsSeen")

# M4: a fix's pull request.
m("W11 another repository's pull request is the fix's", H, "err == nil && m[1] == repo {", "err == nil && (true || m[1] == repo) {", PULL)
m("W11 a pull request looked at is the fix's", H, "|| !publishes(command) {", "|| false && !publishes(command) {", PULL)
m("W11 a pull request is every earlier commit's", H, "\t\t\thave[len(have)-1].pr = n\n", "\t\t\tfor i := range have {\n\t\t\t\thave[i].pr = n\n\t\t\t}\n", PULL)
m("W11 a commit's pull request is the last one opened", H, "|| have[len(have)-1].pr != 0 ||", "|| false && have[len(have)-1].pr != 0 ||", PULL)

# M5, L1, L6: what is laid to a compaction, and what is in the window.
m("W11 a failure is laid to the first compaction", S, "s.cut, s.dropped = x.Cuts[i].At, true", "s.cut, s.dropped = x.Cuts[0].At, true", CUT)
m("W11 a failure of an outside tool counts from any day", S, "if w.holds(x.External[i].At) {", "if true || w.holds(x.External[i].At) {", "TestExternal_CountsTheWindowAlone")
m("W11 a note counts from any day", J, "if l.AtUnixMS == 0 || w.holds(", "if true || l.AtUnixMS == 0 || w.holds(", TOLD)
m("W11 a note with no stamp is outside the window", J, "if l.AtUnixMS == 0 || w.holds(", "if w.holds(", TOLD)

# L4, L5, L7: what could not be read or written.
m("W11 a folder that does not open is not said", D, '\t\twarnings = append(warnings, "The report is incomplete, since some sessions could not be listed: "+err.Error())\n', "", "TestRun_SaysWhichSessionsItCouldNotList")
m("W11 an oversized pack is refused half written", "internal/diagnose/pack.go", "if len(content[i]) > packMax {", "if false && len(content[i]) > packMax {", "TestWritePack_AnOversizedFileLeavesNothing")
m("W11 a malformed spec ends the diagnosis", D, "\tp := readProject(o.Project)\n", "\tp := readProject(o.Project)\n\tif len(p.warnings) > 0 {\n\t\treturn Report{}, errors.New(p.warnings[0])\n\t}\n", SPEC)
m("W11 a malformed spec is not said", D, "\twarnings := p.warnings\n", "\tvar warnings []string\n", SPEC)
