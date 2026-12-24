# SG-2: a guarded command's second check. With no agent's variable set, a
# declaration recorded in the last 120 s that ran rashomon, or whose command
# names rashomon and the verb, refuses the command as the first check does.
# One break per promise: the window's two ends, what names rashomon, the kind
# of record, what is read of a store, failing open, the refusal's words, and
# the wiring in cmd/rashomon.
G = "internal/selfguard/selfguard.go"
WINDOW = "TestSG2_ADeclarationIsASignalForTheWindow"
READS = "TestSG2_ReadsNoMoreThanItMust"

m("SG-2 a call of any age is a signal", G, "d.RecordedAtMS >= oldest && ", "", WINDOW)
m("SG-2 a stamp from any future is a signal", G, "d.RecordedAtMS <= newest && ", "", WINDOW)
m("SG-2 the window is a minute", G, "const RecentWindow = 120 * time.Second\n", "const RecentWindow = 60 * time.Second\n", WINDOW)
m("SG-2 no skew is allowed", G, "const clockSkew = 5 * time.Second\n", "const clockSkew = 0 * time.Second\n", WINDOW)
m("SG-2 any program is rashomon", G, "*d.Shape.Program == binaryName {\n", "*d.Shape.Program != \"\" {\n", WINDOW)
m("SG-2 the program is not read", G, "*d.Shape.Program == binaryName {\n", "*d.Shape.Program == binaryName && false {\n", WINDOW)
m("SG-2 a command naming the verb alone counts", G, "strings.Contains(*d.Command, binaryName) && ", "", WINDOW)
m("SG-2 a command naming another verb counts", G, " && strings.Contains(*d.Command, verb)\n", "\n", WINDOW)
m("SG-2 a record of any kind is a declaration", G, "\t\tif d.Type != store.TypeDeclaration {\n", "\t\tif d.Type == \"\" && false {\n",
  "TestSG2_OnlyADeclarationCounts")
m("SG-2 a file last written before the window is read", G, " || info.ModTime().Before(oldest) {\n",
  " || info.ModTime().Before(oldest) && false {\n", READS)
m("SG-2 a long file is read from its start", G, "over > 0 {\n", "over > 0 && false {\n", READS)
m("SG-2 a missing store is a signal", G, "\t\treturn \"\"\n\t}\n\toldest, newest :=",
  "\t\treturn SignalRecentDeclaration\n\t}\n\toldest, newest :=", "TestSG2_AStoreThatCannotBeReadIsNoSignal")
m("SG-2 the refusal speaks of a variable", G, "\tif signal == SignalRecentDeclaration {\n",
  "\tif signal == SignalRecentDeclaration && false {\n", "TestSG2_TheRefusalSaysWhatWasRecorded")

# The wiring: every command through refuseRecentIn, then one command for each
# way a site asks, and the screen the consent refusal speaks of.
R = "cmd/rashomon/recent_agent.go"
WIRED = "TestSG2_ARecentCallRefusesTheGuardedCommands"
m("SG-2 no command refuses on a recent call", R, "\tif signal == \"\" {\n", "\tif signal != \"never\" {\n", WIRED)
m("SG-2 the consent refusal prints no screen", R, "stdout.Write(screen)", "stdout.Write(screen[:0])",
  "TestSG2_ARecentCallRefusesTheConsentScreen")
m("SG-2 askConsent goes on past a recent call", "cmd/rashomon/watch.go",
  "\tif err := refuseRecentScreen(verb, screen, stdout); err != nil {\n",
  "\tif err := refuseRecentScreen(verb, screen, stdout); err != nil && false {\n", "TestSG2_ARecentCallRefusesTheConsentScreen")
m("SG-2 pause runs after a recent call", "cmd/rashomon/main.go",
  "personsRoot(\"pause stops the recording of your sessions until you resume it\", \"pause\", \"written\")",
  "store.DefaultRoot()", WIRED + "|TestSG2_EveryGuardHasItsSecondCheck")
m("SG-2 detach runs after a recent call", "cmd/rashomon/detach.go",
  "detachCommand(installID, all, force), \"written\"); err != nil {\n",
  "detachCommand(installID, all, force), \"written\"); err != nil && false {\n", WIRED)
