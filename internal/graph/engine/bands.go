package engine

import (
	"slices"

	"github.com/altrace-ai/rashomon/internal/graph"
	"github.com/altrace-ai/rashomon/internal/steer/render/slot"
)

// Abstention by evidence (PLAN W-M1.38): a line is stated only as far as
// the engine's own record on lines like it allows. A unit line of a basis,
// or a role line of a kind under a unit of a basis, is stated when that
// cell's delivered precision is at least StatedFloor, a candidate from
// CandidateFloor, and withheld below it: the line is not delivered, and
// the unit line names the kinds withheld.
const (
	StatedFloor    = 0.8
	CandidateFloor = 0.5
)

// The bands: the two a line is delivered in are the slot's.
const (
	BandStated    = slot.BandStated
	BandCandidate = slot.BandCandidate
	BandWithheld  = "withheld"
)

// tally is the lines of a cell judged right, of those judged.
type tally struct{ right, judged int }

// band is the band a tally's precision falls in; a cell with nothing
// judged states nothing.
func (t tally) band() string {
	if t.judged == 0 {
		return BandWithheld
	}
	switch p := float64(t.right) / float64(t.judged); {
	case p >= StatedFloor:
		return BandStated
	case p >= CandidateFloor:
		return BandCandidate
	}
	return BandWithheld
}

// calibration is delivered precision by line kind and unit basis, read at
// engine 55fcef02 (the engine of 28ca31b9) over the kept lines of every row
// of classes.tsv and classes2.tsv (320 rows; plain tree, Options{IDF:
// true}), with the kinds and their right rules registered before the
// reading ran. A unit line's cell is its own basis (a record claim's, the
// basis it rests on: Roles.cell); a role line's is its
// kind under the basis of the unit line it hangs off, the granularity PLAN
// W-M1.38 rules after the reading showed a kind's pooled precision mixes
// lines under right units with lines under wrong ones (target 36 of 37
// under a named unit, 94 of 195 pooled). BasisNone is the brief with no
// unit claim whose lines the judge reads by the first line's unit (W-M1.38's
// "no roles unit"): the same reading's fallback row, 7 of the 55 such briefs.
var calibration = [...]struct {
	kind, basis string
	tally
}{
	{RoleUnit, BasisNamed, tally{71, 75}},
	{RoleUnit, BasisUnitName, tally{57, 81}},
	{RoleUnit, BasisCoverage, tally{56, 105}},
	{RoleUnit, BasisNone, tally{7, 55}},
	{RoleTarget, BasisNamed, tally{36, 37}},
	{RoleTarget, BasisUnitName, tally{21, 64}},
	{RoleTarget, BasisCoverage, tally{37, 94}},
	{RoleReuse, BasisNamed, tally{0, 6}},
	{RoleReuse, BasisUnitName, tally{1, 8}},
	{RoleReuse, BasisCoverage, tally{2, 17}},
	{RoleConsumer, BasisNamed, tally{69, 73}},
	{RoleConsumer, BasisUnitName, tally{62, 76}},
	{RoleConsumer, BasisCoverage, tally{60, 103}},
	{RoleKnowledge, BasisNamed, tally{105, 111}},
	{RoleKnowledge, BasisUnitName, tally{57, 92}},
	{RoleKnowledge, BasisCoverage, tally{75, 156}},
}

// bandFunc is the band of a cell: a line of kind under a unit claimed on
// basis.
type bandFunc func(kind, basis string) string

// calibrated is calibration's band for a cell; a cell it lacks states
// nothing.
func calibrated(kind, basis string) string {
	return calibrationOf(kind, basis).band()
}

// calibrationOf is calibration's tally for a cell, the zero tally for a cell
// it lacks. The table is an array the linker lays out and is read by a walk
// of its 16 cells: as a map it was built at every start of the binary, about
// 1.9 KB of init heap, for a brief that reads it a few times (RES-2).
func calibrationOf(kind, basis string) tally {
	for i := range calibration {
		if c := &calibration[i]; c.kind == kind && c.basis == basis {
			return c.tally
		}
	}
	return tally{}
}

// lower is the less certain of two bands.
func lower(a, b string) string {
	rank := map[string]int{BandWithheld: 0, BandCandidate: 1, BandStated: 2}
	if rank[a] < rank[b] {
		return a
	}
	return b
}

// withhold bands the merged lines and takes out the withheld ones. The
// unit line's band is its basis's cell; a role line's is its kind's cell
// under the unit's basis, capped at the unit line's band, since a role
// line is right only when its unit is. A line taken out leaves its slot
// empty, so no related line moves up into it; the unit line names the
// kinds taken out (Unknown), and a line found through a file taken out is
// anchored to the unit instead, so a record names the unit where it
// applies within it and that file only where the record itself applies to
// it first (knowledgeFact). A decision on a line taken out says so; the
// rest are renumbered to the lines kept. A unit withheld, by its cell or
// because the request names no unit (Roles.Unnamed, the unit rule), takes
// every role line with it and leaves the related lines; a not-known line
// takes the unit line's slot and names the unit and the kinds taken out,
// so no related line is read as the unit's. A brief with no unit claim
// whose cell (BasisNone) is withheld opens with the not-known line too,
// which takes the first slot and cuts the last line to the budget. A
// record claim's unit line names no knowledge kind its records cover
// (Roles.unitUnknown); the not-known line names every kind.
//
// An index of one unit gets no not-known line (Roles.OneUnit): the unit to
// change is the only one there is, so the line would spend the model's
// tokens to say what is not in doubt, and no related line can be read as
// another unit's. The lines withheld are still withheld, and the decisions
// still say why.
func withhold(lines []Line, decisions []Decision, r Roles, band bandFunc) ([]Line, []Decision) {
	unit := band(RoleUnit, r.cell())
	if r.Unnamed {
		unit = BandWithheld
	}
	kept := make([]Line, 0, len(lines)+1)
	opens := !r.Found() && unit == BandWithheld && len(lines) > 0 && !r.OneUnit
	if opens {
		kept = append(kept, Line{Role: RoleNotKnown})
	}
	at := make([]int, len(lines)+1)
	why := make([]string, len(lines)+1)
	gone := map[graph.ID]bool{}
	var unknown []string
	var knows []graph.ID
	for i, l := range lines {
		switch l.Role {
		case "":
		case RoleUnit:
			l.Band = unit
		default:
			l.Band = lower(band(l.Role, r.cell()), unit)
		}
		if l.Band == BandWithheld {
			gone[l.Key] = true
			why[i+1] = "withheld: role " + l.Role
			if l.Role == RoleKnowledge {
				knows = append(knows, l.Key)
			}
			switch {
			case l.Role == RoleUnit:
				if r.Unnamed {
					why[i+1] += ": the request names no unit"
				}
				if !r.OneUnit {
					kept = append(kept, Line{Role: RoleNotKnown})
				}
			case !slices.Contains(unknown, l.Role):
				unknown = append(unknown, l.Role)
			}
			continue
		}
		kept = append(kept, l)
		at[i+1] = len(kept)
	}
	if opens {
		for i, n := range at {
			if n > MaxLines {
				at[i], why[i] = 0, "cut: budget (not-known line)"
			}
		}
		kept = kept[:min(len(kept), MaxLines)]
	}
	anchor := r.Unit
	if gone[r.Unit] {
		anchor = ""
	}
	for i := range kept {
		switch kept[i].Role {
		case RoleUnit:
			kept[i].Unknown = r.unitUnknown(unknown, knows)
		case RoleNotKnown:
			kept[i].Unknown = append([]string{slot.UnknownUnit}, unknown...)
		}
		if kept[i].Anchor != "" && gone[kept[i].Anchor] {
			kept[i].Anchor = anchor
		}
	}
	for i, d := range decisions {
		switch {
		case d.Line <= 0 || d.Line >= len(at):
		case why[d.Line] != "":
			decisions[i] = Decision{ID: d.ID, Why: why[d.Line]}
		default:
			decisions[i].Line = at[d.Line]
		}
	}
	return kept, decisions
}
