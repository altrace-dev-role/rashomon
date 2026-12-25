package verify

import "github.com/altrace-dev-role/rashomon/internal/store"

// lookups are the maps over the run that one evaluation asks more than once,
// each built at its first ask and kept in the classification it is asked of.
// None is built where nothing asks, so a small record pays for no more than it
// did.
type lookups struct {
	picked   map[string]*store.Execution // picks
	owners   map[int64]int64             // callOwners, at ownersAt
	ownersAt int64
}

// picks is pickExecutions(run): evaluate's own where the record was complete.
func (c *lookups) picks(run *store.Run) map[string]*store.Execution {
	if c.picked == nil {
		c.picked = pickExecutions(run)
	}
	return c.picked
}

// callOwners is the call, by its declaration's seq, of each execution at or
// before at: what withCalls returns over the seqs of every declaration, with no
// window built to say so. No reader writes to it.
func (c *lookups) callOwners(run *store.Run, at int64) map[int64]int64 {
	if c.owners == nil || c.ownersAt != at {
		c.owners, c.ownersAt = ownersOf(run, at), at
	}
	return c.owners
}

// ownersOf is callOwners' answer, made. Of two declarations with one id the
// later is the call, as in withCalls.
func ownersOf(run *store.Run, at int64) map[int64]int64 {
	calls := make(map[string]int64, len(run.Declarations))
	for i := range run.Declarations {
		if d := &run.Declarations[i]; d.ToolUseID != "" {
			calls[d.ToolUseID] = d.Seq
		}
	}
	owners := map[int64]int64{}
	for i := range run.Executions {
		x := &run.Executions[i]
		if x.Seq == nil || *x.Seq > at {
			continue
		}
		if s, ok := calls[x.ToolUseID]; ok {
			owners[*x.Seq] = s
		}
	}
	return owners
}

// callSpan is the calls a count was read over: the seqs in its window, those of
// the calls' executions among them, and the call of each of those (withCalls).
// The owed gates read the span the count was read over.
type callSpan struct {
	window map[int64]bool
	owner  map[int64]int64
}

// spanOf is window with its calls' executions at or before at added.
func spanOf(run *store.Run, window map[int64]bool, at int64) callSpan {
	return callSpan{window: window, owner: withCalls(run, window, at)}
}
