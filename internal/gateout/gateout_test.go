package gateout

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
)

func TestGO1_GoTestOkIsSummaryPass(t *testing.T) {
	want(t, Classify("test", "go", []byte("ok\tpkg\t0.01s\n")), "summary_pass", "go", nil)
}

func TestGO2_GoTestFailLineIsFailLine(t *testing.T) {
	want(t, Classify("test", "go", []byte("--- FAIL: TestBad (0.00s)\n")), "fail_line", "go", nil)
}

func TestGO3_NoTestFilesIsEmptyRun(t *testing.T) {
	want(t, Classify("test", "go", []byte("?\tpkg\t[no test files]\n")), "empty_run", "go", nil)
}

func TestGO4_PytestCounts(t *testing.T) {
	for _, tc := range []struct{ output, kind string }{
		{"5 passed in 0.2s", "summary_pass"}, {"2 failed, 1 passed in 0.31s", "summary_fail"}, {"2 errors in 0.05s", "summary_fail"},
		{"no tests ran in 0.0s", "empty_run"},
	} {
		want(t, Classify("test", "pytest", []byte(tc.output)), tc.kind, "pytest", nil)
	}
}

func TestGO5_JestSummary(t *testing.T) {
	for _, tc := range []struct{ output, kind string }{
		{"Tests: 4 passed, 4 total", "summary_pass"}, {"Tests: 2 failed, 2 passed, 4 total", "summary_fail"},
	} {
		want(t, Classify("test", "jest", []byte(tc.output)), tc.kind, "jest", nil)
	}
}

func TestGO6_CargoResult(t *testing.T) {
	for _, tc := range []struct{ output, kind string }{
		{"test result: ok. 1 passed; 0 failed", "summary_pass"}, {"test result: FAILED. 0 passed; 1 failed", "summary_fail"},
	} {
		want(t, Classify("test", "cargo", []byte(tc.output)), tc.kind, "cargo", nil)
	}
}

func TestGO7_Delegates(t *testing.T) {
	for _, tc := range []struct{ program, output, kind, parser string }{
		// go's package line as go prints it, its time "%.3fs" (33b53a3b): in a
		// delegate's output go's pass is that whole line (8dd864c4).
		{"make", "ok\tpkg\t0.010s", "summary_pass", "go"},
		{"npm", "Tests: 4 passed, 4 total", "summary_pass", "jest"},
		// vitest 1.6.1's summary lines as recorded (testdata/wr1/vitest-*.stdout):
		// a delegate's output counts vitest's lines where vitest signed it (D3).
		{"yarn", " Test Files  1 passed (1)\n      Tests  2 passed (2)", "summary_pass", "vitest"},
		{"yarn", " Test Files  1 failed (1)\n      Tests  1 failed | 1 passed (2)", "summary_fail", "vitest"},
		{"yarn", "Tests 1 passed", "no_summary", "yarn"},
		{"pnpm", "no recognizable result", "no_summary", "pnpm"},
	} {
		want(t, Classify("test", tc.program, []byte(tc.output)), tc.kind, tc.parser, nil)
	}
}

func TestGO8_UnknownProgramIsUnattributable(t *testing.T) {
	want(t, Classify("test", "mocha", []byte("1 passing")), "unattributable", "", nil)
}

func TestGO9_CapBoundary(t *testing.T) {
	exact := make([]byte, MaxScanBytes)
	copy(exact, []byte("ok\tpkg\t0.01s"))
	want(t, Classify("test", "go", exact), "summary_pass", "go", nil)
	over := append(exact, 'x')
	want(t, Classify("test", "go", over), "unread", "", stringPointer("too_large"))
}

// tablePins is tableDigest under each shape.RulesVersion a build ships it at.
// The runner tables are lists a build decides with, so they are versioned by
// the one counter that names those lists (verify/snapshot.go): a table change
// with no new version and pin fails here, and so does a RulesVersion bump with
// no pin for the tables it ships. The digest covers every list Classify
// decides with: each row's program word, its delegate flag and its pass, fail,
// fail-line, empty and signature patterns, in row order (the order a delegated
// run's lines are matched in), the ran lines of a row that has them, the
// per-unit mark and the no-test exit of a row that has them, the alias, tally,
// direct-fail and end-line patterns of a row that has them, and the scan bound
// MaxScanBytes.
//
// 10 is v1.2.0-alpha.1's tables (949d6aca; pin 21b4d3f8 before the bound
// joined the digest, 10c0ad3b before the signatures did). 11 is #149's
// tables, which main's builds at 11 and at 12 shipped before GATEOUT-ZERO1
// merged (3c9478c2 before the signatures joined). 12 carries GATEOUT-ZERO1's
// anchored pytest fail forms over them, and WRAPPER-RUN1's signatures and
// vitest's indented summary: 12 was never released, so no user's store holds
// a record the earlier 12 tables judged (D232's reasoning, as GATEOUT-ZERO1
// rode 11 before #229 moved main to 12; main's builds at 12 between the two
// merges read 946d253c, 8ad8fc2f with the signatures). If a build at 12 is
// released before WRAPPER-RUN1 merges, 13 is forced, with 12 pinned at
// 8ad8fc2f. 12 also carries C8's lint, typecheck and scan runner lists, whose
// check kinds Classify reads as no_summary; no table changed, and tableDigest
// covers only Classify's lists.
var tablePins = map[int]string{
	10: "9491d497d9ba44407067b6ae5c519106a0603d64940285f3942bf6af9f0e7962",
	11: "5ca3da77d4411c55988c6c1988ea83cc5ee9558bcbf65f926a53acf8ebccd344",
	12: "e92aa6a92377227eb9310bc8b28a7ae30af094d7709645085f2e48ebd917f596",
	13: "e92aa6a92377227eb9310bc8b28a7ae30af094d7709645085f2e48ebd917f596", // shape.RulesVersion 13 reads a later echo or date stage as one that prints (printOnly, card F2c); the tables are unchanged
	14: "e92aa6a92377227eb9310bc8b28a7ae30af094d7709645085f2e48ebd917f596", // shape.RulesVersion 14 reads ruff check's --fix and --fix-only as writing in place (inPlaceEditors, RH-11); the tables are unchanged
	20: "bea68e0cd570062b7ea4724228f582ae8d1b141d5a4bcee817563086017c2257", // shape.RulesVersion 20 makes tox and nox delegate rows (1f1cc613), and seven later commits changed tables.go under 20 with no bump (6fb6180b to 3b1ebeb9); 15 to 19 were bumped with no pin row; none of these is in a release
	21: "bea68e0cd570062b7ea4724228f582ae8d1b141d5a4bcee817563086017c2257", // shape.RulesVersion 21 reads a done word after a "before" as no claim (verify's accept, beforeAhead); the tables are unchanged
	22: "bea68e0cd570062b7ea4724228f582ae8d1b141d5a4bcee817563086017c2257", // shape.RulesVersion 22 reads four more misreads of a done claim as no claim or a loose one (verify's claim reader); the tables are unchanged
	23: "bea68e0cd570062b7ea4724228f582ae8d1b141d5a4bcee817563086017c2257", // shape.RulesVersion 23 reads a bare -D or --define and the next word as one Maven property (mavenWord); the tables are unchanged
	24: "bea68e0cd570062b7ea4724228f582ae8d1b141d5a4bcee817563086017c2257", // shape.RulesVersion 24 reads a Maven or Gradle line word by word where the test row's words are not at its front (buildToolRuns) and refuses mvn -version; the tables are unchanged
	25: "59f59dd1387792d19b1b69f4e5ad785bb7ca478418f7a94baf1d307aa793df3a", // shape.RulesVersion 25 stops an empty_run read through a tail of a per-unit runner from deciding the run (verify's tailedPerUnit), marks go and cargo per-unit on their rows (table.perUnit), reads an empty_run beside a failed exit as a failure unless the exit is the runner's own no-test exit (table.noTestExit: pytest's and unittest's 5), and adds the unittest and node rows, with the ran lines a row may have, to the tables
	26: "59f59dd1387792d19b1b69f4e5ad785bb7ca478418f7a94baf1d307aa793df3a", // shape.RulesVersion 26 reads a line on which a guard can end it 0 before its runner has run as hiding the runner's status (runsAround); the tables are unchanged
	27: "04153e8e35ccbe55584356423d49843dc4a02354a6e50948f597fe01b058213f", // shape.RulesVersion 27 adds Maven's row to the tables (mvn, also launched as mvnw), with the alias a row may have and the tally lines it reads a count by, and Gradle's row (gradle, also launched as gradlew), read by its test task's own line; a row may name the line that ends a good run (ends: BUILD SUCCESS, BUILD SUCCESSFUL in), and its results then read only where that line stands after the last of them, and may have fail lines that are its own only where the output is the run's own (directFail: BUILD FAILURE, a failed goal, BUILD FAILED in); a signature holds only lines a test run prints, and Maven's class-line fail forms end at the total's Skipped count; a row may name lines that leave its run unproven wherever they stand (unproven: Gradle's unit test task of an Android variant), and a directFail line in a script's or a delegate's output leaves its row's pass and empty run unproven in the same way
	28: "04153e8e35ccbe55584356423d49843dc4a02354a6e50948f597fe01b058213f", // shape.RulesVersion 28 leaves out of a test runner's words the flags that change no verdict (verdictFlags); gateout's tables are unchanged
	29: "04153e8e35ccbe55584356423d49843dc4a02354a6e50948f597fe01b058213f", // shape.RulesVersion 29 reads a bare [ or [[ that starts a command as the test it is (bracketTest) and keeps the pass of a per-unit runner behind a time limit that may have fired as no_summary (RunnerLimit); no table or corpus field moves, so it repeats the digest of version 27
	30: "6c5255d5c72e29d8e050428754b2e8d822d9e800e6ac6f329f695a09b5569c06", // shape.RulesVersion 30 adds CTest's row to gateout's tables (ctest), read by the count line of its summary with the tests it skipped counted from the block that follows it (skipList)
	31: "30477b24b25576828e5feca7c9f331f32d3d3168c4f435be4b8eca487c1e89c3", // shape.RulesVersion 31 adds jest's failing count line as a signature read in a wrapper's output alone (failSig)
	32: "24c0f4f2efa72f8796d0bb9066d5d9d62fc76741d0ca6133c78e28ecdc02ddd9", // shape.RulesVersion 32 reads Pest's and php artisan test's runs by one row and swift test's by another (total)
	33: "a3b46042439c083a223a21481ea9965360b6612bcf7de78322b9814694a20b6d", // shape.RulesVersion 33 reads a failed suite or test file of jest and vitest as a failure, and cargo's result line by its count
	34: "88b07bf17ee4071f391e3f88156495f42852793c65c10dcfa65c11031150fd0f", // shape.RulesVersion 34 reads bun test's runs by bun's own row and bun run's, a script's, as a delegate's (bun run)
	35: "0389f342cf7d4c43d0532d9c176aaeeea3500a02370bc138a4b82aae0dd5e403", // shape.RulesVersion 35 names the lint, typecheck and scan runs behind a wrapper, reads seven check runners by rows of their own (kind), and unittest's count with the verdict under it (verdict)
	36: "f45bffa828006688f326ec5ba5e8302b46cab8a7da67fba7a67b3b5dacb049e4", // shape.RulesVersion 36 reads dotnet test's runs by a row of their own (dotnet), by the summary line it prints for each test assembly and testcase-filter empty runs
	37: "eb21bc02d97732c05fd08af03d209a45fdeb468505a25aa3ac3950ec8e4931ab", // shape.RulesVersion 37 reads mix test's runs by a row of their own (mix), by the count line ExUnit prints for each app, whose excluded and skipped tests are counted off it (tally)
}

func TestGO10_TablesPinned(t *testing.T) {
	got := tableDigest()
	pin, ok := tablePins[shape.RulesVersion]
	if !ok {
		t.Fatalf("no runner-table pin for RulesVersion %d: a bump pins the tables it ships (digest %s)", shape.RulesVersion, got)
	}
	if got != pin {
		t.Fatalf("table digest %s at RulesVersion %d, want %s: a table change takes a new RulesVersion and pin", got, shape.RulesVersion, pin)
	}
	// patternGroups is every group of patterns a row has. The digest pins what
	// a group holds, and only this list holds it to the pattern limits, so a
	// group left off it is pinned and never checked (unproven was left off it
	// once). The count of the table struct's pattern fields is the check on the
	// list: a group added to table and not listed fails here.
	patternGroups := func(row table) [][]*regexp.Regexp {
		return [][]*regexp.Regexp{row.pass, row.fail, row.failLine, row.empty, row.sig, row.delegatedPass, row.ran, row.tally, row.directFail, row.ends, row.unproven, row.skipList, row.failSig, row.total, row.verdict}
	}
	rowType, groupType := reflect.TypeOf(table{}), reflect.TypeOf([]*regexp.Regexp(nil))
	fields := 0
	for i := range rowType.NumField() {
		if rowType.Field(i).Type == groupType {
			fields++
		}
	}
	if listed := len(patternGroups(table{})); listed != fields {
		t.Fatalf("table has %d pattern groups ([]*regexp.Regexp fields) and the limit check lists %d: list the group that was added, so its patterns are held to the pattern limits", fields, listed)
	}
	for _, row := range tables() {
		for _, group := range patternGroups(row) {
			for _, pattern := range group {
				if _, reason, _ := spec.CheckRegex(pattern.String()); reason != "" {
					t.Errorf("%s pattern %q rejected: %s", row.program, pattern, reason)
				}
			}
		}
	}
}

func TestGO11_GoTestFailSummaryIsSummaryFail(t *testing.T) {
	want(t, Classify("test", "go", []byte("--- FAIL: TestBad (0.00s)\nFAIL\tpkg\t0.01s\n")), "summary_fail", "go", nil)
}

func TestGO12_FailBeatsPassAcrossPackages(t *testing.T) {
	want(t, Classify("test", "go", []byte("ok\tpkg/a\t0.01s\nFAIL\tpkg/b\t0.01s\nok\tpkg/c\t0.01s\n")), "summary_fail", "go", nil)
}

func TestGO13_PassBeatsEmptyAcrossPackages(t *testing.T) {
	want(t, Classify("test", "go", []byte("ok\tpkg/a\t0.01s\n?\tpkg/z\t[no test files]\n")), "summary_pass", "go", nil)
}

func TestGO14_OkWithNoTestsToRunIsEmptyRun(t *testing.T) {
	want(t, Classify("test", "go", []byte("ok\tpkg\t0.01s [no tests to run]\n")), "empty_run", "go", nil)
}

func TestGO15_AttributableWithoutSummaryIsNoSummary(t *testing.T) {
	want(t, Classify("test", "go", []byte("# pkg\n./pkg.go:2: undefined: nope\n")), "no_summary", "go", nil)
}

func TestGO16_BuildKindIsNoSummary(t *testing.T) {
	want(t, Classify("build", "go", []byte("ok\tpkg\t0.01s")), "no_summary", "go", nil)
}

func TestGO17_ReasonIsNilExceptTooLarge(t *testing.T) {
	for _, tc := range []struct{ kind, program, output string }{
		{"test", "go", "ok\tpkg\t0.01s"}, {"test", "pytest", "no tests ran"},
		{"test", "unknown", ""}, {"build", "go", "anything"},
	} {
		if got := Classify(tc.kind, tc.program, []byte(tc.output)); got.Reason != nil {
			t.Errorf("%s/%s Reason = %v, want nil", tc.kind, tc.program, got.Reason)
		}
	}
}

func TestGO18_MultipleRunnerRowsRetainTheDecidingParser(t *testing.T) {
	got := Classify("test", "make", []byte("Tests: 1 passed\n"))
	want(t, got, "summary_pass", "jest", nil)
}

func TestGO19_GoFixtures(t *testing.T) {
	for _, tc := range []struct{ name, kind string }{
		{"pass.txt", "summary_pass"}, {"fail-line.txt", "fail_line"}, {"empty.txt", "empty_run"},
		{"fail-summary.txt", "summary_fail"}, {"multi-package.txt", "summary_fail"},
		{"empty-after-pass.txt", "summary_pass"},
	} {
		data, err := os.ReadFile(filepath.Join("testdata", "go", tc.name))
		if err != nil {
			t.Fatal(err)
		}
		want(t, Classify("test", "go", data), tc.kind, "go", nil)
	}
}

func TestGO20_OtherProgramFixtures(t *testing.T) {
	for _, tc := range []struct{ program, filename, kind string }{
		{"pytest", "pass.txt", "summary_pass"}, {"pytest", "fail.txt", "summary_fail"}, {"pytest", "empty.txt", "empty_run"},
		{"jest", "pass.txt", "summary_pass"}, {"jest", "fail.txt", "summary_fail"},
		{"vitest", "pass.txt", "summary_pass"}, {"vitest", "fail.txt", "summary_fail"},
		{"cargo", "pass.txt", "summary_pass"}, {"cargo", "fail.txt", "summary_fail"},
	} {
		data, err := os.ReadFile(filepath.Join("testdata", tc.program, tc.filename))
		if err != nil {
			t.Fatal(err)
		}
		want(t, Classify("test", tc.program, data), tc.kind, tc.program, nil)
	}
}

func TestGO21_FailLineBeatsPassAcrossPackages(t *testing.T) {
	want(t, Classify("test", "go", []byte("--- FAIL: TestBad (0.00s)\nok\tpkg/other\t0.01s\n")), "fail_line", "go", nil)
}

func BenchmarkClassify(b *testing.B) {
	pass := []byte("ok\tpkg\t0.01s\n")
	fail := []byte("--- FAIL: TestBad (0.00s)\n" + strings.Repeat("x", MaxScanBytes-len("--- FAIL: TestBad (0.00s)\n")))
	b.Run("go_pass", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(pass)))
		_ = Classify("test", "go", pass) // Initialize regexp match state before measurement.
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = Classify("test", "go", pass)
		}
	})
	b.Run("go_fail_at_cap", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(fail)))
		_ = Classify("test", "go", fail) // Initialize regexp match state before measurement.
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = Classify("test", "go", fail)
		}
	})
}

func want(t *testing.T, got Output, kind, parser string, reason *string) {
	t.Helper()
	if got.Kind != kind || got.Parser != parser || !sameStringPointer(got.Reason, reason) {
		t.Fatalf("got %+v, want kind=%s parser=%s reason=%v", got, kind, parser, reason)
	}
}

func tableDigest() string {
	h := sha256.New()
	for _, row := range tables() {
		fmt.Fprintf(h, "%s\x00%t\x00", row.program, row.delegate)
		for _, group := range [][]*regexp.Regexp{row.pass, row.fail, row.failLine, row.empty, row.sig, row.delegatedPass} {
			for _, pattern := range group {
				fmt.Fprintf(h, "%s\x00", pattern.String())
			}
			fmt.Fprint(h, "\x01")
		}
		// A row's ran lines join its bytes only where it has them, so the bytes of
		// every row without them, and the pins over them, are as they were.
		if len(row.ran) > 0 {
			fmt.Fprint(h, "ran\x00")
			for _, pattern := range row.ran {
				fmt.Fprintf(h, "%s\x00", pattern.String())
			}
			fmt.Fprint(h, "\x01")
		}
		// The per-unit mark joins a row's bytes the same way: only on a row that
		// has it, so every other row's bytes are as they were.
		if row.perUnit {
			fmt.Fprint(h, "per_unit\x00\x01")
		}
		// So does the exit the runner gives for a run that ran no test.
		if row.noTestExit != 0 {
			fmt.Fprintf(h, "no_test_exit\x00%d\x00\x01", row.noTestExit)
		}
		// And the other word a runner is launched by, and the lines that count
		// its tests.
		if row.alias != "" {
			fmt.Fprintf(h, "alias\x00%s\x00\x01", row.alias)
		}
		if len(row.tally) > 0 {
			fmt.Fprint(h, "tally\x00")
			for _, pattern := range row.tally {
				fmt.Fprintf(h, "%s\x00", pattern.String())
			}
			fmt.Fprint(h, "\x01")
		}
		// The fail lines a run's own output has and a script's has not, the line
		// that ends a good run and the lines that leave a run unproven join a
		// row's bytes the same way.
		if len(row.directFail) > 0 {
			fmt.Fprint(h, "direct_fail\x00")
			for _, pattern := range row.directFail {
				fmt.Fprintf(h, "%s\x00", pattern.String())
			}
			fmt.Fprint(h, "\x01")
		}
		if len(row.ends) > 0 {
			fmt.Fprint(h, "ends\x00")
			for _, pattern := range row.ends {
				fmt.Fprintf(h, "%s\x00", pattern.String())
			}
			fmt.Fprint(h, "\x01")
		}
		if len(row.unproven) > 0 {
			fmt.Fprint(h, "unproven\x00")
			for _, pattern := range row.unproven {
				fmt.Fprintf(h, "%s\x00", pattern.String())
			}
			fmt.Fprint(h, "\x01")
		}
		// The heading and the entry of the block that lists the skipped tests join
		// a row's bytes the same way.
		if len(row.skipList) > 0 {
			fmt.Fprint(h, "skip_list\x00")
			for _, pattern := range row.skipList {
				fmt.Fprintf(h, "%s\x00", pattern.String())
			}
			fmt.Fprint(h, "\x01")
		}
		// And the signature a failing run alone prints.
		if len(row.failSig) > 0 {
			fmt.Fprint(h, "fail_sig\x00")
			for _, pattern := range row.failSig {
				fmt.Fprintf(h, "%s\x00", pattern.String())
			}
			fmt.Fprint(h, "\x01")
		}
		// And the heading and the count of a run whose every part prints one.
		if len(row.total) > 0 {
			fmt.Fprint(h, "total\x00")
			for _, pattern := range row.total {
				fmt.Fprintf(h, "%s\x00", pattern.String())
			}
			fmt.Fprint(h, "\x01")
		}
		// And the count and the verdict that are read together.
		if len(row.verdict) > 0 {
			fmt.Fprint(h, "verdict\x00")
			for _, pattern := range row.verdict {
				fmt.Fprintf(h, "%s\x00", pattern.String())
			}
			fmt.Fprint(h, "\x01")
		}
		// And the kind of run a check runner's row reads.
		if row.kind != "" {
			fmt.Fprintf(h, "kind\x00%s\x00\x01", row.kind)
		}
	}
	fmt.Fprintf(h, "max_scan_bytes\x00%d\x00", MaxScanBytes)
	return hex.EncodeToString(h.Sum(nil))
}

func stringPointer(s string) *string { return &s }

func sameStringPointer(a, b *string) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// MASKED-OUTCOME1 (D229): a piped run's output reaches gateout as the pipe
// kept it, usually its last lines, and the runner is named by the run's own
// words.

func TestMO1_GoBareFailIsSummaryFail(t *testing.T) {
	// go prints one bare FAIL at the end of a failed multi-package run, which
	// a `| tail` may keep with no package line beside it.
	for _, name := range []string{"bare-fail-tail.txt", "bare-fail-only.txt"} {
		data, err := os.ReadFile(filepath.Join("testdata", "go", name))
		if err != nil {
			t.Fatal(err)
		}
		want(t, Classify("test", "go", data), "summary_fail", "go", nil)
	}
	// Only the bare line: not FAIL as a word of another line.
	want(t, Classify("test", "go", []byte("FAILURE\nFAIL: x\n")), "no_summary", "go", nil)
}

func TestMO1_CargoErrorLinesAreSummaryFail(t *testing.T) {
	// cargo test --no-fail-fast ends with a "test result: ok" for the last
	// target and reports the failure on stderr.
	for _, name := range []string{"error-test-failed.txt", "error-targets-failed.txt"} {
		data, err := os.ReadFile(filepath.Join("testdata", "cargo", name))
		if err != nil {
			t.Fatal(err)
		}
		want(t, Classify("test", "cargo", data), "summary_fail", "cargo", nil)
		both := append([]byte("test result: ok. 3 passed; 0 failed\n"), data...)
		want(t, Classify("test", "cargo", both), "summary_fail", "cargo", nil)
	}
	want(t, Classify("test", "cargo", []byte("error: 1 target failed\n")), "summary_fail", "cargo", nil)
	want(t, Classify("test", "cargo", []byte("error: could not compile `x`\n")), "no_summary", "cargo", nil)
}

func TestMO1_PytestUnderATail(t *testing.T) {
	for _, tc := range []struct{ name, kind string }{
		{"tail-pass.txt", "summary_pass"}, {"tail-fail.txt", "summary_fail"},
	} {
		data, err := os.ReadFile(filepath.Join("testdata", "pytest", tc.name))
		if err != nil {
			t.Fatal(err)
		}
		want(t, Classify("test", "pytest", data), tc.kind, "pytest", nil)
	}
}

func TestMO1_ProgramForNamesTheLaunchedRunner(t *testing.T) {
	for _, tc := range []struct{ program, runner, want string }{
		{"python3", "python3 -m pytest", "pytest"},
		{"python", "python -m pytest", "pytest"},
		{"uv", "uv run pytest", "pytest"},
		{"npx", "npx jest", "jest"},
		{"npx", "npx vitest", "vitest"},
		{"go", "go test", "go"},
		{"cargo", "cargo test", "cargo"},
		{"make", "make test", "make"},
		{"npm", "npm run test", "npm"},
		{"pytest", "pytest", "pytest"},
		{"python3", "python3 -m unittest", "unittest"},
		{"python", "python -m unittest", "unittest"},
		// A row's alias is its project's own wrapper script. The word returned is
		// the row's, so the record, a declared gate and the table name the runner
		// by one word.
		{"mvnw", "mvnw test", "mvn"},
		{"", "mvnw test", "mvn"},
		{"mvn", "mvn test", "mvn"},
		{"gradlew", "gradlew test", "gradle"},
		{"", "gradlew test", "gradle"},
		{"gradle", "gradle test", "gradle"},
		// bun test is bun's own runner; bun run is a script's, which may be
		// another's, so it is a delegate's word of its own (rules version 34).
		{"bun", "bun test", "bun"},
		{"", "bun test", "bun"},
		{"bun", "bun build", "bun"},
		{"bun", "bun run", "bun run"},
		{"bun", "bun run test", "bun run"},
		{"", "bun run lint", "bun run"},
		{"dotnet", "dotnet test", "dotnet"},
		{"", "dotnet test", "dotnet"},
		{"mix", "mix test", "mix"},
		{"", "mix test", "mix"},
		// No table names this: the program stays, and Classify says
		// unattributable for it as it did.
		{"bazel", "bazel test", "bazel"},
		{"python3", "", "python3"},
		{"python3", "something else", "python3"},
		// A launch the line's runner list did not name keeps its word, which the
		// alias still reads in Classify.
		{"mvnw", "", "mvnw"},
		{"gradlew", "", "gradlew"},
	} {
		if got := ProgramFor(tc.program, tc.runner); got != tc.want {
			t.Errorf("ProgramFor(%q, %q) = %q, want %q", tc.program, tc.runner, got, tc.want)
		}
	}
	want(t, Classify("test", ProgramFor("python3", "python3 -m pytest"), []byte("3 passed in 0.1s\n")), "summary_pass", "pytest", nil)
	want(t, Classify("test", ProgramFor("python3", ""), []byte("3 passed in 0.1s\n")), "unattributable", "", nil)
	// A run is a pass where its own end line stands after its last result, so
	// each of these ends as the runner's does.
	want(t, Classify("test", ProgramFor("mvnw", "mvnw test"), []byte("[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n")), "summary_pass", "mvn", nil)
	want(t, Classify("test", "mvnw", []byte("[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n")), "summary_pass", "mvn", nil)
	want(t, Classify("test", ProgramFor("gradlew", "gradlew test"), []byte("> Task :test\nBUILD SUCCESSFUL in 1s\n")), "summary_pass", "gradle", nil)
	want(t, Classify("test", "gradlew", []byte("> Task :test\nBUILD SUCCESSFUL in 1s\n")), "summary_pass", "gradle", nil)
}

// TestMO1_EveryRunnerHasASummaryForm: each table row that reads a run itself
// has a fail pattern of its own, the runner's own verdict, so a fail line
// alone (`--- FAIL`, a substring a pipe may keep out of a run that then
// passed) decides for no row, and a pass pattern or a tally of its own unless
// noPassLine says why it has none. A new row without a fail pattern must say so here, and
// its readers then rest on its fail line.
func TestMO1_EveryRunnerHasASummaryForm(t *testing.T) {
	// noPassLine is the rows with no pass pattern, and why: an exact list, so a
	// row named here has none and a row not named has one.
	noPassLine := map[string]string{
		"tsc":          "a clean run prints nothing",
		"eslint":       "a clean run prints nothing",
		"cargo clippy": "a clean run ends as any cargo build does, and prints no word of the lints",
	}
	for _, row := range tables() {
		if row.delegate {
			continue
		}
		if len(row.fail) == 0 {
			t.Errorf("%s has no summary form (fail %d patterns)", row.program, len(row.fail))
		}
		reason, listed := noPassLine[row.program]
		if listed && len(row.pass) != 0 {
			t.Errorf("%s is listed as having no pass line (%s) but has %d", row.program, reason, len(row.pass))
		}
		// A row with a tally, a total or a verdict reads its pass by the count, and
		// a pass pattern beside it would read the zero count they leave out as a
		// pass.
		counted := len(row.tally) != 0 || len(row.total) != 0 || len(row.verdict) != 0
		if !listed && len(row.pass) == 0 && !counted {
			t.Errorf("%s has no pass pattern, tally, total or verdict and no entry in noPassLine saying why", row.program)
		}
		if counted && len(row.pass) != 0 {
			t.Errorf("%s has %d pass patterns beside its count: a pass pattern reads a zero count as a pass", row.program, len(row.pass))
		}
		if FailLineDecides(row.program) {
			t.Errorf("FailLineDecides(%q) is true, but its table has a summary form", row.program)
		}
	}
	for _, p := range []string{"make", "npm", "yarn", "pnpm", "bun run", "unknown", ""} {
		if FailLineDecides(p) {
			t.Errorf("FailLineDecides(%q) = true: a delegate or unknown program is no row without a summary form", p)
		}
	}
}

// TestMO1_ADelegatedFailureMarkerIsSummaryFail: make, npm, yarn, pnpm and bun
// run run other runners, so a step's pass line is no verdict on the run. Each one's
// own failure marker decides, and fail outranks the pass line before it.
// go's package lines are as go prints them, the time "%.3fs" (33b53a3b),
// so each is go's pass in make's output (8dd864c4). Break: drop a row's
// fail pattern and its run reads summary_pass.
func TestMO1_ADelegatedFailureMarkerIsSummaryFail(t *testing.T) {
	for _, tc := range []struct{ name, program, output, kind string }{
		{"make after pytest", "make", "== 5 passed in 1s ==\nerror: lint failed\nmake: *** [lint] Error 2", "summary_fail"},
		{"make after go test", "make", "ok  \tx/a\t0.100s\nmake: *** [vet] Error 1", "summary_fail"},
		{"npm after jest", "npm", "Tests: 5 passed, 5 total\nnpm ERR! code ELIFECYCLE\nnpm ERR! errno 1", "summary_fail"},
		{"recursive make", "make", "ok  \tx/a\t0.100s\nmake[2]: *** [sub] Error 1", "summary_fail"},
		{"npm error", "npm", "Tests: 5 passed, 5 total\nnpm error code 1", "summary_fail"},
		{"npm lifecycle alone", "npm", "Tests: 5 passed, 5 total\nELIFECYCLE  Command failed.", "summary_fail"},
		{"yarn", "yarn", "Tests 5 passed (5)\nerror Command failed with exit code 1.", "summary_fail"},
		{"pnpm", "pnpm", "Tests 5 passed (5)\nERR_PNPM_RECURSIVE_RUN_FIRST_FAIL x", "summary_fail"},
		{"bun run after vitest", "bun run", "Tests 5 passed (5)\nerror: script \"test\" exited with code 1", "summary_fail"},
		{"make running npm", "make", "Tests: 5 passed, 5 total\nnpm ERR! code ELIFECYCLE", "summary_fail"},
		{"a clean make test | tail", "make", "ok  \tx/a\t0.100s\nok  \tx/b\t0.200s", "summary_pass"},
		{"a make line that is not a failure", "make", "ok  \tx/a\t0.100s\nmake: Nothing to be done for 'x'.", "summary_pass"},
	} {
		got := Classify("test", tc.program, []byte(tc.output))
		if got.Kind != tc.kind {
			t.Errorf("%s: %s, want %s", tc.name, got.Kind, tc.kind)
		}
	}
	for p, want := range map[string]bool{"make": true, "npm": true, "yarn": true, "pnpm": true, "bun run": true, "bun": false, "go": false, "pytest": false, "unknown": false, "": false} {
		if Delegated(p) != want {
			t.Errorf("Delegated(%q) = %v, want %v", p, !want, want)
		}
	}
}

// TestMO1_PytestPassIsItsSummaryLine: pytest's pass is its summary line, the
// -q form ("5 passed in 0.12s") or the banner form, never "N passed" inside
// another line, and a crash that leaves a stray count is red. Break: unanchor
// the pass pattern, or drop a crash marker.
func TestMO1_PytestPassIsItsSummaryLine(t *testing.T) {
	for _, tc := range []struct{ name, output, kind string }{
		{"q form", "5 passed in 0.12s", "summary_pass"},
		{"q form with skips and warnings", "3 skipped, 5 passed, 1 warning in 0.12s", "summary_pass"},
		{"q form with a duration", "5 passed in 0.12s (0:00:00)", "summary_pass"},
		{"banner", "============== 5 passed in 0.12s ==============", "summary_pass"},
		{"banner with warnings", "===== 5 passed, 2 warnings in 1.50s =====", "summary_pass"},
		{"a stray count in another line", "migrated 5 passed", "no_summary"},
		{"a stray count after a segfault", ".....\nmigrated 5 passed\nSegmentation fault (core dumped)", "no_summary"},
		{"a passed count without its timing", "5 passed", "no_summary"},
		{"fatal python error", "5 passed in 0.12s\nFatal Python error: Segmentation fault", "summary_fail"},
		{"oom kill", "5 passed in 0.12s\nKilled", "summary_fail"},
	} {
		got := Classify("test", "pytest", []byte(tc.output))
		if got.Kind != tc.kind {
			t.Errorf("%s: %s, want %s", tc.name, got.Kind, tc.kind)
		}
	}
}

// TestC8_CheckKindsAreNoSummary: a lint, typecheck or scan run of a program no
// row names is attributable like a build: its output is not scanned, the word
// is no_summary and the parser is the program. A program with a row of the kind
// is read by it (TestPG2_ACheckRunIsReadByItsRow). Any other kind is still
// unattributable (custom, "").
func TestC8_CheckKindsAreNoSummary(t *testing.T) {
	for _, kind := range []string{"lint", "typecheck", "scan"} {
		want(t, Classify(kind, "flake8", []byte("All checks passed!")), "no_summary", "flake8", nil)
		want(t, Classify(kind, "flake8", nil), "no_summary", "flake8", nil)
		want(t, Classify(kind, "ruff", nil), "no_summary", "ruff", nil)
	}
	want(t, Classify("lint", "ruff", []byte("All checks passed!")), "summary_pass", "ruff", nil)
	for _, kind := range []string{"custom", "", "Lint"} {
		want(t, Classify(kind, "ruff", nil), "unattributable", "", nil)
	}
}
