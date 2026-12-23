package pylite

import (
	"strings"
	"testing"
)

// TestVD2a_NestedCallsCopyNothing (CRIT-2.4): a line of calls nested as far
// as a file may nest them allocates a small multiple of its bytes, not one
// copy of its inside for each call.
func TestVD2a_NestedCallsCopyNothing(t *testing.T) {
	const calls = maxBrackets - 1
	src := "def g():\n    " + strings.Repeat("f(", calls) + strings.Repeat("a ", 32768) + strings.Repeat(")", calls) + "\n"
	if f, err := scan(src); err != nil || len(f.calls) != calls {
		t.Fatalf("%d calls, %v; want %d", len(f.calls), err, calls)
	}
	r := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			if _, err := scan(src); err != nil {
				b.Fatal(err)
			}
		}
	})
	if got := r.AllocedBytesPerOp(); got > int64(16*len(src)) {
		t.Errorf("reading %d bytes of nested calls allocates %d", len(src), got)
	}
}
