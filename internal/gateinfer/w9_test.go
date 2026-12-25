package gateinfer

import (
	"path"
	"slices"
	"strings"
	"testing"
	"time"
)

// readCI reads src as fromCI reads a workflow, cut saying the bound cut it
// short, and false where a line is over MaxLine.
func readCI(src string, cut bool) (*runLines, bool) {
	r := &runLines{}
	for more := true; more && src != ""; {
		var line string
		line, src, _ = strings.Cut(src, "\n")
		if len(line) >= MaxLine {
			return r, false
		}
		more = r.line(line)
	}
	r.end(cut)
	return r, true
}

// dirBytes is what the directories of the commands r holds take.
func dirBytes(r *runLines) (n int) {
	for _, f := range slices.Concat(r.out, r.late) {
		n += len(f.dir)
	}
	return n
}

// TestW9_AStepsDirectoryIsHeldOnce: a file's first command alone is named, so
// it alone is joined to its step's directory, however many commands the step
// holds, and the rest are counted. Each held a copy: a long directory over
// thousands of commands took more than a gigabyte from a file of 256 KiB, in
// the Stop hook. Break: join every command's directory.
func TestW9_AStepsDirectoryIsHeldOnce(t *testing.T) {
	dir := strings.Repeat("d/", maxDir/2-1) + "d"
	run := "      - run: |\n" + strings.Repeat("          tox\n", 5000) + strings.Repeat("          pytest\n", 5000)
	for name, src := range map[string]string{
		"after the runs":  ciSteps + run + "        working-directory: " + dir + "\n",
		"before the runs": ciSteps + "      - working-directory: " + dir + "\n        run: |\n" + strings.SplitN(run, "\n", 2)[1],
	} {
		r, _ := readCI(src, false)
		if len(r.out) != 5000 || len(r.late) != 5000 || r.out[0].dir != dir || r.late[0].dir != dir {
			t.Fatalf("%s: %d commands and %d late, want 5000 of each under the step's directory", name, len(r.out), len(r.late))
		}
		if n := dirBytes(r); n > 2*maxDir {
			t.Errorf("%s: %d bytes of directories held for a file of %d", name, n, len(src))
		}
	}
	many := ciSteps + "      - working-directory: backend\n        run: |\n          pytest\n          cd api && pytest\n"
	if got, ok := Infer(project(t, map[string]string{ciFile: many})); !ok || got.More != 1 || got.Dir != "backend" {
		t.Errorf("Infer = %q in %q and %d more (ok %v), want pytest in backend and 1 more", got.Argv, got.Dir, got.More, ok)
	}
	most := strings.Repeat("d", 4096) // maxDir, written out so that a change of it is seen
	checkCI(t, []ciRow{
		{"the commands after the first are counted", many, "pytest", "backend", true},
		{"a directory as long as is read", ciSteps + "      - run: pytest\n        working-directory: " + most + "\n", "pytest", most, true},
		{"a directory a byte longer", ciSteps + "      - run: pytest\n        working-directory: " + most + "d\n", "cargo test", "", false},
		{"two in one step", ciSteps + "      - working-directory: a\n        run: pytest\n        working-directory: b\n", "cargo test", "", false},
		{"one in each step", ciSteps + "      - run: tox\n        working-directory: a\n      - run: pytest\n        working-directory: b\n", "pytest", "b", true},
	})
}

// TestW9_AChainOfDirectoryChangesIsBounded: a line of more directory changes
// than maxMoves, or that goes deeper than maxDir, is unknown, and one within
// both is read. Each change joined its directory to all before it, the square
// of the line. A cd to an absolute directory is out of the checkout after
// another cd too: `cd a && cd /srv` read as a/srv. Break: drop either bound.
func TestW9_AChainOfDirectoryChangesIsBounded(t *testing.T) {
	deep := strings.Repeat("d", 4096) // maxDir, written out so that a change of it is seen
	for _, tc := range []struct {
		name, line, dir string
		ok              bool
	}{
		{"as many as are read", strings.Repeat("cd a;", maxMoves) + "pytest", strings.TrimSuffix(strings.Repeat("a/", maxMoves), "/"), true},
		{"one more", strings.Repeat("cd a;", maxMoves+1) + "pytest", "", false},
		{"one more, to nowhere", strings.Repeat("cd .;", maxMoves+1) + "pytest", "", false},
		{"as deep as is read", "cd " + deep + " && cd . && pytest", deep, true},
		{"a byte deeper", "cd " + deep + "d && pytest", "", false},
		{"a byte deeper, by two changes", "cd " + deep[:4095] + " && cd a && pytest", "", false},
		{"absolute after another", "cd a && cd /srv && pytest", "", false},
		{"back, and into another", "cd a && cd ../b && pytest", "b", true},
	} {
		if f, ok := command(tc.line); ok != tc.ok || f.dir != tc.dir {
			t.Errorf("%s: %q, %v; want %q, %v", tc.name, f.dir, ok, tc.dir, tc.ok)
		}
	}
	line := "      - run: cd " + deep[:100] + strings.Repeat(";cd a", (MaxLine-200)/5) + ";pytest\n"
	start := time.Now()
	if r, ok := readCI(ciSteps+strings.Repeat(line, 4*MaxWorkflows), false); !ok || len(r.out) > 0 {
		t.Errorf("read %v with %d commands, want none", ok, len(r.out))
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("%d workflows of cd chains took %v", MaxWorkflows, d)
	}
}

// FuzzCILines: whatever a CI file's lines, reading them ends without a panic;
// the directories held are no more than a few times the file and are each in
// the checkout; no command is empty; and a file the bound cuts short names no
// command the whole does not, so long as no later working-directory unsays
// one.
func FuzzCILines(f *testing.F) {
	step := ciSteps + "      - run: "
	for _, s := range []struct {
		head, unit, tail string
		cut              uint16
	}{
		{step + "|\n", "          go test ./...\n", "        working-directory: backend/api\n", 60},
		{ciSteps + "      - working-directory: a\n        run: |\n", "          cd b && pytest\n", "", 90},
		{ciSteps + "      - run: tox\n", "        working-directory: a\n", "", 40},
		{step + "cd a", ";cd a", " && pytest\n", 50},
		{step + "cd a && cd /srv && pytest\n", "", "", 0},
		{step + ">-\n          echo\n", "          go test\n", "\n          pytest\n", 80},
		{step + "|\n          cat <<A <<-'B'\n", "          go test ./...\n", "          A\n          B\n          pytest \\\n", 70},
		{step + "cd ${{ matrix.dir }} && go test ./...\n", "      - run: \"pytest -q\"\n", "defaults:\n  run:\n    working-directory: a\n", 99},
		{"test:\n  script:\n", "    - cargo test\n    - |\n      cd a \\\n        && tox\n", "", 77},
	} {
		f.Add(s.head, s.unit, s.tail, s.cut)
	}
	f.Fuzz(func(t *testing.T, head, unit, tail string, cut uint16) {
		if len(head)+len(unit)+len(tail) > 8<<10 {
			return
		}
		src := head + tail
		if unit != "" {
			src = head + strings.Repeat(unit, (16<<10)/len(unit)+1) + tail
		}
		whole, ok := readCI(src, false)
		if !ok {
			return
		}
		// A byte that is no UTF-8 is held as the three of U+FFFD.
		if n := dirBytes(whole); n > 3*len(src)+4*maxDir {
			t.Fatalf("%d bytes of directories held for a file of %d", n, len(src))
		}
		for _, c := range slices.Concat(whole.out, whole.late) {
			if len(c.argv) == 0 || path.IsAbs(c.dir) || strings.Contains(c.dir, "$") || slices.Contains(strings.Split(c.dir, "/"), "..") {
				t.Fatalf("%q in %q, want a command in the checkout", c.argv, c.dir)
			}
		}
		if strings.Contains(src, "working-directory:") {
			return
		}
		// The lines before the bound, as scanCut feeds them: no torn one.
		short := src[:min(int(cut), len(src))]
		short = short[:strings.LastIndexByte(short, '\n')+1]
		part, _ := readCI(short, true)
		for _, held := range [][2][]found{{part.out, whole.out}, {part.late, whole.late}} {
			same := func(a, b found) bool { return a.dir == b.dir && slices.Equal(a.argv, b.argv) }
			if len(held[0]) > len(held[1]) || !slices.EqualFunc(held[0], held[1][:len(held[0])], same) {
				t.Fatalf("%q read as %+v, and the whole file as %+v", short, held[0], held[1])
			}
		}
	})
}
