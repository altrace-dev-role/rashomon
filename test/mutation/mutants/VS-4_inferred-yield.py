# VS-4: an inferred delegate gate nobody made run yields to the project's own
# runner that passed after the last edit (internal/verify/yield.go, card D7).
Y = "internal/verify/yield.go"

m("VS-4 an inferred target never yields", "internal/verify/evaluate.go",
  "\t\t\tyieldInferred(snap.Gates, dgs, idx)\n", "", "TestVS4a_")
m("VS-4 a target an earlier session ran yields", Y,
  "gate == nil || idx != nil && gate.ranBefore(idx)", "gate == nil || false && gate.ranBefore(idx)", "TestVS4a_")
m("VS-4 a target that ran and failed yields", Y,
  "*g.LastRun.ExitCode == exitNotFound", "*g.LastRun.ExitCode != 0", "TestVS4a_")
m("VS-4 a target whose program was not found is owed", Y,
  "\treturn g.State == Red && g.LastRun", "\treturn false && g.LastRun", "TestVS4a_")
m("VS-4 a target whose program was not found reads as a failed test", Y,
  "\t\t\t\tif g.State == Red {", "\t\t\t\tif false && g.State == Red {", "TestVS4a_")
m("VS-4 a stale or failed run takes the requirement", Y,
  "g.State == Green && g.root == root", "g.root == root", "TestVS4a_")
m("VS-4 another delegate takes the requirement", Y,
  "\t\t\tgateout.Runner(gateout.ProgramFor(\"\", g.LastRun.RunnerName.String())) {",
  "\t\t\t(true || gateout.Runner(gateout.ProgramFor(\"\", g.LastRun.RunnerName.String()))) {", "TestVS4a_")
