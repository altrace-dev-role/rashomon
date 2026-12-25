package shape

import (
	"bytes"
	"fmt"
	"math/rand"
	"path"
	"slices"
	"strings"
	"testing"
	"time"
)

// The readings below were each a search repeated for every shell, run, cd,
// stage or word of a line (RES-29), and are now one pass. Each test holds the
// pass to the search it replaced, written out here as it stood.

// readLine is line as the masked parser reads it, nil where it refuses.
func readLine(line string) (*lineParser, list) {
	toks, err := tokenizeList(line)
	if err != nil {
		return nil, list{}
	}
	p := &lineParser{toks: toks, groups: map[string]int{}, assigned: map[string]bool{}, reading: &listReading{cmd: line}}
	body, ok := p.parseLine()
	if !ok {
		return nil, list{}
	}
	return p, body
}

// randomLine is a line of n commands from a small vocabulary, joined and
// grouped at random: runs, limits, cds and pipes, repeated and out of order.
func randomLine(r *rand.Rand, n int) string {
	cmds := []string{"make", "make lint", "go test ./a", "timeout 5 go test ./a", "timeout 2 make", "timeout 0 make",
		"cd x", "pushd y", "popd", "tail -5", "tee log", "cat", "head", "grep x", "echo done", "go test ./a > o", "sed -i s/a/b/ f"}
	joins := []string{"; ", " && ", " || ", " | ", " | ", " | ", "\n", " & "}
	var b strings.Builder
	open := 0
	for i := range n {
		if r.Intn(6) == 0 {
			b.WriteString("( ")
			open++
		}
		b.WriteString(cmds[r.Intn(len(cmds))])
		if open > 0 && r.Intn(3) == 0 {
			b.WriteString(" )")
			open--
		}
		if i < n-1 {
			b.WriteString(joins[r.Intn(len(joins))])
		}
	}
	return b.String() + strings.Repeat(" )", open)
}

// randomLines is enough random lines that the parser reads count of them,
// handed to read.
func randomLines(t *testing.T, count int, read func(line string, p *lineParser, body list)) {
	t.Helper()
	r := rand.New(rand.NewSource(10))
	got := 0
	for range 20 * count {
		line := randomLine(r, 1+r.Intn(10))
		if p, body := readLine(line); p != nil && len(p.runners) > 0 {
			read(line, p, body)
			if got++; got == count {
				return
			}
		}
	}
	t.Fatalf("the parser read %d of the random lines, want %d", got, count)
}

// TestRES29_AShellsLineIsFoundInOnePass: runsShellLine finds a -c after a
// shell, at or past the program, wherever both stand on the command.
func TestRES29_AShellsLineIsFoundInOnePass(t *testing.T) {
	search := func(toks []token, ws []int, i int) bool {
		for n, j := range ws {
			if tk := toks[j]; j < i || tk.meta || tk.opaque || !shells[path.Base(tk.text)] {
				continue
			}
			for _, a := range ws[n+1:] {
				if w := toks[a].text; len(w) > 1 && w[0] == '-' && w[1] != '-' && strings.ContainsRune(w, 'c') {
					return true
				}
			}
		}
		return false
	}
	check := func(line string) bool {
		toks, err := tokenizeList(line)
		if err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		ws := argWords(toks, 0, len(toks))
		i, _ := programToken(toks, false)
		got := runsShellLine(toks, ws, i)
		if want := search(toks, ws, i); got != want {
			t.Errorf("runsShellLine(%q) = %t, want %t", line, got, want)
		}
		return got
	}
	for _, c := range []struct {
		line string
		want bool
	}{
		{"sh -c x", true},
		{"-c sh", false},
		{"sudo sh -lc x", true},
		{"echo -c/sh", false},
		{"echo sh -c/sh", true},
		{"/bin/bash -ec x", true},
		{"sh --rcfile f", false},
		{"sh x.sh", false},
		{"echo -c sh", false},
		{"echo sh sh sh", false},
		{"A=sh echo -c", false},
	} {
		if got := check(c.line); got != c.want {
			t.Errorf("runsShellLine(%q) = %t, want %t", c.line, got, c.want)
		}
	}
	r := rand.New(rand.NewSource(1))
	words := []string{"sh", "bash", "/bin/sh", "echo", "-c", "-lc", "--c", "-", "-x", "-c/sh", "x", "'sh'", "$sh", "\"-c\"", "A=sh"}
	for range 2000 {
		line := "p"
		for range r.Intn(7) {
			line += " " + words[r.Intn(len(words))]
		}
		check(line)
	}
}

// TestRES29_OnePassOverALinesRuns: the runners a cd displaces, the stage that
// hid a runner's status and the limit before a run, over random lines.
func TestRES29_OnePassOverALinesRuns(t *testing.T) {
	displaced, masked, limits := 0, 0, 0
	randomLines(t, 3000, func(line string, p *lineParser, body list) {
		for _, after := range []int{0, 3, len(p.toks)} {
			for g := range p.runners {
				p.runners[g].displaced = false
			}
			p.displace(after)
			for g, run := range p.runners {
				want := false
				for _, s := range p.simples {
					want = want || s.op == opCd && s.start >= after && slices.ContainsFunc(run.starts, func(at int) bool { return s.start < at })
				}
				if run.displaced != want {
					t.Errorf("%q: runner %d past %d displaced %t, want %t", line, g, after, run.displaced, want)
				}
				if want {
					displaced++
				}
			}
		}
		for g := range p.runners {
			var drop, keep *string
			searchStages(p, body, g, &drop, &keep)
			if drop == nil {
				drop = keep
			}
			got := p.maskedBy(body, g)
			if got != drop {
				t.Errorf("%q: runner %d masked by %v, want %v", line, g, show(got), show(drop))
			}
			if got != nil {
				masked++
			}
		}
		for s := range len(p.toks) + 1 {
			ms, ok := p.limitOf(s)
			wantMS, wantOK := searchLimit(p, s)
			if ms != wantMS || ok != wantOK {
				t.Errorf("%q: the limit at %d is %d, %t, want %d, %t", line, s, ms, ok, wantMS, wantOK)
			}
			if ok {
				limits++
			}
		}
	})
	if displaced == 0 || masked == 0 || limits == 0 {
		t.Errorf("the random lines hold %d displaced runners, %d masked ones and %d limits, want some of each", displaced, masked, limits)
	}
}

// searchStages is stagesAfter reading the followers of every stage that holds g.
func searchStages(p *lineParser, l list, g int, drop, keep **string) {
	for _, it := range l.items {
		for _, pl := range it.ao.pipes {
			for n, c := range pl.stages {
				if n < len(pl.stages)-1 && p.holds(c, g) {
					for _, after := range pl.stages[n+1:] {
						w := &stageNames[p.stageWord(after)]
						if !keepsSummary(p.stageWord(after)) {
							if *drop == nil {
								*drop = w
							}
						} else if *keep == nil {
							*keep = w
						}
					}
				}
				if sub, ok := c.(*subshell); ok {
					searchStages(p, sub.body, g, drop, keep)
				}
			}
		}
	}
}

// searchLimit is limitOf looking at every command for the one at s.
func searchLimit(p *lineParser, s int) (int64, bool) {
	for _, c := range p.simples {
		if c.start != s {
			continue
		}
		k, ok := programToken(p.toks[c.start:c.end], false)
		if !ok {
			return 0, false
		}
		i := c.start + k
		if path.Base(p.toks[i].text) != "timeout" || i+1 >= c.end {
			return 0, false
		}
		return durationMS(p.toks[i+1].text)
	}
	return 0, false
}

// TestRES29_TheSmallestOfMixedLimits: the limit read is the hidden runner's
// smallest, whatever stands between its runs.
func TestRES29_TheSmallestOfMixedLimits(t *testing.T) {
	line := "timeout 30 go test ./a | tail; echo x; timeout 0 go test ./a | tail; cd y; timeout 7 go test ./a | tail; go test ./a | tail"
	if ms, ok := RunnerLimit("Bash", bashInput(t, line)); !ok || ms != 7000 {
		t.Errorf("RunnerLimit(%q) = %d, %t; want 7000, true", line, ms, ok)
	}
}

// TestRES29_AfterRunPassesTheRunsOwnRepeats: afterRunPast passes over each
// quiet stage at one of ownStarts and reads every other, also where a start
// stands before the first stage it reads or inside one.
func TestRES29_AfterRunPassesTheRunsOwnRepeats(t *testing.T) {
	passed := 0
	randomLines(t, 3000, func(line string, p *lineParser, _ list) {
		for _, run := range p.runners {
			if len(run.starts) < 2 {
				continue
			}
			end := pipelineEnd(p.toks, run.starts[0])
			got := p.afterRunPast(end, run.starts)
			// The same with each quiet repeat named alone: the stages it passes
			// are those whose start is in the list.
			var quiet []int
			for s := 0; s < len(p.toks); {
				e, next := stageEnd(p.toks, s)
				if s >= end && slices.Contains(run.starts, s) && !stageMayWrite(p.toks, s, e) {
					quiet = append(quiet, s)
				}
				s = next
			}
			passed += len(quiet)
			if want := p.afterRunPast(end, quiet); (got == nil) != (want == nil) || got != nil && *got != *want {
				t.Errorf("%q: past %d with starts %v: %+v, want %+v", line, end, run.starts, got, want)
			}
		}
	})
	if passed == 0 {
		t.Error("no random line repeats a quiet run")
	}
	// The repeat is passed, and what stands between and after it is not.
	for line, want := range map[string]*AfterRun{
		"make; make; make":                     nil,
		"make; ./gen.sh; make":                 {Unread: true},
		"make; make; sed -i s/a/b/ f; make":    {Paths: 1},
		"make; make > out.txt; make":           {Paths: 1, Unnamed: true},
		"if make; then make; fi; make; ./x.sh": {Unread: true},
	} {
		p, _ := readLine(line)
		if p == nil {
			t.Fatalf("%q is not read", line)
		}
		if got := p.afterRun(0); (got == nil) != (want == nil) || got != nil && *got != *want {
			t.Errorf("%q: after_run %+v, want %+v", line, got, want)
		}
	}
}

// searchMissing is a search of out for the not-found message of one word.
func searchMissing(out []byte, word string) bool {
	if word == "" {
		return false
	}
	for _, line := range bytes.Split(out, []byte("\n")) {
		line = bytes.TrimRight(line, " \t\r")
		for _, end := range []string{"command not found: " + word, ": " + word + ": command not found", ": " + word + ": not found"} {
			if bytes.HasSuffix(line, []byte(end)) {
				return true
			}
		}
	}
	return false
}

// TestRES29_MissingWordsAreFoundInOnePass: every word is reported by one
// output or the other, as a search for each finds it, words with a colon or a
// message inside them among them. None holds a blank after a colon: a program
// word has no blank in it (plainWord).
func TestRES29_MissingWordsAreFoundInOnePass(t *testing.T) {
	words := []string{"make", "uv", "python3", "/opt/b/make", "a:b", "x:make", ":z", "not found", "b", "make "}
	parts := []string{"make", "uv", "python3", "/opt/b/make", "a:b", "x:make", ":z", "b", "sh", "1", "(eval):1", "bash", "command not found", "not found", "", " "}
	r := rand.New(rand.NewSource(3))
	found := 0
	for range 30_000 {
		var outs [2][]byte
		for i := range outs {
			for range r.Intn(4) {
				var line []string
				for range 1 + r.Intn(5) {
					line = append(line, parts[r.Intn(len(parts))])
				}
				outs[i] = append(outs[i], strings.Join(line, ": ")+[]string{"\n", "\r\n", " \n", ""}[r.Intn(4)]...)
			}
		}
		m, want := missingWords{}, true
		for range 1 + r.Intn(2) {
			w := words[r.Intn(len(words))]
			m[w] = true
			want = want && (searchMissing(outs[0], w) || searchMissing(outs[1], w))
		}
		asked := fmt.Sprint(m)
		if got := m.reportedBy(outs[0], outs[1]); got != want {
			t.Fatalf("%s in %q and %q: %t, want %t", asked, outs[0], outs[1], got, want)
		}
		if want {
			found++
		}
	}
	if found < 100 {
		t.Errorf("%d of the random outputs report their words, want at least 100", found)
	}
}

// TestRES29_NotRunReadsAnOutputOnce: a line of 3,000 runs and an output just
// under 1 MiB of short lines, whose last names the runs' program as not found:
// read once for the program, where it was read once for each run. The bound is
// RES-29's CPU limit on a whole hook, thousands of times what one read takes.
func TestRES29_NotRunReadsAnOutputOnce(t *testing.T) {
	in := bashInput(t, strings.Repeat("make|", 3000)+"tail")
	out := []byte(strings.Repeat("0123456 8\n", (1<<20-64)/10) + "bash: make: command not found\n")
	start := time.Now()
	if !NotRun("Bash", in, nil, out) {
		t.Error("a line whose only program was not found reads as a run")
	}
	if took := time.Since(start); took > 4*time.Second {
		t.Errorf("NotRun took %v, want one read of the output", took)
	}
	// A fallback stands where only its first half was missing.
	or := bashInput(t, "(uv run pytest X || python3 -m pytest X) | tail")
	uv, py := []byte("bash: uv: command not found\n"), []byte("(eval):1: command not found: python3\r\n")
	if NotRun("Bash", or, uv, nil) {
		t.Error("python3 may have run the tests, and the line reads as not run")
	}
	if !NotRun("Bash", or, uv, py) || !NotRun("Bash", or, append(slices.Clone(py), uv...), nil) {
		t.Error("both halves were not found, and the line reads as a run")
	}
}
