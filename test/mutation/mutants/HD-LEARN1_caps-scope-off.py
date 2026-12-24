# HD-LEARN1 (PF-HD10, PF-HD11): the learner's two caps, its off switch, and
# the ledger's scope. A write past either cap is refused; a switch value that
# is not exactly "on", or a config that does not read, is off, and off gives
# no lesson; a ledger is named by the repository's origin, by the checkout
# where there is none, and an older one under the checkout's name is kept.
K = "internal/learn/kept.go"
P = "internal/learn/scope.go"
CAPS = "TestHD10_TheLearnerCapsHoldForRowsAndWholeFiles"
CLOSED = "TestHD10_ALearnSwitchFailsClosed"
GIVEN = "TestHD10_LearnOffGivesNoLesson"
ROOM = "\troom := min(CapProjectLearn-inProject, CapTotalLearn-inAll)\n"

# The caps.
m("HD-LEARN1 a project may hold what all may", K,
  ROOM, "\troom := min(CapTotalLearn-inProject, CapTotalLearn-inAll)\n", CAPS)
m("HD-LEARN1 the learner's total cap is doubled", K,
  ROOM, "\troom := min(CapProjectLearn-inProject, 2*CapTotalLearn-inAll)\n", CAPS)
m("HD-LEARN1 a whole file ignores the learner caps", K,
  "\tif int64(len(content)) > room {\n", "\tif false && int64(len(content)) > room {\n", CAPS)

# The switch.
m("HD-LEARN1 a project's mistyped switch is on", "internal/store/config.go",
  "steerSwitchOff(c.LearnProjects[project])", "c.LearnProjects[project] == SwitchOff", CLOSED)
m("HD-LEARN1 an unreadable config is on", "cmd/rashomon/learn_switch.go",
  "\treturn err != nil || c.LearnOffFor(project)\n", "\treturn err == nil && c.LearnOffFor(project)\n", CLOSED)
m("HD-LEARN1 off still gives a lesson with a prompt", "cmd/rashomon/recap_learn.go",
  "if proj.cfgErr == nil && !proj.cfg.LearnOffFor(proj.key) {", "if true || (proj.cfgErr == nil && !proj.cfg.LearnOffFor(proj.key)) {", GIVEN)
m("HD-LEARN1 off still gives a lesson at its trigger", "cmd/rashomon/learn_deliver.go",
  "len(fired) == 0 || learnOff(root, proj) {", "len(fired) == 0 || false && learnOff(root, proj) {", GIVEN)

# The scope.
m("HD-LEARN1 the ledger is always the checkout's", P,
  "\tif ephemeral || rid == \"\" {\n", "\tif true || ephemeral || rid == \"\" {\n", "TestHD11_ClonesOfOneOriginShareALedger")
m("HD-LEARN1 a checkout with no origin leaves its ledger", P,
  "\tif ephemeral || rid == \"\" {\n", "\tif false && ephemeral || rid == \"\" {\n", "TestHD11_NoOriginIsTheCheckout")
m("HD-LEARN1 an older ledger is left for a new one", P,
  "&& present(top, legacy) {", "&& false && present(top, legacy) {", "TestHD11_AnOlderLedgerIsKept")
m("HD-LEARN1 an older ledger hides the origin's", P,
  "\tif !present(top, origin) &&", "\tif (true || !present(top, origin)) &&", "TestHD11_AnOlderLedgerIsKept")
m("HD-LEARN1 sources are looked for by the ledger's folder", P,
  "scopeDir(filepath.Join(storeRoot, DirSources), cwd)", "scopeDir(filepath.Join(storeRoot, DirLearn), cwd)", "TestHD11_SourcesLookUnderSources")
