package verify

import (
	"slices"
	"strconv"
)

// ProducedRow is one row a producer outside this package derived from the
// graph (W-M3.3), which the Stop's caller converts and the ledger places
// without reading a graph: the consumers of a changed unit to verify as
// platform_impact, the tests covering it as proposed_check. Unit is the
// unit's global id, in UnitOf's form; Subject is what the row is about and
// Source its producer; Seqs are the record seqs it cites, ascending. Known
// false is a row its producer could not decide, a row unknown and never met
// (INV-2); Met, whether the session did what the row asks, and Open, whether
// it has not started to, are read only where Known, as ReqRow's Holds is. A
// known row that is neither is unmet.
type ProducedRow struct {
	Kind                  ObligationKind
	Unit, Source, Subject string
	Seqs                  []int64
	Met, Open, Known      bool
}

// ProducedFamily is the family a produced row's id digests: its source and
// unit, each with its length before it, then its subject, so no two rows that
// differ in one of the three share a family.
func ProducedFamily(p ProducedRow) string {
	return "prod:" + strconv.Itoa(len(p.Source)) + ":" + p.Source + ":" + strconv.Itoa(len(p.Unit)) + ":" + p.Unit + ":" + p.Subject
}

// ProposedCheckRow is the proposed_check row of a check source proposes for
// unit: subject seen red at redSeq, the write answering it at writeSeq and
// the check green at greenSeq, each 0 where the record holds none. It is met
// only in that order, red, then write, then green: a check never seen red
// proves nothing by passing (PF-PG7). It is open where it has not run at all,
// unmet otherwise, and unknown where known is false.
func ProposedCheckRow(unit, source, subject string, redSeq, writeSeq, greenSeq int64, known bool) ProducedRow {
	p := ProducedRow{Kind: ProposedCheck, Unit: unit, Source: source, Subject: subject, Known: known}
	for _, s := range []int64{redSeq, writeSeq, greenSeq} {
		if s > 0 {
			p.Seqs = append(p.Seqs, s)
		}
	}
	slices.Sort(p.Seqs)
	p.Met = redSeq > 0 && writeSeq > redSeq && greenSeq > writeSeq
	p.Open = redSeq == 0 && greenSeq == 0
	return p
}

// producedObligations is one row per produced row of the two kinds a producer
// emits, proposed_check and platform_impact, in scope and in rows' order. Two
// rows with one id are one, the first. A row its producer could not decide,
// and every row over a record not Complete, is unknown (INV-2).
func producedObligations(scope string, snap *Snapshot, rows []ProducedRow) []Obligation {
	var out []Obligation
	seen := make(map[string]bool, len(rows))
	for _, p := range rows {
		if p.Kind != ProposedCheck && p.Kind != PlatformImpact {
			continue
		}
		id := ObligationID(scope, p.Kind, ProducedFamily(p))
		if seen[id] {
			continue
		}
		seen[id] = true
		state := ObligationUnmet
		switch {
		case snap.Recording != Complete || !p.Known:
			state = ObligationUnknown
		case p.Met:
			state = ObligationMet
		case p.Open:
			state = ObligationOpen
		}
		ev := append([]int64{}, p.Seqs...)
		slices.Sort(ev)
		out = append(out, Obligation{ID: id, Scope: scope, Kind: p.Kind, Source: p.Source, State: state, Evidence: ev, Unit: p.Unit})
	}
	return out
}
