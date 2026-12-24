package store

import "errors"

// ErrUnknownKind is AppendRecord's refusal of a record whose kind, at its
// version, AcceptsKind does not accept: a writer never puts on the record a
// line its own reader would count as unreadable.
var ErrUnknownKind = errors.New("store: record kind is not accepted at its version")

// SeqRecord is a record a package above the store builds and the store
// orders: it names its own kind and version, and takes the seq the store
// allocates under the run's lock. The interface lives here and its
// implementations in their callers (verify.Checkpoint), so the store imports
// none of them.
type SeqRecord interface {
	Kind() (string, int)
	SetSeq(*int64)
}

// AppendRecord appends rec to the session's records.ndjson as an ordered
// record: the seq is allocated and set inside the critical section, and
// fitLine's caps and the degraded rule apply to it as to every record. A kind
// AcceptsKind refuses is ErrUnknownKind, and nothing is written. A lock
// timeout is ErrLockTimeout and spills nothing: a spilled copy without a seq
// would place nothing. Every record written here is derivable from the
// records before it, so losing one loses no fact, except a spec_event's
// rule_hit, the call's verdict at the post, which the record at v4 cannot
// derive, an after_hit, the same for an order rule's After call, and a
// then_check, the same for its Then. Losing one of those still fails safe
// where a line shows it: the Stop reads a forbid_command rule undecided,
// never clear (card SPEC-RULES-STOP1), an order rule's Then reads undecided
// where the After's line is recorded (v5), and a call with no then_check
// reads as one that may run the Then, so the rule is never met past it.
// Where lines are withheld (v4) a lost after_hit leaves the Then with none to
// qualify it, a violation the rule's nudge or flag names; no block rests on it.
// An outcome_join is a background command's end, which no other record
// holds: losing one leaves the run as launched, moved to the background, as
// before its writer (card BG-OUTCOME phase 1). An instructions record is a
// load no other record holds: losing one can leave a load unseen, which
// `learn efficacy` cannot tell from a file that was not loaded (PF-HD9).
func (s *Store) AppendRecord(sessionID string, rec SeqRecord) error {
	if kind, version := rec.Kind(); !AcceptsKind(kind, version) {
		return ErrUnknownKind
	}
	return s.appendOrdered(sessionID, func(seq int64) any {
		rec.SetSeq(&seq)
		return rec
	})
}
