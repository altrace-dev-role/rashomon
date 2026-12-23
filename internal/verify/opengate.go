package verify

import "slices"

// OpenGate is the required gate v's point stands worst on: one whose last run
// failed, then one with a covered write after its last pass, then one never
// run since a write. name is the word the agent is told it by (gateName), id
// its own id and seqs the record seqs it stands on, ascending. A stale or
// absent gate with no covered write is passed over: "after the last edit"
// would name an edit the record does not hold. false where every required gate
// is green or unread, and on an incomplete record, whose gates are not judged.
func (v *StopView) OpenGate() (name, id string, seqs []int64, ok bool) {
	if v.Snap.Recording != Complete {
		return "", "", nil, false
	}
	for _, state := range [...]State{Red, Stale, Absent} {
		for i := range v.Snap.Gates {
			g := &v.Snap.Gates[i]
			if !g.Required || g.State != state || state != Red && g.LastWrite == nil {
				continue
			}
			if name = v.gateName(g); name == "" {
				continue
			}
			if g.LastRun != nil {
				seqs = append(seqs, g.LastRun.Seq)
			}
			if g.LastWrite != nil {
				seqs = append(seqs, g.LastWrite.Seq)
			}
			slices.Sort(seqs)
			return name, g.Gate, slices.Compact(seqs), true
		}
	}
	return "", "", nil, false
}
