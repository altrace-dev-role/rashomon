# TRU-4: no terminal, no install without --yes; --yes records watch_yes at
# this build's steer disclosure (STEER-DISCLOSE-YES1, R32); an agent session
# is refused with or without --yes, and the refusal never names --yes.
# The break removes watch.go's only use of steer, so it drops the import
# beside it; without it the mutant does not build, which sweep.py read as red (MASKED-BUILD1).
IMPORTS['TRU-4 a --yes consent holds every note'] = ('cmd/rashomon/watch.go',
  '\t"github.com/altrace-dev-role/rashomon/internal/steer"\n', '')
m("TRU-4 a --yes consent holds every note", "cmd/rashomon/watch.go",
  "\t\tSteerDisclosure: steer.DisclosureVersion,\n", "\t\tSteerDisclosure: 0,\n",
  "TestTRU4_")
m("TRU-4 the agent signal is ignored", "cmd/rashomon/watch.go",
  "\tif signal := selfguard.AgentSignal(os.Getenv); signal != \"\" {\n",
  "\tif signal := selfguard.AgentSignal(os.Getenv); signal == \"never\" {\n",
  "TestTRU4_")
m("TRU-4 CLAUDECODE is not an agent signal", "internal/selfguard/selfguard.go",
  "\t\tif getenv(s.env) != \"\" {\n", "\t\tif s.env != EnvClaudeCode && getenv(s.env) != \"\" {\n",
  "TestTRU4_")
m("TRU-4 the agent refusal names --yes", "cmd/rashomon/watch.go",
  "\"the screen above is yours to agree to\", verb, \"written\"+refusalLeaves(verb))",
  "\"the screen above is yours to agree to\", verb+\" --yes\", \"written\"+refusalLeaves(verb))",
  "TestTRU4_")
m("TRU-4 --yes still asks on the terminal", "cmd/rashomon/watch.go",
  "\tif yes {\n\t\tif _, err := stdout.Write(screen); err != nil {",
  "\tif yes && false {\n\t\tif _, err := stdout.Write(screen); err != nil {",
  "TestTRU4_")
m("TRU-4 entries in place are already watching without consent", "cmd/rashomon/watch.go",
  "\tif !plan.changes && plan.covered {\n", "\tif !plan.changes {\n",
  "TestTRU4_")
m("TRU-4 --yes on a fresh store records no Agent SDK default", "internal/consent/harnesses.go",
  "\tif _, ok := h.sdk[\"record\"]; ok {\n\t\treturn nil\n\t}\n\treturn h.write(SDKRecordPaused)\n", "\t_ = h\n\treturn nil\n",
  "TestTRU4_NonInteractiveWatchNeedsYes")
