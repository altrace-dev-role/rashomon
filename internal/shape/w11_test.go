package shape

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// cLines is a line of n -c lines, no two alike, each of so many words: an echo
// of them, and then the write of a file of its own number.
func cLines(n, words int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "bash -c 'echo%s > out/%d.txt'; ", strings.Repeat(" a", words), i)
	}
	return b.String()
}

// TestW11M1_LinesPastTheirBoundTogetherAreSaid: the lines a shell's -c runs
// have one line's bound between them, and a call whose lines go on past it says
// it was cut, as a call whose own line does. Break: give each line its own
// bound, or leave the set's cut out of the call's.
func TestW11M1_LinesPastTheirBoundTogetherAreSaid(t *testing.T) {
	for _, c := range []struct {
		name  string
		lines int
		cut   bool
	}{
		{"within the bound", 6, false},
		{"past it", 7, true},
	} {
		if _, cut, _ := DeriveWithDirs("Bash", bashInput(t, cLines(c.lines, 10_000)), benchKey); cut != c.cut {
			t.Errorf("%s, %d lines of 10,000 words: cut %v, want %v", c.name, c.lines, cut, c.cut)
		}
	}
	// One line met many times is charged once.
	same := strings.Repeat("bash -c 'echo"+strings.Repeat(" a", 10_000)+"'; ", 30)
	if _, cut, _ := DeriveWithDirs("Bash", bashInput(t, same), benchKey); cut {
		t.Error("one line thirty times over: cut, want it charged once")
	}
}

// TestW11M1_TheAfterRunCountsTheTargetsTheLineNames: an after_run's Paths
// counts the last entries of WrittenPaths' list, so the two have to end at the
// same -c line where the lines are past their bound together. Seven lines of
// 10,000 words stand past the run, and six are read whole: the six files they
// write are on the list and in the count. The reading of each is found by its
// place on the line, whichever the walk asks for first. Break: charge a line
// where a walk first asks for it, and the launch rule, which reads the text of
// a -c line the shell expands and the target walk does not, takes a line's
// worth of the bound the other has.
func TestW11M1_TheAfterRunCountsTheTargetsTheLineNames(t *testing.T) {
	expanded := `bash -c "echo $X` + strings.Repeat(" b", 10_000) + `"; `
	for _, c := range []struct {
		name, line string
		paths      int
	}{
		{"six lines are read", "./t.sh; " + cLines(7, 10_000), 6},
		{"an expanded line is charged too", "./t.sh; " + expanded + cLines(7, 10_000), 5},
		{"an expanded line past the bound", "./t.sh; " + cLines(7, 10_000) + expanded, 6},
	} {
		in := bashInput(t, c.line)
		s := Derive("Bash", in, benchKey)
		paths, complete := WrittenPaths("Bash", in)
		if complete {
			t.Errorf("%s: the list is said to be complete, and a line was not read", c.name)
		}
		var want []string
		for i := range c.paths {
			want = append(want, fmt.Sprintf("out/%d.txt", i))
		}
		if !slices.Equal(paths, want) {
			t.Errorf("%s: written paths %v, want %v", c.name, paths, want)
		}
		if s.AfterRun == nil || s.AfterRun.Paths != len(paths) || !s.AfterRun.Unnamed && !s.AfterRun.Unread {
			t.Errorf("%s: after_run %+v, want %d paths and that something is not named", c.name, s.AfterRun, len(paths))
		}
	}
}

// TestW11M1_ABodyInACLineIsReadOnce: a -c line whose here-document's body
// cannot be placed is read again as the program search reads it, up to that
// body (toFirstBody), and that reading is held to the bound the lines share as
// the first one is. Forty lines of 60,000 words each in such a body name what
// the first writes, and cost the readings of two lines and not of forty.
// Break: read the body's line with tokenizeProgram on its own.
func TestW11M1_ABodyInACLineIsReadOnce(t *testing.T) {
	var b strings.Builder
	for i := range 40 {
		fmt.Fprintf(&b, "bash -c \"cat > out/%d.txt <<E\n%s\n\"; ", i, strings.Repeat("a ", 60_000))
	}
	in := bashInput(t, b.String())
	var paths []string
	alloc := allocated(func() { paths, _ = WrittenPaths("Bash", in) })
	if len(paths) == 0 || paths[0] != "out/0.txt" {
		t.Errorf("written paths %v, want out/0.txt first", paths)
	}
	if const40 := uint64(60 << 20); alloc > const40 {
		t.Errorf("allocated %d MiB, want at most %d", alloc>>20, const40>>20)
	}
}

// TestW11M1_ALineIsWalkedOnceForItsLaunch: a -c line that stands behind many
// commands is parsed for a launch and for a runner once, and its answer kept,
// not once for each command and each walk. One line of 5,000 stages, forty
// times over, costs less than three of it. Break: drop the kept answer of
// launchesIn or of namesRunner.
func TestW11M1_ALineIsWalkedOnceForItsLaunch(t *testing.T) {
	line := "bash -c '" + strings.Repeat("echo sh; ", 5_000) + "'; "
	cost := func(n int) uint64 {
		r := &listReading{cmd: strings.Repeat(line, n)}
		return allocated(func() {
			if launches(r) {
				t.Error("a line of echoes launches")
			}
		})
	}
	one, forty := cost(1), cost(40)
	t.Logf("once %d KiB, forty times %d KiB", one>>10, forty>>10)
	if forty > 3*one {
		t.Errorf("forty times over: %d KiB, want at most three times the %d KiB of once", forty>>10, one>>10)
	}
}

// TestW11M2_CompoundsNestToTheirBound: a line parses with maxCompound compound
// commands around a command and not with one more, of each kind the parser calls
// itself for. The count is of what is around a command, not of what came before
// it, so a line of many side by side is read. Break: count without giving back,
// or drop the bound.
func TestW11M2_CompoundsNestToTheirBound(t *testing.T) {
	parses := func(line string) bool {
		toks, err := tokenizeList(line)
		if err != nil {
			t.Fatalf("%.40q: %v", line, err)
		}
		p := &lineParser{toks: toks, groups: map[string]int{}, assigned: map[string]bool{}}
		_, ok := p.parseLine()
		return ok
	}
	for _, c := range []struct{ name, open, shut string }{
		{"subshells", "( ", " )"},
		{"groups", "{ ", "; }"},
		{"ifs", "if a; then ", "; fi"},
		{"conditions", "if ", "; then a; fi"},
		{"loops", "while a; do ", "; done"},
		{"fors", "for f in a; do ", "; done"},
	} {
		nest := func(n int) string { return strings.Repeat(c.open, n) + "ls" + strings.Repeat(c.shut, n) }
		if !parses(nest(maxCompound)) {
			t.Errorf("%s: %d deep is not read, want it read", c.name, maxCompound)
		}
		if parses(nest(maxCompound + 1)) {
			t.Errorf("%s: %d deep is read, want it refused", c.name, maxCompound+1)
		}
		if !parses(strings.Repeat(nest(1)+"; ", 3*maxCompound) + "ls") {
			t.Errorf("%s: %d side by side are not read, want them read", c.name, 3*maxCompound)
		}
	}
}

// TestW11L5_ALineIsReadAtItsOwnDepth: the launch rule reads a shell's -c line
// two levels down and no further, and so do the walks that look for the run or
// the launch a line has, whatever line they start from. Read as if from the
// call's own line, a -c line's walk took a shell three levels down for the run,
// which the launch rule had not found, and called what stood after it an edit
// past a run. Break: pass 0 for the depth in runStage or in launchStage.
// quietTail's changes no answer: its parser refuses a line with a -c on it.
func TestW11L5_ALineIsReadAtItsOwnDepth(t *testing.T) {
	quoted := func(line string) string { return "'" + strings.ReplaceAll(line, "'", `'\''`) + "'" }
	deep := "bash -c " + quoted("./t.sh")
	r := &listReading{cmd: deep + "; ls"}
	toks, err := r.tokens()
	if err != nil {
		t.Fatal(err)
	}
	for depth := range maxLaunchDepth + 1 {
		reads := depth < maxLaunchDepth
		if _, _, ok := runStage(r, toks, false, depth); ok != reads {
			t.Errorf("runStage at depth %d: found a run %v, want %v", depth, ok, reads)
		}
		if _, _, ok := launchStage(r, toks, false, depth); ok != reads {
			t.Errorf("launchStage at depth %d: found a launch %v, want %v", depth, ok, reads)
		}
	}
}
