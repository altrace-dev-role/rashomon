package lang

import "testing"

// tracer is a fake resolver that is an InterruptTracer stating p.
type tracer struct {
	fake
	p string
}

func (t tracer) InterruptTraceParser() string { return t.p }

// TestInterruptTracer_TheRegistryAnswersByTheWordAResolverStates: the
// registry says a parser word traces an interrupt where a registered
// resolver is an InterruptTracer that states it, wherever in the order that
// resolver is, and for no other word, the empty one included even where a
// tracer states it. A resolver that is no InterruptTracer states none. Break:
// answer true for any registered tracer whatever the word (the rows of a word
// no tracer states), or let the empty word match a tracer that states ""
// (the last row).
func TestInterruptTracer_TheRegistryAnswersByTheWordAResolverStates(t *testing.T) {
	plain := fake{l: "a", ext: ".a"}
	one := tracer{fake{l: "go", ext: ".go"}, "go"}
	two := tracer{fake{l: "py", ext: ".py"}, "pytest"}
	empty := tracer{fake{l: "x", ext: ".x"}, ""}
	for _, c := range []struct {
		name   string
		rs     []Resolver
		parser string
		want   bool
	}{
		{"no resolver", nil, "go", false},
		{"a resolver that is no tracer", []Resolver{plain}, "go", false},
		{"a tracer and its word", []Resolver{one}, "go", true},
		{"a tracer after a plain resolver", []Resolver{plain, one}, "go", true},
		{"the second tracer's word", []Resolver{one, two}, "pytest", true},
		{"a word no tracer states", []Resolver{one, two}, "cargo", false},
		{"a prefix of a stated word", []Resolver{one, two}, "pyt", false},
		{"a word that extends a stated one", []Resolver{one}, "gofmt", false},
		{"the empty word", []Resolver{one, two}, "", false},
		{"the empty word and a tracer that states it", []Resolver{empty}, "", false},
	} {
		var g Registry
		for _, r := range c.rs {
			g.Register(r)
		}
		if got := g.TracesInterrupt(c.parser); got != c.want {
			t.Errorf("%s: TracesInterrupt(%q) = %v, want %v", c.name, c.parser, got, c.want)
		}
	}
}

// TestInterruptTracer_TheAnswerAllocatesNothing: the hook asks per interrupted
// call under a Stop's allocation budget, so the walk of the entries and the
// type assertion allocate nothing. Break: build a list of the tracers' words
// to search.
func TestInterruptTracer_TheAnswerAllocatesNothing(t *testing.T) {
	var g Registry
	g.Register(fake{l: "a", ext: ".a"})
	g.Register(tracer{fake{l: "go", ext: ".go"}, "go"})
	if n := testing.AllocsPerRun(100, func() { _ = g.TracesInterrupt("go") }); n != 0 {
		t.Fatalf("TracesInterrupt allocates %v times; want 0", n)
	}
}
