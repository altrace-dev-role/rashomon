package gopg

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
)

// TestInterruptTrace_GoStatesTheWordOfItsTestRow: the Go resolver is the
// lang.InterruptTracer whose word is "go", the parser of the go test row's
// read, and a registry holding it answers true for that word and for no other.
// The hook asks the registry and names no runner, so this is the one place
// the word is written. Break: state another word, or drop the method (the
// assertion fails to compile).
func TestInterruptTrace_GoStatesTheWordOfItsTestRow(t *testing.T) {
	var r lang.Resolver = Resolver{}
	tr, ok := r.(lang.InterruptTracer)
	if !ok {
		t.Fatal("the Go resolver is no lang.InterruptTracer")
	}
	if got := tr.InterruptTraceParser(); got != "go" {
		t.Errorf("InterruptTraceParser = %q, want %q", got, "go")
	}
	var g lang.Registry
	g.Register(r)
	for word, want := range map[string]bool{"go": true, "gofmt": false, "pytest": false, "": false} {
		if got := g.TracesInterrupt(word); got != want {
			t.Errorf("TracesInterrupt(%q) = %v, want %v", word, got, want)
		}
	}
}
