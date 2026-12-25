# W10 (Wave IX-B and IX-C), the contract reader's caps, an index's stages and
# the amnesia score's two ends.
#
# "a long route is cut again" and "a long path is joined" fail by time: LONG
# gives each file 10 s, and by estimate they take over a minute.
C, RC = "internal/graph/lang/treesit/contract.go", "internal/graph/lang/treesit/records.go"
G, AM = "internal/gitindex/gitindex.go", "internal/xray/amnesia.go"
LONG = "TestW9C_ALongStringIsNotReadOnceForEachCallThatFindsIt"
ARGS, EDIT = "TestW9_WhatArgumentsHoldIsFoundWhereItWas", "TestW9C_AnEditReadsNoContract"
FORMS, REFUSE, ZERO = "TestParseForms", "TestParseRefusals", "TestADroppedRuleIsNeverAScoreOfZero"

m("W10 a contract's name has no bound", C, "len(c.Name) > maxContractBytes || len(c.Method) > maxMethodBytes", "len(c.Method) > maxMethodBytes", ARGS)
m("W10 a contract's method has no bound", C, "len(c.Name) > maxContractBytes || len(c.Method) > maxMethodBytes", "len(c.Name) > maxContractBytes", LONG)
m("W10 a long method is copied for each request around it", C, "if len(text) > maxMethodBytes {", "if false && len(text) > maxMethodBytes {", LONG)
m("W10 a long route is cut again for each method", C, "\tif len(path) > maxContractBytes {\n\t\treturn // no route of it is kept (contract)\n\t}\n", "", LONG)
m("W10 a route is measured with its query", C, "path := route(r.t[args[0][0]].text)", "path := r.t[args[0][0]].text", LONG)
m("W10 a topic at the cap is none", C, "if len(s) > maxContractBytes {", "if len(s) >= maxContractBytes {", LONG)
m("W10 a long path is joined for each annotation around it", C, "if len(base) > maxContractBytes || len(path) > maxContractBytes {", "if len(base) > maxContractBytes {", LONG)
m("W10 the first class's path is lost to its routes", C, "if p := pre.in.at(r.t[i].at); p >= 0 {", "if p := pre.in.at(r.t[i].at); p > 0 {", ARGS)
m("W10 an edit reads a file's contracts", RC, "scanParts(rel, content, whole, whole)", "scanParts(rel, content, true, whole)", EDIT)
m("W10 a merged name may have stages", G, "if order == 0 && prevStage == 0 {", "if false && order == 0 && prevStage == 0 {", REFUSE)
m("W10 a name with stages is refused", G, "if order == 0 && prevStage == 0 {", "if order == 0 {", FORMS)
m("W10 a name repeated at its stage is in order", G, "ent.stage <= prevStage", "ent.stage < prevStage", REFUSE)
m("W10 one rule dropped of many scores none", AM, "if a.Dropped > 0 && a.Score == 0 {", "if false && a.Dropped > 0 && a.Score == 0 {", ZERO)
m("W10 one rule kept of many scores all dropped", AM, "if a.Dropped < a.Checks && a.Score == 100 {", "if false && a.Dropped < a.Checks && a.Score == 100 {", ZERO)
m("W10 every rule dropped never scores 100", AM, "a.Dropped < a.Checks && a.Score == 100", "a.Score == 100", ZERO)
m("W10 a score is rounded up", AM, "a.Checks/2", "a.Checks", "TestAmnesiaCountsWhatEachLaterSummaryLeftOut")

# NEW_TEST needed, so no rows:
#  - amnesia.go `(a.Dropped*100 + a.Checks/2) / a.Checks` to
#    `a.Dropped * 100 / a.Checks`: 16 of 20 is 80 either way, and the ends are
#    clamped. Test 2 of 3 dropped: 67, where the cut-off gives 66.
#  - contract.go's `len(base) > maxContractBytes ||` dropped: contract() refuses
#    the route anyway, so only time tells. Test one long class path over many
#    annotated methods.
#  - `const maxMethodBytes = 32` and `const maxContractBytes = 1024`: the tests
#    count by the constants. Write the numbers out in one.
