# W9 (audit 1), internal/gateinfer and internal/gateout: the commands a CI file
# runs and the lines a runner's output is read by.
C = "internal/gateinfer/ci.go"

m("W9 a command the bound cut is read", C, "\tif cut {\n", "\tif false && cut {\n", "TestW8_ACommandTheBoundCutIsNotRead")
m("W9 a dash-led run block swallows its sibling key", C, "indent+len(text)-len(item)", "indent", "TestW8_ASiblingKeyEndsADashLedRunBlock")
m("W9 a tab-stripping here-document never ends", C, 'strings.TrimPrefix(cmd[i+2:], "-")', "cmd[i+2:]", "TestW8_AHereDocumentsBodyIsNoCommand")
m("W9 a step's directory reaches the next step", C, "if r.step > 0 && (indent < r.step-1", "if false && r.step > 0 && (indent < r.step-1", "TestW8_AStepsWorkingDirectoryIsWhereItRuns")
m("W9 a CRLF run states no time", "internal/gateout/stated.go", "lineMS(lines, trimCR(line))", "lineMS(lines, line)", "TestW8_ACRLFRunStatesTheSameTime")
m("W9 a CRLF skip list is not read", "internal/gateout/skiplist.go", "\t\tline = trimCR(line)\n\t\tswitch {", "\t\tswitch {", "TestW8_ACRLFLineIsReadAsItsLine")
m("W9 a verdict group short of its pair is indexed", "internal/gateout/tally.go", '\tif len(verdict) < 2 {\n\t\treturn ""\n\t}\n', "", "TestW8_APatternGroupShortOfItsPairReadsNothing")
