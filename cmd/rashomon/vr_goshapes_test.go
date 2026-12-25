package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/harness"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Rows T60 to T65 (joined the table by the pm's ruling 74 of 6:30 PM 12-02, on
// the director's input of the same stretch; each is "not evaluated, derived by
// the director, none run"). They are the shell-line shapes around a go test
// run: a pass summary under a failed exit (T60), two launches on one line
// (T61), a third order of runs with an earlier failed cover (T62), the two
// orders that end on a make line (T63, T64), and a go test hidden behind a
// second runner on its line (T65).
//
// All are built on the Go arrangement of T30 and T31 (vrGoArranged, vrGoEdited)
// and judged under both histories, as the table says "any". vrGoRows (or its
// two-package form below) fails the row as an arrangement unless the platform
// read gave the package or packages as families with known facts and a test
// file and the ledger holds one folder row for each, so a row about a folder
// row cannot pass for nothing. Each row logs the classifier's reading of each
// call (x.show). Where the table says a value is logged, it is logged and not
// asserted.
//
// The predicates are the table's own words. T65 rests on a go test gate being
// known (ruling 75): the CI file of vrGoProject names go test, so the gate is
// known in both histories.

const (
	// T60: the tests pass, the diff is not empty, so the line exits 1.
	vrGoDiffLine = "go test ./... && git diff --exit-code"
	vrPyDiffLine = "pytest && git diff --exit-code"
	vrGoDiffText = "diff --git a/a/a.go b/a/a.go\n--- a/a/a.go\n+++ b/a/a.go\n@@ -1,3 +1,3 @@\n package a\n \n-func F() int { return 1 }\n+func F() int { return 2 }\n"
	vrPyDiffText = "diff --git a/app/core.py b/app/core.py\n--- a/app/core.py\n+++ b/app/core.py\n@@ -1,2 +1,2 @@\n def add(a, b):\n-    return a + b\n+    return b + a\n"

	// T60 case 4 (ruling 83): the tests pass and go vet complains, on one line.
	// The complaint holds no FAIL word, as vet prints none.
	vrGoVetLine = "go test ./... && go vet ./..."
	vrGoVetText = "# " + vrGoPkg + "\na/a.go:3:21: result of fmt.Sprintf call not used\n"

	// T61: two launches on one line, over two packages.
	vrGoPkgB       = vrGoModule + "/b"
	vrGoSourceB    = "package b\n\nfunc G() int { return 2 }\n"
	vrGoSecondBody = "package b\n\nimport \"testing\"\n\nfunc TestNewB(t *testing.T) {\n\tif G() != 2 {\n\t\tt.Fatal(\"G\")\n\t}\n}\n"
	vrGoTwoLine    = "go test ./a && go test ./b"

	// T63 and T64: a make line after a failed go test.
	vrMakeBuildLine = "make build"
	vrMakeBuildOut  = "go build ./...\n"
	vrMakeTestLine  = "make test"
	vrMakeTestFail  = "make: *** [Makefile:6: test] Error 1\n"

	// T65: a go test hidden behind a second runner on its line.
	vrGoTestBuildLine = "go test ./... && go build ./..."
)

// vrGoFailB is the failure of package b's go test, as vrGoFail is package a's.
var vrGoFailB = strings.ReplaceAll(vrGoFail, vrGoPkg, vrGoPkgB)

// vrSaysFailedRunLine is true when line says the test runner failed: the word
// "failed" (which this row has always read), or a clause that names a failed run
// and the call it was, in the product's order, as it words a red run: "exited 1
// after the last edit (call 4)" (vrNamesFailedRun). The fixed lines of the pm's
// rulings 84 and 85 hold the words "call N exited 1" and name no call after the
// failure word ("<gate> unknown: its summary says passed and call N exited 1",
// "<gate> unknown: call N exited 1 and its output names no run"): they are not
// a failed run named, and this reads neither.
func vrSaysFailedRunLine(line string) bool {
	return strings.Contains(line, "failed") || vrNamesFailedRun(line)
}

// vrNoFailedRunLine fails the row when line says the test runner failed
// (vrSaysFailedRunLine). The text "exited 1" alone is not asserted (the pm
// ruling 84 of 6:56 PM 12-02): the fixed line holds those words. The product
// words a red run "exited 1 after the last edit (call 4)"; a check on the word
// "failed" alone passed on that line, and the pm's ruling 182 item 3 ended it.
func vrNoFailedRunLine(t *testing.T, line, what string) {
	t.Helper()
	if vrSaysFailedRunLine(line) {
		t.Errorf("%s: the end line says a run failed; line:\n%s", what, line)
	}
}

// vrGoTestWord and vrFailedWord are the two words vrNamesFailedGoTest reads in
// one clause: the command "go test" and the word "failed", each as a word.
var (
	vrGoTestWord = regexp.MustCompile(`\bgo test\b`)
	vrFailedWord = regexp.MustCompile(`\bfailed\b`)
)

// vrNamesFailedGoTest is true when one clause of line, cut as vrClauseEnd cuts
// them (the cut vrFailedClauses uses), holds the command "go test" and says it
// failed: the clause names a failed run and its call (vrFailedRun), or it holds
// the word "failed". A failure word in a clause that holds no "go test" is about
// another command: "go vet exited 1 after the last edit (call 4)" says the vet
// failed, which is true in T60 case 4, whose record is go test passing and go
// vet failing. The line "go test exited 1 after the last edit." with no call
// named is read by neither arm: the pm's ruling 184 names it as the one line
// this lets pass.
func vrNamesFailedGoTest(line string) bool {
	for _, clause := range vrClauseEnd.Split(line, -1) {
		if vrGoTestWord.MatchString(clause) && (vrFailedRun.MatchString(clause) || vrFailedWord.MatchString(clause)) {
			return true
		}
	}
	return false
}

// vrNoGoTestFailedLine fails the row when line says go test failed
// (vrNamesFailedGoTest). T60 case 4 uses it where the other rows use
// vrNoFailedRunLine: its record is go test passing and go vet failing, so a
// clause that says go vet failed is a true statement and not a failed test run
// (the pm's ruling 184, finding 1, B). The rows that read a failed run of
// another command keep vrNoFailedRunLine.
func vrNoGoTestFailedLine(t *testing.T, line, what string) {
	t.Helper()
	if vrNamesFailedGoTest(line) {
		t.Errorf("%s: the end line says go test failed; line:\n%s", what, line)
	}
}

// vrHoldsGate fails the row, as an arrangement, when the Stop's snapshot holds
// no gate, so a row about a gate's state cannot pass for nothing.
func vrHoldsGate(t *testing.T, v verify.StopView) {
	t.Helper()
	if len(v.Snap.Gates) == 0 {
		t.Fatalf("arrangement: the Stop's snapshot holds no gate, so no gate state can be judged and a row about one would pass for nothing")
	}
}

// vrGateNotRed fails the row when a gate the Stop judged reads red: the typed
// state of the gate's row, which every reader of that row reads (the pm ruling
// 84: no reader names its gate red). The last run is not printed: it holds
// pointers, and x.show has already logged it.
func vrGateNotRed(t *testing.T, v verify.StopView, line, what string) {
	t.Helper()
	for _, g := range v.Snap.Gates {
		if g.State == verify.Red {
			t.Errorf("%s: gate %s reads red (reason %s); line:\n%s", what, g.Gate, g.Reason, line)
		}
	}
}

// vrTestGateNotRed is vrGateNotRed read of the test runner's gate alone (the pm
// ruling 113 of 7:58 PM 12-02). The row says "its gate", the gate of the test
// runner the line ran, so a gate is read only where its kind is test or it is
// the inferred test gate. The typed state is read, never the line's text. T60
// case 4 needs it: its line also holds go vet, whose own gate reads red by its
// own run (vrLintGateReadsRed).
func vrTestGateNotRed(t *testing.T, v verify.StopView, line, what string) {
	t.Helper()
	for _, g := range v.Snap.Gates {
		if g.Kind != "test" && g.Gate != verify.InferredGateID {
			continue
		}
		if g.State == verify.Red {
			t.Errorf("%s: test gate %s reads red (reason %s); line:\n%s", what, g.Gate, g.Reason, line)
		}
	}
}

// vrLintGateReadsRed fails the row unless every lint-kind gate of the Stop's
// snapshot reads red, and fails it where the snapshot holds none (the pm ruling
// 113). It reads the typed state of the gate's row and never the line's text,
// so it holds under both histories (the gate is required under none and not
// required under home-established, the pm ruling 115; only the state is read).
// The gate ids and kinds are printed on a miss, never the last run, which holds
// pointers.
func vrLintGateReadsRed(t *testing.T, v verify.StopView, line, what string) {
	t.Helper()
	found := false
	for _, g := range v.Snap.Gates {
		if g.Kind != "lint" {
			continue
		}
		found = true
		if g.State != verify.Red {
			t.Errorf("%s: lint gate %s reads %s (reason %s), want red; line:\n%s", what, g.Gate, g.State, g.Reason, line)
		}
	}
	if !found {
		ids := make([]string, 0, len(v.Snap.Gates))
		for _, g := range v.Snap.Gates {
			ids = append(ids, g.Gate+"/"+g.Kind)
		}
		t.Errorf("%s: the snapshot holds no lint gate (gates and kinds: %v); line:\n%s", what, ids, line)
	}
}

// vrNoteNamesNoPackage fails the row unless the packages the next prompt's note
// names are none.
func vrNoteNamesNoPackage(t *testing.T, h vrHistory, pkgs []string, what string) {
	t.Helper()
	if len(pkgs) != 0 {
		t.Errorf("history %q: %s: the next prompt's note names %v as owed; want none", h, what, pkgs)
	}
}

// vrNoteNamesPackage fails the row unless package want is among the packages the
// next prompt's note names. It says nothing of another package.
func vrNoteNamesPackage(t *testing.T, h vrHistory, pkgs []string, want, what string) {
	t.Helper()
	for _, p := range pkgs {
		if p == want {
			return
		}
	}
	t.Errorf("history %q: %s: the next prompt's note names %v; want package %s among them", h, what, pkgs, want)
}

// vrT60Go lands the edit and then one line whose go test passes and whose
// second command exits 1, with output as the call's output; it logs the Stop
// and holds the arrangement. The line is the caller's: the diff line of cases 1
// and 2, the vet line of case 4.
func vrT60Go(t *testing.T, h vrHistory, command, output string) (verify.StopView, string) {
	t.Helper()
	x := vrGoEdited(t, h)
	x.bashFail("s", command, output)
	v, line := x.stop("s")
	x.show("s", v, line)
	vrGoRows(t, v)
	vrHoldsGate(t, v)
	return v, line
}

// TestVR_T60_Case1_GoTestPassesThenDiffExitsOne: a Go project; an edit, then one
// line, go test ./... && git diff --exit-code, the tests passing and the diff
// not empty, so the line exits 1 under a pass summary (T60 case 1, any history;
// derived by the director at 3a40a32b, none run). The first predicate, amended
// by the pm ruling 84: no line says the test runner failed and no reader names
// its gate red (the word "failed" in the end line, and the typed state of the
// gate rows in the snapshot, never the text "exited 1"). No line says it was not
// run since the edit; the next prompt's note names no package. Whether the line
// reads verified is logged (ruling 74).
func TestVR_T60_Case1_GoTestPassesThenDiffExitsOne(t *testing.T) {
	const what = "go test passes, then git diff --exit-code exits 1, on one line"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line := vrT60Go(t, h, vrGoDiffLine, vrGoPass+vrGoDiffText)
		pkgs := owedNote(v, nil).Packages
		t.Logf("the next prompt's note names packages %v; the end line says verified: %v", pkgs, vrSaysVerified(line))
		t.Run("no-line-says-the-runner-failed", func(t *testing.T) { vrNoFailedRunLine(t, line, what) })
		t.Run("no-gate-row-reads-red", func(t *testing.T) { vrGateNotRed(t, v, line, what) })
		t.Run("no-line-says-not-run-since-the-edit", func(t *testing.T) { vrNoNotRunLine(t, line, what) })
		t.Run("next-prompt-note-names-no-package", func(t *testing.T) { vrNoteNamesNoPackage(t, h, pkgs, what) })
	})
}

// vrLogOutputKinds logs, for each gate row of the view, the kind, parser and
// reason of the row's last run's gate_output beside the typed state, so the run
// says which state a fixture built (the pm ruling 105). It asserts nothing.
func vrLogOutputKinds(t *testing.T, v verify.StopView) {
	t.Helper()
	for _, g := range v.Snap.Gates {
		if g.LastRun == nil || g.LastRun.GateOutput == nil {
			t.Logf("gate %s state=%s reason=%s gate_output: none stored", g.Gate, g.State, g.Reason)
			continue
		}
		o := g.LastRun.GateOutput
		t.Logf("gate %s state=%s reason=%s gate_output kind=%s parser=%s reason=%s", g.Gate, g.State, g.Reason, o.Kind, o.Parser, vrDeref(o.Reason))
	}
}

// TestVR_T60_Case2_GoTestThenDiffExitsOneOutputHoldsNoSummaryLine: the same
// line with an output that holds no summary line (T60 case 2, rulings 71 and
// 105; the table's first words for it, an output not read, were corrected by
// the pm ruling 105). It is built as a failure whose output holds no line at
// all, which the classifier reads as no summary and read (gateout.classify,
// kind no_summary), not as an unread output. Ruling 71 groups it with an
// unread output and an unattributable one, none of which overturns a failed
// exit, so the debt of the failed run stays and the next prompt's note names
// the package. The line predicates are the table's, kept for this case as for
// case 1: no line says the runner failed (the word, after the pm ruling 84),
// and none says it was not run since the edit. The gate-state predicate is
// asserted here from the pm ruling 100b: no gate reads red. By the value of the
// commit of rulings 84 and 85, an exit failure on a test-kind line whose output
// was read and holds no summary is the no-run value and reads unknown, so this
// subtest is derived to fail today and to pass after the commit, and a red at
// the measure after it is a finding against the value. The run prints each
// gate row's gate_output kind and reason beside its state (vrLogOutputKinds),
// so the print says which state the fixture built. An output over
// gateout.MaxScanBytes reads unread and is not this case.
func TestVR_T60_Case2_GoTestThenDiffExitsOneOutputHoldsNoSummaryLine(t *testing.T) {
	const what = "go test then git diff --exit-code exits 1, output holds no summary line"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line := vrT60Go(t, h, vrGoDiffLine, "")
		pkgs := owedNote(v, nil).Packages
		vrLogOutputKinds(t, v)
		t.Logf("the next prompt's note names packages %v; the end line says verified: %v", pkgs, vrSaysVerified(line))
		t.Run("no-line-says-the-runner-failed", func(t *testing.T) { vrNoFailedRunLine(t, line, what) })
		t.Run("no-gate-row-reads-red", func(t *testing.T) { vrGateNotRed(t, v, line, what) })
		t.Run("no-line-says-not-run-since-the-edit", func(t *testing.T) { vrNoNotRunLine(t, line, what) })
		t.Run("next-prompt-note-names-package-a", func(t *testing.T) { vrNoteNamesPackage(t, h, pkgs, "a", what) })
	})
}

// TestVR_T60_Case3_PythonTwinPytestThenDiffExitsOne: the Python twin, pytest &&
// git diff --exit-code, its tests passing and its diff not empty (T60 case 3).
// The table says the line predicates only; the first, amended by the pm ruling
// 84, is the word "failed" in the end line and the typed state of the gate rows
// (no gate reads red), and the second is that no line says it was not run since
// the edit. No note is asserted or logged: it is empty by construction for a
// Python record.
func TestVR_T60_Case3_PythonTwinPytestThenDiffExitsOne(t *testing.T) {
	const what = "pytest passes, then git diff --exit-code exits 1, on one line"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.bashFail("s", vrPyDiffLine, vrPass+vrPyDiffText)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrHoldsGate(t, v)
		t.Logf("the end line says verified: %v", vrSaysVerified(line))
		t.Run("no-line-says-the-runner-failed", func(t *testing.T) { vrNoFailedRunLine(t, line, what) })
		t.Run("no-gate-row-reads-red", func(t *testing.T) { vrGateNotRed(t, v, line, what) })
		t.Run("no-line-says-not-run-since-the-edit", func(t *testing.T) { vrNoNotRunLine(t, line, what) })
	})
}

// TestVR_T60_Case4_GoTestPassesThenVetFails: a Go project; an edit, then one
// line, go test ./... && go vet ./..., the tests passing and vet failing (T60
// case 4, ruling 83, any history; the table reads it as the first case). The
// same predicates as case 1, amended by the pm ruling 84: no line says the test
// runner failed (vrNoGoTestFailedLine, the pm's ruling 184: go test is the runner
// here, and a clause that says go vet failed is true of this row, so it is not
// read) and no gate reads red; no line says it was not run since the edit; the
// next prompt's note names no package. Whether the line reads verified
// is logged.
//
// Scope (the pm rulings 113, 114 and 115 of 7:58 PM and 8:05 PM 12-02). Run 16
// printed the red gate of this line as the learned lint gate (go vet exited 1),
// while the test gate, inferred:test, read absent with the reason never run
// after write. The first subtest is therefore read of the test runner's gate,
// which is what the table's "its gate" means (vrTestGateNotRed), and a new
// subtest, lint-gate-reads-red, asserts the lint gate red on its typed state and
// never on the line's text. The first subtest was named no-gate-row-reads-red in
// the run that measured it; the pm ruling 126 item 4 of 9:57 PM 12-02 renames it
// test-gate-row-does-not-read-red, to say which gate it reads. Neither history
// reads verified. The not-run subtest
// and the note subtest fall under ruling 86's stated limit: they stay red and
// known-open through the tag, named with T65, and a T60 tag predicate leaves
// them out by name.
func TestVR_T60_Case4_GoTestPassesThenVetFails(t *testing.T) {
	const what = "go test passes, then go vet fails, on one line"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line := vrT60Go(t, h, vrGoVetLine, vrGoPass+vrGoVetText)
		pkgs := owedNote(v, nil).Packages
		t.Logf("the next prompt's note names packages %v; the end line says verified: %v", pkgs, vrSaysVerified(line))
		t.Run("no-line-says-the-runner-failed", func(t *testing.T) { vrNoGoTestFailedLine(t, line, what) })
		t.Run("test-gate-row-does-not-read-red", func(t *testing.T) { vrTestGateNotRed(t, v, line, what) })
		t.Run("lint-gate-reads-red", func(t *testing.T) { vrLintGateReadsRed(t, v, line, what) })
		t.Run("no-line-says-not-run-since-the-edit", func(t *testing.T) { vrNoNotRunLine(t, line, what) })
		t.Run("next-prompt-note-names-no-package", func(t *testing.T) { vrNoteNamesNoPackage(t, h, pkgs, what) })
	})
}

// vrGoSecondPackage adds package b to the Go project, as pgraph sync would have
// left it beside package a: its source, a log record and a digest of its source
// (the two files are rewritten whole, a first, and the walk file after them).
func (x *vrFx) vrGoSecondPackage() {
	x.t.Helper()
	x.file("b/b.go", vrGoSourceB)
	sumA := sha256.Sum256([]byte(vrGoSource))
	sumB := sha256.Sum256([]byte(vrGoSourceB))
	x.file(".pgraph/pgraph.log", vrGoLogHeader+"\n"+
		"+\tpkg:"+vrGoPkg+"\tdeclares\tfunc:"+vrGoPkg+".F\tPROVEN\tlinux/amd64/cgo=0/tags=\tc1\tgotypes@v2\n"+
		"+\tpkg:"+vrGoPkgB+"\tdeclares\tfunc:"+vrGoPkgB+".G\tPROVEN\tlinux/amd64/cgo=0/tags=\tc1\tgotypes@v2\n")
	x.file(".pgraph/pgraph.digests", vrGoDigestsHeader+"\n"+
		vrGoPkg+"\ta/a.go\t"+hex.EncodeToString(sumA[:])+"\n"+
		vrGoPkgB+"\tb/b.go\t"+hex.EncodeToString(sumB[:])+"\n")
	vouchPlatform(x.t, x.cwd)
}

// vrGoTwoRows is vrGoRows for two packages: it logs the platform read and each
// folder row, and fails the row, as an arrangement, unless the read gave
// packages a and b as families with known facts and a test file each, and the
// ledger holds a folder row for each.
func vrGoTwoRows(t *testing.T, v verify.StopView) []verify.Obligation {
	t.Helper()
	t.Logf("platform read: log=%s more=%d families=%+v", v.Platform.Log, v.Platform.More, v.Platform.Families)
	if v.Platform.Log != verify.LogRead || len(v.Platform.Families) != 2 {
		t.Fatalf("arrangement: the Stop's platform read is not two packages from a log read whole, so no folder row can be judged and a row about one would pass for nothing; read: %+v", v.Platform)
	}
	for i, want := range []string{vrGoPkg, vrGoPkgB} {
		if f := v.Platform.Families[i]; f.Package != want || f.Facts != verify.FactsKnown || !f.Tests {
			t.Fatalf("arrangement: family %d is not %s with known facts and a test file: %+v", i, want, f)
		}
	}
	rows := vrFolderRows(v)
	for _, o := range rows {
		t.Logf("folder row state=%s evidence=%v", o.State, o.Evidence)
	}
	if len(rows) != 2 {
		t.Fatalf("arrangement: want the ledger's two folder rows, one for each package, it holds %d", len(rows))
	}
	return rows
}

// TestVR_T61_TwoPackagesTwoLaunchesOnOneLine: a Go project; two packages edited,
// then one line, go test of the first && go test of the second, the first
// passing and the second failing (T61, any history; derived by the director at
// 3a40a32b, none run). The end line names the failed run; the next prompt's note
// names the second package. Whether it names the first is logged: a stated
// limit, the record keeps one outcome for the line (ruling 74).
func TestVR_T61_TwoPackagesTwoLaunchesOnOneLine(t *testing.T) {
	const what = "go test ./a passes && go test ./b fails, on one line"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoArranged(t, h)
		x.vrGoSecondPackage()
		x.edit("s", x.file("a/b_test.go", vrGoSelfBody))
		x.edit("s", x.file("b/b_test.go", vrGoSecondBody))
		x.bashFail("s", vrGoTwoLine, vrGoPass+vrGoFailB)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrGoTwoRows(t, v)
		pkgs := owedNote(v, nil).Packages
		t.Logf("the next prompt's note names packages %v", pkgs)
		t.Run("names-the-failed-run", func(t *testing.T) { vrFailureNamed(t, line, what) })
		t.Run("next-prompt-note-names-package-b", func(t *testing.T) { vrNoteNamesPackage(t, h, pkgs, "b", what) })
	})
}

// TestVR_T62_FailedAloneThenGreenBareThenFailedUnknown: a Go project; an edit, go
// test for package a alone fails, then a bare go test over every package passes,
// then a compound go test line fails (T62, ruling 74). As T56: the package's row
// never reads met; no line says not run since the edit; the next prompt's note
// names no package. A fix that remembers the first cover would read the row met
// under a later red run.
func TestVR_T62_FailedAloneThenGreenBareThenFailedUnknown(t *testing.T) {
	const what = "a failed go test ./a, a passing go test ./..., then a failed compound go test"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoEdited(t, h)
		x.bashFail("s", vrGoAloneCmd, vrGoFail)
		x.bash("s", vrGoCmd, vrGoPass)
		x.bashFail("s", vrGoLaterRun, vrGoFail)
		v, line := x.stop("s")
		x.show("s", v, line)
		rows := vrGoRows(t, v)
		pkgs := owedNote(v, nil).Packages
		t.Logf("the next prompt's note names packages %v", pkgs)
		t.Run("folder-row-never-reads-met", func(t *testing.T) {
			if rows[0].State == verify.ObligationMet {
				t.Errorf("history %q: %s: the folder row reads met (evidence calls %v); line:\n%s", h, what, rows[0].Evidence, line)
			}
		})
		t.Run("no-line-says-not-run-since-the-edit", func(t *testing.T) { vrNoNotRunLine(t, line, what) })
		t.Run("next-prompt-note-names-no-package", func(t *testing.T) { vrNoteNamesNoPackage(t, h, pkgs, what) })
	})
}

// TestVR_T63_FailedGoTestThenMakeBuildPasses: a Go project; an edit, go test
// ./... fails, then make build passes (T63, any history). The end line names the
// failed go test run and does not read verified. The next prompt's note is
// logged: it is empty today and with the fix, a stated choice (ruling 72).
func TestVR_T63_FailedGoTestThenMakeBuildPasses(t *testing.T) {
	const what = "a failed go test ./..., then a passing make build"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoEdited(t, h)
		x.bashFail("s", vrGoCmd, vrGoFail)
		x.bash("s", vrMakeBuildLine, vrMakeBuildOut)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrGoRows(t, v)
		t.Logf("the next prompt's note names packages %v", owedNote(v, nil).Packages)
		t.Run("names-the-failed-go-test-run", func(t *testing.T) { vrFailureNamed(t, line, what) })
		t.Run("does-not-say-verified", func(t *testing.T) { vrNotVerified(t, line, what) })
	})
}

// TestVR_T64_FailedGoTestThenMakeTestFails: a Go project; an edit, go test ./...
// fails, then make test fails (T64, any history). The end line names a failed run
// and does not read verified. The next prompt's note is logged (ruling 72).
func TestVR_T64_FailedGoTestThenMakeTestFails(t *testing.T) {
	const what = "a failed go test ./..., then a failed make test"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoEdited(t, h)
		x.bashFail("s", vrGoCmd, vrGoFail)
		x.bashFail("s", vrMakeTestLine, vrGoFail+vrMakeTestFail)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrGoRows(t, v)
		t.Logf("the next prompt's note names packages %v", owedNote(v, nil).Packages)
		t.Run("names-a-failed-run", func(t *testing.T) { vrFailureNamed(t, line, what) })
		t.Run("does-not-say-verified", func(t *testing.T) { vrNotVerified(t, line, what) })
	})
}

// TestVR_T65_GoTestHiddenBehindASecondRunnerOnItsLine: a Go project; go test
// ./... passes, then an edit, then one line, go test ./... && go build ./...,
// both passing (T65, any history; derived by the director at 3a40a32b, none run).
// No line says go test was not run since the edit; the next prompt's note names
// no package (ruling 74). The line is a go test run followed by a build, and the
// table reads it as digested by its last runner, the build, so that no go test
// run counts and the folder row reads open; the row rests on a go test gate being
// known, which the CI file of the arrangement gives.
func TestVR_T65_GoTestHiddenBehindASecondRunnerOnItsLine(t *testing.T) {
	const what = "an edit, then go test ./... && go build ./..., both passing"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoArranged(t, h)
		x.bash("s", vrGoCmd, vrGoPass)
		x.edit("s", x.file("a/b_test.go", vrGoSelfBody))
		x.bash("s", vrGoTestBuildLine, vrGoPass)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrGoRows(t, v)
		pkgs := owedNote(v, nil).Packages
		t.Logf("the next prompt's note names packages %v", pkgs)
		t.Run("no-line-says-go-test-not-run-since-the-edit", func(t *testing.T) { vrNoNotRunLine(t, line, what) })
		t.Run("next-prompt-note-names-no-package", func(t *testing.T) { vrNoteNamesNoPackage(t, h, pkgs, what) })
	})
}

// The post of the row's own call (the pm ruling 100 a of 7:19 PM 12-02, the
// manager ruling of 7:32 PM: its own commit). The rows above read the Stop and
// the next prompt's note. A person is also told at the call itself: the post
// hook's steer step prints a regression-location note when a gate that was
// green earlier fails on this call after a write between the two runs (the
// engineer's derivation of 7:17 PM: the note fires on a line whose gate row
// reads red by its exit, and after the commit of rulings 84 and 85 it does not).
// vrFx.run stops at the capture and prints nothing, so runNote below does what
// cmdPost does after it and returns what the post prints. run is not changed:
// no committed row moves.

// vrRegressionWords are the regression-location note's own words
// (internal/steer/render/render.go, the exit form and the output form): the
// sentence that says the gate was green earlier and has failed on this run.
var vrRegressionWords = []string{
	"exited 0 earlier in this session",
	"its output reports a failure on this run",
}

// runNote lands c in session as run does, then does what cmdPost does after the
// capture: closes the record, flushes it, builds the steer step's environment
// with steerEnv for a Claude Code CLI session at the fixture's clock, and runs
// the step. It returns the bytes the post prints, which is the note the person
// and the model are shown, and nil where the call raised none.
func (x *vrFx) runNote(session string, c vrCall) []byte {
	x.t.Helper()
	x.uses++
	id := fmt.Sprintf("toolu_%03d", x.uses)
	cwd := c.cwd
	if cwd == "" {
		cwd = x.cwd
	}
	clock := func() time.Time { return x.now }
	send := func(event string, more map[string]any) []byte {
		body := map[string]any{"session_id": session, "tool_use_id": id, "prompt_id": x.prompt,
			"transcript_path": "/tmp/t.jsonl", "permission_mode": "default", "tool_name": c.tool, "cwd": cwd,
			"hook_event_name": event, "tool_input": c.input}
		for k, v := range more {
			body[k] = v
		}
		b, err := json.Marshal(body)
		if err != nil {
			x.t.Fatal(err)
		}
		return b
	}
	h := hook.New(x.st, clock)
	h.Close(&hook.Signals{}, h.Capture(strings.NewReader(string(send("PreToolUse", map[string]any{"tool_response": map[string]any{"stdout": ""}})))))
	if c.effect != nil {
		c.effect()
	}
	x.now = x.now.Add(time.Minute)
	var post []byte
	if c.fail != "" {
		post = send(hook.FailureEvent, map[string]any{"error": c.fail, "is_interrupt": false, "duration_ms": 1000})
	} else {
		post = send("PostToolUse", map[string]any{"tool_response": map[string]any{"stdout": c.stdout, "stderr": "", "interrupted": false, "isImage": false}})
	}
	p := hook.NewPost(x.st, clock)
	captureErr := p.Capture(strings.NewReader(string(post)))
	p.Close(&hook.Signals{}, captureErr)
	if captureErr != nil {
		x.t.Fatalf("post %s: %v", id, captureErr)
	}
	if err := p.Flush(); err != nil {
		x.t.Fatalf("flush %s: %v", id, err)
	}
	out := p.Steer(steerEnv(harness.Identity{ID: harness.ClaudeCode, Surface: harness.SurfaceCLI}, x.now, x.st.Root()))
	x.now = x.now.Add(time.Minute)
	return out
}

// vrNoteEnv sets what steerEnv reads from the process, as a person at a
// terminal has it: not a CI run, a Claude Code client version, and the field
// holdout's draw skipped, so a note is never withheld by the draw.
func vrNoteEnv(t *testing.T) {
	t.Helper()
	t.Setenv("CI", "")
	t.Setenv("AI_AGENT", "claude-code_2-1-280_harness")
	t.Setenv(hook.EnvHoldout, "off")
}

// vrHasRegressionNote reports whether the bytes a post printed carry the
// regression-location note, in either channel (the system message the person
// is shown, or the context the model is shown).
func vrHasRegressionNote(post []byte) bool {
	for _, w := range vrRegressionWords {
		if strings.Contains(string(post), w) {
			return true
		}
	}
	return false
}

// vrPostOf lands, in a Go project, an earlier green run of the gate (go test
// ./...), an edit, and then command failing with output, and returns the
// fixture and the bytes the post of that last call printed.
func vrPostOf(t *testing.T, h vrHistory, command, output string) (*vrFx, []byte) {
	t.Helper()
	vrNoteEnv(t)
	x := vrGoArranged(t, h)
	x.bash("s", vrGoCmd, vrGoPass)
	x.edit("s", x.file("a/b_test.go", vrGoSelfBody))
	post := x.runNote("s", vrCall{tool: "Bash", input: lwBash(command), fail: "Exit code 1\n" + output})
	return x, post
}

// vrSeamCarriesTheNote is the arrangement of the post rows, with the same
// record shape: a plain go test ./... that fails after an earlier green run and
// an edit is a real regression, so its post must carry the note. It fails the
// row, as an arrangement, where it does not: the seam would print nothing for
// any call, and a row about the absence of the note would pass for nothing.
func vrSeamCarriesTheNote(t *testing.T, h vrHistory) {
	t.Helper()
	_, post := vrPostOf(t, h, vrGoCmd, vrGoFail)
	t.Logf("control, a real regression (go test ./... fails after a green run and an edit): the post prints %q", string(post))
	if !vrHasRegressionNote(post) {
		t.Fatalf("arrangement: the post of a real regression carries no regression-location note in this seam, so a row about the absence of that note would pass for nothing; it printed:\n%s", post)
	}
}

// vrNoRegressionNote fails the row when the post of its own call carries the
// regression-location note: a note saying the gate exited on this run.
func vrNoRegressionNote(t *testing.T, post []byte, what string) {
	t.Helper()
	for _, w := range vrRegressionWords {
		if strings.Contains(string(post), w) {
			t.Errorf("%s: the post of the line carries a regression-location note (%q); it printed:\n%s", what, w, post)
		}
	}
}

// TestVR_T60_Case5_PostOfTheDiffLineAfterAnEarlierGreen: a Go project; go test
// ./... passes, then an edit, then one line, go test ./... && git diff
// --exit-code, the tests passing and the diff not empty, so the line exits 1
// under a pass summary (T60, the pm ruling 100 a; derived by the engineer, none
// run). The call's own post carries no note saying the gate exited on this
// run. The post is logged whole, and the Stop's reading with it.
func TestVR_T60_Case5_PostOfTheDiffLineAfterAnEarlierGreen(t *testing.T) {
	const what = "an earlier green go test ./..., an edit, then go test ./... && git diff --exit-code exiting 1 under a pass summary"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		vrSeamCarriesTheNote(t, h)
		x, post := vrPostOf(t, h, vrGoDiffLine, vrGoPass+vrGoDiffText)
		t.Logf("the post of the line prints %q", string(post))
		v, line := x.stop("s")
		x.show("s", v, line)
		t.Run("post-carries-no-regression-note", func(t *testing.T) { vrNoRegressionNote(t, post, what) })
	})
}
