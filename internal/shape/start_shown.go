package shape

// StartShownApplies is the write condition of a declaration's start_shown
// (store.Declaration.StartShown; rulings 130 and 133): the hook recorded a
// runner kind for the line, any kind on RunnerKinds' list, with no list of
// kinds inside the condition. The hook asks it before it writes the key, and
// verify asks it before it reads the key's absence: an absent key says
// something only where this held when the hook wrote the record, since a key
// that is present where true says nothing by its absence on a line the hook
// never considered for it (a declared gate's line that no runner names).
func StartShownApplies(runnerKind *string) bool {
	return runnerKind != nil
}
