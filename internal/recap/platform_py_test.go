package recap

import (
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// row6View is a Stop view whose platform rows have states, in order, and
// whose platform families are fams.
func row6View(states []verify.ObligationState, fams ...verify.PlatformFamily) verify.StopView {
	var v verify.StopView
	for _, s := range states {
		v.Obligations = append(v.Obligations, verify.Obligation{Kind: verify.PlatformImpact, State: s})
	}
	v.Platform.Families = fams
	return v
}

// TestROW6_OwedPackagesNamesGoPackagesAlone (parity row 6): of the open and
// unmet rows, the next prompt's note gets the Go packages' folders alone,
// in the ledger's order, since its words name go test; the person's lines
// name the Python unit too. Python units alone give the note none. Break:
// drop OwedPackages' Lang check, and app and svc join pkg and lib.
func TestROW6_OwedPackagesNamesGoPackagesAlone(t *testing.T) {
	py := verify.PlatformPython
	open, unmet := verify.ObligationOpen, verify.ObligationUnmet
	v := row6View([]verify.ObligationState{open, open, unmet, unmet},
		pgFam(py, "app", "."), pgFam("", "pkg", "."), pgFam(py, "svc", "svc"), pgFam("", "lib", "."))
	if got := OwedPackages(v); !slices.Equal(got, []string{"pkg", "lib"}) {
		t.Errorf("OwedPackages = %q, want [pkg lib]", got)
	}
	want := pgMargin + "platform: pytest (app) not run since the edit\n" +
		pgMargin + "platform: go test ./pkg/... not run since the edit\n" +
		pgMargin + "and 2 more: rashomon report --ledger\n"
	if got := PlatformLines(v, false); got != want {
		t.Errorf("PlatformLines = %q, want %q", got, want)
	}
	if got := OwedPackages(row6View([]verify.ObligationState{open, unmet}, pgFam(py, "app", "."), pgFam(py, "svc", "svc"))); len(got) != 0 {
		t.Errorf("Python units alone: OwedPackages = %q, want none", got)
	}
}

// TestROW6_AFamilyLessRowAfterThePythonRows: the Stop puts the Python rows
// and families before Go's (verify's pyPlatform), so the unreadable Go
// log's row, which has no family, comes after the Python unit's and pairs
// with none: the unit's open row prints its line, and the note gets no
// package. Break: let owedFamilies index the families past their end, and
// the Go row panics.
func TestROW6_AFamilyLessRowAfterThePythonRows(t *testing.T) {
	v := row6View([]verify.ObligationState{verify.ObligationOpen, verify.ObligationUnknown}, pgFam(verify.PlatformPython, "app", "."))
	if got, want := PlatformLines(v, false), pgMargin+"platform: pytest (app) not run since the edit\n"; got != want {
		t.Errorf("PlatformLines = %q, want %q", got, want)
	}
	if got := OwedPackages(v); len(got) != 0 {
		t.Errorf("OwedPackages = %q, want none", got)
	}
}
