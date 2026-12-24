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
// or unknown row prints nothing: unknown is the ledger's to explain, but for
// a package with a file in no tracked build, or with a call boundary, which
// UntrackedLines and BoundaryLines warn of after these. At most maxPlatformLines, then one line counting the rest. The rows pair with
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
	warning := UntrackedLines(v.Platform, continuation(), maxPlatformLines) + BoundaryLines(v.Platform, continuation(), maxPlatformLines)
	if len(lines) == 0 {
		return warning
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
	return b.String() + warning
}

// UntrackedLines is the warning for read's packages with a written file no
// tracked build configuration compiles (PF-PL12), each line led by margin and
// at most lineColumns wide: a line naming each such package's file, for at
// most most packages (0 for all) and then one counting the rest, and last
// that their obligations read unknown and which configurations are tracked.
// "" where there is no such package. The Stop's lines and the ledger verb
// both print it, so the two say one thing.
func UntrackedLines(read verify.PlatformRead, margin string, most int) string {
	var b strings.Builder
	n := 0
	for _, f := range read.Families {
		if f.Facts != verify.FactsUntracked {
			continue
		}
		if n++; most == 0 || n <= most {
			b.WriteString(untrackedLine(f, margin))
		}
	}
	if n == 0 {
		return ""
	}
	if most > 0 && n > most {
		b.WriteString(margin + "platform: warning: and " + strconv.Itoa(n-most) + " more in no tracked build\n")
	}
	return b.String() + trackedLine(read.TrackedConfigs, margin)
}

// untrackedLine names f's first untracked file and counts its others. Past
// lineColumns the name goes on a line of its own, and past that it keeps its
// end, the file's own name. A name folderWhy refuses is not printed, as in
// platformLine (TREENAME1).
func untrackedLine(f verify.PlatformFamily, margin string) string {
	name, more, verb := f.Dir, "", " is"
	if len(f.UntrackedFiles) > 0 {
		name = f.UntrackedFiles[0]
	}
	if folderWhy(name) != "" {
		name = "a file whose name is left out"
	}
	if n := len(f.UntrackedFiles) - 1; n > 0 {
		more, verb = " and "+strconv.Itoa(n)+" more", " are"
	}
	one := margin + "platform: warning: " + name + more + verb + " in no tracked build"
	if columns(one) <= lineColumns {
		return one + "\n"
	}
	if room := lineColumns - columns(margin+"  "+more); len(name) > room {
		name = "..." + name[len(name)-room+3:]
	}
	return margin + "platform: warning: in no tracked build:\n" + margin + "  " + name + more + "\n"
}

// trackedLine says what the warning means for the ledger and names the
// tracked configurations: all of them where they fit, on this line or one of
// their own, else the first and a count, cut at lineColumns. They hold only
// the characters internal/platform's parseConfig admits.
func trackedLine(configs []string, margin string) string {
	lead := margin + "  obligations read unknown; tracked:"
	all := strings.Join(configs, ", ")
	if columns(lead+" "+all) <= lineColumns {
		return lead + " " + all + "\n"
	}
	room := lineColumns - columns(margin+"    ")
	if n := len(configs) - 1; n > 0 && len(all) > room {
		all = configs[0] + " and " + strconv.Itoa(n) + " more"
	}
	if len(all) > room {
		all = all[:room-3] + "..."
	}
	return lead + "\n" + margin + "    " + all + "\n"
}

// BoundaryLines is the warning for read's packages with a call the platform
// graph cannot follow (PF-PL11), each line led by margin and at most
// lineColumns wide: a line for each such package, for at most most of them (0
// for all) and then one counting the rest, and last that their obligations
// read unknown. "" where there is no such package. The Stop's lines and the
// ledger verb both print it, as they do UntrackedLines.
func BoundaryLines(read verify.PlatformRead, margin string, most int) string {
	var b strings.Builder
	n := 0
	for _, f := range read.Families {
		if f.Facts != verify.FactsBoundary {
			continue
		}
		if n++; most == 0 || n <= most {
			b.WriteString(boundaryLine(f, margin))
		}
	}
	if n == 0 {
		return ""
	}
	if most > 0 && n > most {
		b.WriteString(margin + "platform: warning: and " + strconv.Itoa(n-most) + " more with calls not followed\n")
	}
	return b.String() + margin + "  obligations read unknown past a call boundary\n"
}

// boundaryLine names f's folder, the project's root as "the root package",
// and why its calls are not followed. Its name wraps and is cut as
// untrackedLine's is, and one folderWhy refuses is not printed.
func boundaryLine(f verify.PlatformFamily, margin string) string {
	name, why := f.Dir, " calls through "+strings.ReplaceAll(f.Boundary, ",", " and ")
	switch {
	case name == "." || name == "":
		name = "the root package"
	case folderWhy(name) != "":
		name = "a package whose name is left out"
	}
	one := margin + "platform: warning: " + name + why
	if columns(one) <= lineColumns {
		return one + "\n"
	}
	if room := lineColumns - columns(margin+"  "); len(name) > room {
		name = "..." + name[len(name)-room+3:]
	}
	return margin + "platform: warning:" + why + ":\n" + margin + "  " + name + "\n"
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
