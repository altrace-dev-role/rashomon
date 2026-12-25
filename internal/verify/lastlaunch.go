package verify

import "github.com/altrace-dev-role/rashomon/internal/store"

// lastLaunch is the call number of the last wrapper's call (a shell or a
// script, unreadCandidate) that landed at or before at and after the last
// relevant write of writes, an opaque call's own aside (it is the launch
// looked for, never an edit); 0 for none (StopView.Launched). What its output
// said is not asked: with no gate to count it, a run read in it and one not
// read leave the turn with the same row. Cost: one pass over the record's
// calls, on the no-gate row alone. picked is pickExecutions(run).
func lastLaunch(run *store.Run, picked map[string]*store.Execution, writes []write, at int64) int64 {
	var edited int64
	for i := range writes {
		if w := &writes[i]; w.Seq <= at && Relevant(w.Class) && (w.Path != nil || w.decl == nil || !opaque(w.decl)) {
			edited = max(edited, w.Seq)
		}
	}
	var last int64
	cands := lineRuns(run, picked)
	for i := range cands {
		c := &cands[i]
		if s, _ := landed(c.gateRun); s <= at && c.Seq > edited && unreadCandidate(c) {
			last = max(last, c.Seq)
		}
	}
	return last
}
