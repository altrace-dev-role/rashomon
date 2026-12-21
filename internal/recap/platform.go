package recap

import (
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// maxPlatformLines is how many packages the Stop names; the rest are one
// line that counts them.
const maxPlatformLines = 2

// platformLines is a line for each changed package the Stop's platform read
// owes a go test (PW1b-ON-230 step 2, WED-SLICE row 2): open, no go test
// after the edit, or unmet, a red one that named the package alone. A met
// or unknown row prints nothing: unknown is the ledger's to explain. At most
// maxPlatformLines, then one line counting the rest. The rows pair with
// v.Platform.Families in order (StopView.Platform); the unreadable log's
// row and the cap's row have no family and print nothing. It is the
// systemMessage, the person's channel: no line here reaches the model; the
// next prompt's note gives it the same packages (OwedPackages).
func platformLines(v verify.StopView, fromPlugin bool) string {
	var lines []string
	for _, o := range owedFamilies(v) {
		what := "not run since the edit"
		if o.failed {
			what = "failed after the edit"
		}
		lines = append(lines, platformLine(o.f, what))
	}
	if len(lines) == 0 {
		return ""
	}
	var b strings.Builder
	for _, l := range lines[:min(len(lines), maxPlatformLines)] {
		b.WriteString(l)
	}
	if n := len(lines) - maxPlatformLines; n > 0 {
		where := ": rashomon report --ledger"
		if fromPlugin {
			where = " packages"
		}
		b.WriteString(continuation() + "and " + strconv.Itoa(n) + " more" + where + "\n")
	}
	return b.String()
}

// PlatformLines is platformLines for a caller outside this package:
// recapTurn hands them to LineWith for recap.Line's sentences to carry.
func PlatformLines(v verify.StopView, fromPlugin bool) string { return platformLines(v, fromPlugin) }

// owedFamily is a changed package the Stop's platform read owes a go test:
// open (failed false) or unmet (failed true).
type owedFamily struct {
	f      verify.PlatformFamily
	failed bool
}

// owedFamilies is the families whose platform_impact row is open or unmet,
// the rows paired with v.Platform.Families in order (StopView.Platform).
func owedFamilies(v verify.StopView) []owedFamily {
	var out []owedFamily
	i := 0
	for _, o := range v.Obligations {
		if o.Kind != verify.PlatformImpact {
			continue
		}
		if i >= len(v.Platform.Families) {
			break
		}
		f := v.Platform.Families[i]
		i++
		if o.State == verify.ObligationOpen || o.State == verify.ObligationUnmet {
			out = append(out, owedFamily{f: f, failed: o.State == verify.ObligationUnmet})
		}
	}
	return out
}

// OwedPackages is the project-relative directories of the changed packages
// the Stop's platform read owes a go test, the ones platformLines names to
// the person: what the turn end leaves the next prompt's note to give the
// model (PW1b-ON-230 step 3, ARCH-INLINE1 item 3; Owed.Packages). Go
// packages alone: the note's words name go test, so a Python unit's line
// stays the person's (parity row 6).
//
// It reads the debt (debtFamilies), not owedFamilies' open and unmet rows:
// the note's sentence is "no passing go test since", which is true of an
// unknown row where no run after the write passed, as after a failed go
// test on a line the judge cannot prove covered the package (RC-1, 12-02).
// The person's lines still read owedFamilies.
func OwedPackages(v verify.StopView) []string {
	var out []string
	for _, f := range debtFamilies(v) {
		if f.Lang != "" {
			continue
		}
		out = append(out, f.Dir)
	}
	return out
}

// debtFamilies is the families whose platform_impact row owes a passing run:
// NoPassSince, or open or unmet, so every family owedFamilies gives is in
// it whoever built the row. Rows pair with v.Platform.Families in order, as
// owedFamilies pairs them.
func debtFamilies(v verify.StopView) []verify.PlatformFamily {
	var out []verify.PlatformFamily
	i := 0
	for _, o := range v.Obligations {
		if o.Kind != verify.PlatformImpact {
			continue
		}
		if i >= len(v.Platform.Families) {
			break
		}
		f := v.Platform.Families[i]
		i++
		if o.NoPassSince || o.State == verify.ObligationOpen || o.State == verify.ObligationUnmet {
			out = append(out, f)
		}
	}
	return out
}

// platformLine is one package's line: "platform: go test ./<dir>/... <what>",
// with the module's directory where the package's go.mod is not the
// project's. Past lineColumns the command goes on a line of its own, and
// past that it prints whole (D86). A folder folderWhy refuses is not
// printed: the line says a package's go test, or a Python unit's pytest,
// is owed and why its folder's name is left out, so no name puts a byte
// the path slot's shape checks do not admit on the terminal (TREENAME1).
// The guard runs before the Python branch, so every language's line
// passes it. tool is the line's one literal naming the toolchain
// (LANG-0). A Python unit's line is otherwise pyPlatformLine's.
func platformLine(f verify.PlatformFamily, what string) string {
	tool, unit := "go test", "package"
	if f.Lang == verify.PlatformPython {
		tool, unit = "pytest", "folder"
	}
	why := folderWhy(f.Dir)
	if why == "" {
		why = folderWhy(f.ModuleDir)
	}
	if why != "" {
		return continuation() + "platform: " + tool + " " + what + " in one " + unit + ":\n" +
			continuation() + "  its folder name is left out: " + why + "\n"
	}
	if f.Lang == verify.PlatformPython {
		return pyPlatformLine(f, what)
	}
	rel := f.Dir
	in := ""
	if f.ModuleDir != "." {
		rel = strings.TrimPrefix(strings.TrimPrefix(f.Dir, f.ModuleDir), "/")
		in = " in " + f.ModuleDir
	}
	cmd := tool + " ./..."
	if rel != "." && rel != "" {
		cmd = tool + " ./" + rel + "/..."
	}
	one := continuation() + "platform: " + cmd + in + " " + what
	if columns(one) <= lineColumns {
		return one + "\n"
	}
	return continuation() + "platform: " + what + ":\n" + continuation() + "  " + cmd + in + "\n"
}

// pyPlatformLine is one Python unit's line: "platform: pytest <what>", with
// the project's directory where it is not the root, where the run that
// covers the unit is placed (verify's pyCoverOf), and the unit's directory
// where it is not the project's. Past lineColumns the command goes on a
// line of its own, as platformLine's does. Its folders have passed
// platformLine's folderWhy, its one caller.
func pyPlatformLine(f verify.PlatformFamily, what string) string {
	cmd := "pytest"
	if f.ModuleDir != "." {
		cmd += " in " + f.ModuleDir
	}
	if f.Dir != f.ModuleDir {
		cmd += " (" + f.Dir + ")"
	}
	one := continuation() + "platform: " + cmd + " " + what
	if columns(one) <= lineColumns {
		return one + "\n"
	}
	return continuation() + "platform: " + what + ":\n" + continuation() + "  " + cmd + "\n"
}

// folderWhy is "" for a folder platformLine may print: the project's root
// ".", an empty name, which puts no byte on the terminal, or a path the
// path slot's shape checks admit (slot.Path's ValidateShape). Otherwise it
// is why the name is left out, in the person's terms: a character outside
// the slot's set, a part starting with a hyphen, or a length past its
// bound. The slot's checks for secrets are not applied here: they guard
// model text and stored slots, and this line is the person's alone
// (TREENAME1).
func folderWhy(dir string) string {
	if dir == "." || dir == "" || slot.Path(dir).ValidateShape() == nil {
		return ""
	}
	return "it has a character or a leading hyphen this line does not print, or is too long"
}
