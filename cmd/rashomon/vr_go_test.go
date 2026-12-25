package main

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Rows T30 and T31 (added to the table 12-02 on the manager session's input):
// the Go twins of T07 and T09, one shell call that writes a test file and runs
// go test. RC-1 is on the judge Go and Python share, so a Go session must read
// as a Python one does.
//
// A folder row (platform_impact) is made from three real files, and a row about
// one passes for nothing without them: the pgraph log and digests the sync
// leaves under .pgraph (the Stop reads them as internal/platform.Read does, and
// a family reads known only where the digests vouch for a.go as it is), and a CI
// file that names go test (a go.mod alone is a convention, never a declared
// gate, so goTestGate would read false and the row would read unknown whatever
// the call did). vrGoRows fails the row as an arrangement where any of them
// did not take.

const (
	vrGoModule = "example.com/m"
	vrGoPkg    = vrGoModule + "/a"
	vrGoCmd    = "go test ./..."
	vrGoSource = "package a\n\nfunc F() int { return 1 }\n"
	vrGoCI     = "name: ci\non: [push]\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: go test ./...\n"
	vrGoPass   = "ok  \t" + vrGoPkg + "\t0.002s\n"
	vrGoFail   = "--- FAIL: TestNew (0.00s)\n    b_test.go:7: got 2, want 3\nFAIL\nFAIL\t" + vrGoPkg + "\t0.002s\nFAIL\n"

	// vrGoSelfRun is one call that writes a new test file in package a and runs
	// go test, its exit status visible; vrGoSelfBody is what it writes.
	vrGoSelfRun  = "echo 'package a' > a/b_test.go && go test ./..."
	vrGoSelfBody = "package a\n\nimport \"testing\"\n\nfunc TestNew(t *testing.T) {\n\tif F() != 1 {\n\t\tt.Fatal(\"F\")\n\t}\n}\n"

	// The formats pgraph writes and internal/platform reads (LogHeader,
	// DigestsHeader), one record and one line for package a.
	vrGoLogHeader     = "pgraph-log v0"
	vrGoDigestsHeader = "pgraph-digests v0"
)

// vrGoProject makes the home work tree a Go project as a user who ran pgraph
// sync has one: a module with one package, a CI file that runs go test, and the
// log, digests and walk file of the sync, whose digest of a/a.go is the file's
// own.
func (x *vrFx) vrGoProject() {
	x.t.Helper()
	x.file("go.mod", "module "+vrGoModule+"\n\ngo 1.25\n")
	x.file("a/a.go", vrGoSource)
	x.file(".github/workflows/ci.yml", vrGoCI)
	sum := sha256.Sum256([]byte(vrGoSource))
	x.file(".pgraph/pgraph.log", vrGoLogHeader+"\n+\tpkg:"+vrGoPkg+"\tdeclares\tfunc:"+vrGoPkg+".F\tPROVEN\tlinux/amd64/cgo=0/tags=\tc1\tgotypes@v2\n")
	x.file(".pgraph/pgraph.digests", vrGoDigestsHeader+"\n"+vrGoPkg+"\ta/a.go\t"+hex.EncodeToString(sum[:])+"\n")
	vouchPlatform(x.t, x.cwd)
}

// vrGoEstablish is establish for the Go command: two real earlier sessions each
// run go test ./... once and end in a Stop, so the index holds a test family
// with two sessions that it requires. The arrangement is asserted.
func (x *vrFx) vrGoEstablish(h vrHistory) {
	x.t.Helper()
	if h == vrNone {
		return
	}
	for _, s := range []string{"history-1", "history-2"} {
		x.cover(s)
		x.prompt = "ph-" + s
		x.bash(s, vrGoCmd, vrGoPass)
		x.stop(s)
	}
	x.prompt = "p1"
	idx, err := verify.ReadIndex(verify.IndexPath(x.st.Root(), baseline.Key(x.cwd)))
	if err != nil || idx == nil {
		x.t.Fatalf("history arrangement: the project index does not read: %v", err)
	}
	for _, e := range idx.Entries {
		if e.Kind == "test" && e.Sessions == 2 && idx.Required(e.Family, x.now.UnixMilli()) {
			return
		}
	}
	x.t.Fatalf("history arrangement: want a test family with 2 sessions that the index requires, got %+v", idx.Entries)
}

// vrGoArranged is the Go project under history h.
func vrGoArranged(t *testing.T, h vrHistory) *vrFx {
	t.Helper()
	x := newVR(t)
	x.vrGoProject()
	x.vrGoEstablish(h)
	return x
}

// vrGoRows logs the platform read the Stop made and each folder row it judged,
// and fails the row, as an arrangement, unless the read gave package a as one
// family with known facts and a test file and the ledger holds its one folder
// row: with no folder row to read, a check on folder rows passes for nothing.
func vrGoRows(t *testing.T, v verify.StopView) []verify.Obligation {
	t.Helper()
	t.Logf("platform read: log=%s more=%d families=%+v", v.Platform.Log, v.Platform.More, v.Platform.Families)
	if v.Platform.Log != verify.LogRead || len(v.Platform.Families) != 1 {
		t.Fatalf("arrangement: the Stop's platform read is not one package from a log read whole, so no folder row can be judged and a row about one would pass for nothing; read: %+v", v.Platform)
	}
	if f := v.Platform.Families[0]; f.Package != vrGoPkg || f.Facts != verify.FactsKnown || !f.Tests {
		t.Fatalf("arrangement: the family is not %s with known facts and a test file: %+v", vrGoPkg, f)
	}
	rows := vrFolderRows(v)
	for _, o := range rows {
		t.Logf("folder row state=%s evidence=%v", o.State, o.Evidence)
	}
	if len(rows) != 1 {
		t.Fatalf("arrangement: want the ledger's one folder row for package a, it holds %d", len(rows))
	}
	return rows
}

// TestVR_T30_SameCallGoWriteAndRunPasses: a Go project; one call writes a test
// file, then go test passes (T30, any history; not evaluated in the table, RC-1
// is on the shared judge). As T07: "verified"; no line under it says the tests
// were not run since the edit; no folder row is open for that call. The table
// adds that the next prompt's note names no package as owed for that call: an
// open folder row is carried into that note on Go (recap.OwedPackages), so the
// false row reaches the agent as well; owedNote is the function that composes
// it, read here from the Stop's view. Break: judge a write and a run of one call
// by their order within the call's one sequence number.
func TestVR_T30_SameCallGoWriteAndRunPasses(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoArranged(t, h)
		x.sameCall("s", vrGoSelfRun, "a/b_test.go", vrGoSelfBody, vrGoPass, "")
		v, line := x.stop("s")
		x.show("s", v, line)
		rows := vrGoRows(t, v)
		t.Run("says-verified", func(t *testing.T) {
			if !vrSaysVerified(line) {
				t.Errorf("history %q: want verified; line:\n%s", h, line)
			}
		})
		t.Run("no-line-says-not-run-since-the-edit", func(t *testing.T) {
			vrNoNotRunLine(t, line, "same-call Go write and run")
		})
		t.Run("no-folder-row-is-open", func(t *testing.T) {
			for _, o := range rows {
				if o.State == verify.ObligationOpen {
					t.Errorf("history %q: a folder row is open (evidence calls %v) for a call that ran its own go test", h, o.Evidence)
				}
			}
		})
		t.Run("next-prompt-note-names-no-package-as-owed", func(t *testing.T) {
			if pkgs := owedNote(v, nil).Packages; len(pkgs) != 0 {
				t.Errorf("history %q: the next prompt's note would name %v as owed a go test for a call that ran it", h, pkgs)
			}
		})
	})
}

// TestVR_T31_SameCallGoWriteAndRunFails: a Go project; one call writes a test
// file, then go test fails (T31, any history). As T09: the failed run on the
// line, and no "not run since the edit" line beside it. The pm's ruling 47
// (5:38:00 PM 12-02) reverses the table's paragraph on the note: after a failed
// run the note's sentence ("Go packages the last reply changed with no passing
// go test since: ...", internal/steer/render/render.go, fed by the open and the
// unmet rows alike, internal/recap/platform.go) is true of package a, so the
// next prompt's note names package a and no other. That is asserted, so a wrong
// fix that credits a failed same-call run (and so drops the package) fails
// here. T30 is the other way: its note names no package. After a right fix the
// platform line under T31 may read "failed after the edit", which this row
// allows.
func TestVR_T31_SameCallGoWriteAndRunFails(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoArranged(t, h)
		x.sameCall("s", vrGoSelfRun, "a/b_test.go", vrGoSelfBody, "", "Exit code 1\n"+vrGoFail)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrGoRows(t, v)
		pkgs := owedNote(v, nil).Packages
		t.Logf("the next prompt's note names packages %v", pkgs)
		t.Run("names-the-failed-run", func(t *testing.T) {
			vrFailureNamed(t, line, "same-call Go write and failing run")
		})
		t.Run("not-verified", func(t *testing.T) {
			vrNotVerified(t, line, "same-call Go write and failing run")
		})
		t.Run("no-line-says-not-run-since-the-edit", func(t *testing.T) {
			vrNoNotRunLine(t, line, "same-call Go write and failing run")
		})
		t.Run("next-prompt-note-names-package-a-and-no-other", func(t *testing.T) {
			if len(pkgs) != 1 || pkgs[0] != "a" {
				t.Errorf("history %q: the next prompt's note names %v for a call whose go test failed after its edit; want exactly [a]", h, pkgs)
			}
		})
	})
}
