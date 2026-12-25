package codex

import (
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// TestW9_AHunkLineWithNoMarkIsWhole: a line of a hunk that opens with none of
// the three marks is a line kept, whole on both sides; one that has its mark
// loses that alone. Break: take the first byte off every line, and "é" is half
// a letter.
func TestW9_AHunkLineWithNoMarkIsWhole(t *testing.T) {
	_, changes := patched("*** Update File: a\n@@\né\n\tx\n\n +y\n-é\n+é\n")
	want := []trace.Change{{Path: "a", Old: "é\n\tx\n\n+y\né\n", New: "é\n\tx\n\n+y\né\n"}}
	if !reflect.DeepEqual(changes, want) {
		t.Errorf("changes %q, want %q", changes, want)
	}
}

// TestCRIT2_APatchIsReadInItsOwnSize: each hunk is a change of its own with
// its two sides whole, and one hunk of 20,000 lines costs a few times its
// size to read. Break: grow a side by +=, and it costs gigabytes; keep a
// side from one hunk to the next, and the second change holds the first.
func TestCRIT2_APatchIsReadInItsOwnSize(t *testing.T) {
	paths, changes := patched("*** Begin Patch\n*** Update File: a\n@@\n x\n-y\n+z\n@@\n-1\n+2\n*** Add File: b\n+n\n*** Delete File: c\n*** End Patch\n")
	want := []trace.Change{{Path: "a", Old: "x\ny\n", New: "x\nz\n"}, {Path: "a", Old: "1\n", New: "2\n"}, {Path: "b", New: "n\n"}}
	if !reflect.DeepEqual(changes, want) || !reflect.DeepEqual(paths, []string{"a", "b", "c"}) {
		t.Errorf("paths %q, changes %+v; want %+v", paths, changes, want)
	}
	big := "*** Update File: a\n@@\n" + strings.Repeat(" "+strings.Repeat("x", 48)+"\n", 20_000)
	var was, is runtime.MemStats
	runtime.ReadMemStats(&was)
	_, changes = patched(big)
	runtime.ReadMemStats(&is)
	if len(changes) != 1 || len(changes[0].Old) != 20_000*49 || changes[0].New != changes[0].Old {
		t.Fatalf("%d changes from one hunk", len(changes))
	}
	if n := is.TotalAlloc - was.TotalAlloc; n > 32*uint64(len(big)) {
		t.Errorf("a patch of %d bytes allocated %d", len(big), n)
	}
}
