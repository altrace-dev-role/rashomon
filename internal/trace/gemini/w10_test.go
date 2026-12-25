package gemini

import (
	"encoding/json"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// TestW10_OnlyTheArgumentsReadAreKept (W10 M13): a call with a great many
// arguments is held in none of them but those this package reads, and what is
// read is found wherever it stands among them. Break: decode them all into a
// map, or stop at a number of them.
func TestW10_OnlyTheArgumentsReadAreKept(t *testing.T) {
	const many = 200_000
	var b strings.Builder
	b.WriteString(`{"a":"\"x\""`)
	for i := range many {
		b.WriteString(`,"k` + strconv.Itoa(i) + `":"1"`)
	}
	encoded := b.String() + `,"CommandLine":"\"make\"","Cwd":"\"/w\""}`
	held := func(raw string) (in map[string]json.RawMessage, enc bool, kept uint64) {
		var was, is runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&was)
		in, enc, ok := named([]byte(raw))
		runtime.GC()
		runtime.ReadMemStats(&is)
		if !ok {
			t.Fatal("an object that does not read as one")
		}
		return in, enc, is.HeapAlloc - min(was.HeapAlloc, is.HeapAlloc)
	}
	if in, enc, kept := held(encoded); len(in) != 2 || !enc || kept > 1<<20 {
		t.Errorf("%d arguments kept in %d bytes, encoded %v; want 2 of %d", len(in), kept, enc, many)
	}
	c := trace.CallStep{Class: trace.ActExec, Input: json.RawMessage(encoded)}
	if Fill(&c); c.Command != "make" || Dir(c.Input) != "/w" {
		t.Errorf("the command is %q in %q", c.Command, Dir(c.Input))
	}
	// One that holds no JSON among them, and none is read as if it did.
	c.Input = json.RawMessage(strings.Replace(encoded, `"k7":"1"`, `"k7":"plain"`, 1))
	if Fill(&c); c.Command != `"make"` {
		t.Errorf("the command is %q, want it with its quotes", c.Command)
	}
	for _, raw := range []string{``, `null`, `[]`, `7`, `{"CommandLine":"ls"`, `{"CommandLine":`} {
		if got := arguments([]byte(raw))("CommandLine"); got != "" {
			t.Errorf("arguments(%s) names the command %q", raw, got)
		}
	}
	if got := arguments([]byte(`{"CommandLine":"a","CommandLine":"b"}`))("CommandLine"); got != "b" {
		t.Errorf("a name given twice reads as %q, want the last", got)
	}
}
