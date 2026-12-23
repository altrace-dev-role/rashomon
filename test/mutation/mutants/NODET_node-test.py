# NODET (rules version 33): node --test is a test run and a CI step's test
# command; a symbol's short receiver is passed over by the entropy test; and a
# dotted module name marks an endpoint as a test's.
RN = "internal/shape/runner.go"
G = "internal/gateinfer/gateinfer.go"
SC = "internal/steer/render/slot/secret.go"
N = "internal/graph/engine/endpoints.go"
RUNS = "TestTestRunnerIsRecognised"
CI = "TestGI1_NodeTestIsRead"
KEEP = "TestPW1b3_SymbolFactsKeepShortReceivers"
ORDER = "TestEndpoints_Order"

m("NODET node --test is no test run", RN, '\t{"node", "--test"},\n', "", RUNS)
m("NODET any node command is a test run", RN, '\t{"node", "--test"},\n', '\t{"node"},\n', RUNS)
m("NODET the row moves the rows verdictFlags names", RN,
  '\t{"pest"}, {"php", "artisan", "test"}, {"swift", "test"},\n\n\t{"node", "--test"},\n',
  '\t{"node", "--test"},\n\n\t{"pest"}, {"php", "artisan", "test"}, {"swift", "test"},\n', "TestVF1g_EachRowConstantNamesItsRow")
m("NODET a CI step's node --test is not read", G, ', {"node", "--test"},\n', ",\n", CI)
m("NODET a CI step's node on a script is a test command", G, ', {"node", "--test"},\n', ', {"node"},\n', CI)

m("NODET a short receiver is not passed over", SC,
  "len(parts) == 2 && shortReceiver(parts[0])", "false && shortReceiver(parts[0])", KEEP)
m("NODET any receiver is passed over", SC,
  "len(parts) == 2 && shortReceiver(parts[0])", "len(parts) == 2 && (shortReceiver(parts[0]) || true)", KEEP)
m("NODET a receiver of five letters is short", SC, "const maxReceiver = 4\n", "const maxReceiver = 5\n", KEEP)
m("NODET a receiver of four letters is long", SC, "const maxReceiver = 4\n", "const maxReceiver = 3\n", KEEP)
m("NODET a receiver may hold a digit", SC, "\t\tif !isLetter(s[i]) {\n", "\t\tif !isAlnum(s[i]) {\n", KEEP)

DIRS = '"test/", "tests/", "test.", "tests."}'
for mark in ('"test."', '"tests."'):
    m("NODET a name that starts " + mark + " is code", N, DIRS, DIRS.replace(", " + mark, ""), ORDER)
MARKS = '".spec.", ".test_", ".tests."}'
for mark in ('".test_"', '".tests."'):
    m("NODET a name that holds " + mark + " is code", N, MARKS, MARKS.replace(", " + mark, ""), ORDER)
