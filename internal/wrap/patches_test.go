package wrap

import (
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// TestCRIT2_AStagedDiffIsReadInItsOwnSize: each hunk holds its own two
// sides, and one hunk of 20,000 lines costs a few times its size to read.
// Break: grow a side by +=, and it costs gigabytes; keep a side from one
// hunk to the next, or drop a file's last hunk, and a side differs.
func TestCRIT2_AStagedDiffIsReadInItsOwnSize(t *testing.T) {
	got, ok := patches("diff --git a/a b/a\n@@ -1 +1 @@\n-1\n+2\n@@ -9 +9 @@\n+3\ndiff --git a/b b/b\nBinary files a/b and b/b differ\ndiff --git a/c b/c\n@@ -1 +0,0 @@\n-4\n")
	want := []patch{{hunks: []hunk{{removed: "1\n", added: "2\n"}, {added: "3\n"}}}, {binary: true}, {hunks: []hunk{{removed: "4\n"}}}}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("patches: %+v, %v; want %+v", got, ok, want)
	}
	big := "diff --git a/a b/a\n@@ -0,0 +1,20000 @@\n" + strings.Repeat("+"+strings.Repeat("x", 48)+"\n", 20_000)
	var was, is runtime.MemStats
	runtime.ReadMemStats(&was)
	got, _ = patches(big)
	runtime.ReadMemStats(&is)
	if len(got) != 1 || len(got[0].hunks) != 1 || len(got[0].hunks[0].added) != 20_000*49 {
		t.Fatalf("%d files from one hunk", len(got))
	}
	if n := is.TotalAlloc - was.TotalAlloc; n > 32*uint64(len(big)) {
		t.Errorf("a diff of %d bytes allocated %d", len(big), n)
	}
}
