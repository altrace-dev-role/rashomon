# VS-3: a run's outcome is the worst word its output holds: a file that did
# not load under passing tests, a target of no test, a failure on the other
# stream (internal/gateout/tables.go, internal/hook/worstoutput.go); and
# node --test is a runner by its own words.
T = "internal/gateout/tables.go"
W = "internal/hook/worstoutput.go"
G = "internal/hook/gateoutput.go"

m("VS-3 jest's failed suite is no failure", T,
  ", `^Test Suites:.*\\b[1-9]\\d* failed`),", "),", "TestVS3a_")
m("VS-3 a script's jest is not signed by its failed suite", T,
  ", `^Test Suites:\\s+(\\d+ \\w+, )*[1-9]\\d* failed, (\\d+ \\w+, )*\\d+ (of \\d+ )?total$`)", ")", "TestVS3a_")
m("VS-3 vitest's failed file is no failure", T,
  ", `^\\s*Test Files\\s+.*\\b[1-9]\\d* failed`)", ")", "TestVS3a_")
m("VS-3 jest passes with no test", T,
  "pass: compile(`^Tests:.*\\b[1-9]\\d* passed`)", "pass: compile(`^Tests:.*\\d+ passed`)", "TestVS3a_")
# A line of no test is matched as one before it is matched as a pass, so the
# pass's own count shows only where the empty form is gone too.
m("VS-3 cargo passes with no test", T,
  "pass: compile(`^test result: ok\\. [1-9]\\d* passed`), empty: compile(`^test result: ok\\. 0 passed`),",
  "pass: compile(`^test result: ok`),", "TestVS3a_")
m("VS-3 cargo's run of no test says nothing", T,
  " empty: compile(`^test result: ok\\. 0 passed`),", "", "TestVS3a_")
m("VS-3 stderr is read only where stdout says nothing", G,
  "i > 0 && out.Kind == \"summary_fail\"", "i > 0 && out.Kind != \"no_summary\"", "TestVS3b_")
m("VS-3 the last stream's words stand", W,
  "return outputRank(next) > outputRank(out)", "return outputRank(next) > 0", "TestVS3b_")
m("VS-3 a pass on stderr outranks a failure", W,
  "\t\treturn 4\n", "\t\treturn 0\n", "TestVS3b_")
m("VS-3 an empty run stands over a pass", W,
  "\t\treturn 2\n", "\t\treturn 1\n", "TestVS3b_")
m("VS-3 node --test is no runner", "internal/shape/runner.go",
  "\n\t{\"node\", \"--test\"},\n", "", "TestTestRunnerIsRecognised|TestRulesVersion_RunnerLists")
m("VS-3 a CI step's node --test names no gate", "internal/gateinfer/gateinfer.go",
  "\t{\"node\", \"--test\"},\n", "", "TestVS3c_")
