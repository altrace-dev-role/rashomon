package recap

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// plBoundary is a package in dir with a call boundary of kind.
func plBoundary(dir, kind string) verify.PlatformFamily {
	return verify.PlatformFamily{Package: dir, Dir: dir, ModuleDir: ".", Facts: verify.FactsBoundary, Boundary: kind}
}

// TestPL11_TheStopWarnsOfACallBoundary (PF-PL11): the Stop's platform lines
// name the package whose calls the log cannot follow and why, say its
// obligations read unknown, and follow the line of a package that owes a go
// test and the warning of one in no tracked build; two packages at most, then
// a count. With no such package they are as they were. Break: print nothing
// for an unknown row, and the warning is lost.
func TestPL11_TheStopWarnsOfACallBoundary(t *testing.T) {
	const last = "  obligations read unknown past a call boundary\n"
	warn := func(s string) string { return pgMargin + "platform: warning: " + s + "\n" }
	unknown := verify.ObligationUnknown
	for _, c := range []struct {
		name   string
		states []verify.ObligationState
		fams   []verify.PlatformFamily
		want   string
	}{
		{"reflect", []verify.ObligationState{unknown}, []verify.PlatformFamily{plBoundary("a", "reflect")},
			warn("a calls through reflect") + pgMargin + last},
		{"both, at the root", []verify.ObligationState{unknown}, []verify.PlatformFamily{plBoundary(".", "reflect,cgo")},
			warn("the root package calls through reflect and cgo") + pgMargin + last},
		{"after an owed package and an untracked file", []verify.ObligationState{unknown, unknown, verify.ObligationOpen},
			[]verify.PlatformFamily{plBoundary("a", "cgo"), plUntracked("b", "b/x_linux.go"), pgFam("", "c", ".")},
			pgMargin + "platform: go test ./c/... not run since the edit\n" + warn("b/x_linux.go is in no tracked build") +
				pgMargin + "  obligations read unknown; tracked: " + plDarwin + "\n" + warn("a calls through cgo") + pgMargin + last},
		{"past the cap", []verify.ObligationState{unknown, unknown, unknown},
			[]verify.PlatformFamily{plBoundary("a", "reflect"), plBoundary("b", "cgo"), plBoundary("c", "cgo")},
			warn("a calls through reflect") + warn("b calls through cgo") + warn("and 1 more with calls not followed") + pgMargin + last},
		{"none", []verify.ObligationState{unknown}, []verify.PlatformFamily{pgFam("", "b", ".")}, ""},
	} {
		v := row6View(c.states, c.fams...)
		v.Platform.TrackedConfigs = []string{plDarwin}
		if got := PlatformLines(v, false); got != c.want {
			t.Errorf("%s: PlatformLines =\n%q, want\n%q", c.name, got, c.want)
		}
	}
}

// TestPL11_EveryBoundaryLineFitsEightyColumns: whatever the folder's name, no
// line is over 80 columns, under the Stop's margin and the ledger verb's
// none; a long name keeps its end, and one the path slot refuses is not
// printed (TREENAME1).
func TestPL11_EveryBoundaryLineFitsEightyColumns(t *testing.T) {
	long := strings.Repeat("services/payments/", 6) + "ledger"
	for _, margin := range []string{pgMargin, ""} {
		for _, dir := range []string{"a", ".", long, long[:70], "a/\x1b[2Jx"} {
			got := BoundaryLines(verify.PlatformRead{Families: []verify.PlatformFamily{plBoundary(dir, "reflect,cgo")}}, margin, 0)
			for _, line := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
				if columns(line) > lineColumns || !strings.HasPrefix(line, margin) {
					t.Errorf("line %q is %d columns, want at most %d after the margin", line, columns(line), lineColumns)
				}
			}
			if strings.Contains(got, "\x1b") || !strings.Contains(got, "calls through reflect and cgo") {
				t.Errorf("warning %q: want no escape byte and both kinds named", got)
			}
			if dir == long && !strings.Contains(got, "payments/ledger\n") {
				t.Errorf("warning %q: want the end of the folder's name kept", got)
			}
		}
	}
}
