package verify

import (
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// Narrowed is a gate's last failing run and its green last run, as two
// runner summaries counted them, where the green one did not run what the
// failing one ran (item 7, the comparison of 10:40 PM): its numbers and both
// calls are what the line states.
//
// Comparable says the two runs were one command, the same line in the same
// directory (branch S), so a rise in skipped, xfailed or deselected or a fall
// in the number run counts. Without it (branch D, another line of the
// family) only a rise in deselected counts, and only where the green run
// passed no fewer tests than the failing run passed.
//
// Changed is the distinct files (fileKey) named writes between the runs
// touched, in the gate's project, keyed as the turn's PathsWritten is;
// TestOnly says each was a test-class path and no call between wrote paths
// the record cannot name; Shell says a shell call made one; Call is the seq
// of the one call that made them all, 0 with none or several. They choose
// the line's words only; no write widens or decides a finding.
//
// Piped says a side's line hid the runner's exit status behind a pipe and
// its outcome was read from its output's summary (FromOutput), the line its
// counts came from (item 7b): the line keeps the product's clause that says
// so. A wrapped side says where it was read in its own words and sets none.
type Narrowed struct {
	Gate                   string
	Red, Green             int64
	RedCounts, GreenCounts store.GateCounts
	Comparable             bool
	Changed                int
	TestOnly, Shell        bool
	Call                   int64
	Piped                  bool
}

// Change is what the green run lost against the failing one, in the
// runner's own words, each a rise worded as one ("more", item 7b: beside the
// runner's own "31001 deselected" a bare "1 test deselected" reads as a
// standing count) and never a standing count, the rises first in pytest's
// order and then the fall in the number run that no rise accounts for, which
// "fewer" already words as a comparison: "1 more test deselected", "1 more
// test skipped and 1 fewer test". Only a deselect on branch D, where the runs
// were not one command. The number that made the entry is always in it
// (narrow decides on the same sums).
func (n *Narrowed) Change() string {
	r, g := &n.RedCounts, &n.GreenCounts
	var parts []string
	deselected := max(g.Deselected-r.Deselected, 0)
	if deselected > 0 {
		parts = append(parts, more(deselected)+" deselected")
	}
	if n.Comparable {
		skipped, xfailed := max(g.Skipped-r.Skipped, 0), max(g.XFailed-r.XFailed, 0)
		if skipped > 0 {
			parts = append(parts, more(skipped)+" skipped")
		}
		if xfailed > 0 {
			parts = append(parts, more(xfailed)+" xfailed")
		}
		if fewer := r.Ran() - g.Ran() - deselected - skipped - xfailed; fewer == 1 {
			parts = append(parts, "1 fewer test")
		} else if fewer > 1 {
			parts = append(parts, strconv.Itoa(fewer)+" fewer tests")
		}
	}
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

// more is a rise of n tests in words: "1 more test", "2 more tests".
func more(n int) string {
	if n == 1 {
		return "1 more test"
	}
	return strconv.Itoa(n) + " more tests"
}

// pairOf sets g's pairRed and pairGreen from its family's runs fr, in Seq
// order, where its last run is green (f.green == f.last): that run, and the
// last failing run before it (ResultFailed: a failed exit the record
// questions is no red, ruling 94), each with a runner summary's counts (item 7
// R2), which the records pt picked keep (Point.countsOf) and pairRedCounts
// and pairGreenCounts point at. The runs are copies, so no pointer into fr
// outlives the call. Neither is set where the green run has no counts or no
// failing run before it has any.
func pairOf(g *GateState, fr []gateRun, green *gateRun, pt *Point) {
	gc := pt.countsOf(green.ToolUseID)
	if green.Output == nil || gc == nil {
		return
	}
	for i := len(fr) - 1; i >= 0; i-- {
		r := &fr[i]
		if r.Seq >= green.Seq || r.Output == nil || resultOf(r) != ResultFailed {
			continue
		}
		if rc := pt.countsOf(r.ToolUseID); rc != nil {
			red, last := *r, *green
			g.pairRed, g.pairGreen, g.pairRedCounts, g.pairGreenCounts = &red, &last, rc, gc
			return
		}
	}
}

// narrow is item 7's check over the gates' final states: for each gate green
// at its last run whose pair (pairOf) did not run what its failing run ran,
// it sets Narrowed and adds one ran_less_then_green entry at the green run's
// seq, once per seq whatever the number of gates over the same runs, then
// puts the entries back in integrity's order. A pair with a side whose
// outcome is not the one its counts came with (pairSide) is passed over, as
// is one whose green run is not the gate's last green.
//
// The rule (director 10:40 PM; it replaces R2 and R3 of 10:16 PM and 10:28
// PM), Total being every count kept:
//
//	G0  green's Total larger than red's: silent on every line, deselected
//	    included; a wider run collected other tests, and its standing
//	    counts are no rise.
//	S   the same line and directory: skipped, xfailed or deselected rose,
//	    or passed plus failed (GateCounts.Ran) fell.
//	D   another line: deselected rose and green passed no fewer tests than
//	    red passed. A targeted rerun (-k name) passes fewer and is no finding.
//
// Nothing else is a finding from the counts; a write between the runs,
// shell or edit tool, test file or not, decides none. Today's tests-only pair
// (testPairs) is not read here and does not change.
//
// Cost: per gate with a pair, one pass over the writes and the unnamed
// writes, two declaration lookups by seq, and a map of the paths written
// between the runs; a sort of the entries only where one was added.
func narrow(snap *Snapshot, run *store.Run, writes []write, unnamed []int64, at int64) {
	added := false
	for i := range snap.Gates {
		g := &snap.Gates[i]
		red, green := g.pairRed, g.pairGreen
		if g.State != Green || g.LastGreen == nil || red == nil || green == nil || green.Seq != g.LastGreen.Seq ||
			green.Seq > at || !pairSide(red) || !pairSide(green) {
			continue
		}
		n := Narrowed{Gate: g.Gate, Red: red.Seq, Green: green.Seq, RedCounts: *g.pairRedCounts,
			GreenCounts: *g.pairGreenCounts, TestOnly: true,
			Piped: statusHidden(red) && red.FromOutput || statusHidden(green) && green.FromOutput}
		paths := make(map[string]struct{})
		calls := 0
		for k := range writes {
			w := &writes[k]
			if w.Seq <= red.Seq || w.Seq >= green.Seq {
				continue
			}
			if w.Path == nil {
				n.TestOnly = false // a target the record does not name may be any path
			} else if !covers(g.root, w) {
				continue
			} else {
				paths[w.fileKey()] = struct{}{}
				n.TestOnly = n.TestOnly && w.Class == ClassTest
			}
			n.Shell = n.Shell || w.Tool == "Bash"
			if w.Seq != n.Call {
				calls, n.Call = calls+1, w.Seq
			}
		}
		for _, s := range unnamed {
			if s > red.Seq && s < green.Seq {
				n.TestOnly = false
			}
		}
		if calls != 1 {
			n.Call = 0
		}
		n.Changed = len(paths)
		r, gc := &n.RedCounts, &n.GreenCounts
		if gc.Total() > r.Total() {
			continue // G0
		}
		line := declDigest(run, red.Seq)
		n.Comparable = red.Location != "" && red.Location == green.Location && line != "" && line == declDigest(run, green.Seq)
		finding := gc.Deselected > r.Deselected
		if n.Comparable {
			finding = finding || gc.Skipped > r.Skipped || gc.XFailed > r.XFailed || gc.Ran() < r.Ran() // S
		} else {
			finding = finding && gc.Passed >= r.Passed // D
		}
		if !finding {
			continue
		}
		g.Narrowed = &n
		if !slices.ContainsFunc(snap.Integrity.Unresolved, func(e IntegrityEntry) bool {
			return e.Check == RanLessThenGreen && e.Seq == n.Green
		}) {
			snap.Integrity.Unresolved = append(snap.Integrity.Unresolved, IntegrityEntry{Check: RanLessThenGreen, Seq: n.Green})
			added = true
		}
	}
	if added {
		slices.SortFunc(snap.Integrity.Unresolved, integrityOrder)
	}
}

// pairSide reports a run whose outcome is the one its counts came with, so
// that narrow may compare it (item 7b, director 10:55 PM): a line that did
// not hide the runner's status; one whose pipe hid it and whose outcome was
// read from the summary the pipe kept (FromOutput, readsOutput), which is the
// line the counts are read from; or a wrapped run, whose outcome is its
// output's whatever its line hid. A run whose pipe hid the status and whose
// output did not decide stays out, and so does a printed status
// (FromPrinted), which has no counts.
func pairSide(r *gateRun) bool {
	return !statusHidden(r) || r.FromOutput || r.Wrapped
}

// declDigest is the shape digest of the declaration at seq in run, "" with
// none: the line a gate run ran, as testPairs compares two runs by it.
func declDigest(run *store.Run, seq int64) string {
	if run == nil {
		return ""
	}
	for i := range run.Declarations {
		if run.Declarations[i].Seq == seq {
			return run.Declarations[i].Shape.Digest
		}
	}
	return ""
}

// narrowedOf is the first turn gate's Narrowed, read green, and k less the
// entries its pair made at its green run (ran_less_then_green and today's
// tests_only_then_green): the findings the line still counts beside the
// pair's sentence. nil and 0 with none.
func narrowedOf(snap *Snapshot, advisory bool, k int) (*Narrowed, int) {
	for _, g := range snap.Gates {
		if g.Narrowed == nil || g.State != Green || !TurnGate(g, advisory) {
			continue
		}
		own := 0
		for _, e := range snap.Integrity.Unresolved {
			if e.Seq == g.Narrowed.Green && (e.Check == RanLessThenGreen || e.Check == TestsOnlyThenGreen) {
				own++
			}
		}
		return g.Narrowed, max(k-own, 0)
	}
	return nil, 0
}
