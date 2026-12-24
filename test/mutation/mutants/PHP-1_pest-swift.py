# PHP-1 (rules version 32): pest, php artisan test and swift test are test runs,
# with the words that run no test and the flags that change no verdict, and
# gateout reads what each prints: Pest's recap and laravel/pao's JSON line by one
# row, and the total XCTest prints for the whole run by another.
P = "internal/gateout/pest.go"
SW = "internal/gateout/swift.go"
Y = "internal/gateout/tally.go"
T = "internal/gateout/tables.go"
RN = "internal/shape/runner.go"
V = "internal/shape/verb.go"
F = "internal/shape/verdict_flags.go"
R1 = "TestPHP1_PestIsReadByItsRecap"
R2 = "TestPHP1_AnOutputWithNoRecapSaysNothing"
R3 = "TestPHP1_TheRecapIsReadWhole"
S1 = "TestSWT1_SwiftTestIsReadByItsTotal"
S2 = "TestSWT1_ATotalNeedsItsHeading"
S3 = "TestSWT1_SwiftTestingSaysTestsRanAndWhichFailed"
HK = "TestPHP1_PestAndSwiftAreReadThroughATail"
OF = "TestPHP1_AFilteredRunIsPartOfTheGate"
NR = "TestTestClassRefusesWhatDoesNotRunTests"

# The recap.
m("PHP-1 no colour code between the recap's words", P, 'pestInk  = `(?:\\x1b\\[[\\d;]*m)*`', 'pestInk  = ``', R1)
m("PHP-1 a failed count of none is a failure", P, '`)*[1-9]\\d* failed`', '`)*\\d+ failed`', R3)
m("PHP-1 the recap is read by its start alone", P, "pestTail = `(?:, [^()]+)?\\)` + pestInk + `$`", "pestTail = ``", R3)
m("PHP-1 a plugin's extra ends the recap", P, 'pestTail = `(?:, [^()]+)?\\)`', 'pestTail = `\\)`', R3)
m("PHP-1 a recap with a failed test can pass", P, "pestNotFailed = `\\d+ (?:deprecated|", "pestNotFailed = `\\d+ (?:failed|deprecated|", R1 + "|" + R3)
m("PHP-1 a risky test that asserted is none", P, "pestInk + ` \\(0 assertions` + pestTail", "pestInk + ` \\(\\d+ assertions` + pestTail", R3)
m("PHP-1 the recap is not indented", P, "pestHead = `^  ` + pestInk + `Tests:`", "pestHead = `^ *` + pestInk + `Tests:`", R3)
m("PHP-1 a run of skipped tests is no empty run", T, "empty: compile(pestNone, pestNoneRisky,", "empty: compile(pestNoneRisky,", R1 + "|" + R3)
m("PHP-1 a run that asserted nothing is no empty run", T, "compile(pestNone, pestNoneRisky, pestNoTests", "compile(pestNone, pestNoTests", R1)
m("PHP-1 no tests found is no empty run", T, "pestNoneRisky, pestNoTests, paoNone)", "pestNoneRisky, paoNone)", R2)
m("PHP-1 the recap signs nothing", T, "compile(pestRecap, paoTool", "compile(paoTool", R1)
m("PHP-1 the row has no other word", T, '{program: "pest", alias: "artisan", ', '{program: "pest", ', R1)

# The JSON line.
m("PHP-1 the JSON line signs nothing", T, 'compile(pestRecap, paoTool+`"(?:passed|failed)","tests":\\d+,`)', "compile(pestRecap)", R1)
m("PHP-1 a failed JSON line is no failure", T, 'compile(pestFailed, paoTool+`"failed"`)', "compile(pestFailed)", R1 + "|" + R3)
m("PHP-1 a JSON run that found no test is no empty run", T, "pestNoTests, paoNone)", "pestNoTests)", R1)
m("PHP-1 a filter that matched none is a failure", P, 'paoNone = paoTool + `"(?:passed|failed)"', 'paoNone = paoTool + `"passed"', R1)
m("PHP-1 another tool's JSON line is read", P, '"(?:phpunit|pest|paratest)"', '"(?:phpunit|pest|paratest|phpstan)"', R3)
m("PHP-1 a JSON line cut off passes", P, '`"passed","tests":(\\d+),"passed":\\d+,"assertions":[1-9]\\d*,"duration_ms":\\d+` + paoUnchecked + `(?:,.*)?\\}$`',
  '`"passed","tests":(\\d+),"passed":\\d+,"assertions":[1-9]\\d*,"dur`', R1 + "|" + R3)
m("PHP-1 a risky test of a run with no assertion ran", P, '(?:,.*?"risky":(\\d+))?', '', R1 + "|" + R3)
m("PHP-1 an incomplete JSON test ran", P, '(?:,"incomplete":(\\d+))?`', '(?:,"incomplete":\\d+)?`', R1 + "|" + R3)

# The count.
m("PHP-1 only the first of the counts is taken off", Y, "\t\tsum += count\n\t}\n", "\t\tsum += count\n\t\tbreak\n\t}\n", R1 + "|" + R3)
m("PHP-1 only the last of the counts is taken off", Y, "\t\tsum += count\n", "\t\tsum = count\n", R3)

# swift test's total.
m("PHP-1 a suite's heading is the run's", SW, "'(?:All|Selected) tests' passed`", "'.+' passed`", S1 + "|" + S2)
m("PHP-1 a filtered run has no total", SW, "'(?:All|Selected) tests'", "'All tests'", S1)
m("PHP-1 the total is not read", Y, "if len(row.total) > 0 && row.total[0].Match(line) {", "if false && len(row.total) > 0 && row.total[0].Match(line) {", S1)
m("PHP-1 a total of skipped tests is a pass", Y, "\tcase skipped == tests:\n\t\treturn \"empty\"\n\t}\n\treturn \"pass\"\n}\n\n// unchecked",
  "\tcase tests == 0:\n\t\treturn \"empty\"\n\t}\n\treturn \"pass\"\n}\n\n// unchecked", S1 + "|" + S2)
m("PHP-1 more skipped than counted is read in a total", Y, "uncheckedCount(line, at)\n\tswitch {\n\tcase !ok || !known || skipped > tests:",
  "uncheckedCount(line, at)\n\tswitch {\n\tcase !ok || !known:", S2)
# No row lets swiftCount count failures: such a line is swiftFailed's too, and a
# failure outranks every other result (the next row holds that pattern).
m("PHP-1 a suite's failure is none", T, "fail: compile(swiftFailed, swiftRunFailed,", "fail: compile(swiftRunFailed,", S1 + "|" + S2)
m("PHP-1 swift-testing's failed line is no failure", T, "compile(swiftFailed, swiftRunFailed, swiftRunCrashed)", "compile(swiftFailed, swiftRunCrashed)", S3)
m("PHP-1 a crash is no failure", T, "swiftRunFailed, swiftRunCrashed)", "swiftRunFailed)", S3)
m("PHP-1 swift-testing's passed line says nothing", T, "\t\t\t\tran:  compile(swiftRunTested), sig", "\t\t\t\tsig", S3)
m("PHP-1 swift-testing's run of no test ran one", SW, "with [1-9]\\d*` + swiftSuites + `passed after `", "with \\d+` + swiftSuites + `passed after `", S3)
m("PHP-1 swift's lines sign nothing", T, "sig: compile(swiftSuite, swiftExecuted, swiftRun)", "sig: compile(swiftRun)", S1)

# The runner list, the words that run no test and the flags.
m("PHP-1 pest is no test run", RN, '\t{"pest"}, {"php", "artisan", "test"}', '\t{"pestx"}, {"php", "artisan", "test"}', HK + "|TestTestRunnerIsRecognised")
m("PHP-1 any artisan command is a test run", RN, '{"php", "artisan", "test"}', '{"php", "artisan"}', NR + "|TestTestRunnerIsRecognised")
m("PHP-1 pest's lists run the tests", V, '\t"pest":    {"--list-*", ', '\t"pest":    {', NR)
m("PHP-1 artisan's lists run the tests", V, '\t"php":     {"--list-*", ', '\t"php":     {', NR)
m("PHP-1 swift's lists run the tests", V, '\t"swift": {"list", "last", "-l", "--list-tests", ', '\t"swift": {"last", ', NR)
m("PHP-1 pest's filter changes no verdict", F, 'words: []string{"--bail", "--compact", ', 'words: []string{"--filter=adds|x", "--bail", "--compact", ', OF)
m("PHP-1 artisan's filter changes no verdict", F, 'words: []string{"--compact", "--profile", "--ansi"', 'words: []string{"--filter=adds|x", "--compact", "--profile", "--ansi"', OF)
m("PHP-1 pest has no flags that change no verdict", F, '\t{row: testRowPest,\n\t\twords: []string{"--bail", "--compact", ', '\t{row: testRowPest,\n\t\twords: []string{"--bail", ', OF)
