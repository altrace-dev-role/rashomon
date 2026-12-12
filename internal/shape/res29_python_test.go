package shape

import (
	"strings"
	"testing"
)

// TestRES29_APythonLineCostsNoMoreThanItsMisspelling: whether a call's line
// names python as its kept program (keptPython) is answered once, from the
// program search Derive has already made (listReading.python), and not by a
// lex of the line for each walk that asks: the masked status, the launch rule
// and the after_run of a line the parser refuses. BenchmarkDerive's
// bash_long_4k holds the word python (a script cat writes, python3 runs it at
// the end of the pipeline) and keeps cat, so the word is all that python costs
// it, and it cost two readings of the line: the row rose by 199,441 B/op, 2.011
// times the 99,184 B one reading of the line allocates. Past what the same
// line costs with the word misspelled, Derive may allocate at most one reading
// of it; each lex of its own puts it at one more.
func TestRES29_APythonLineCostsNoMoreThanItsMisspelling(t *testing.T) {
	line := benchLongCommand()
	if n := strings.Count(line, "python"); n != 1 {
		t.Fatalf("bash_long_4k holds python %d times, want once: the respelling below changes only one", n)
	}
	pythom := strings.Replace(line, "python", "pythom", 1)
	for _, c := range []string{line, pythom} {
		if s := Derive("Bash", benchBashInput(t, c), benchKey); s.Program == nil || *s.Program != "cat" {
			t.Fatalf("program %v, want cat: the line must hold python without keeping it", show(s.Program))
		}
	}
	reading := testing.AllocsPerRun(5, func() { tokenizeProgram(line) })
	if reading < 20 {
		t.Fatalf("one reading of the 4 KB line allocates %.0f times, want a line that costs something to lex", reading)
	}
	in, inMisspelled := benchBashInput(t, line), benchBashInput(t, pythom)
	with := testing.AllocsPerRun(5, func() { Derive("Bash", in, benchKey) })
	without := testing.AllocsPerRun(5, func() { Derive("Bash", inMisspelled, benchKey) })
	if gap := with - without; gap > reading {
		t.Errorf("Derive allocated %.0f times on the line holding python and %.0f on the same line spelled pythom: %.0f more, %.2f readings of the line (%.0f allocs each), want at most one",
			with, without, gap, gap/reading, reading)
	}
}
