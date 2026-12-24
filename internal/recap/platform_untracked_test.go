package recap

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// plUntracked is a package in dir with files in no tracked build.
func plUntracked(dir string, files ...string) verify.PlatformFamily {
	return verify.PlatformFamily{Package: dir, Dir: dir, ModuleDir: ".", Facts: verify.FactsUntracked, UntrackedFiles: files}
}

const plDarwin = "darwin/arm64/cgo=0/tags="

// TestPL12e_TheStopWarnsOfAnUntrackedFile (PF-PL12): the Stop's platform
// lines name the file no tracked build configuration compiles, say its
// obligations read unknown and name the tracked configuration, alone and
// after the line of a package that owes a go test; two packages at most, then
// a count. With no such package they are as they were. Break: print nothing
// for an unknown row, and the warning is lost.
func TestPL12e_TheStopWarnsOfAnUntrackedFile(t *testing.T) {
	tracked := pgMargin + "  obligations read unknown; tracked: " + plDarwin + "\n"
	warn := func(s string) string { return pgMargin + "platform: warning: " + s + "\n" }
	a := plUntracked("a", "a/x_linux.go")
	for _, c := range []struct {
		name   string
		states []verify.ObligationState
		fams   []verify.PlatformFamily
		want   string
	}{
		{"alone", []verify.ObligationState{verify.ObligationUnknown}, []verify.PlatformFamily{a},
			warn("a/x_linux.go is in no tracked build") + tracked},
		{"after an owed package", []verify.ObligationState{verify.ObligationUnknown, verify.ObligationOpen}, []verify.PlatformFamily{a, pgFam("", "b", ".")},
			pgMargin + "platform: go test ./b/... not run since the edit\n" + warn("a/x_linux.go is in no tracked build") + tracked},
		{"two files", []verify.ObligationState{verify.ObligationUnknown}, []verify.PlatformFamily{plUntracked("a", "a/x.go", "a/y.go")},
			warn("a/x.go and 1 more are in no tracked build") + tracked},
		{"past the cap", []verify.ObligationState{verify.ObligationUnknown, verify.ObligationUnknown, verify.ObligationUnknown},
			[]verify.PlatformFamily{a, plUntracked("b", "b/x.go"), plUntracked("c", "c/x.go")},
			warn("a/x_linux.go is in no tracked build") + warn("b/x.go is in no tracked build") + warn("and 1 more in no tracked build") + tracked},
		{"none", []verify.ObligationState{verify.ObligationUnknown}, []verify.PlatformFamily{pgFam("", "b", ".")}, ""},
	} {
		v := row6View(c.states, c.fams...)
		v.Platform.TrackedConfigs = []string{plDarwin}
		if got := PlatformLines(v, false); got != c.want {
			t.Errorf("%s: PlatformLines =\n%q, want\n%q", c.name, got, c.want)
		}
	}
}

// TestPL12f_EveryWarningLineFitsEightyColumns: whatever the file's name and
// however many configurations are tracked, no line is over 80 columns, under
// the Stop's margin and the ledger verb's none; a long name keeps its end, and
// a name the path slot refuses is not printed (TREENAME1).
func TestPL12f_EveryWarningLineFitsEightyColumns(t *testing.T) {
	long := strings.Repeat("services/payments/", 6) + "ledger_windows.go"
	many := []string{plDarwin, "linux/amd64/cgo=0/tags=", "windows/amd64/cgo=0/tags="}
	for _, margin := range []string{pgMargin, ""} {
		for _, files := range [][]string{{"a/x_linux.go"}, {long}, {long, long + "x"}, {"a/\x1b[2Jx.go"}} {
			for _, cfgs := range [][]string{many[:1], many[:2], many, {"linux/amd64/cgo=0/tags=" + strings.Repeat("tag,", 40) + "end"}} {
				got := UntrackedLines(verify.PlatformRead{Families: []verify.PlatformFamily{plUntracked("a", files...)}, TrackedConfigs: cfgs}, margin, 0)
				for _, line := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
					if columns(line) > lineColumns || !strings.HasPrefix(line, margin) {
						t.Errorf("line %q is %d columns, want at most %d after the margin", line, columns(line), lineColumns)
					}
				}
				if strings.Contains(got, "\x1b") || !strings.Contains(got, cfgs[0][:20]) {
					t.Errorf("warning %q: want no escape byte and the first configuration named", got)
				}
				if files[0] == long && !strings.Contains(got, "ledger_windows.go") {
					t.Errorf("warning %q: want the file's own name kept", got)
				}
			}
		}
	}
}
