package join

import (
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/recap"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// ClaimRow is the row id of a claim class.
func ClaimRow(class verify.ClaimClass) string { return "claim:" + string(class) }

// Claims is the classes of claim in the last message at the stop that the
// record does not back: a break at stop for each, once, in the order they were
// made. The claim is not the observation, since an agent's account of itself
// never is one: what is observed is the gates' state in the hook record, which
// went against it. A claim that is backed, one no gate answers and a loose one
// add nothing (recap.ClaimUnbacked), so a session whose last word the record
// bears out reads as it did. Each class's row is added: read Known after this,
// and call it before Told, which joins a record check to its class's row.
func (g *Graph) Claims(cs []verify.ClaimVerdict, stop int64) []gad.Observation {
	var out []gad.Observation
	for _, c := range cs {
		row := ClaimRow(c.Class)
		if !recap.ClaimUnbacked(c) || slices.ContainsFunc(out, func(o gad.Observation) bool { return o.Row == row }) {
			continue
		}
		g.Add(gad.Knowledge{ID: row, Kind: "claim", Tier: gad.Declared, Source: "claim check", Rev: g.rev})
		out = append(out, gad.Observation{Row: row, Kind: gad.ObsClaim, Verdict: gad.Broken, Seq: stop, Rev: g.rev,
			Subject: string(c.Class), Predicate: "claim_backed", By: gad.ByRecord, Reason: string(c.Verdict)})
	}
	return out
}
