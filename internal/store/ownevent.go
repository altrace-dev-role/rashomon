package store

import "errors"

// errNotThisRuns is a reader's refusal of an event record that is not one
// AppendRecord wrote to this run: the line counts as Skipped, as a line
// whose pair changed does (errPairChanged).
var errNotThisRuns = errors.New("store: the record is not this run's")

// ownEvent checks the header of an event record a Stop's judge reads for
// facts about the run's calls (after_hit, then_check, unitbrief_miss,
// outcome_join) against the run it was read in (STORE-5). AppendRecord is
// their one writer: it files a record under its own session's directory and
// sets its seq inside the run's lock. So a record with no seq, or whose
// session id names another run directory, is not one this store wrote here,
// and is refused, so nothing a judge concludes rests on it. A Run read from
// no directory (Dir "") has no session to compare.
func ownEvent(run *Run, h *EventHeader) error {
	if h.Seq == nil || run.Dir != "" && segment(h.SessionID) != run.Dir {
		return errNotThisRuns
	}
	return nil
}
