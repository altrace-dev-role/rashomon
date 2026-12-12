package lang

// InterruptTracer is the optional half of a language whose test runner ends a
// run that a signal stopped with the same failing summary a failing run
// prints: InterruptTraceParser is the word that summary's read carries as its
// parser, the one gate_output names. A failing summary read from an
// interrupted call under that word may be the trace of the interruption and
// no failing run (interrupt_trace, row T88), so the hook reads it as not
// known. A resolver that states none has no summary read that way, and no
// language is named where the hook decides.
type InterruptTracer interface {
	InterruptTraceParser() string
}

// TracesInterrupt is whether a registered resolver is an InterruptTracer that
// states parser as its trace's parser word. The empty word is no resolver's.
// It allocates nothing.
func (g *Registry) TracesInterrupt(parser string) bool {
	if parser == "" {
		return false
	}
	for _, e := range g.es {
		if t, ok := e.r.(InterruptTracer); ok && t.InterruptTraceParser() == parser {
			return true
		}
	}
	return false
}
