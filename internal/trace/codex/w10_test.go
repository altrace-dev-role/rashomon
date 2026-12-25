package codex

import (
	"runtime"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// TestW10_AnArgumentListIsReadToABound (W10 M13): the arguments of a command
// are read one at a time and no more than trace.MaxList of them, so a line of a
// megabyte of empty ones costs a few times its size. A list of ordinary length
// reads as it did. Break: decode the list whole.
func TestW10_AnArgumentListIsReadToABound(t *testing.T) {
	for raw, want := range map[string]string{
		`["bash","-lc","make test"]`: "make test", `["git","commit","-m","it's one"]`: `git commit -m 'it'\''s one'`,
		`"make"`: "make", `[]`: "", `7`: "", `null`: "", `["a",""]`: "a ''",
	} {
		if got := commandLine([]byte(raw)); got != want {
			t.Errorf("commandLine(%s) = %q, want %q", raw, got, want)
		}
	}
	raw := []byte(`["tool"` + strings.Repeat(`,"x"`, 1_000_000) + `]`)
	var was, is runtime.MemStats
	runtime.ReadMemStats(&was)
	got := commandLine(raw)
	runtime.ReadMemStats(&is)
	if want := "tool" + strings.Repeat(" x", trace.MaxList-1); got != want {
		t.Errorf("%d bytes of a command, want the first %d arguments", len(got), trace.MaxList)
	}
	if n := is.TotalAlloc - was.TotalAlloc; n > 4*uint64(len(raw)) {
		t.Errorf("a list of %d bytes allocated %d", len(raw), n)
	}
}
