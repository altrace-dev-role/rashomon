package recap

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The words of the check by file state, moved here from value.go
// unchanged (Law 10): how many of the project's files changed or went after
// a gate's green run, the git-ignored ones on lines of their own, and the
// folders the check could not read. TestFUN15b scans this file as it scans
// value.go.

// changedAfterNames is the most files changedAfter and ignoredAfter name
// (fileNames).
const changedAfterNames = 3

// changedAfter is the check by file state's clause (item 10): how many of
// the project's listed files changed after the gate's green run, naming up
// to changedAfterNames of them in path order (fileNames: one the path slot
// refuses is counted and not named), then how many went, which have no
// name. It is ignoredAfter's shape, so each name stands beside its count
// (TREENAME1). Where none changed, how many went after it.
func changedAfter(g *verify.GateState) string {
	n, gone := len(g.TreeChanged), g.TreeGone
	if n == 0 {
		return fileCount(gone) + " removed after that"
	}
	s := fileCount(n) + " changed after that" + fileNames(g.TreeChanged)
	if g.TreeKept {
		s = fileCount(n) + " changed after that" + namesNotKept(n)
	}
	if gone > 0 {
		s += "; " + strconv.Itoa(gone) + " removed"
	}
	return s
}

// namesNotKept is the clause that stands for the names of n files the Stop
// read as changed, on a replay of it from its checkpoint, which keeps counts
// and no names (GateState.TreeKept; the PM's answer 4 of 4:01 PM 12-04). The
// words are report's, whose activity row reads them (ruling 214 3(a)).
func namesNotKept(n int) string {
	if n == 1 {
		return report.NameNotKept
	}
	return report.NamesNotKept
}

// fileCount is n with "file" in number.
func fileCount(n int) string {
	if n == 1 {
		return "1 file"
	}
	return strconv.Itoa(n) + " files"
}

// fileNames is ": " and the first changedAfterNames of paths in their
// order, then "and N more" for the rest. Of those first names, one the
// path slot's shape rules refuse (ValidateShape: a byte outside its set) is
// counted and not named, so no name puts a byte the slot does not admit on
// the terminal (TREENAME1). "" where none is named.
func fileNames(paths []string) string {
	var names []string
	for _, p := range paths[:min(len(paths), changedAfterNames)] {
		if slot.Path(p).ValidateShape() == nil {
			names = append(names, p)
		}
	}
	if len(names) == 0 {
		return ""
	}
	s := ": " + strings.Join(names, ", ")
	if k := len(paths) - len(names); k > 0 {
		s += " and " + strconv.Itoa(k) + " more"
	}
	return s
}

// folderCount is n folders with its noun in number.
func folderCount(n int) string {
	if n == 1 {
		return "1 folder"
	}
	return strconv.Itoa(n) + " folders"
}

// FileCheck is the body of the report's file check line for a gate whose
// check by file state could not read a folder (GateState.TreeSkipped), ""
// for one that read every folder: how many, at which walk (the green run's,
// when its call ended, and the report's own, when it read the project), and
// that a change inside one is not seen.
func FileCheck(g verify.GateState) string {
	n := g.TreeSkipped
	if n == 0 {
		return ""
	}
	var at []string
	if g.TreeSkippedRun > 0 && g.LastGreen != nil {
		at = append(at, "at the end of call "+strconv.FormatInt(g.LastGreen.Seq, 10))
	}
	switch {
	case g.TreeSkippedNow > 0 && g.TreeKept:
		// The Stop's walk, read back from its checkpoint (card RC-8).
		at = append(at, "when the last Stop read the project")
	case g.TreeSkippedNow > 0:
		at = append(at, "when this report read the project")
	}
	s := folderCount(n) + " could not be read"
	if len(at) > 0 {
		s += " (" + strings.Join(at, "; ") + ")"
	}
	if n == 1 {
		return s + "; changes inside it are not seen"
	}
	return s + "; changes inside them are not seen"
}

// GitIgnoredChanges is the report's line for g's git-ignored files
// (ignoredAfter), g named as GateName names it; "" for none.
func GitIgnoredChanges(v verify.StopView, g verify.GateState) string {
	return gateSet{programs: v.Programs}.ignoredAfter(&g)
}

// ignoredLine is the lines under the state line for the git-ignored files
// (I5), one per green call whose check by file state read such a file as
// changed or removed after it (GateState.TreeIgnored), in call order: the
// earliest call's, and a later call's only where its reading names a file
// no earlier reading does or counts a removed file, which has no name to
// compare. Each line is its call's whole reading (ignoredAfter), naming the
// first turn gate that passed in that call: the gates of one call read one
// table. "" with none, and on a record that is not complete, whose sentence
// names no gate (BareIncomplete reads as without it). The files decide
// nothing (verify.StateVerdict.IgnoredChanged), so the lines are their own:
// the state line, its fit and every other rider read as without them. The
// done flag prints them under its sentence too (DoneFlag).
func ignoredLine(v verify.StopView) string {
	if v.Snap.Recording != verify.Complete {
		return ""
	}
	t := turnGates(v)
	var calls []*verify.GateState
	for i := range t.gates {
		if g := &t.gates[i]; t.ignoredAfter(g) != "" {
			calls = append(calls, g)
		}
	}
	slices.SortStableFunc(calls, func(a, b *verify.GateState) int { return cmp.Compare(a.LastGreen.Seq, b.LastGreen.Seq) })
	var b strings.Builder
	named := map[string]bool{}
	for k, g := range calls {
		if k > 0 && g.LastGreen.Seq == calls[k-1].LastGreen.Seq {
			continue
		}
		fresh := k == 0 || g.TreeIgnoredGone > 0
		for _, p := range g.TreeIgnored {
			fresh = fresh || !named[p]
			named[p] = true
		}
		if fresh {
			b.WriteString(continuation() + t.ignoredAfter(g) + ".\n")
		}
	}
	return b.String()
}

// ignoredAfter is the clause for g's git-ignored files (I5): how many
// changed, up to changedAfterNames of them named in path order and "and N
// more", then how many were removed, which have no name; after g as the
// line names it, "passed" for every green run, and its call, since no call
// stands beside the clause for "that" to point at. Of the first
// changedAfterNames names, one the path slot's shape rules refuse
// (slot.Path.ValidateShape: a byte outside its set) is counted and not
// named, as fileNames does. "" for none, and where g has no green run.
func (t gateSet) ignoredAfter(g *verify.GateState) string {
	n, gone := len(g.TreeIgnored), g.TreeIgnoredGone
	if (n == 0 && gone == 0) || g.LastGreen == nil {
		return ""
	}
	after := " after " + t.name(g) + " passed (call " + strconv.FormatInt(g.LastGreen.Seq, 10) + ")"
	if n == 0 {
		return ignoredFiles(gone) + " removed" + after
	}
	s := ignoredFiles(n) + " changed" + after + fileNames(g.TreeIgnored)
	if g.TreeKept {
		s = ignoredFiles(n) + " changed" + after + namesNotKept(n)
	}
	if gone > 0 {
		s += "; " + strconv.Itoa(gone) + " removed"
	}
	return s
}

// ignoredFiles is n git-ignored files with the noun in number.
func ignoredFiles(n int) string {
	if n == 1 {
		return "1 git-ignored file"
	}
	return strconv.Itoa(n) + " git-ignored files"
}
