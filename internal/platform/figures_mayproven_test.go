package platform

import (
	"context"
	"testing"
)

// provenMayCallRows is a small module with one fact no pgraph log holds and
// the tier axis rules: Maybe may call Probe, stated with the PROVEN tier.
// The ruled reading is that the tier, not the predicate, decides what a fact
// is proof of, and the predicate decides which edge it is: a may-call fact is
// a possible call whatever its tier, so Probe has no PROVEN caller and one
// that counts inclusive.
const provenMayCallRows = `
pkg:shape declares func:shape.Probe PROVEN
func:app.Maybe may-call func:shape.Probe PROVEN
`

// TestPL7_AProvenMayCallCountsInclusiveAndNotProven (PL7 render pair, the
// 5b row): a may-call fact stated with the PROVEN tier is a possible call, so
// Probe's fan-in reads 0 PROVEN and 1 inclusive. Counting it as a PROVEN
// call reads 1 and 1; counting it in neither reads 0 and 0. Break: sort a
// fact by its tier alone, or drop a may-call fact of a tier that is not
// ALGORITHMIC, and this fails.
func TestPL7_AProvenMayCallCountsInclusiveAndNotProven(t *testing.T) {
	root := dispatchSynced(t, provenMayCallRows)
	entry := figuresFor(t, Figures(context.Background(), root, []string{"Probe"}, DefaultBound), "Probe")
	wantFigure(t, "Probe: fan-in", entry.FanIn, readFigure(0, 1))
}
