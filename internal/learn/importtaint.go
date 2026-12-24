package learn

// TaintImported marks as tainted, and as cleared by no person, each lesson
// the ledger holds whose id is not in had: the rows an Import just added,
// where had is the ids held before it. It returns how many it marked.
//
// It is for `rashomon learn import`, whose file is text written somewhere
// else, by a person or by a tool, with nothing here to say which: a row that
// does not call itself tainted is believed no more than one that does. Such
// a lesson is approved here like any other, and crosses a tier (Promote,
// BuildShareBundle) only once a person has read it whole and said so.
// Import itself is left as it is: the miner's rows carry their own taint
// (propose), and a team pack's rows are tainted there already.
//
// The caller saves.
func (l *Ledger) TaintImported(had map[string]bool) int {
	n := 0
	for i := range l.file.Lessons {
		if had[l.file.Lessons[i].ID] {
			continue
		}
		l.file.Lessons[i].Tainted = true
		l.file.Lessons[i].TaintScrubbed = false
		n++
	}
	return n
}
