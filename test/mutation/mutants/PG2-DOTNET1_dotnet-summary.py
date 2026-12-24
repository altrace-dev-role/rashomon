# PG2-DOTNET1 (PF-PG2, rules version 36): dotnet test's output is read by a row
# of its own, by the summary line VSTest prints for each test assembly. Its
# heading says Passed! where no test ran, so the count decides the pass.
T = "internal/gateout/tables.go"
EMPTY = "TestPG2_DotnetAllSkippedIsEmptyRun"

# The empty patterns are read before the pass (matchRow), so a count of 0 let
# into dotnetPass alone changes no reading and would survive. The break moves
# the zero-count line from the empty patterns to the pass ones.
m("PG2-DOTNET1 a run whose every test was skipped passed", T,
  "pass: compile(dotnetPass), fail: compile(dotnetFail, dotnetRunF),\n\t\t\t\tempty: compile(dotnetZero, ",
  "pass: compile(dotnetPass, dotnetZero), fail: compile(dotnetFail, dotnetRunF),\n\t\t\t\tempty: compile(", EMPTY)
m("PG2-DOTNET1 a failed assembly is no failure", T,
  "fail: compile(dotnetFail, dotnetRunF)", "fail: compile(dotnetRunF)", "TestPG2_DotnetSummaryFail")
m("PG2-DOTNET1 a summary with no test passed is no empty run", T,
  "empty: compile(dotnetZero, dotnetNoAv, dotnetTot0)", "empty: compile(dotnetNoAv, dotnetTot0)", EMPTY)
m("PG2-DOTNET1 dotnet is no per-unit runner", T,
  '{program: "dotnet", perUnit: true,', '{program: "dotnet", perUnit: false,', "TestPG2_DotnetIsPerUnit")
m("PG2-DOTNET1 dotnet's summary line signs nothing", T,
  ", sig: compile(dotnetSig)}", "}", "TestPG2_DotnetDelegatedAndWrapped")
