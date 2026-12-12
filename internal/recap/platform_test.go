package recap

import (
	"errors"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// pgWhy is the reason a platform row gives for a folder name it leaves out.
const pgWhy = "it has a character or a leading hyphen this line does not print, or is too long"

// pgMargin is the margin every platform row starts with: the width of the
// line's prefix, one reference mark and " rashomon: ".
var pgMargin = strings.Repeat(" ", 12)

// The two lines a row whose folder is left out prints: the tool and what
// is owed, in one package for Go or one folder for Python, then why the
// name is not printed.
var (
	pgGoNotRun = pgMargin + "platform: go test not run since the edit in one package:\n" + pgMargin + "  its folder name is left out: " + pgWhy + "\n"
	pgGoFailed = pgMargin + "platform: go test failed after the edit in one package:\n" + pgMargin + "  its folder name is left out: " + pgWhy + "\n"
	pgPyNotRun = pgMargin + "platform: pytest not run since the edit in one folder:\n" + pgMargin + "  its folder name is left out: " + pgWhy + "\n"
	pgPyFailed = pgMargin + "platform: pytest failed after the edit in one folder:\n" + pgMargin + "  its folder name is left out: " + pgWhy + "\n"
)

// pgRow is one platformLine call and the text it returns.
type pgRow struct {
	name string
	f    verify.PlatformFamily
	what string
	want string
}

// pgFam is a family of language lang (empty for Go) whose package or unit
// is in folder dir, in the module or project folder mod.
func pgFam(lang, dir, mod string) verify.PlatformFamily {
	return verify.PlatformFamily{Package: dir, Dir: dir, ModuleDir: mod, Lang: lang}
}

// pgCheck runs platformLine on each row and reports each row whose text is
// not its want, byte for byte.
func pgCheck(t *testing.T, rows []pgRow) {
	t.Helper()
	for _, r := range rows {
		if got := platformLine(r.f, r.what); got != r.want {
			t.Errorf("%s: platformLine = %q, want %q", r.name, got, r.want)
		}
	}
}

// TestFolderWhy: one row per refusal of the path slot's shape checks, each
// giving the reason, and none for the project root, an empty name, a plain
// nested path, every character the slot admits, a part of exactly 128
// bytes or a path of exactly 256.
func TestFolderWhy(t *testing.T) {
	part128 := strings.Repeat("a", 128)
	part129 := strings.Repeat("a", 129)
	path256 := strings.Repeat("abcdefg/", 31) + "abcdefgh"
	path257 := strings.Repeat("abcdefg/", 31) + "abcdefghi"
	for _, dir := range []string{"a b", "caf\xc3\xa9", "a\x1bb", "-x", "pkg/-x", part129, path257, "a/../b", "a/./b", "/abs", "a/"} {
		if got := folderWhy(dir); got != pgWhy {
			t.Errorf("folderWhy(%q) = %q, want %q", dir, got, pgWhy)
		}
	}
	for _, dir := range []string{".", "", "internal/recap", "a.b/c@d+e-f_g", part128, path256} {
		if got := folderWhy(dir); got != "" {
			t.Errorf("folderWhy(%q) = %q, want \"\": the line prints it", dir, got)
		}
	}
}

// TestPlatformLineLeavesOutARefusedFolder: a Go package or a Python unit
// whose folder the path slot's shape checks refuse prints the left-out
// form, for each refusal, and so does a row where only the package folder
// or only the module folder is refused: the guard asks about both, and
// runs before the Python branch.
func TestPlatformLineLeavesOutARefusedFolder(t *testing.T) {
	py := verify.PlatformPython
	part129 := strings.Repeat("a", 129)
	path257 := strings.Repeat("abcdefg/", 31) + "abcdefghi"
	pgCheck(t, []pgRow{
		{"go, a space", pgFam("", "a b", "."), "not run since the edit", pgGoNotRun},
		{"go, an accented letter", pgFam("", "caf\xc3\xa9", "."), "failed after the edit", pgGoFailed},
		{"go, a terminal escape", pgFam("", "a\x1b[2Jb", "."), "not run since the edit", pgGoNotRun},
		{"go, a part starting with a hyphen", pgFam("", "pkg/-x", "."), "not run since the edit", pgGoNotRun},
		{"go, a part over 128 bytes", pgFam("", part129, "."), "not run since the edit", pgGoNotRun},
		{"go, a path over 256 bytes", pgFam("", path257, "."), "not run since the edit", pgGoNotRun},
		{"go, a dot-dot part", pgFam("", "a/../b", "."), "not run since the edit", pgGoNotRun},
		{"go, an absolute folder", pgFam("", "/abs/pkg", "."), "not run since the edit", pgGoNotRun},
		{"go, only the package folder refused", pgFam("", "mod/a b", "mod"), "failed after the edit", pgGoFailed},
		{"go, only the module folder refused", pgFam("", ".", "my mod"), "failed after the edit", pgGoFailed},
		{"python, a space", pgFam(py, "tests/a b", "."), "failed after the edit", pgPyFailed},
		{"python, a terminal escape", pgFam(py, "t\x1b]0;x\x07", "."), "not run since the edit", pgPyNotRun},
		{"python, only the unit folder refused", pgFam(py, "app/-x", "app"), "not run since the edit", pgPyNotRun},
		{"python, only the project folder refused", pgFam(py, ".", "my app"), "failed after the edit", pgPyFailed},
	})
}

// TestPlatformLineGoldenRows: a row whose folders the guard admits prints
// as it did before the guard, byte for byte: the command on the line when
// the line is at most 80 columns, and on a line of its own past that.
func TestPlatformLineGoldenRows(t *testing.T) {
	if got := continuation(); got != pgMargin {
		t.Fatalf("continuation() = %q, want %q: the rows below are cut to that margin", got, pgMargin)
	}
	py := verify.PlatformPython
	pgCheck(t, []pgRow{
		{"go, the project root", pgFam("", ".", "."), "not run since the edit", pgMargin + "platform: go test ./... not run since the edit\n"},
		{"go, a nested package", pgFam("", "internal/recap", "."), "failed after the edit", pgMargin + "platform: go test ./internal/recap/... failed after the edit\n"},
		{"go, a package in a module folder", pgFam("", "tools/gen/cmd", "tools/gen"), "not run since the edit", pgMargin + "platform: go test ./cmd/... in tools/gen not run since the edit\n"},
		{"go, a module folder's own package", pgFam("", "tools/gen", "tools/gen"), "not run since the edit", pgMargin + "platform: go test ./... in tools/gen not run since the edit\n"},
		{"go, 80 columns stays on one line", pgFam("", "internal/abcdefghijkl", "."), "not run since the edit", pgMargin + "platform: go test ./internal/abcdefghijkl/... not run since the edit\n"},
		{"go, 81 columns wraps", pgFam("", "internal/abcdefghijklm", "."), "not run since the edit", pgMargin + "platform: not run since the edit:\n" + pgMargin + "  go test ./internal/abcdefghijklm/...\n"},
		{"go, a long module line wraps", pgFam("", "services/payments/backend/internal/ledger", "services/payments/backend"), "failed after the edit", pgMargin + "platform: failed after the edit:\n" + pgMargin + "  go test ./internal/ledger/... in services/payments/backend\n"},
		{"python, the project root", pgFam(py, ".", "."), "not run since the edit", pgMargin + "platform: pytest not run since the edit\n"},
		{"python, a unit folder under the root", pgFam(py, "tests/unit", "."), "failed after the edit", pgMargin + "platform: pytest (tests/unit) failed after the edit\n"},
		{"python, a unit folder in a project folder", pgFam(py, "svc/tests", "svc"), "not run since the edit", pgMargin + "platform: pytest in svc (svc/tests) not run since the edit\n"},
		{"python, a project folder's own unit", pgFam(py, "svc", "svc"), "not run since the edit", pgMargin + "platform: pytest in svc not run since the edit\n"},
		{"python, 80 columns stays on one line", pgFam(py, "tests/abcdefghijklmnopqrst", "."), "not run since the edit", pgMargin + "platform: pytest (tests/abcdefghijklmnopqrst) not run since the edit\n"},
		{"python, 81 columns wraps", pgFam(py, "tests/abcdefghijklmnopqrstu", "."), "not run since the edit", pgMargin + "platform: not run since the edit:\n" + pgMargin + "  pytest (tests/abcdefghijklmnopqrstu)\n"},
	})
}

// TestPlatformLineGuardIsShapeOnly: the guard applies the slot's shape
// checks alone, never its secret checks, so a folder shaped like a key
// but clean in shape prints whole, for Go and for Python.
func TestPlatformLineGuardIsShapeOnly(t *testing.T) {
	key := "AKIAIOSFODNN7EXAMPLE"
	if err := slot.Path(key).Validate(); !errors.Is(err, slot.ErrSecretShaped) {
		t.Fatalf("slot.Path(%q).Validate() = %v, want ErrSecretShaped: the row needs a secret-shaped folder", key, err)
	}
	if err := slot.Path(key).ValidateShape(); err != nil {
		t.Fatalf("slot.Path(%q).ValidateShape() = %v, want nil: the row needs a folder clean in shape", key, err)
	}
	pgCheck(t, []pgRow{
		{"go", pgFam("", key, "."), "not run since the edit", pgMargin + "platform: go test ./AKIAIOSFODNN7EXAMPLE/... not run since the edit\n"},
		{"python", pgFam(verify.PlatformPython, key, key), "failed after the edit", pgMargin + "platform: pytest in AKIAIOSFODNN7EXAMPLE failed after the edit\n"},
	})
}

// TestPlatformLinesLeavesOutBothLanguages: through the Stop's lines, an
// open Go row and an unmet Python row, each with a refused folder, print
// the left-out form in the ledger's order, with fromPlugin false and true.
func TestPlatformLinesLeavesOutBothLanguages(t *testing.T) {
	var v verify.StopView
	open := verify.Obligation{Kind: verify.PlatformImpact, State: verify.ObligationOpen}
	unmet := verify.Obligation{Kind: verify.PlatformImpact, State: verify.ObligationUnmet}
	v.Obligations = append(v.Obligations, open, unmet)
	v.Platform.Families = append(v.Platform.Families, pgFam("", "a b", "."), pgFam(verify.PlatformPython, "tests/-x", "."))
	want := pgGoNotRun + pgPyFailed
	for _, fromPlugin := range []bool{false, true} {
		if got := PlatformLines(v, fromPlugin); got != want {
			t.Errorf("PlatformLines(fromPlugin %v) = %q, want %q", fromPlugin, got, want)
		}
	}
}
