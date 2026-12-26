//go:build !windows

// The mutation sweep's own tests: the acceptance tests of DEL-1, DEL-2,
// DEL-17 and DEL-21. sweep.py rewrites tracked source files in place and
// restores them afterwards, so these tests drive its read-only modes (--list, --check)
// against the real tree and against fixtures, and read the workflow files
// directly. TestStrict_ is one exception: it runs the full sweep, but only
// against a throwaway module of its own under a TempDir, never this tree.
package mutation

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// sweep runs sweep.py with dir as the working directory and returns its stdout
// and exit status. Thirty seconds is a generous bound for the read-only modes,
// which exec a few dozen small files and read their targets.
//
// On timeout the whole process group gets SIGTERM, never SIGKILL. The sweep
// backs tracked files up in memory and restores them from a signal handler;
// SIGKILL skips that handler and leaves a deliberately broken source file in
// the tree, the one residue the script says it cannot prevent. The group
// matters too: a `go test ./...` the sweep may have started would otherwise
// outlive it.
func sweep(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	return sweepRun(t, dir, 30*time.Second, nil, args...)
}

// sweepTimeout is sweep with an explicit bound. TestStrict_ is the one
// caller that needs more than 30s: it is the only test that runs the real
// sweep, which shells out to `go test ./...` twice against a throwaway
// module, and a cold build cache can make that slower than 30s has room for.
func sweepTimeout(t *testing.T, dir string, timeout time.Duration, args ...string) (string, int) {
	t.Helper()
	return sweepRun(t, dir, timeout, nil, args...)
}

// sweepEnv is sweep with extra environment entries, so a test can put a fake
// go on PATH.
func sweepEnv(t *testing.T, dir string, extraEnv []string, args ...string) (string, int) {
	t.Helper()
	return sweepRun(t, dir, 30*time.Second, extraEnv, args...)
}

// sweepErr is sweep, but returns stderr instead of stdout: report() (the
// --check problem printer) writes every problem line to stderr, never
// stdout, so a test asserting on a problem's own text (not just the exit
// code) needs this, not sweep.
func sweepErr(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	_, errOut, code := sweepRunStderr(t, dir, 30*time.Second, nil, args...)
	return errOut, code
}

// sweepRun is what sweep, sweepTimeout and sweepEnv share: an explicit bound
// and extra environment entries, either of which may be the default.
func sweepRun(t *testing.T, dir string, timeout time.Duration, extraEnv []string, args ...string) (string, int) {
	t.Helper()
	stdout, _, code := sweepRunStderr(t, dir, timeout, extraEnv, args...)
	return stdout, code
}

// sweepRunStderr is sweepRun with stderr returned too: --check prints each
// problem there, so a test that wants a refusal to name its row reads it.
func sweepRunStderr(t *testing.T, dir string, timeout time.Duration, extraEnv []string, args ...string) (string, string, int) {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not on PATH; the sweep cannot run here")
	}
	script, err := filepath.Abs("sweep.py")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, append([]string{script}, args...)...)
	cmd.Dir = dir
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("sweep.py %s did not finish within %s; stderr:\n%s", strings.Join(args, " "), timeout, stderr.String())
	}
	// A bad mutant file is a reported problem, never an unhandled Python
	// exception: a traceback here means a malformed input reached code that
	// assumed it was well-formed, which is the defect itself, not evidence
	// that the input was rejected.
	if strings.Contains(stderr.String(), "Traceback (most recent call last)") {
		t.Fatalf("sweep.py %s crashed with an unhandled exception instead of reporting a problem:\n%s",
			strings.Join(args, " "), stderr.String())
	}
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("sweep.py %s: %v", strings.Join(args, " "), err)
		}
		t.Logf("sweep.py %s exited %d; stderr:\n%s", strings.Join(args, " "), exit.ExitCode(), stderr.String())
		return stdout.String(), stderr.String(), exit.ExitCode()
	}
	return stdout.String(), stderr.String(), 0
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// mutant renders one m(...) call, and importEntry the IMPORTS assignment a
// break with an import edit adds beside it. Go's %q and Python's double-quoted
// string share the escapes these fixtures need.
func mutant(name, file, old, new, test string) string {
	return fmt.Sprintf("m(%q, %q, %q, %q, %q)\n", name, file, old, new, test)
}

func importEntry(name, file, old, new string) string {
	return fmt.Sprintf("IMPORTS[%q] = (%q, %q, %q)\n", name, file, old, new)
}

// mutantOnPlatform is mutant with the platform= keyword a mutant adds when
// its judging test only means something on one GOOS, even though its target
// builds everywhere.
func mutantOnPlatform(name, file, old, new, test, platform string) string {
	return fmt.Sprintf("m(%q, %q, %q, %q, %q, platform=%q)\n", name, file, old, new, test, platform)
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, ln := range strings.Split(s, "\n") {
		if ln != "" {
			out = append(out, ln)
		}
	}
	return out
}

// pyStyleGlob matches filepath.Glob, except it drops any result whose base
// name starts with ".". Python's glob module does that by default and
// sweep.py relies on it; Go's does not, so a dotfile sitting in mutants/ --
// an editor lock, a stray ".DS_Store" -- is a file this test would expect
// the sweep to load and the sweep would never attempt to.
func pyStyleGlob(pattern string) ([]string, error) {
	all, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range all {
		if !strings.HasPrefix(filepath.Base(f), ".") {
			out = append(out, f)
		}
	}
	return out, nil
}

// Python's glob skips a dotfile by default; filepath.Glob does not. A
// leftover editor lock or ".DS_Store" dropped into mutants/ would then be a
// file this suite expects the sweep to load, and one the sweep never does.
func TestPyStyleGlobDropsDotfiles(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.py"), "")
	write(t, filepath.Join(dir, ".#a.py"), "")
	write(t, filepath.Join(dir, ".DS_Store"), "")
	got, err := pyStyleGlob(filepath.Join(dir, "*"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(dir, "a.py")}
	if !slicesEqual(got, want) {
		t.Errorf("pyStyleGlob = %v, want %v", got, want)
	}
}

// DEL-1. --list is the concatenation, in sorted file order, of what each file
// under mutants/ declares, and no name repeats. Names are counted rather than
// m( calls, deliberately: one call may declare several mutants from a loop, so
// a count of calls is wrong in both directions.
func TestDEL1_SweepLoadsEveryMutantFileOnce(t *testing.T) {
	root := moduleRoot(t)
	out, code := sweep(t, root, "--list")
	if code != 0 {
		t.Fatalf("--list exited %d", code)
	}
	full := nonEmptyLines(out)
	if len(full) == 0 {
		t.Fatal("--list printed no mutant")
	}
	seen := map[string]int{}
	for i, name := range full {
		if j, ok := seen[name]; ok {
			t.Errorf("name %q is listed twice, at %d and %d", name, j+1, i+1)
		}
		seen[name] = i
	}

	files, err := pyStyleGlob("mutants/*.py")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no files under mutants/")
	}
	sort.Strings(files)
	var joined []string
	for _, f := range files {
		out, code := sweep(t, root, "--list", "--files", f)
		if code != 0 {
			t.Errorf("--list --files %s exited %d", f, code)
			continue
		}
		names := nonEmptyLines(out)
		if len(names) == 0 {
			t.Errorf("%s declares no mutant", f)
		}
		joined = append(joined, names...)
	}
	if strings.Join(joined, "\n") != strings.Join(full, "\n") {
		t.Errorf("--list (%d names) is not the per-file lists in sorted order (%d names from %d files)",
			len(full), len(joined), len(files))
	}
}

// DEL-1, the import edits. An IMPORTS entry is declared beside the mutant it
// belongs to: each file loads into a namespace of its own, and an entry whose
// mutant another file declares, or that no file declares, is refused rather
// than merged, so no file can overwrite another's import edit.
func TestDEL1b_ImportEntryDeclaredBesideItsMutant(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "target.go"), "package x\n\nimport (\n\t\"fmt\"\n)\n\nfunc a() int { return 1 }\n")
	const name = "fixture mutant with an import edit"
	declaring := mutant(name, "target.go", "return 1", "return 2", "TestFixture_")
	entry := importEntry(name, "target.go", "\t\"fmt\"\n", "\t\"fmt\"\n\t\"os\"\n")
	other := mutant("fixture other mutant", "target.go", "func a", "func z", "TestFixture_")
	cases := []struct {
		name   string
		files  map[string]string
		wantOK bool
	}{
		{"beside its mutant", map[string]string{"a.py": declaring + entry}, true},
		{"in another file", map[string]string{"a.py": declaring, "b.py": other + entry}, false},
		{"for a mutant no file declares", map[string]string{"b.py": other + entry}, false},
		{"IMPORTS rebound instead of updated in place", map[string]string{
			"a.py": declaring + fmt.Sprintf("IMPORTS = {%q: (%q, %q, %q)}\n", name, "target.go", "\t\"fmt\"\n", "\t\"fmt\"\n\t\"os\"\n"),
		}, false},
		{"IMPORTS entry is not a 3-tuple", map[string]string{
			"a.py": declaring + fmt.Sprintf("IMPORTS[%q] = (%q, %q)\n", name, "target.go", "\t\"fmt\"\n"),
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fixtures := t.TempDir()
			args := []string{"--check"}
			for _, f := range []string{"a.py", "b.py"} {
				if text, ok := tc.files[f]; ok {
					path := filepath.Join(fixtures, f)
					write(t, path, text)
					args = append(args, "--files", path)
				}
			}
			_, code := sweep(t, dir, args...)
			if (code == 0) != tc.wantOK {
				t.Errorf("--check exited %d with the import entry %s", code, tc.name)
			}
		})
	}
}

// --files is documented as relative to test/mutation, which is where a path
// typed by hand usually is -- but the sweep is run from the module root, and
// a path tab-completed from there carries the test/mutation/ prefix. That
// shape must resolve too.
func TestFilesPatternResolvesAgainstCurrentDirectoryFirst(t *testing.T) {
	root := moduleRoot(t)
	out, code := sweep(t, root, "--list", "--files", "test/mutation/mutants/DEL-1_per-change-files.py")
	if code != 0 {
		t.Fatalf("--files with a module-root-relative path exited %d", code)
	}
	if len(nonEmptyLines(out)) == 0 {
		t.Fatal("--files with a module-root-relative path listed no mutant")
	}
}

// DEL-2. --check refuses an anchor that occurs other than exactly once in its
// target, and an import edit's anchor likewise: the sweep applies each by
// replacing its first occurrence, so a repeated anchor mutates whichever site
// comes first and the verdict is about a break nobody wrote.
func TestDEL2_NewAnchorsAreUnique(t *testing.T) {
	dir := t.TempDir()
	// The duplicate anchor used for the import-anchor cases, "return 1", is
	// kept out of the function the main mutation targets: check() now counts
	// an import anchor against the text AFTER the main mutation is applied,
	// so an anchor that only duplicated inside the mutated span would read as
	// unique once that span is gone, which is not what these cases test.
	write(t, filepath.Join(dir, "target.go"), "package x\n\nimport (\n\t\"fmt\"\n)\n\nfunc a() int { return 1 }\n\nfunc b() int { return 1 }\n\nfunc c() int { return 9 }\n")
	const unique = "func c() int { return 9 }"
	cases := []struct {
		name, old, importAnchor string
		wantOK                  bool
	}{
		{"anchor occurs twice", "return 1", "", false},
		{"anchor occurs once", unique, "", true},
		{"anchor occurs never", "return 42", "", false},
		{"import anchor occurs once", unique, "\t\"fmt\"\n", true},
		{"import anchor occurs twice", unique, "return 1", false},
		{"import anchor occurs never", unique, "\t\"nope\"\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			name := "fixture " + tc.name
			text := mutant(name, "target.go", tc.old, "mutated", "TestFixture_")
			if tc.importAnchor != "" {
				text += importEntry(name, "target.go", tc.importAnchor, tc.importAnchor+"\t\"os\"\n")
			}
			file := filepath.Join(t.TempDir(), "fixture.py")
			write(t, file, text)
			_, code := sweep(t, dir, "--check", "--files", file)
			if (code == 0) != tc.wantOK {
				t.Errorf("--check exited %d when the %s", code, tc.name)
			}
		})
	}
}

// check() must count an import anchor in the text the sweep actually sees,
// which is AFTER the main mutation is applied to that file -- not in the
// pristine file, which is what check() reads by default. Here the anchor is
// duplicated in the pristine file, once inside the span the main mutation
// replaces, so the mutated file carries exactly one copy and the import edit
// is well-formed even though a pristine-only count would call it a duplicate.
func TestDEL2d_ImportAnchorCountedAfterMutation(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "target.go"),
		"package x\n\nimport (\n\t\"fmt\"\n)\n\n"+
			"func a() int { fmt.Println(\"x\"); return 1 }\n\n"+
			"func b() int { fmt.Println(\"x\"); return 2 }\n")
	name := "fixture import anchor duplicated only inside the mutated span"
	text := mutant(name, "target.go",
		"func a() int { fmt.Println(\"x\"); return 1 }", "func a() int { return 1 }", "TestFixture_")
	text += importEntry(name, "target.go", "fmt.Println(\"x\")", "fmt.Println(\"x again\")")
	file := filepath.Join(t.TempDir(), "fixture.py")
	write(t, file, text)
	_, code := sweep(t, dir, "--check", "--files", file)
	if code != 0 {
		t.Errorf("--check exited %d for an import anchor duplicated only inside the mutated span", code)
	}
}

// DEL-2, import drift (MASKED-BUILD1). --check refuses a break that leaves an
// import unused and an import edit that drops a package the file still uses,
// naming the row and the package: neither mutant builds, which the sweep would
// learn only hours into a dispatch, and which a harness that builds the binary
// in its TestMain once printed as a red. A use only in a comment or a string
// is no use, a string literal in a body is no import, and a package used
// elsewhere in the file is not orphaned.
func TestDEL2g_ImportDriftIsRefusedAtCheck(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "target.go"), "package x\n\nimport (\n\t\"fmt\"\n\t\"strings\"\n)\n\n"+
		"// fmt.Sprint is named here, in a comment.\nfunc a() string { return fmt.Sprint(1) }\n\n"+
		"func b() string { return strings.ToUpper(\"fmt.x\") }\n\n"+
		"func c() string { return strings.ToLower(\"y\") }\n\n"+
		"var words = []string{\n\t\"strings\",\n}\n")
	cases := []struct {
		name, old, new string
		imports        []string // the import edit's anchor and replacement; none when nil
		wantOK         bool
		named          string // the package a refusal names
	}{
		{"a break that removes the last use, with no import entry",
			"return fmt.Sprint(1)", "return \"1\"", nil, false, "fmt"},
		{"the same break with its import entry",
			"return fmt.Sprint(1)", "return \"1\"", []string{"\t\"fmt\"\n", ""}, true, ""},
		{"a break that leaves another use",
			"return strings.ToUpper(\"fmt.x\")", "return \"FMT.X\"", nil, true, ""},
		{"an import entry that drops a package still used",
			"return fmt.Sprint(1)", "return fmt.Sprint(2)", []string{"\t\"strings\"\n", ""}, false, "strings"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			name := "fixture " + tc.name
			text := mutant(name, "target.go", tc.old, tc.new, "TestFixture_")
			if tc.imports != nil {
				text += importEntry(name, "target.go", tc.imports[0], tc.imports[1])
			}
			file := filepath.Join(t.TempDir(), "fixture.py")
			write(t, file, text)
			_, stderr, code := sweepRunStderr(t, dir, 30*time.Second, nil, "--check", "--files", file)
			if (code == 0) != tc.wantOK {
				t.Fatalf("--check exited %d for %s; stderr:\n%s", code, tc.name, stderr)
			}
			if !tc.wantOK && (!strings.Contains(stderr, name) || !strings.Contains(stderr, " "+tc.named+" ")) {
				t.Errorf("--check refused %s without naming the row and %s:\n%s", tc.name, tc.named, stderr)
			}
		})
	}
}

// DEL-2, second half. A mutant file named <PREFIX>-<n>_... claims that
// requirement row, and the tests it names must pin the same row -- a suffix
// letter (TestREC56b_) pins its parent -- unless shared-tests.txt declares the
// pair. Names that predate the rows (TestH15_) claim nothing, and neither does
// a file that is not named for a row.
func TestDEL2b_TestNameMatchesItsRow(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "target.go"), "package x\n\nfunc a() int { return 1 }\n")
	// A fixture, not the real shared-tests.txt: this test's own declared pair
	// (STR-19 TestSTR82_) is data for THIS test, not a project-wide claim,
	// and must not depend on what the real file happens to hold.
	sharedFixture := filepath.Join(t.TempDir(), "shared-tests.txt")
	write(t, sharedFixture, "STR-19 TestSTR82_\n")
	cases := []struct {
		file, test string
		wantOK     bool
	}{
		{"REC-56_fixture.py", "TestREC49b_", false},
		{"REC-56_fixture.py", "TestREC56_", true},
		{"REC-56_fixture.py", "TestREC56b_|TestREC56_Other", true},
		{"REC-56_fixture.py", "TestH15_", true},
		{"REC-56_fixture.py", "TestREC4[0-9]_", false},
		{"REC-56_fixture.py", "^TestREC49b$", false},
		{"REC-56_fixture.py", "TestREC49b", false},
		{"STR-19_fixture.py", "TestSTR82_", true},
		{"STR-19_fixture.py", "TestSTR82b_", true},
		{"STR-19_fixture.py", "TestSTR81_", false},
		{"H-15_fixture.py", "TestREC49b_", true},
	}
	for _, tc := range cases {
		t.Run(tc.file+" "+tc.test, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), tc.file)
			write(t, file, mutant("fixture "+tc.file+" "+tc.test, "target.go", "return 1", "return 2", tc.test))
			_, code := sweep(t, dir, "--check", "--files", file, "--shared-tests", sharedFixture)
			if (code == 0) != tc.wantOK {
				t.Errorf("--check exited %d for %s naming %s", code, tc.file, tc.test)
			}
		})
	}
}

// The literal scan above finds a row token by its spelling, so a regex that
// reaches the same real test through a metacharacter wedged between its
// letters -- TestRE[C]49_, Test(REC)49_ -- names no literal "TestREC" and
// passed with no problem reported, even though `go test -run` matches it
// exactly as it would match the spelled-out form. Checked by matching the
// regex against the real test corpus, which needs the complete set (no
// --files) and a real func Test to match against.
func TestDEL2f_RowCheckMatchesRealTestsNotJustLiteralSpelling(t *testing.T) {
	cases := []struct {
		name, test string
		wantOK     bool
	}{
		{"bracket class splits the prefix", "TestRE[C]49_", false},
		{"group splits the prefix", "Test(REC)49_", false},
		{"bracket class still pins its own row", "TestRE[C]56_", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, filepath.Join(dir, "target.go"), "package x\n\nfunc a() int { return 1 }\n")
			write(t, filepath.Join(dir, "real_test.go"),
				"package x\n\nimport \"testing\"\n\n"+
					"func TestREC49_(t *testing.T) {}\n\n"+
					"func TestREC56_(t *testing.T) {}\n")
			mdir := filepath.Join(dir, "mutants")
			if err := os.MkdirAll(mdir, 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(mdir, "REC-56_fixture.py"),
				mutant("fixture "+tc.name, "target.go", "return 1", "return 2", tc.test))
			_, code := sweep(t, dir, "--check")
			if (code == 0) != tc.wantOK {
				t.Errorf("--check exited %d for REC-56_fixture.py naming %s", code, tc.test)
			}
		})
	}
}

// check() only validates a mutant's judging test when the whole set was
// loaded (no --files), the same signal DEL-2's legacy-entry check uses,
// because a --files fixture directory carries no real *_test.go and every
// mutant's test name would otherwise fail to match anything that exists.
func TestCheckValidatesJudgingTestExists(t *testing.T) {
	cases := []struct {
		name, test string
		wantOK     bool
	}{
		{"names a real test", "TestReal_Something", true},
		{"does not compile", "Test(", false},
		{"compiles but matches nothing real", "TestNoSuchThing_", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, filepath.Join(dir, "target.go"), "package x\n\nfunc a() int { return 1 }\n")
			write(t, filepath.Join(dir, "real_test.go"),
				"package x\n\nimport \"testing\"\n\nfunc TestReal_Something(t *testing.T) {}\n")
			mdir := filepath.Join(dir, "mutants")
			if err := os.MkdirAll(mdir, 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(mdir, "x.py"), mutant("fixture "+tc.name, "target.go", "return 1", "return 2", tc.test))
			_, code := sweep(t, dir, "--check")
			if (code == 0) != tc.wantOK {
				t.Errorf("--check exited %d for test regex %q", code, tc.test)
			}
		})
	}
}

// swm1Fixture is a root module holding a nested module, sub, with a go.mod of
// its own; each has one function and the test that pins it. Beside them are a
// test under testdata, which `go test ./...` never runs, and notmod, a
// directory with no go.mod.
func swm1Fixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, d := range []string{"sub", "testdata", "notmod", "mutants"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(dir, "go.mod"), "module fixture\n\ngo 1.21\n")
	write(t, filepath.Join(dir, "root.go"), "package fixture\n\nfunc R() int { return 1 }\n")
	write(t, filepath.Join(dir, "root_test.go"), "package fixture\n\nimport \"testing\"\n\n"+
		"func TestFixtureRoot_(t *testing.T) {\n\tif R() != 1 {\n\t\tt.Fatal(R())\n\t}\n}\n")
	write(t, filepath.Join(dir, "testdata", "t_test.go"),
		"package t\n\nimport \"testing\"\n\nfunc TestFixtureTestdata_(t *testing.T) {}\n")
	write(t, filepath.Join(dir, "sub", "go.mod"), "module fixture/sub\n\ngo 1.21\n")
	write(t, filepath.Join(dir, "sub", "s.go"), "package sub\n\nfunc S() int { return 1 }\n")
	write(t, filepath.Join(dir, "sub", "s_test.go"), "package sub\n\nimport \"testing\"\n\n"+
		"func TestFixtureSub_(t *testing.T) {\n\tif S() != 1 {\n\t\tt.Fatal(S())\n\t}\n}\n")
	return dir
}

// SWEEP-MODULE1. A directory with a go.mod of its own is a module apart:
// `go test ./...` from the root stops at it, so a row judged by a test that
// only that module defines prints NOT DETECTED in the sweep, while --check,
// which read every *_test.go under the current directory, passed it. A mutant
// file names the module that runs its rows with MODULE = "<dir>", and --check
// matches each row's test against that module's tests alone (the root's when
// the file names none), read as ./... reads them: no testdata, no directory
// starting with . or _, and no nested module. The module is the test's, not
// the target's: a root test may judge a file inside a nested module through a
// binary it builds (PLW1's pgraph/syncroot.go rows).
func TestSWM1_CheckRefusesATestOutsideTheModuleThatRunsIt(t *testing.T) {
	cases := []struct {
		name, decl, file, test string
		wantErr                string // "" when --check passes
	}{
		{"a nested module's test with no MODULE", "", "sub/s.go", "TestFixtureSub_", `declare MODULE = "sub"`},
		{"the same row declaring its module", `MODULE = "sub"`, "sub/s.go", "TestFixtureSub_", ""},
		{"a module row naming a root test", `MODULE = "sub"`, "sub/s.go", "TestFixtureRoot_", "no func Test in module sub"},
		{"a root row naming a root test", "", "root.go", "TestFixtureRoot_", ""},
		{"a root test judging a nested module's file", "", "sub/s.go", "TestFixtureRoot_", ""},
		{"a test defined only under testdata", "", "root.go", "TestFixtureTestdata_", "no func Test in the root module"},
		{"MODULE names a directory with no go.mod", `MODULE = "notmod"`, "root.go", "TestFixtureRoot_", "has no go.mod"},
		{"MODULE outside the current directory", `MODULE = "../sub"`, "sub/s.go", "TestFixtureSub_", "outside the current directory"},
		{"MODULE that is not a string", `MODULE = 1`, "root.go", "TestFixtureRoot_", "MODULE is 1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := swm1Fixture(t)
			write(t, filepath.Join(dir, "mutants", "x.py"),
				tc.decl+"\n"+mutant("fixture "+tc.name, tc.file, "return 1", "return 2", tc.test))
			errOut, code := sweepErr(t, dir, "--check")
			switch {
			case tc.wantErr == "" && code != 0:
				t.Errorf("--check exited %d; want 0:\n%s", code, errOut)
			case tc.wantErr != "" && code == 0:
				t.Errorf("--check exited 0; want a refusal naming %q", tc.wantErr)
			case tc.wantErr != "" && !strings.Contains(errOut, tc.wantErr):
				t.Errorf("--check refused, but not with %q:\n%s", tc.wantErr, errOut)
			}
		})
	}
}

// SWEEP-MODULE1 (b). The sweep runs a MODULE row's go test with that module as
// the working directory, behind a green baseline of the module's own. The
// root's baseline never enters the module, so a test already red there would
// make each of its rows read as detected; the sweep stops on it instead. The
// target path stays relative to the root, and the tree is restored after.
func TestSWM1b_AModuleRowRunsInItsModuleBehindItsOwnBaseline(t *testing.T) {
	for _, red := range []bool{false, true} {
		t.Run(fmt.Sprintf("module baseline red %v", red), func(t *testing.T) {
			dir := swm1Fixture(t)
			if red {
				write(t, filepath.Join(dir, "sub", "red_test.go"), "package sub\n\nimport \"testing\"\n\n"+
					"func TestFixtureSubRed_(t *testing.T) { t.Error(\"red before any mutation\") }\n")
			}
			write(t, filepath.Join(dir, "mutants", "x.py"),
				"MODULE = \"sub\"\n"+mutant("sub row", "sub/s.go", "return 1", "return 2", "TestFixtureSub_"))
			out, code := sweepTimeout(t, dir, 90*time.Second)
			if red {
				if code == 0 || !strings.Contains(out, "BASELINE NOT GREEN") || !strings.Contains(out, "--- FAIL: TestFixtureSubRed_") {
					t.Errorf("a red baseline in sub exited %d without stopping on it by name:\n%s", code, out)
				}
				return
			}
			if code != 0 || !strings.Contains(out, "baseline in sub: green") || !strings.Contains(out, "went red       <- sub row") {
				t.Errorf("the sub row exited %d without going red in sub behind sub's own baseline:\n%s", code, out)
			}
			if got := readFile(t, filepath.Join(dir, "sub", "s.go")); got != "package sub\n\nfunc S() int { return 1 }\n" {
				t.Errorf("sub/s.go was not restored:\n%s", got)
			}
		})
	}
}

// workflows is every workflow file, and there must be some.
func workflows(t *testing.T, root string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.y*ml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no workflow files under .github/workflows")
	}
	return files
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// DEL-23. The rubric fix list is a named mutant group, constrained like a
// row by its entry id: a file named RUBRIC_<area>-<n>_<slug>.py claims that
// entry, every TestRubric<AREA><n>_ test its mutants name must be that
// entry's, and each of its mutants must name at least one, so a mutant
// cannot be pinned by another entry's test or by none of its own. A suffix
// letter (TestRubricLLD3b_) pins its parent. Other test names claim nothing,
// as they do in a row's file. A RUBRIC_ file whose name carries no entry id
// is refused rather than read as claiming nothing.
func TestDEL23_RubricMutantsNameTheirOwnEntry(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "target.go"), "package x\n\nfunc a() int { return 1 }\n")
	cases := []struct {
		file, test string
		wantOK     bool
	}{
		{"RUBRIC_lld-3_fixture.py", "TestRubricLLD3_OverLongLine", true},
		{"RUBRIC_lld-3_fixture.py", "TestRubricLLD3b_|TestRubricLLD3_Other", true},
		{"RUBRIC_lld-3_fixture.py", "TestRubricLLD3_A|TestH15_B", true},
		{"RUBRIC_lld-3_fixture.py", "TestRubricLLD7_AnOverCapFile", false},
		{"RUBRIC_lld-3_fixture.py", "TestRubricLLD3_A|TestRubricLLD7_B", false},
		{"RUBRIC_lld-3_fixture.py", "TestH15_ZeroCap", false},
		{"RUBRIC_lld-3_fixture.py", "TestREC31_", false},
		{"RUBRIC_errors-11_fixture.py", "TestRubricERRORS1_", false},
		{"RUBRIC_errors-1_fixture.py", "TestRubricERRORS11_", false},
		{"RUBRIC_errors-1_fixture.py", "TestRubricERRORS1_", true},
		{"RUBRIC_lld3_fixture.py", "TestRubricLLD3_", false},
	}
	for _, tc := range cases {
		t.Run(tc.file+" "+tc.test, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), tc.file)
			write(t, file, mutant("fixture "+tc.file+" "+tc.test, "target.go", "return 1", "return 2", tc.test))
			_, code := sweep(t, dir, "--check", "--files", file)
			if (code == 0) != tc.wantOK {
				t.Errorf("--check exited %d for %s naming %s", code, tc.file, tc.test)
			}
		})
	}
}

// DEL-18. A mutant whose target file is excluded from the build on this
// GOOS -- a //go:build tag naming a different platform -- is reported NOT
// JUDGED (platform), never as undetected: the file is not compiled here, so
// mutating its text changes nothing a test on this host could ever see, and
// that is a fact about the platform, not about the test's thoroughness.
func TestDEL18_PlatformExcludedMutantIsNotJudged(t *testing.T) {
	foreign := "linux"
	if runtime.GOOS == "linux" {
		foreign = "darwin"
	}

	dir := t.TempDir()
	write(t, filepath.Join(dir, "go.mod"), "module fixturemod\n\ngo 1.21\n")
	write(t, filepath.Join(dir, "value_host.go"),
		fmt.Sprintf("//go:build !%s\n\npackage fixture\n\nfunc Value() int { return 1 }\n", foreign))
	write(t, filepath.Join(dir, "value_foreign.go"),
		fmt.Sprintf("//go:build %s\n\npackage fixture\n\nfunc Value() int { return 1 }\n", foreign))
	write(t, filepath.Join(dir, "value_test.go"),
		"package fixture\n\nimport \"testing\"\n\nfunc TestFixtureX_Value(t *testing.T) {\n\tif Value() != 1 {\n\t\tt.Fatalf(\"Value() = %d, want 1\", Value())\n\t}\n}\n")

	const name = "fixture value on the foreign platform"
	mutantFile := filepath.Join(t.TempDir(), "fixture.py")
	write(t, mutantFile, mutant(name, "value_foreign.go", "return 1", "return 2", "TestFixtureX_"))

	out, code := sweep(t, dir, "--files", mutantFile)
	if code != 0 {
		t.Fatalf("sweep exited %d; a mutant whose target is not built for GOOS=%s must not fail the sweep on %s:\n%s",
			code, foreign, runtime.GOOS, out)
	}
	if !strings.Contains(out, "NOT JUDGED (platform)") {
		t.Errorf("sweep output does not report the foreign-platform mutant as NOT JUDGED (platform):\n%s", out)
	}
	if strings.Contains(out, "undetected: ["+name) {
		t.Errorf("the foreign-platform mutant was counted undetected, not merely unjudged:\n%s", out)
	}
	// --strict fails on a judging test that SKIPPED, because in CI that means
	// the tooling broke. A target this GOOS does not build is not that: no
	// tooling makes it build, so it must not fail the strict sweep either.
	out, code = sweep(t, dir, "--strict", "--files", mutantFile)
	if code != 0 {
		t.Errorf("--strict exited %d; a mutant whose target is not built for GOOS=%s must not fail the strict sweep on %s:\n%s",
			code, foreign, runtime.GOOS, out)
	}
}

// TestDEL18b_PlatformDeclaredMutantIsNotJudgedOffItsGOOS: a mutant whose
// TARGET builds everywhere but whose judging test only means something on
// one GOOS -- the test itself skips elsewhere by design -- is NOT JUDGED
// (platform) there too, the same verdict DEL-18 gives a build-excluded
// target, once the mutant declares platform=. Before that declaration
// existed, a test like this one put the mutant in the "skipped" bucket,
// which --strict treats as a failure (TestStrict_NotJudgedFailsOnlyWithTheFlag):
// that was the bug a real GOOS-only mutant (REC-34's "the hook never signals
// before flush") hit on Linux, where its judging test is darwin-only.
func TestDEL18b_PlatformDeclaredMutantIsNotJudgedOffItsGOOS(t *testing.T) {
	foreign := "linux"
	if runtime.GOOS == "linux" {
		foreign = "darwin"
	}

	dir := t.TempDir()
	write(t, filepath.Join(dir, "go.mod"), "module fixturemod\n\ngo 1.21\n")
	write(t, filepath.Join(dir, "value.go"), "package fixture\n\nfunc Value() int { return 1 }\n")
	write(t, filepath.Join(dir, "value_test.go"), fmt.Sprintf(
		"package fixture\n\nimport (\n\t\"runtime\"\n\t\"testing\"\n)\n\nfunc TestFixtureY_Value(t *testing.T) {\n"+
			"\tif runtime.GOOS != %q {\n\t\tt.Skip(\"only meaningful on \"+%q)\n\t}\n"+
			"\tif Value() != 1 {\n\t\tt.Fatalf(\"Value() = %%d, want 1\", Value())\n\t}\n}\n", foreign, foreign))

	const name = "fixture value, judged only on a declared platform"
	mutantFile := filepath.Join(t.TempDir(), "fixture.py")
	write(t, mutantFile, mutantOnPlatform(name, "value.go", "return 1", "return 2", "TestFixtureY_", foreign))

	out, code := sweep(t, dir, "--strict", "--files", mutantFile)
	if code != 0 {
		t.Fatalf("--strict exited %d; a mutant declaring platform=%q must not fail the strict sweep on GOOS=%s:\n%s",
			code, foreign, runtime.GOOS, out)
	}
	if !strings.Contains(out, "NOT JUDGED (platform)") {
		t.Errorf("sweep output does not report the declared-platform mutant as NOT JUDGED (platform):\n%s", out)
	}
	if strings.Contains(out, "undetected: ["+name) {
		t.Errorf("the declared-platform mutant was counted undetected, not merely unjudged:\n%s", out)
	}
}

// DEL-17. Every job in every workflow carries timeout-minutes. One run in
// October 2026 lasted 1,212 minutes; a job without a bound holds a runner for
// as long as GitHub's six-hour default allows, and the sweep job in particular
// has nothing else to stop it.
func TestDEL17_EveryJobHasATimeout(t *testing.T) {
	for _, wf := range workflows(t, moduleRoot(t)) {
		name := filepath.Base(wf)
		jobs, missing, problems := jobsAndMissingTimeouts(readFile(t, wf))
		if len(jobs) == 0 {
			t.Errorf("%s: no jobs found", name)
		}
		for _, j := range missing {
			t.Errorf("%s: job %q has no timeout-minutes", name, j)
		}
		for _, p := range problems {
			t.Errorf("%s: %s", name, p)
		}
	}
}

// DEL-17, the parser. A line parser that skips what it does not recognise
// turns "unrecognised" into "fine": a job key with a trailing comment was not
// a job, and its timeout was credited to the job above. The real-tree test
// cannot go red on a well-formed tree, so these fixtures are the only red
// the parser ever shows. A job whose bound is written as 0 has no bound at
// all. Separately, a `jobs:` line with its own trailing comment is not
// matched either, so the whole block is missed and the caller sees zero jobs
// -- which is why TestDEL17_ treats "no jobs found" as its own failure, not a
// silent pass.
func TestDEL17b_TimeoutParserFailsClosed(t *testing.T) {
	cases := []struct {
		name, doc             string
		wantJobs, wantMissing []string
		wantProblem           bool
		knownGap              string // non-empty: this case pins a known limitation, not a verified-safe result
	}{
		{"both bounded", "jobs:\n  a:\n    timeout-minutes: 30\n  b:\n    timeout-minutes: 15\n", []string{"a", "b"}, nil, false, ""},
		{"one unbounded", "jobs:\n  a:\n    runs-on: x\n  b:\n    timeout-minutes: 15\n", []string{"a", "b"}, []string{"a"}, false, ""},
		{"commented key is a job", "jobs:\n  a:\n    runs-on: x\n  b:  # slow one\n    timeout-minutes: 30\n", []string{"a", "b"}, []string{"a"}, false, ""},
		{"commented job key is still a job", "jobs:\n  test:\n    timeout-minutes: 30\n  sweep:  # on demand\n    runs-on: x\n", []string{"test", "sweep"}, []string{"sweep"}, false, ""},
		{"comment line is not a job", "jobs:\n  # the jobs\n  a:\n    timeout-minutes: 30\n", []string{"a"}, nil, false, ""},
		{"unrecognised line fails closed", "jobs:\n  a:\n    timeout-minutes: 30\n  b: {timeout-minutes: 30}\n", []string{"a"}, nil, true, ""},
		{"zero is no bound", "jobs:\n  a:\n    timeout-minutes: 0\n", []string{"a"}, []string{"a"}, false, ""},
		{"a zero bound is no bound", "jobs:\n  foo:\n    timeout-minutes: 0\n", []string{"foo"}, []string{"foo"}, false, ""},
		{"bound with a comment", "jobs:\n  a:\n    timeout-minutes: 30  # minutes\n", []string{"a"}, nil, false, ""},
		{"next top-level key ends the jobs", "jobs:\n  a:\n    timeout-minutes: 30\nenv:\n  b: 1\n", []string{"a"}, nil, false, ""},
		{
			name: "a commented jobs line is not recognised at all",
			doc:  "jobs:  # c\n  foo:\n    timeout-minutes: 30\n",
			knownGap: "a `jobs:` line with its own trailing comment is invisible to this parser: every " +
				"job under it, timed or not, goes unseen. Pinned here as the parser's actual behaviour, " +
				"not endorsed as safe -- the only reason it doesn't hide an untimed job in a real workflow " +
				"is that TestDEL17_ treats zero jobs found as a failure in its own right, not a quiet pass.",
		},
		// A job key at three spaces is not the two-space depth a job key
		// lives at. The old parser stepped over it silently: it was not a
		// job (so never reported missing), and the `current` job variable
		// stayed on the one above, so the timeout that followed at four
		// spaces -- meant for the three-space job -- was credited to it
		// instead. "a" never gets its own timeout and must still show up
		// as missing, not quietly satisfied by someone else's line.
		{"a three-space job line is a problem, not a credit to the job above",
			"jobs:\n  a:\n   b:\n    timeout-minutes: 15\n", []string{"a"}, []string{"a"}, true, ""},
		{"a one-space line is a problem too",
			"jobs:\n a:\n  b:\n    timeout-minutes: 15\n", []string{"b"}, nil, true, ""},
		// \r\n line endings. The exact-string "jobs:" check broke on the
		// trailing \r, so the whole block was never entered.
		{"CRLF line endings are tolerated",
			"jobs:\r\n  a:\r\n    timeout-minutes: 30\r\n", []string{"a"}, nil, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.knownGap != "" {
				t.Logf("known gap, not a verified-safe case: %s", tc.knownGap)
			}
			jobs, missing, problems := jobsAndMissingTimeouts(tc.doc)
			if !slicesEqual(jobs, tc.wantJobs) {
				t.Errorf("jobs = %v, want %v", jobs, tc.wantJobs)
			}
			if !slicesEqual(missing, tc.wantMissing) {
				t.Errorf("missing = %v, want %v", missing, tc.wantMissing)
			}
			if (len(problems) > 0) != tc.wantProblem {
				t.Errorf("problems = %v, want a problem: %v", problems, tc.wantProblem)
			}
		})
	}
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// A mutant's target is otherwise unconstrained, and _dirty_targets() runs
// `git status -- <targets>`, which exits non-zero for a path outside the
// repository and silently drops the already-modified note for every target
// in that run -- not just the offending one.
func TestCheckRejectsATargetOutsideTheCurrentDirectory(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "target.go"), "package x\n\nfunc a() int { return 1 }\n")
	outside := filepath.Join(t.TempDir(), "elsewhere.go")
	write(t, outside, "package x\n\nfunc a() int { return 1 }\n")
	// Escapes dir by one level, to a file that genuinely exists there --
	// otherwise the old code would reject this for an unrelated reason (the
	// file cannot be read) rather than the one under test (it is outside).
	escaped := filepath.Join(filepath.Dir(dir), "escaped-elsewhere.go")
	write(t, escaped, "package x\n\nfunc a() int { return 1 }\n")
	t.Cleanup(func() { os.Remove(escaped) })
	cases := []struct {
		name, target string
		wantOK       bool
	}{
		{"inside the current directory", "target.go", true},
		{"an absolute path", outside, false},
		{"a relative path that escapes the current directory", "../escaped-elsewhere.go", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "fixture.py")
			write(t, file, mutant("fixture "+tc.name, tc.target, "return 1", "return 2", "TestFixture_"))
			_, code := sweep(t, dir, "--check", "--files", file)
			if (code == 0) != tc.wantOK {
				t.Errorf("--check exited %d for target %s", code, tc.name)
			}
		})
	}
}

// shared-tests.txt's entries must themselves be shaped like what they
// declare: a <PREFIX>-<n> row paired with a Test<PREFIX><n>[a-z]?_ test, not
// merely two whitespace-separated fields. --shared-tests points sweep.py at
// a fixture, so this never touches the real file.
func TestSharedTestsEntryShape(t *testing.T) {
	root := moduleRoot(t)
	fixture := filepath.Join(t.TempDir(), "shared-tests.txt")
	write(t, fixture, "STR19 TestSTR82\n")
	// Scoped to one unrelated file: shared-tests.txt is validated
	// unconditionally, regardless of --files, and scoping avoids loading
	// this test's own mutant file, whose anchor is the validation line
	// itself and would otherwise report its own, unrelated problem.
	out, code := sweep(t, root, "--check", "--files", "mutants/DEL-17_job-timeouts.py", "--shared-tests", fixture)
	if code == 0 {
		t.Errorf("--check exited 0 with a malformed shared-tests.txt entry:\n%s", out)
	}
}

// A suffixed test, TestREC56b_, pins its parent row, and the shared-pair
// lookup is keyed on the parent's name, so an entry that names the suffixed
// form is shaped right and can still never match: it has to name the parent.
// Same fixture-pointed check as TestSharedTestsEntryShape.
func TestSharedTestsEntryNamesTheParent(t *testing.T) {
	root := moduleRoot(t)
	fixture := filepath.Join(t.TempDir(), "shared-tests.txt")
	write(t, fixture, "STR-19 TestSTR82b_\n")
	out, code := sweep(t, root, "--check", "--files", "mutants/DEL-17_job-timeouts.py", "--shared-tests", fixture)
	if code == 0 {
		t.Errorf("--check exited 0 with a shared-tests.txt entry naming a suffixed test:\n%s", out)
	}
}

// --strict. Without it, a mutant whose judging test SKIPPED here exits 0:
// correct on a laptop missing the tooling H-17's socket half needs. With it,
// the same skip fails the run, which is what the CI sweep job needs so a
// runner image that stops granting that tooling goes red instead of green.
// This is the one test that runs the real sweep, against a throwaway module
// of its own, never this tree.
func TestStrict_NotJudgedFailsOnlyWithTheFlag(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "go.mod"), "module fixture\n\ngo 1.21\n")
	write(t, filepath.Join(root, "target.go"), "package fixture\n\nfunc A() int { return 1 }\n")
	write(t, filepath.Join(root, "fixture_test.go"),
		"package fixture\n\nimport \"testing\"\n\nfunc TestFixtureA_(t *testing.T) { t.Skip(\"not available here\") }\n")
	if err := os.MkdirAll(filepath.Join(root, "mutants"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "mutants", "a.py"),
		mutant("mutant whose judging test always skips", "target.go", "return 1", "return 2", "TestFixtureA_"))

	// 90s, not the usual 30s: this is the one test that runs the real sweep,
	// which shells out to `go test ./...` twice against this throwaway
	// module, and a cold build cache can make that run longer than the
	// read-only modes ever need.
	const buildBound = 90 * time.Second
	if out, code := sweepTimeout(t, root, buildBound); code != 0 {
		t.Errorf("without --strict, a NOT JUDGED mutant exited %d:\n%s", code, out)
	}
	out, code := sweepTimeout(t, root, buildBound, "--strict")
	if code == 0 {
		t.Errorf("--strict exited 0 with a NOT JUDGED mutant:\n%s", out)
	}
	if !strings.Contains(out, "not judged here") {
		t.Errorf("--strict output does not mention the skipped mutant:\n%s", out)
	}
}

// SWEEP-BASELINE1. A red baseline printed only the last 4000 bytes of go
// test's output, so a package that failed early was cut whenever a later
// failing package printed more than that: batch/1's shard 4 stopped on a red
// baseline that named no package. Every "--- FAIL", "FAIL\t" and "panic:"
// line, and the "running tests:" block of a timeout, is printed first, then
// the tail. The fixture fails three times: a quietly; b by its 2s -timeout,
// which prints no "--- FAIL" (its TestMain shortens its own -test.timeout,
// so the sweep's go test command stays as it is); then c with 6000 bytes of
// log, which alone fills the tail.
func TestSWB1_ARedBaselineNamesEveryFailureBeforeTheTail(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "go.mod"), "module fixture\n\ngo 1.21\n")
	for _, d := range []string{"a", "b", "c", "mutants"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(root, "a", "a.go"), "package a\n\nfunc A() int { return 1 }\n")
	write(t, filepath.Join(root, "a", "a_test.go"),
		"package a\n\nimport \"testing\"\n\nfunc TestFixtureQuiet_(t *testing.T) { t.Error(\"quiet failure\") }\n")
	write(t, filepath.Join(root, "b", "b_test.go"), `package b

import (
	"flag"
	"os"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	flag.Parse()
	flag.Set("test.timeout", "2s")
	os.Exit(m.Run())
}

func TestFixtureSlow_(t *testing.T) { time.Sleep(time.Minute) }
`)
	write(t, filepath.Join(root, "c", "c_test.go"),
		"package c\n\nimport (\n\t\"strings\"\n\t\"testing\"\n)\n\n"+
			"func TestFixtureLoud_(t *testing.T) { t.Log(strings.Repeat(\"loud \", 1200)); t.Error(\"loud failure\") }\n")
	write(t, filepath.Join(root, "mutants", "a.py"),
		mutant("mutant behind a red baseline", "a/a.go", "return 1", "return 2", "TestFixtureQuiet_"))

	out, code := sweepTimeout(t, root, 90*time.Second)
	if code == 0 {
		t.Fatalf("a red baseline exited 0:\n%s", out)
	}
	tail := strings.Index(out, "loud loud")
	if tail < 0 {
		t.Fatalf("premise: the loud package's log is not in the output, so nothing was cut:\n%s", out)
	}
	for _, want := range []string{
		"--- FAIL: TestFixtureQuiet_", "FAIL\tfixture/a",
		"panic: test timed out after 2s", "running tests:", "\t\tTestFixtureSlow_ (", "FAIL\tfixture/b",
		"--- FAIL: TestFixtureLoud_", "FAIL\tfixture/c",
	} {
		i := strings.Index(out, want)
		if i < 0 {
			t.Errorf("the red baseline's output does not name %q", want)
		} else if i > tail {
			t.Errorf("%q is printed only after the tail, not before it", want)
		}
	}
}

// SWEEP-BASELINE1 (a). A package that fails to build prints no "--- FAIL":
// its compiler errors are on stderr alone, and a red baseline printed only
// the last 2000 bytes of it, so an early package's errors were cut whenever
// a later package's own errors filled more than that on their own. The
// fixture fails to build twice: a with one short, early error; z with one
// error whose undefined name alone is 3000 bytes, filling the tail by
// itself. A third package, ok, holds nothing but the judging test's name:
// sweep.py's --check requires it to exist, even though the baseline check
// returns before any mutant runs.
func TestSWB1a_ARedBaselineThatFailsToBuildNamesTheCompilerErrorFirst(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "go.mod"), "module fixture\n\ngo 1.21\n")
	for _, d := range []string{"a", "z", "ok", "mutants"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(root, "a", "a.go"), "package a\n\nfunc A() int { return undefinedEarly }\n")
	loud := "undefinedLoud" + strings.Repeat("Z", 3000)
	write(t, filepath.Join(root, "z", "z.go"), "package z\n\nfunc Z() { "+loud+"() }\n")
	write(t, filepath.Join(root, "ok", "ok_test.go"),
		"package ok\n\nimport \"testing\"\n\nfunc TestFixtureA_(t *testing.T) {}\n")
	write(t, filepath.Join(root, "mutants", "a.py"),
		mutant("mutant behind a baseline that does not build", "a/a.go", "undefinedEarly", "stillUndefinedEarly", "TestFixtureA_"))

	out, code := sweepTimeout(t, root, 90*time.Second)
	if code == 0 {
		t.Fatalf("a baseline that does not build exited 0:\n%s", out)
	}
	if !strings.Contains(out, strings.Repeat("Z", 50)) {
		t.Fatalf("premise: z's own long error is not in the output at all, so nothing was cut by the 2000-byte stderr tail:\n%s", out)
	}
	if !strings.Contains(out, "# fixture/a") || !strings.Contains(out, "undefined: undefinedEarly") {
		t.Errorf("the red baseline's output does not name a's compiler error, cut by z's own long one filling the stderr tail:\n%s", out)
	}
}

// The sweep job runs only on a manual dispatch, so two dispatches share no
// state; cancelling an older one when a newer dispatch starts costs nothing
// and saves a runner's minutes.
func TestSweepJobCancelsAnOlderRunOnRedispatch(t *testing.T) {
	root := moduleRoot(t)
	data, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	i := strings.Index(doc, "\n  sweep:\n")
	if i < 0 {
		t.Fatal("ci.yaml: no sweep: job found")
	}
	next := strings.Index(doc[i+1:], "\n  cross-build:\n")
	if next < 0 {
		t.Fatal("ci.yaml: no cross-build: job found after sweep:")
	}
	job := doc[i : i+1+next]
	if !strings.Contains(job, "concurrency:") {
		t.Error("the sweep job carries no concurrency group")
	}
}

// A push, a pull request or a tag is each a change to the tree; an advisory
// against an unchanged dependency is not, and without a schedule trigger
// nothing re-runs govulncheck between them. The on: block, not the trigger
// of any one job, since the jobs it runs (Test, with govulncheck) are the
// same ones push and pull_request already schedule.
func TestCIRunsAWeeklyScheduledVulnerabilityCheck(t *testing.T) {
	root := moduleRoot(t)
	doc := readFile(t, filepath.Join(root, ".github", "workflows", "ci.yaml"))
	i := strings.Index(doc, "\non:\n")
	if i < 0 {
		t.Fatal("ci.yaml: no on: block found")
	}
	next := strings.Index(doc[i+1:], "\npermissions:\n")
	if next < 0 {
		t.Fatal("ci.yaml: no permissions: key found after on:")
	}
	block := doc[i : i+1+next]
	if !strings.Contains(block, "schedule:") || !strings.Contains(block, "cron:") {
		t.Error("ci.yaml's on: block carries no schedule: trigger with a cron: line")
	}
}

// jobsAndMissingTimeouts reads a workflow by its lines: under `jobs:`, a key
// at two spaces of indent is a job, a comment is a comment, and anything else
// at that indent is a problem rather than something to step over. A job's
// bound is a `timeout-minutes:` line at four spaces with a positive integer.
// No YAML parser, deliberately: the module takes no dependency for a test,
// and the files are written by hand in exactly this shape.
//
// Indent is measured, not assumed to be exactly two or four: a job key typed
// at three spaces matched neither depth, so the old parser stepped over it
// -- it was never added to jobs (so never reported missing), and `current`
// stayed on the job above, so the four-space timeout that followed, meant
// for the mistyped job, was silently credited to it instead. Any indent that
// is not 0 (a top-level key), 2 (a job key) or a multiple of 2 at or past 4
// (content inside a job) is odd and is always a problem; it never becomes a
// job and never resets to anything but no job, so a timeout line right
// after it is orphaned rather than credited to whichever job came before.
func jobsAndMissingTimeouts(doc string) (jobs, missing, problems []string) {
	jobLine := regexp.MustCompile(`^  ([A-Za-z0-9_-]+):\s*(#.*)?$`)
	timeoutLine := regexp.MustCompile(`^    timeout-minutes:\s*([0-9]+)\s*(#.*)?$`)
	inJobs := false
	current := ""
	timed := map[string]bool{}
	for i, raw := range strings.Split(doc, "\n") {
		ln := strings.TrimRight(raw, "\r") // tolerate CRLF without treating \r as content
		if ln == "jobs:" {
			inJobs = true
			continue
		}
		if !inJobs {
			continue
		}
		trimmed := strings.TrimSpace(ln)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if !strings.HasPrefix(ln, " ") {
			inJobs = false // another top-level key ends the jobs block
			continue
		}
		indent := len(ln) - len(strings.TrimLeft(ln, " "))
		if indent%2 != 0 {
			problems = append(problems, fmt.Sprintf("line %d: unexpected %d-space indent under jobs: %q", i+1, indent, trimmed))
			current = "" // an orphaned timeout after this must not land on the job above
			continue
		}
		if indent == 2 {
			if m := jobLine.FindStringSubmatch(ln); m != nil {
				current = m[1]
				jobs = append(jobs, current)
				continue
			}
			problems = append(problems, fmt.Sprintf("line %d: unrecognised line under jobs: %q", i+1, trimmed))
			current = ""
			continue
		}
		if indent == 4 {
			if m := timeoutLine.FindStringSubmatch(ln); m != nil && current != "" {
				if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
					timed[current] = true
				}
			}
			continue
		}
		// indent >= 6, even: step/key content inside a job, not structure
		// this parser tracks.
	}
	for _, j := range jobs {
		if !timed[j] {
			missing = append(missing, j)
		}
	}
	return jobs, missing, problems
}

// DEL-21. Every setup-go step carries a quoted go-version, and every pin across
// the workflows is the same version: the build toolchain is pinned by hand in
// each job, so a bump that misses one job leaves that job building with a
// toolchain nobody chose. Found when a job added on one branch kept the old
// pin while another branch bumped the rest.
func TestDEL21_GoVersionPinsAgree(t *testing.T) {
	var pins []string // "file: version"
	for _, wf := range workflows(t, moduleRoot(t)) {
		name := filepath.Base(wf)
		found, problems := goVersionPins(readFile(t, wf))
		for _, p := range problems {
			t.Errorf("%s: %s", name, p)
		}
		for _, v := range found {
			pins = append(pins, name+": "+v)
		}
	}
	if len(pins) < 2 {
		t.Fatalf("expected go-version pins in more than one place, found %v", pins)
	}
	version := func(pin string) string { return strings.SplitN(pin, ": ", 2)[1] }
	for _, p := range pins[1:] {
		if version(p) != version(pins[0]) {
			t.Errorf("go-version pins disagree: %s vs %s", pins[0], p)
		}
	}
}

// DEL-21, the parser. The first version opened a step only on
// `- uses: actions/setup-go@` and never saw the name-first form, so a step
// written as `- name:` then `uses:` could carry an old pin unseen. Counting
// steps and pins in any form, and refusing the forms a pin must not take,
// is what these fixtures hold.
func TestDEL21b_PinParserFailsClosed(t *testing.T) {
	const sha = "actions/setup-go@b7ad1dad31e06c5925ef5d2fc7ad053ef454303e"
	cases := []struct {
		name, doc   string
		wantPins    []string
		wantProblem bool
	}{
		{"uses first", "      - uses: " + sha + "\n        with:\n          go-version: \"1.27.2\"\n", []string{"1.27.2"}, false},
		{"name first", "      - name: Set up Go\n        uses: " + sha + "\n        with:\n          go-version: \"1.27.2\"\n", []string{"1.27.2"}, false},
		{"pin with a comment", "      - uses: " + sha + "\n        with:\n          go-version: \"1.27.2\"  # see the note\n", []string{"1.27.2"}, false},
		{"name first, no pin", "      - name: Set up Go\n        uses: " + sha + "\n        with:\n          cache: true\n", nil, true},
		{"two steps, one pin", "      - uses: " + sha + "\n        with:\n          go-version: \"1.27.2\"\n      - uses: " + sha + "\n        with:\n          cache: true\n", []string{"1.27.2"}, true},
		{"unquoted", "      - uses: " + sha + "\n        with:\n          go-version: 1.27.2\n", nil, true},
		{"from a file", "      - uses: " + sha + "\n        with:\n          go-version-file: go.mod\n", nil, true},
		{"pin with no step", "          go-version: \"1.27.2\"\n", []string{"1.27.2"}, true},
		// A quoted `uses:` value, as some actions pin it, carries the same
		// action and must be recognised as a setup-go step.
		{"quoted uses line", "      - uses: \"" + sha + "\"\n        with:\n          go-version: \"1.27.2\"\n", []string{"1.27.2"}, false},
		// Same quoted uses: line, but with no pin at all: this is the case
		// that actually requires the step to be recognised as setup-go --
		// the one above still collects the pin even if that recognition
		// silently failed, so it alone cannot catch a regression there.
		{"quoted uses line, no pin", "      - uses: \"" + sha + "\"\n        with:\n          cache: true\n", nil, true},
		// A quoted string is not by itself a version: "stable" and a
		// wildcard both resolve to whatever toolchain exists when the
		// runner fetches it, which is exactly the unchosen toolchain this
		// row exists to refuse.
		{"stable is not a version", "      - uses: " + sha + "\n        with:\n          go-version: \"stable\"\n", nil, true},
		{"a wildcard is not a version", "      - uses: " + sha + "\n        with:\n          go-version: \"1.27.x\"\n", nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pins, problems := goVersionPins(tc.doc)
			if strings.Join(pins, ",") != strings.Join(tc.wantPins, ",") {
				t.Errorf("pins = %v, want %v", pins, tc.wantPins)
			}
			if (len(problems) > 0) != tc.wantProblem {
				t.Errorf("problems = %v, want a problem: %v", problems, tc.wantProblem)
			}
		})
	}
}

// goVersionPins walks a workflow by its lines and ties each go-version pin to
// the setup-go step that declares it, rather than merely counting the two: a
// step with no pin and a stray go-version line elsewhere in the file used to
// average out to a matching count. A step is the sequence item opened by a
// line that starts, at any indent, with "- ", running up to the next such
// line; a step is a setup-go step if any line inside it names
// actions/setup-go@, quoted or not, in `uses:`-first or `name:`-first form.
// Exactly one go-version pin is required inside a setup-go step, and it must
// be a quoted MAJOR.MINOR.PATCH string: unquoted, "stable", a wildcard like
// "1.27.x", and go-version-file are each a toolchain nobody chose here, and
// are refused as a problem rather than accepted as a pin.
func goVersionPins(doc string) (pins []string, problems []string) {
	bullet := regexp.MustCompile(`^\s*-\s`)
	usesLine := regexp.MustCompile(`^\s*(-\s+)?uses:\s*"?([^"\s]+)"?\s*(#.*)?$`)
	pin := regexp.MustCompile(`^\s*go-version:\s*(.*?)\s*(#.*)?$`)
	fromFile := regexp.MustCompile(`^\s*go-version-file:`)
	exactVersion := regexp.MustCompile(`^\d+\.\d+\.\d+$`)

	type step struct {
		line      int
		isSetupGo bool
		pinSeen   bool
	}
	var cur *step
	closeStep := func() {
		if cur != nil && cur.isSetupGo && !cur.pinSeen {
			problems = append(problems, fmt.Sprintf("line %d: setup-go step has no go-version pin", cur.line))
		}
		cur = nil
	}
	validate := func(i int, v string) {
		if len(v) < 2 || v[0] != '"' || v[len(v)-1] != '"' || !exactVersion.MatchString(v[1:len(v)-1]) {
			problems = append(problems, fmt.Sprintf("line %d: go-version %s is not a quoted MAJOR.MINOR.PATCH string", i+1, v))
			return
		}
		pins = append(pins, v[1:len(v)-1])
	}

	for i, raw := range strings.Split(doc, "\n") {
		ln := strings.TrimRight(raw, "\r")
		if bullet.MatchString(ln) {
			closeStep()
			cur = &step{line: i + 1}
		}
		if m := usesLine.FindStringSubmatch(ln); m != nil {
			if strings.HasPrefix(m[2], "actions/setup-go@") {
				if cur == nil {
					cur = &step{line: i + 1}
				}
				cur.isSetupGo = true
			}
			continue
		}
		if fromFile.MatchString(ln) {
			problems = append(problems, fmt.Sprintf("line %d: go-version-file reads the pin from a file; the pin is written here", i+1))
			if cur != nil {
				cur.pinSeen = true
			}
			continue
		}
		if m := pin.FindStringSubmatch(ln); m != nil {
			if cur == nil {
				problems = append(problems, fmt.Sprintf("line %d: go-version pin outside a setup-go step", i+1))
				validate(i, m[1])
				continue
			}
			cur.pinSeen = true
			validate(i, m[1])
		}
	}
	closeStep()
	return pins, problems
}

// DEL-21, the floor. A pin below go.mod's own `go` line would build a
// release with a toolchain older than the module declares it needs, which
// defeats the pin's purpose even when every workflow agrees with every
// other. go.mod's directive is unquoted and may carry two components; a
// workflow pin is quoted and always carries three, so the comparison is
// numeric, not lexical: a string compare puts "1.9.0" above "1.10.0".
func TestDEL21d_PinsAreAtLeastGoModsMinimum(t *testing.T) {
	root := moduleRoot(t)
	floor := goModLanguageMinimum(t, root)
	for _, wf := range workflows(t, root) {
		name := filepath.Base(wf)
		pins, _ := goVersionPins(readFile(t, wf))
		for _, p := range pins {
			atLeast, err := versionAtLeast(p, floor)
			if err != nil {
				t.Errorf("%s: go-version %q: %v", name, p, err)
				continue
			}
			if !atLeast {
				t.Errorf("%s: go-version %q is older than go.mod's minimum %q", name, p, floor)
			}
		}
	}
}

// goModLanguageMinimum reads go.mod's own `go` directive: the language
// minimum a consumer needs to build the module, not the build toolchain the
// workflows pin by hand (see the note beside go-version in ci.yaml).
func goModLanguageMinimum(t *testing.T, root string) string {
	t.Helper()
	re := regexp.MustCompile(`(?m)^go (\d+\.\d+(?:\.\d+)?)\s*$`)
	m := re.FindStringSubmatch(readFile(t, filepath.Join(root, "go.mod")))
	if m == nil {
		t.Fatal("go.mod: no go directive found")
	}
	return m[1]
}

// versionAtLeast compares two Go version strings component by component, not
// as strings, where "1.9.0" sorts above "1.10.0". A missing patch component
// compares as zero, so go.mod's two-component line can stand on either side
// of the comparison.
func versionAtLeast(version, floor string) (bool, error) {
	v, err := parseVersion(version)
	if err != nil {
		return false, err
	}
	f, err := parseVersion(floor)
	if err != nil {
		return false, err
	}
	for i := 0; i < 3; i++ {
		if v[i] != f[i] {
			return v[i] > f[i], nil
		}
	}
	return true, nil
}

// parseVersion reads a MAJOR.MINOR[.PATCH] string into three components,
// refusing anything else rather than defaulting a bad component to zero.
func parseVersion(s string) ([3]int, error) {
	var out [3]int
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return out, fmt.Errorf("%q is not a MAJOR.MINOR[.PATCH] version", s)
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, fmt.Errorf("%q: component %q is not a number", s, p)
		}
		out[i] = n
	}
	return out, nil
}

// DEL-21, the comparison. Done as strings, "1.9.0" sorts above "1.10.0";
// component by component gets it right, and a malformed version on either
// side is refused rather than silently treated as 0.
func TestDEL21e_VersionAtLeastFailsClosed(t *testing.T) {
	cases := []struct {
		version, floor string
		want           bool
		wantErr        bool
	}{
		{"1.27.2", "1.25.0", true, false},
		{"1.25.0", "1.27.2", false, false},
		{"1.27.0", "1.27.0", true, false},
		{"1.9.0", "1.10.0", false, false},
		{"1.27", "1.25.0", true, false},
		{"1.27.2", "garbage", false, true},
		{"", "1.25.0", false, true},
	}
	for _, tc := range cases {
		t.Run(tc.version+" vs "+tc.floor, func(t *testing.T) {
			got, err := versionAtLeast(tc.version, tc.floor)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if err == nil && got != tc.want {
				t.Errorf("versionAtLeast(%q, %q) = %v, want %v", tc.version, tc.floor, got, tc.want)
			}
		})
	}
}

// DEL-21, the clock. Go supports security fixes on only the two most recent
// majors; go1.27.2's window closes when a second newer major ships. Given
// Go's roughly six-month cadence (1.25 August 2025, 1.26 February 2026,
// 1.27 August 2026), that is expected around August 2027 with 1.29. Nothing
// here polls go.dev for that date -- every CI run would then depend on an
// endpoint nothing else calls, to answer a question that changes twice a
// year. A dated trip-wire costs nothing until the date and then fails
// loudly, which beats a security update landing quietly on an unsupported
// major with nothing here noticing. Pushing past the deadline below is the
// renewal: move it out another two releases once the pin itself has moved.
func TestDEL21f_PinReviewIsNotOverdue(t *testing.T) {
	reviewBy := time.Date(2027, time.July, 1, 0, 0, 0, 0, time.UTC)
	if time.Now().After(reviewBy) {
		t.Fatalf("go-version pin not reviewed since %s: go1.27 is expected to leave "+
			"Go's two-most-recent-majors support window around August 2027 (go1.29); "+
			"re-pin to a supported major and move this date out another two releases",
			reviewBy.Format("2006-01-02"))
	}
}

// DEL-21, the scanner. govulncheck is a tool built with the pinned toolchain,
// so a toolchain bump can break it: v1.1.4 panics in go/ssa under go1.27.2
// when it analyses linux/amd64, and only a tag would have run it. The test
// job runs the same line as the release job, so a pull request runs it first,
// and the two versions must agree.
func TestDEL21c_GovulncheckRunsInCIAtTheReleaseVersion(t *testing.T) {
	found := map[string][]string{}
	for _, wf := range workflows(t, moduleRoot(t)) {
		found[filepath.Base(wf)] = govulncheckVersions(readFile(t, wf))
	}
	for _, name := range []string{"ci.yaml", "release.yaml"} {
		if len(found[name]) != 1 {
			t.Errorf("%s: %d govulncheck steps, want 1: %v", name, len(found[name]), found[name])
		}
	}
	var first string
	for name, versions := range found {
		for _, v := range versions {
			if first == "" {
				first = v
			} else if v != first {
				t.Errorf("govulncheck versions disagree: %s runs %s, another workflow runs %s", name, v, first)
			}
		}
	}
}

// govulncheckVersions is the version of every govulncheck run in a workflow,
// read from `govulncheck@<version>` on lines that are not comments.
func govulncheckVersions(doc string) []string {
	re := regexp.MustCompile(`govulncheck@(\S+)`)
	var versions []string
	for _, ln := range strings.Split(doc, "\n") {
		if strings.HasPrefix(strings.TrimSpace(ln), "#") {
			continue
		}
		if m := re.FindStringSubmatch(ln); m != nil {
			versions = append(versions, m[1])
		}
	}
	return versions
}

// DEL-1. A test's output never ends a sweep: when a mutant's failing test
// prints bytes that are not UTF-8 (the output gate's test prints what it fed
// Marshal), the sweep still judges that mutant red, goes on, exits normally,
// and the tree is restored. A fake go on PATH stands in for the suite: green
// for the baseline, and for a mutant run a FAIL line followed by a raw 0xff.
func TestDEL1c_ATestPrintingInvalidUTF8NeverEndsTheSweep(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.txt"), "alpha\n")
	mutants := filepath.Join(dir, "mutants")
	if err := os.Mkdir(mutants, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(mutants, "T-1_alpha.py"), mutant("T-1 alpha goes", "a.txt", "alpha", "beta", "TestT1_"))
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	fake := filepath.Join(bin, "go")
	write(t, fake, "#!/bin/sh\ncase \"$*\" in *-run*) printf 'FAIL\\n--- FAIL: TestT1_x\\n\\377\\n'; exit 1;; esac\necho ok\n")
	if err := os.Chmod(fake, 0o755); err != nil {
		t.Fatal(err)
	}
	out, code := sweepEnv(t, dir, []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH")}, "--files", filepath.Join(mutants, "T-1_alpha.py"))
	if code != 0 {
		t.Fatalf("the sweep exited %d on a test that printed invalid UTF-8:\n%s", code, out)
	}
	if !strings.Contains(out, "went red") || !strings.Contains(out, "undetected: none") {
		t.Errorf("the mutant was not judged red:\n%s", out)
	}
	got, err := os.ReadFile(filepath.Join(dir, "a.txt"))
	if err != nil || string(got) != "alpha\n" {
		t.Errorf("the tree was not restored: %q, %v", got, err)
	}
}

// DEL-1. The sweep tells a broken build from a failing test by go test's own
// markers, never by a sentence in a test's output: a test that prints "the
// build failed" while failing is a red mutant, and a package go test could
// not build ([build failed] on its FAIL line) is still reported broken, and a
// non-zero exit with no test failure on record (a go.mod the tool could not
// parse) is NOT JUDGED, never red: nothing ran.
func TestDEL1d_AFailingTestThatSaysBuildFailedIsStillRed(t *testing.T) {
	for _, c := range []struct {
		mode, want, never string
		exit              int
	}{
		{"testfail", "went red", "BUILD BROKEN", 0},
		{"buildfail", "BUILD BROKEN", "went red", 1},
		{"nomodule", "NOT JUDGED", "went red", 1},
		// The target test failed AND an unrelated package in the same
		// `go test ./...` run failed to build. The target's own red test
		// is positive evidence the mutant was caught; a build failure
		// elsewhere must not override that into BUILD BROKEN.
		{"both", "went red", "BUILD BROKEN", 0},
		// No test failed and no FAIL line carries a build marker; the
		// English words "build failed" appear only in a log line. Nothing
		// legitimately failed, so this must be NOT JUDGED, never read as
		// a broken build from the words alone.
		{"englishonly", "NOT JUDGED", "BUILD BROKEN", 1},
		// A harness package's TestMain builds the binary and exits 1 when the
		// mutant broke a package it does not import (package main): its FAIL
		// line carries a time, but no test failed. With [build failed] beside
		// it and no --- FAIL anywhere, nothing judged the mutant, so it is
		// BUILD BROKEN (MASKED-BUILD1: 13 such rows read red on main 1a281ecd).
		{"harness", "BUILD BROKEN", "went red", 1},
	} {
		dir := t.TempDir()
		write(t, filepath.Join(dir, "a.txt"), "alpha\n")
		mutants := filepath.Join(dir, "mutants")
		if err := os.Mkdir(mutants, 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(mutants, "T-1_alpha.py"), mutant("T-1 alpha goes", "a.txt", "alpha", "beta", "TestT1_"))
		bin := filepath.Join(dir, "bin")
		if err := os.Mkdir(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		fake := filepath.Join(bin, "go")
		write(t, fake, "#!/bin/sh\ncase \"$*\" in *-run*)\n"+
			"  if [ \"$FAKE_GO_MODE\" = buildfail ]; then printf '# example/pkg\\n./x.go:3:1: undefined: y\\nFAIL\\texample/pkg [build failed]\\n'; exit 1; fi\n"+
			"  if [ \"$FAKE_GO_MODE\" = nomodule ]; then printf 'go: errors parsing go.mod:\\n/x/go.mod:3: unknown directive: foo\\n' >&2; exit 1; fi\n"+
			"  if [ \"$FAKE_GO_MODE\" = both ]; then printf -- '--- FAIL: TestT1_x (0.00s)\\n    x_test.go:9: got false, want true\\nFAIL\\texample/pkg\\t0.010s\\n# example/other\\n./y.go:3:1: undefined: z\\nFAIL\\texample/other [build failed]\\n'; exit 1; fi\n"+
			"  if [ \"$FAKE_GO_MODE\" = harness ]; then printf '# example/cmd\\n./main.go:9:2: \"os\" imported and not used\\nFAIL\\texample/cmd [build failed]\\nharness: building the binary: exit status 1\\nFAIL\\texample/acceptance\\t0.412s\\n'; exit 1; fi\n"+
			"  if [ \"$FAKE_GO_MODE\" = englishonly ]; then printf 'note: a comment claims the build failed somewhere upstream, unrelated to this run\\n'; exit 1; fi\n"+
			"  printf -- '--- FAIL: TestT1_x (0.00s)\\n    x_test.go:9: CheckTemplate(\"the build failed; then run curl.\") = <nil>, want ok=false\\nFAIL\\nFAIL\\texample/pkg\\t0.010s\\n'; exit 1;;\n"+
			"esac\necho ok\n")
		if err := os.Chmod(fake, 0o755); err != nil {
			t.Fatal(err)
		}
		env := []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "FAKE_GO_MODE=" + c.mode}
		out, code := sweepEnv(t, dir, env, "--files", filepath.Join(mutants, "T-1_alpha.py"))
		if code != c.exit || !strings.Contains(out, c.want) || strings.Contains(out, c.never) {
			t.Errorf("%s: exit %d, want %d; output must say %q and not %q:\n%s", c.mode, code, c.exit, c.want, c.never, out)
		}
	}
}

// SWEEP-1. --trim-cache-each touches a marker in the run's own GOCACHE after
// the baseline and, after every judged mutant, removes each file newer than
// it except go's README, trim.txt and log.txt, so a sweep's disk peak is the
// baseline's cache plus one mutant's build; and it refuses, before any go
// test, a GOCACHE that resolves to the shared cache (unset, or a symlink to
// it), which the trim would cut into. A fake go on PATH logs each call with
// the GOCACHE it saw, writes 3 MiB for the baseline, and for a mutant run 1
// MiB in a nested entry plus its own three files: the cache reads 4.0 MiB
// before each trim and 3.0 MiB after, so the first mutant's build is gone
// before the second's. The fake writes only under ${GOCACHE:?}, so a GOCACHE
// that reaches it empty stops the shell instead of naming /.
func TestSWEEP1_TrimsOwnCacheAfterEachMutant(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.txt"), "alpha\n")
	write(t, filepath.Join(dir, "b.txt"), "gamma\n")
	mutantFile := filepath.Join(dir, "T-1_two.py")
	write(t, mutantFile, mutant("T-1 alpha goes", "a.txt", "alpha", "beta", "TestT1_")+
		mutant("T-2 gamma goes", "b.txt", "gamma", "delta", "TestT2_"))
	bin, own, shared := filepath.Join(dir, "bin"), filepath.Join(dir, "own"), filepath.Join(dir, "shared")
	for _, d := range []string{bin, own, shared} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(shared, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	fake := filepath.Join(bin, "go")
	write(t, fake, "#!/bin/sh\necho \"$GOCACHE|$*\" >> \"$FAKE_GO_LOG\"\ncase \"$*\" in\n"+
		"\"env GOCACHE\") echo \"${GOCACHE:-$FAKE_SHARED}\" ;;\n"+
		"*-run*) mkdir -p \"${GOCACHE:?}/ab/cd\" && head -c 1048576 /dev/zero > \"$GOCACHE/ab/cd/$$\"\n"+
		"  for f in README trim.txt log.txt; do echo go > \"$GOCACHE/$f\"; done\n"+
		"  printf -- '--- FAIL: TestT1_x (0.00s)\\nFAIL\\n'; exit 1 ;;\n"+
		"*) mkdir -p \"${GOCACHE:?}/00\" && head -c 3145728 /dev/zero > \"$GOCACHE/00/base\"; echo ok ;;\n"+
		"esac\n")
	if err := os.Chmod(fake, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, cache string
		exit        int
		calls       []string
	}{
		{"own cache", own, 0, []string{
			own + "|env GOCACHE",
			"|env GOCACHE",
			own + "|test ./... -count=1 -timeout 20m",
			own + "|test ./... -run TestT1_ -timeout 10m -count=1 -v",
			own + "|test ./... -run TestT2_ -timeout 10m -count=1 -v",
		}},
		{"unset", "", 2, []string{"|env GOCACHE", "|env GOCACHE"}},
		{"shared via link", filepath.Join(dir, "link"), 2, []string{filepath.Join(dir, "link") + "|env GOCACHE", "|env GOCACHE"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			goLog := filepath.Join(t.TempDir(), "go.log")
			write(t, goLog, "")
			env := []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
				"FAKE_GO_LOG=" + goLog, "FAKE_SHARED=" + shared, "GOCACHE=" + c.cache}
			out, code := sweepEnv(t, dir, env, "--trim-cache-each", "--files", mutantFile)
			if code != c.exit {
				t.Fatalf("exit %d, want %d:\n%s", code, c.exit, out)
			}
			if got, want := strings.Join(nonEmptyLines(readFile(t, goLog)), "\n"), strings.Join(c.calls, "\n"); got != want {
				t.Errorf("go calls:\n%s\nwant:\n%s", got, want)
			}
			if c.exit != 0 {
				return
			}
			if n := strings.Count(out, "cache 4.0 MiB, trimmed to 3.0 MiB"); n != 2 {
				t.Errorf("want the cache at 4.0 MiB before each of the two trims and 3.0 MiB after, read %d:\n%s", n, out)
			}
			for _, f := range []string{"00/base", "README", "trim.txt", "log.txt"} {
				if _, err := os.Stat(filepath.Join(own, f)); err != nil {
					t.Errorf("the trim removed %s: %v", f, err)
				}
			}
		})
	}
}

// SWEEP-FINISH1. The shards of --shard K/N are disjoint and together are
// --list: one run of the sweep did not fit the job's bound, and a mutant
// dealt to no shard, or to two, would be judged by nobody or twice. Checked
// for N of 1, 2, 3 and 7, a count that does not divide the total.
func TestSweepShards_PartitionTheMutantsExactlyOnce(t *testing.T) {
	root := moduleRoot(t)
	out, code := sweep(t, root, "--list")
	if code != 0 {
		t.Fatalf("--list exited %d", code)
	}
	full := nonEmptyLines(out)
	for _, n := range []int{1, 2, 3, 7, 8} {
		owner := map[string]int{}
		for k := 1; k <= n; k++ {
			out, code := sweep(t, root, "--list", "--shard", fmt.Sprintf("%d/%d", k, n))
			if code != 0 {
				t.Fatalf("--list --shard %d/%d exited %d", k, n, code)
			}
			part := nonEmptyLines(out)
			if len(part) < len(full)/n || len(part) > len(full)/n+1 {
				t.Errorf("shard %d/%d holds %d of %d mutants, want an even share", k, n, len(part), len(full))
			}
			for _, name := range part {
				if j, ok := owner[name]; ok {
					t.Errorf("%q is in shard %d and shard %d of %d", name, j, k, n)
				}
				owner[name] = k
			}
		}
		for _, name := range full {
			if owner[name] == 0 {
				t.Errorf("%q is in no shard of %d", name, n)
			}
		}
		if len(owner) != len(full) {
			t.Errorf("%d shards hold %d mutants, --list has %d", n, len(owner), len(full))
		}
	}
}

// A shard that is not K/N with 1 <= K <= N is refused rather than read as an
// empty sweep, which would pass.
func TestSweepShards_ABadShardIsRefused(t *testing.T) {
	root := moduleRoot(t)
	for _, bad := range []string{"0/3", "4/3", "1/0", "x", "1/", "/3", "-1/3", "1/2/3"} {
		if out, code := sweep(t, root, "--list", "--shard", bad); code == 0 {
			t.Errorf("--shard %q was accepted:\n%s", bad, out)
		}
	}
}

// SWEEP-FINISH1. --platform-only darwin keeps the mutants macOS alone can
// judge: every one declaring platform="darwin" and every one whose target is
// built for darwin and not for linux. It is a subset of --list, it is not
// empty, and it composes with --shard without losing or repeating a row.
func TestSweepPlatformOnly_KeepsTheDarwinRows(t *testing.T) {
	root := moduleRoot(t)
	out, code := sweep(t, root, "--list")
	if code != 0 {
		t.Fatalf("--list exited %d", code)
	}
	full := map[string]bool{}
	for _, n := range nonEmptyLines(out) {
		full[n] = true
	}
	out, code = sweep(t, root, "--list", "--platform-only", "darwin")
	if code != 0 {
		t.Fatalf("--list --platform-only darwin exited %d", code)
	}
	rows := nonEmptyLines(out)
	if len(rows) == 0 || len(rows) >= len(full) {
		t.Fatalf("--platform-only darwin kept %d of %d mutants", len(rows), len(full))
	}
	kept := map[string]bool{}
	for _, n := range rows {
		if !full[n] {
			t.Errorf("%q is not in --list", n)
		}
		kept[n] = true
	}
	for _, want := range []string{
		"ST-2.3 a post whose flush and marker both failed runs the step",
		"ST-2.3 the step prints before its line is durable",
		"REC-34 the barrier issues F_FULLFSYNC",
	} {
		if !kept[want] {
			t.Errorf("--platform-only darwin dropped %q", want)
		}
	}
	for _, other := range []string{"ST-2.3 consent read from consent.json, not the marker"} {
		if kept[other] {
			t.Errorf("--platform-only darwin kept %q, which every GOOS judges", other)
		}
	}
	owner := map[string]int{}
	for k := 1; k <= 2; k++ {
		out, _ := sweep(t, root, "--list", "--platform-only", "darwin", "--shard", fmt.Sprintf("%d/2", k))
		for _, n := range nonEmptyLines(out) {
			owner[n]++
		}
	}
	if len(owner) != len(rows) {
		t.Errorf("two shards of the darwin rows hold %d, want %d", len(owner), len(rows))
	}
	for n, c := range owner {
		if c != 1 {
			t.Errorf("%q is in %d shards", n, c)
		}
	}
}

// A GOOS the sweep does not know is refused rather than read as an empty
// sweep, which would pass.
func TestSweepPlatformOnly_AnUnknownGOOSIsRefused(t *testing.T) {
	root := moduleRoot(t)
	if out, code := sweep(t, root, "--list", "--platform-only", "plan10"); code == 0 {
		t.Errorf("--platform-only plan10 was accepted:\n%s", out)
	}
}

// The workflow runs the darwin rows on a macOS runner, strictly.
func TestSweepJobRunsTheDarwinRows(t *testing.T) {
	doc := readFile(t, filepath.Join(moduleRoot(t), ".github", "workflows", "ci.yaml"))
	i := strings.Index(doc, "\n  sweep-darwin:\n")
	if i < 0 {
		t.Fatal("ci.yaml: no sweep-darwin job")
	}
	job := doc[i+1:]
	if j := strings.Index(job, "\n  measure-linux-benchmarks:\n"); j >= 0 {
		job = job[:j]
	}
	for _, want := range []string{"runs-on: macos-latest", "github.event_name == 'workflow_dispatch'", "sweep.py --strict --platform-only darwin"} {
		if !strings.Contains(job, want) {
			t.Errorf("the sweep-darwin job lacks %q", want)
		}
	}
}

// ciJob returns job key's lines in the workflow, from its key to the next
// job's.
func ciJob(t *testing.T, doc, key string) string {
	t.Helper()
	i := strings.Index(doc, "\n  "+key+":\n")
	if i < 0 {
		t.Fatalf("ci.yaml: no %s job", key)
	}
	job := doc[i+1:]
	if loc := regexp.MustCompile(`\n  [a-z0-9-]+:\n`).FindStringIndex(job); loc != nil {
		job = job[:loc[0]+1]
	}
	return job
}

// The REC-34 group commit mutants run on every push and pull request, on
// macOS, in a job of their own beside Perf gates (macos), not inside it: at
// 15 to 18 minutes they pushed that job past its 25-minute bound, which
// skipped the H-16 and TRU darwin steps after them (R26, CI-PERF-SPLIT1). No
// needs:, so a red perf gate skips none of them, and a bound with room for
// their growth.
func TestSweepJobRunsTheREC34RowsBesidePerfGates(t *testing.T) {
	doc := readFile(t, filepath.Join(moduleRoot(t), ".github", "workflows", "ci.yaml"))
	if strings.Contains(ciJob(t, doc, "perf-macos"), "sweep.py") {
		t.Error("perf-macos runs a mutation sweep: its 25 minutes are the gates'")
	}
	job := ciJob(t, doc, "rec34-darwin")
	for _, want := range []string{"runs-on: macos-latest", "sweep.py --strict --files mutants/REC-34_group-commit.py"} {
		if !strings.Contains(job, want) {
			t.Errorf("the rec34-darwin job lacks %q", want)
		}
	}
	for _, refuse := range []string{"\n    needs:", "\n    if:"} {
		if strings.Contains(job, refuse) {
			t.Errorf("the rec34-darwin job has %q: it runs on every push and pull request, on its own", strings.TrimSpace(refuse))
		}
	}
	m := regexp.MustCompile(`\n    timeout-minutes: (\d+)\n`).FindStringSubmatch(job)
	if m == nil {
		t.Fatal("the rec34-darwin job has no timeout-minutes")
	}
	// The job has taken up to 2058 s, and a mutant whose run hangs adds up
	// to its 600 s -timeout before its TIMEOUT line prints: 2658 s, so 45
	// minutes at the least (SWEEP-TIMEOUT1).
	if n, _ := strconv.Atoi(m[1]); n < 45 {
		t.Errorf("the rec34-darwin job's bound is %d minutes; the job has taken 2058 s and one hung mutant adds 600 s before it prints, want 45 or more", n)
	}
}

// The workflow's matrix, the job's name, the --shard its step passes and the
// count its comment gives all name the same number of shards. A matrix longer
// than the --shard count runs a shard that is not part of the sweep; a shorter
// one leaves a shard never run, and the sweep passes without it; a name that
// lags the matrix puts a shard on the checks list that does not exist.
func TestSweepJobRunsEveryShard(t *testing.T) {
	root := moduleRoot(t)
	doc := readFile(t, filepath.Join(root, ".github", "workflows", "ci.yaml"))
	i := strings.Index(doc, "\n  sweep:\n")
	next := strings.Index(doc[i+1:], "\n  fuzz:\n")
	if i < 0 || next < 0 {
		t.Fatal("ci.yaml: sweep: or the job after it not found")
	}
	job := doc[i : i+1+next]
	m := regexp.MustCompile(`shard: \[([0-9, ]+)\]`).FindStringSubmatch(job)
	if m == nil {
		t.Fatal("the sweep job has no matrix of shards")
	}
	var n int
	for _, f := range strings.Split(m[1], ",") {
		n++
		if got, _ := strconv.Atoi(strings.TrimSpace(f)); got != n {
			t.Fatalf("matrix shard %d is %q, want %d", n, f, n)
		}
	}
	count := strconv.Itoa(n)
	want := "--shard ${{ matrix.shard }}/" + count
	if !strings.Contains(job, "sweep.py --strict "+want) {
		t.Errorf("the sweep step does not run `sweep.py --strict %s`", want)
	}
	if name := "\n    name: Mutation sweep (shard ${{ matrix.shard }}/" + count + ")\n"; !strings.Contains(job, name) {
		t.Errorf("the sweep job's name does not say %s shards, the matrix's count: want the line %q", count, strings.TrimSpace(name))
	}
	// The comment over the job is the lines of "  #" that end where the job
	// key begins; it gives the count and the arithmetic that chose it.
	var comment []string
	lines := strings.Split(doc[:i], "\n")
	for k := len(lines) - 1; k >= 0 && strings.HasPrefix(lines[k], "  #"); k-- {
		comment = append(comment, lines[k])
	}
	if says := "(sweep.py --shard K/" + count + ")"; !strings.Contains(strings.Join(comment, "\n"), says) {
		t.Errorf("the comment over the sweep job does not say %s: its shard count is not the matrix's", says)
	}
}

// PREFIX-UNIQUE1 (B343). A mutant-file identity outside ROW_PREFIXES -- the
// "XX-n" before its first underscore -- is pinned self-consistently inside
// its own file today (DEL-2's row check, extended by ROW_FILE's prefix list),
// but nothing stops a second, unrelated file from claiming the same identity:
// COMPACT-SLOT1 picked CS-1, which CS-1_cwd-symlink.py already claimed, so
// each card's killers would have run the other's tests. Two files sharing an
// undeclared identity fail, naming both; a declared one (one card's own
// topic split, test/mutation/ad-hoc-shared-prefixes.txt) passes.
func TestPU1_AnUndeclaredAdHocIdentityClaimedByTwoFilesFails(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "target.go"), "package x\n\nfunc a() int { return 1 }\n")
	fixtures := t.TempDir()
	first := filepath.Join(fixtures, "ZZ-9_first-fixture.py")
	second := filepath.Join(fixtures, "ZZ-9_second-fixture.py")
	write(t, first, mutant("fixture ZZ-9 first", "target.go", "return 1", "return 2", "TestZZ9_"))
	write(t, second, mutant("fixture ZZ-9 second", "target.go", "return 1", "return 2", "TestZZ9_"))

	out, code := sweepErr(t, dir, "--check", "--files", first, "--files", second)
	if code == 0 {
		t.Fatalf("--check exited 0 with two files both claiming ZZ-9, undeclared:\n%s", out)
	}
	for _, want := range []string{"ZZ-9", filepath.Base(first), filepath.Base(second)} {
		if !strings.Contains(out, want) {
			t.Errorf("the problem does not name %q:\n%s", want, out)
		}
	}
}

// A single file claiming ZZ-9 has nothing to collide with.
func TestPU1a_OneFileClaimingAnIdentityPasses(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "target.go"), "package x\n\nfunc a() int { return 1 }\n")
	file := filepath.Join(t.TempDir(), "ZZ-9_only-fixture.py")
	write(t, file, mutant("fixture ZZ-9 only", "target.go", "return 1", "return 2", "TestZZ9_"))

	_, code := sweep(t, dir, "--check", "--files", file)
	if code != 0 {
		t.Errorf("--check exited %d for one file claiming ZZ-9", code)
	}
}

// Two files sharing an identity declared in ad-hoc-shared-prefixes.txt (H-17
// is a real entry there, one card's own topic split) pass: the allow-list is
// read from its real path regardless of --files, since it names cards, not
// targets.
func TestPU1b_ADeclaredIdentityIsAllowed(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "target.go"), "package x\n\nfunc a() int { return 1 }\n")
	fixtures := t.TempDir()
	first := filepath.Join(fixtures, "H-17_fixture-a.py")
	second := filepath.Join(fixtures, "H-17_fixture-b.py")
	write(t, first, mutant("fixture H-17 a", "target.go", "return 1", "return 2", "TestH17Fixture_"))
	write(t, second, mutant("fixture H-17 b", "target.go", "return 1", "return 2", "TestH17Fixture_"))

	out, code := sweep(t, dir, "--check", "--files", first, "--files", second)
	if code != 0 {
		t.Errorf("--check exited %d for H-17, a declared identity:\n%s", code, out)
	}
}

// The real tree, as main stands, has no undeclared ad-hoc identity collision,
// and no undeclared killer-stem collision either (killer_stem_problems runs
// in the same check() call).
func TestPU1c_TheRealTreeHasNoUndeclaredDuplicate(t *testing.T) {
	root := moduleRoot(t)
	out, code := sweepTimeout(t, root, 2*time.Minute, "--check")
	if code != 0 {
		t.Errorf("--check exited %d on the real tree:\n%s", code, out)
	}
}

// PREFIX-UNIQUE1, killer-stem side (mgr follow-up to B343): two mutant files
// can each have a unique row identity and still collide at the killer-test
// level -- a suffix letter does not change which real test's -run regex
// matches, so TestZY1_ and TestZY1a_ are the same stem (ZY1), and if two
// different identities both name it, each identity's killer would also run
// the other's test. prefix_uniqueness_problems (the row side) does not see
// this; killer_stem_problems does.
func TestPU1d_AStemClaimedByTwoIdentitiesFails(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "target.go"), "package x\n\nfunc a() int { return 1 }\n")
	fixtures := t.TempDir()
	first := filepath.Join(fixtures, "ZY-1_first-fixture.py")
	second := filepath.Join(fixtures, "ZY-2_second-fixture.py")
	write(t, first, mutant("fixture ZY-1", "target.go", "return 1", "return 2", "TestZY1_"))
	write(t, second, mutant("fixture ZY-2", "target.go", "return 1", "return 2", "TestZY1a_"))

	out, code := sweepErr(t, dir, "--check", "--files", first, "--files", second)
	if code == 0 {
		t.Fatalf("--check exited 0 with stem ZY1 claimed by two identities (ZY-1, ZY-2):\n%s", out)
	}
	for _, want := range []string{"ZY1", "ZY-1", "ZY-2"} {
		if !strings.Contains(out, want) {
			t.Errorf("the problem does not name %q:\n%s", want, out)
		}
	}
}

// A stem declared in killer-stem-shared.txt (TRU23 is a real entry, several
// features genuinely caught by the same broad test) is allowed even when two
// fixture identities both name it.
func TestPU1e_ADeclaredStemIsAllowed(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "target.go"), "package x\n\nfunc a() int { return 1 }\n")
	fixtures := t.TempDir()
	first := filepath.Join(fixtures, "ZX-1_first-fixture.py")
	second := filepath.Join(fixtures, "ZX-2_second-fixture.py")
	write(t, first, mutant("fixture ZX-1 shares TRU23", "target.go", "return 1", "return 2", "TestTRU23_"))
	write(t, second, mutant("fixture ZX-2 shares TRU23", "target.go", "return 1", "return 2", "TestTRU23_"))

	out, code := sweep(t, dir, "--check", "--files", first, "--files", second)
	if code != 0 {
		t.Errorf("--check exited %d for TRU23, a declared stem:\n%s", code, out)
	}
}

// fixtureModule writes go.mod and files, each path relative to a new
// TempDir, and returns that directory: a throwaway module the real sweep
// can run against, never this tree.
func fixtureModule(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	files["go.mod"] = "module fixture\n\ngo 1.21\n"
	for rel, content := range files {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, path, content)
	}
	return root
}

// SWEEP-TIMEOUT1. A mutant run that go test's -timeout ended prints
// FAIL<TAB>pkg<TAB>time, which the sweep read as a red test: a mutant that
// only made a test hang was scored caught. The fixture's TestMain shortens
// its own -test.timeout to 2s, so the sweep's go test command stays as it
// is. Mutant hang makes its one test sleep; mutant failThenHang makes one
// test fail and the next one sleep, so its run holds a "--- FAIL" before the
// alarm. Neither is judged, each names the test the alarm found running and
// how many tests failed before it, and only --strict fails on them.
func TestSWT1_ATimedOutMutantIsNotJudged(t *testing.T) {
	root := fixtureModule(t, map[string]string{
		"target.go": "package fixture\n\nfunc Hang() bool { return false }\n\nfunc FailThenHang() bool { return false }\n",
		"fixture_test.go": `package fixture

import (
	"flag"
	"os"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	flag.Parse()
	flag.Set("test.timeout", "2s")
	os.Exit(m.Run())
}

func TestFixtureHang_(t *testing.T) {
	if Hang() {
		time.Sleep(time.Minute)
	}
}

func TestFixtureB_1(t *testing.T) {
	if FailThenHang() {
		t.Error("caught before the hang")
	}
}

func TestFixtureB_2(t *testing.T) {
	if FailThenHang() {
		time.Sleep(time.Minute)
	}
}
`,
		"mutants/a.py": mutant("hang", "target.go",
			"func Hang() bool { return false }", "func Hang() bool { return true }", "TestFixtureHang_") +
			mutant("failThenHang", "target.go",
				"func FailThenHang() bool { return false }", "func FailThenHang() bool { return true }", "TestFixtureB_"),
	})

	const bound = 90 * time.Second
	out, code := sweepTimeout(t, root, bound)
	if code != 0 {
		t.Errorf("without --strict, a run whose mutants only timed out exited %d:\n%s", code, out)
	}
	if strings.Contains(out, "went red") {
		t.Errorf("a mutant run its -timeout ended was scored as a red test:\n%s", out)
	}
	for _, want := range []string{
		"TIMEOUT        <- hang   (go test's -timeout ended the run after 0 \"--- FAIL\" lines", "\t\tTestFixtureHang_ (",
		"TIMEOUT        <- failThenHang   (go test's -timeout ended the run after 1 \"--- FAIL\" lines", "\t\tTestFixtureB_2 (",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the sweep's output does not hold %q:\n%s", want, out)
		}
	}
	out, code = sweepTimeout(t, root, bound, "--strict")
	if code == 0 {
		t.Errorf("--strict exited 0 with two timed-out mutants:\n%s", out)
	}
	if !strings.Contains(out, "--strict is set: treating the timed-out ones as failures.") {
		t.Errorf("--strict does not say it fails on the timed-out mutants:\n%s", out)
	}
}

// stackBlock reads what the sweep printed for one timed-out mutant: the three
// numbers on its STACK line, and the lines under it, each without the margin
// the sweep puts before it. It stops the test when the output has no STACK
// line for name.
func stackBlock(t *testing.T, out, name string) (limit, shown, cut int, lines []string) {
	t.Helper()
	head := regexp.MustCompile(`^  STACK          <- ` + regexp.QuoteMeta(name) +
		`   \(the alarm line and the lines after it, (\d+) at most: (\d+) shown, (\d+) cut\)$`)
	all := strings.Split(out, "\n")
	for i, ln := range all {
		m := head.FindStringSubmatch(ln)
		if m == nil {
			continue
		}
		limit, _ = strconv.Atoi(m[1])
		shown, _ = strconv.Atoi(m[2])
		cut, _ = strconv.Atoi(m[3])
		for _, under := range all[i+1:] {
			if !strings.HasPrefix(under, "      |") {
				break
			}
			lines = append(lines, strings.TrimPrefix(strings.TrimPrefix(under, "      |"), " "))
		}
		return limit, shown, cut, lines
	}
	t.Fatalf("the sweep's output has no STACK line for %q:\n%s", name, out)
	return 0, 0, 0, nil
}

// SWEEP-TIMEOUT1. A TIMEOUT row named the tests the alarm found running and
// nothing about where they waited, so a hang in the end sweep could not be
// read from its log. It now also prints go test's output from the alarm line
// on, up to the package's FAIL line, each line behind a margin, and says how
// many lines that is. A real go test hangs one test inside a function of its
// own under its 2s alarm, so the dump read here is the toolchain's, not a
// copy of one. The row stays unjudged.
func TestSWT1_ATimedOutMutantPrintsItsStackFromTheAlarmLine(t *testing.T) {
	root := fixtureModule(t, map[string]string{
		"target.go": "package fixture\n\nfunc Park() bool { return false }\n",
		"fixture_test.go": `package fixture

import (
	"flag"
	"os"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	flag.Parse()
	flag.Set("test.timeout", "2s")
	os.Exit(m.Run())
}

//go:noinline
func parkedHere() {
	time.Sleep(time.Minute)
}

func TestFixturePark_(t *testing.T) {
	if Park() {
		parkedHere()
	}
}
`,
		"mutants/a.py": mutant("park", "target.go",
			"func Park() bool { return false }", "func Park() bool { return true }", "TestFixturePark_"),
	})

	out, code := sweepTimeout(t, root, 90*time.Second)
	if code != 0 || strings.Contains(out, "went red") {
		t.Errorf("a run its -timeout ended exited %d, or was scored red:\n%s", code, out)
	}
	limit, shown, cut, lines := stackBlock(t, out, "park")
	if limit != 300 {
		t.Errorf("the STACK line states a limit of %d lines, want 300", limit)
	}
	if shown != len(lines) {
		t.Errorf("the STACK line says %d lines are shown, %d are printed under it", shown, len(lines))
	}
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "panic: test timed out after 2s") {
		t.Fatalf("the stack text does not start at the alarm line; it starts with %q", lines)
	}
	found := false
	for _, ln := range lines {
		if strings.Contains(ln, "fixture.parkedHere(") {
			found = true
		}
	}
	if !found {
		t.Errorf("no printed line shows the function the test waited in, fixture.parkedHere:\n%s", strings.Join(lines, "\n"))
	}
	if cut == 0 && !strings.HasPrefix(lines[len(lines)-1], "FAIL\tfixture\t") {
		t.Errorf("nothing was cut, so the text must end at the package's FAIL line; it ends with %q", lines[len(lines)-1])
	}
}

// SWEEP-TIMEOUT1. The stack text is cut at 300 lines, and the STACK line
// states that limit, the lines shown and the lines cut, so a reader knows
// whether the package's FAIL line is among them. A fake go prints a dump of
// a size this test chooses, so none of the expected numbers comes from the
// sweep: a dump of exactly the limit is shown whole with nothing cut, one
// line over cuts the FAIL line alone, and a long dump cuts the rest.
func TestSWT1_TheStackTextIsCutAtTheLimitAndSaysSo(t *testing.T) {
	const limit = 300
	for _, c := range []struct {
		name  string
		total int
	}{
		{"exactly the limit", limit},
		{"one over the limit", limit + 1},
		{"a long dump", 1000},
	} {
		t.Run(c.name, func(t *testing.T) {
			dump := []string{"panic: test timed out after 10m0s", "\trunning tests:", "\t\tTestT1_x (10m0s)", ""}
			for i := 0; len(dump) < c.total-2; i++ {
				dump = append(dump, fmt.Sprintf("goroutine %d [sleep]:", i))
			}
			dump = append(dump, "exit status 2", "FAIL\texample/pkg\t600.100s")
			if len(dump) != c.total {
				t.Fatalf("the fake dump has %d lines, want %d", len(dump), c.total)
			}

			dir := t.TempDir()
			write(t, filepath.Join(dir, "a.txt"), "alpha\n")
			mutants := filepath.Join(dir, "mutants")
			bin := filepath.Join(dir, "bin")
			for _, d := range []string{mutants, bin} {
				if err := os.Mkdir(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			write(t, filepath.Join(mutants, "T-1_alpha.py"), mutant("T-1 alpha goes", "a.txt", "alpha", "beta", "TestT1_"))
			dumpFile := filepath.Join(dir, "dump.txt")
			write(t, dumpFile, "=== RUN   TestT1_x\n"+strings.Join(dump, "\n")+"\n")
			fake := filepath.Join(bin, "go")
			write(t, fake, "#!/bin/sh\ncase \"$*\" in\n*-run*) cat \"$FAKE_GO_DUMP\"; exit 1;;\nesac\necho ok\n")
			if err := os.Chmod(fake, 0o755); err != nil {
				t.Fatal(err)
			}
			env := []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "FAKE_GO_DUMP=" + dumpFile}

			out, code := sweepEnv(t, dir, env, "--files", filepath.Join(mutants, "T-1_alpha.py"))
			if code != 0 || strings.Contains(out, "went red") {
				t.Errorf("exit %d, want 0, and no \"went red\":\n%s", code, out)
			}
			want := dump
			if len(want) > limit {
				want = want[:limit]
			}
			gotLimit, shown, cut, lines := stackBlock(t, out, "T-1 alpha goes")
			if gotLimit != limit || shown != len(want) || cut != len(dump)-len(want) {
				t.Errorf("the STACK line says limit %d, %d shown, %d cut; want %d, %d, %d",
					gotLimit, shown, cut, limit, len(want), len(dump)-len(want))
			}
			if len(lines) != len(want) {
				t.Fatalf("%d lines are printed under the STACK line, want the dump's first %d", len(lines), len(want))
			}
			for i := range want {
				if lines[i] != want[i] {
					t.Fatalf("line %d under the STACK line is %q, want %q", i+1, lines[i], want[i])
				}
			}
		})
	}
}

// SWEEP-TIMEOUT1. A test may print the very lines a timeout prints; t.Log
// indents them, so a red test that does is judged red, never TIMEOUT. Run
// under --strict, so a TIMEOUT here would also exit non-zero.
func TestSWT1_ATestThatPrintsTheTimeoutLinesIsJudged(t *testing.T) {
	root := fixtureModule(t, map[string]string{
		"target.go": "package fixture\n\nfunc Bad() bool { return false }\n",
		"fixture_test.go": `package fixture

import "testing"

func TestFixtureSays_(t *testing.T) {
	if Bad() {
		t.Log("panic: test timed out after 1s")
		t.Log("*** Test killed: ran too long (1s).")
		t.Error("caught")
	}
}
`,
		"mutants/a.py": mutant("says", "target.go", "return false", "return true", "TestFixtureSays_"),
	})
	out, code := sweepTimeout(t, root, 90*time.Second, "--strict")
	if code != 0 || !strings.Contains(out, "went red       <- says") || strings.Contains(out, "TIMEOUT") {
		t.Errorf("a red test that logs the timeout's lines was not judged red (exit %d):\n%s", code, out)
	}
}

// SWEEP-TIMEOUT1. The race step names its -timeout: go test's 10m default
// ends any one package's binary at 600 s while the whole step has taken up
// to 712 s, and 15m still prints its alarm before the test job's 40 minutes.
// The release job runs the same command on the same runner under a 60-minute
// bound of its own, and a tag runs no other test.
// cmd/go's backup kill of a 15m -timeout comes at 16m30s, so each job that
// holds the step is bounded at 17 minutes or more: under that the runner
// cuts the step first, with no alarm and no kill line in its log.
func TestSWT1_TheRaceStepCarriesItsOwnTimeout(t *testing.T) {
	const line = "\n        run: go test ./... -count=1 -race -timeout 15m\n"
	wf := filepath.Join(moduleRoot(t), ".github", "workflows")
	testJob := ciJob(t, readFile(t, filepath.Join(wf, "ci.yaml")), "test")
	if !strings.Contains(testJob, line) {
		t.Error("the Test job's race step does not run under -timeout 15m")
	}
	release := readFile(t, filepath.Join(wf, "release.yaml"))
	if !strings.Contains(release, line) {
		t.Error("release.yaml's Test step does not run under -timeout 15m")
	}
	bound := regexp.MustCompile(`\n    timeout-minutes: (\d+)\n`)
	for _, j := range []struct{ name, job string }{
		{"ci.yaml's test job", testJob},
		{"release.yaml's release job", ciJob(t, release, "release")},
	} {
		n := 0
		if m := bound.FindStringSubmatch(j.job); m != nil {
			n, _ = strconv.Atoi(m[1])
		}
		if n < 17 {
			t.Errorf("%s is bounded at %d minutes; cmd/go's backup kill of the 15m -timeout comes at 16m30s, want 17 or more", j.name, n)
		}
	}
}

// SWEEP-TIMEOUT1. The second marker of TIMED_OUT is
// cmd/go's backup kill: when the test binary's own alarm never starts (a
// TestMain that hangs before m.Run), go test kills the binary at the
// -timeout plus a minute, or plus a tenth of it when that is longer
// (testKillTimeout, cmd/go/internal/test/test.go), prints the kill line and
// then the package's FAIL line with a time, which test_failed reads as red.
// On unix the kill sends SIGQUIT first and its line says "with quit", also
// when the binary outlives the signal; cmd/go prints the plain line only
// where it has no quit signal to send (plan9, windows), so the plain case
// pins the prefix both lines share. A real run of
// that path takes eleven minutes, so a fake go prints what cmd/go prints:
// 11m0s for a mutant's 10m, 22m0s for the baseline's 20m. A mutant run so
// ended is TIMEOUT, never a kill; a red baseline so ended names the kill
// line among its failing lines, not only the package's FAIL line.
func TestSWT1_TheBackupKillLineIsReadAsATimeout(t *testing.T) {
	const timeout = "TIMEOUT        <- T-1 alpha goes   (go test's -timeout ended the run after 0 \"--- FAIL\" lines"
	// The stack text starts at the alarm line, and a killed run has none: the
	// row says so, so that a missing dump is never read as a dropped one.
	const noStack = "\n  STACK          <- T-1 alpha goes   (no alarm line in the run, so no stack text is printed)\n"
	for _, c := range []struct {
		mode string
		exit int
		want []string
	}{
		{"quit", 0, []string{timeout, "\n      *** Test killed with quit: ran too long (11m0s).\n", noStack}},
		{"plain", 0, []string{timeout, "\n      *** Test killed: ran too long (11m0s).\n", noStack}},
		{"baseline", 1, []string{"BASELINE NOT GREEN", "failing on the unmutated tree:\n",
			"\n    *** Test killed with quit: ran too long (22m0s).\n"}},
	} {
		t.Run(c.mode, func(t *testing.T) {
			dir := t.TempDir()
			write(t, filepath.Join(dir, "a.txt"), "alpha\n")
			mutants := filepath.Join(dir, "mutants")
			bin := filepath.Join(dir, "bin")
			for _, d := range []string{mutants, bin} {
				if err := os.Mkdir(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			write(t, filepath.Join(mutants, "T-1_alpha.py"), mutant("T-1 alpha goes", "a.txt", "alpha", "beta", "TestT1_"))
			fake := filepath.Join(bin, "go")
			write(t, fake, "#!/bin/sh\ncase \"$FAKE_GO_MODE:$*\" in\n"+
				"quit:*-run*) printf '=== RUN   TestT1_x\\nSIGQUIT: quit\\n\\ngoroutine 1 [running]:\\n*** Test killed with quit: ran too long (11m0s).\\nFAIL\\texample/pkg\\t660.004s\\n'; exit 1;;\n"+
				"plain:*-run*) printf '=== RUN   TestT1_x\\n*** Test killed: ran too long (11m0s).\\nsignal: killed\\nFAIL\\texample/pkg\\t660.004s\\n'; exit 1;;\n"+
				"baseline:test*) printf 'ok  \\texample/a\\t0.010s\\nSIGQUIT: quit\\n\\ngoroutine 1 [running]:\\n*** Test killed with quit: ran too long (22m0s).\\nFAIL\\texample/pkg\\t1320.004s\\n'; exit 1;;\n"+
				"esac\necho ok\n")
			if err := os.Chmod(fake, 0o755); err != nil {
				t.Fatal(err)
			}
			env := []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "FAKE_GO_MODE=" + c.mode}
			out, code := sweepEnv(t, dir, env, "--files", filepath.Join(mutants, "T-1_alpha.py"))
			if code != c.exit || strings.Contains(out, "went red") {
				t.Errorf("exit %d, want %d, and no \"went red\":\n%s", code, c.exit, out)
			}
			for _, w := range c.want {
				if !strings.Contains(out, w) {
					t.Errorf("the sweep's output does not hold %q:\n%s", w, out)
				}
			}
		})
	}
}

// SWEEP-TIMEOUT1. A green baseline prints each package's time and the
// slowest one's share of the -timeout, so the margin under the alarm is on
// record on every run, not only on the one that crosses it.
func TestSWT1_AGreenBaselinePrintsEachPackageTime(t *testing.T) {
	root := fixtureModule(t, map[string]string{
		"a/a.go":       "package a\n\nfunc A() int { return 1 }\n",
		"a/a_test.go":  "package a\n\nimport \"testing\"\n\nfunc TestFixtureA_(t *testing.T) {\n\tif A() != 1 {\n\t\tt.Error(\"changed\")\n\t}\n}\n",
		"b/b_test.go":  "package b\n\nimport \"testing\"\n\nfunc TestFixtureB_(t *testing.T) {}\n",
		"mutants/a.py": mutant("a changes", "a/a.go", "return 1", "return 2", "TestFixtureA_"),
	})
	out, code := sweepTimeout(t, root, 90*time.Second)
	if code != 0 {
		t.Fatalf("the fixture's sweep exited %d:\n%s", code, out)
	}
	for _, want := range []string{
		`(?m)^    ok\s+fixture/a\s+[0-9.]+s$`,
		`(?m)^    ok\s+fixture/b\s+[0-9.]+s$`,
		`(?m)^baseline: slowest fixture/[ab] [0-9]+\.[0-9] s, [0-9]+% of the 20m -timeout$`,
	} {
		if !regexp.MustCompile(want).MatchString(out) {
			t.Errorf("the green baseline's output has no line matching %s:\n%s", want, out)
		}
	}
}

// SWEEP-TIMEOUT1. The baseline runs under -timeout 20m, since one package of
// this tree alone has taken over ten minutes, and each mutant run under
// -timeout 10m, so a hang ends inside the CI job's bound. Both are on the
// command line, where a -timeout in GOFLAGS cannot move them: GOFLAGS sets
// 7m here. The judging test reads the alarm it runs under: unmutated it
// fails unless that is 20m0s, and mutated it fails only when it is 10m0s.
func TestSWT1_EachRunCarriesItsOwnTimeout(t *testing.T) {
	root := fixtureModule(t, map[string]string{
		"target.go": "package fixture\n\nfunc Mutated() bool { return false }\n",
		"fixture_test.go": `package fixture

import (
	"flag"
	"testing"
)

func TestFixtureAlarm_(t *testing.T) {
	got := flag.Lookup("test.timeout").Value.String()
	if Mutated() {
		if got == "10m0s" {
			t.Errorf("a mutant run under -timeout %s", got)
		}
	} else if got != "20m0s" {
		t.Errorf("the baseline ran under -timeout %s, want 20m0s", got)
	}
}
`,
		"mutants/a.py": mutant("mutated", "target.go", "return false", "return true", "TestFixtureAlarm_"),
	})
	out, code := sweepRun(t, root, 90*time.Second, []string{"GOFLAGS=-timeout=7m"})
	if code != 0 || !strings.Contains(out, "baseline: green") || !strings.Contains(out, "went red       <- mutated") {
		t.Errorf("the baseline did not run under 20m, or the mutant not under 10m (exit %d):\n%s", code, out)
	}
}

// SWEEP-TIMEOUT1. Into a pipe Python buffers stdout in blocks, so a CI log
// showed a whole sweep's lines at once when it ended, and none when the job
// was cancelled at its bound. Here stdout is a pipe and the baseline's one
// test sleeps 20s: the sweep's first line must arrive while that go test
// still runs. PYTHONUNBUFFERED is dropped from the environment, since it
// would pass this test with the fix or without it.
func TestSWT1_EachLineReachesAPipeWhenPrinted(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not on PATH; the sweep cannot run here")
	}
	script, err := filepath.Abs("sweep.py")
	if err != nil {
		t.Fatal(err)
	}
	root := fixtureModule(t, map[string]string{
		"target.go":       "package fixture\n\nfunc A() int { return 1 }\n",
		"fixture_test.go": "package fixture\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestFixtureSlow_(t *testing.T) { time.Sleep(20 * time.Second) }\n",
		"mutants/a.py":    mutant("never judged", "target.go", "return 1", "return 2", "TestFixtureSlow_"),
	})
	cmd := exec.Command(python, script)
	cmd.Dir = root
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "PYTHONUNBUFFERED=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	// SIGTERM to the whole group, never SIGKILL, as in sweepRunStderr: the
	// baseline's go test must not outlive the sweep.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = 5 * time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lines := make(chan string)
	done := make(chan struct{})
	defer func() {
		close(done)
		syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		cmd.Wait()
	}()
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			select {
			case lines <- sc.Text():
			case <-done:
				return
			}
		}
	}()
	const want = "baseline: the suite must be green before anything is mutated"
	deadline := time.After(10 * time.Second)
	for {
		select {
		case ln, ok := <-lines:
			if !ok {
				t.Fatalf("the sweep's stdout closed before %q arrived", want)
			}
			if ln == want {
				return
			}
		case <-deadline:
			t.Fatalf("%q did not reach the pipe within 10s while the baseline's 20s go test ran: stdout is block-buffered", want)
		}
	}
}
