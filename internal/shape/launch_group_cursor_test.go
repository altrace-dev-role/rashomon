package shape

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// launchGroupRescan is launchGroup as it was before it kept its place: for
// each stage that launches, the first simple command of the stage is looked
// for from the line's first one. It is the answer launchGroup is held to.
func launchGroupRescan(p *lineParser, limited bool) (int, bool) {
	g := len(p.runners)
	group := runnerGroup{last: -1}
	found := true
	eachCommand(p.toks, true, func(c Command, s int) bool {
		runs := launch(p.reading, c, 0)
		if limited {
			_, behind := launchLimitOf(c)
			runs = runs && behind
		} else {
			runs = runs || p.py && pythonFile(c)
		}
		if !runs {
			return false
		}
		e, _ := stageEnd(p.toks, s)
		var hit *simple
		for _, sc := range p.simples {
			if sc.start >= s && sc.start < e {
				hit = sc
				break
			}
		}
		if hit == nil || hit.op != opOther {
			found = false
			return true
		}
		hit.op, hit.runner = opRunner, g
		group.starts = append(group.starts, hit.start)
		group.last = hit.start
		return false
	})
	if !found || len(group.starts) == 0 {
		return 0, false
	}
	p.runners = append(p.runners, group)
	return g, true
}

// parsedLine is cmd parsed as LaunchPrintedStatus and LaunchLimit parse it.
func parsedLine(t *testing.T, cmd string, py bool) *lineParser {
	t.Helper()
	reading := &listReading{cmd: cmd}
	toks, err := reading.tokens()
	if err != nil {
		t.Fatalf("%q: tokens: %v", cmd, err)
	}
	p := &lineParser{toks: toks, groups: map[string]int{}, assigned: map[string]bool{}, py: py, reading: reading}
	if _, ok := p.parseLine(); !ok {
		t.Fatalf("%q: the line did not parse; the row is no test of launchGroup", cmd)
	}
	return p
}

// launchLines are lines whose launches stand first, last and between other
// commands, behind assignments, in pipes, and-or lists, compounds and loops,
// behind time limits, and many in a row.
var launchLines = []string{
	`./t.sh; echo "EXIT=$?"`,
	`echo start; ./t.sh; echo "EXIT=$?"`,
	`[ -d out ] || ./run-tests.sh; echo "EXIT: $?"`,
	`git diff --name-only | grep -q '\.md$' && ./run-tests.sh | tail -5; echo "EXIT: ${PIPESTATUS[0]}"`,
	`A=1 ./a.sh; ./b.sh && ./c.sh || ./d.sh; echo $?`,
	`X=1; Y=2; ./a.sh; Z=3; ./b.sh`,
	`if ./a.sh; then ./b.sh; else ./c.sh; fi; ./d.sh`,
	`for f in a b; do ./t.sh "$f"; done; ./u.sh`,
	`while ./poll.sh; do sleep 1; done; ./after.sh`,
	`( ./a.sh ); { ./b.sh; }; ./c.sh`,
	`[[ -f x ]] && ./a.sh; ./b.sh`,
	`./a.sh > out 2>&1; cat out; ./b.sh | tee log; ls`,
	`timeout 5 ./a.sh; time ./b.sh; timeout 10 ./c.sh | tail; ./d.sh`,
	`ls | ./filter.sh | ./count.sh; ./a.sh & ./b.sh`,
	`python3 check.py; ./a.sh; ls; python3 other.py | tail`,
	`cd sub && ./a.sh; cd ..; ./b.sh; echo "EXIT=$?"`,
	`echo hi; ls -l | wc -l`,
	strings.Repeat("./t.sh; ", 200) + `echo "EXIT=$?"`,
	strings.Repeat("echo x; ", 100) + strings.Repeat("timeout 5 ./t.sh | tail; ls; ", 100) + `./last.sh`,
}

// TestW73_L13_LaunchGroupKeepsItsPlaceAndAnswersAsBefore: launchGroup looks
// for each launching stage's simple command from where the last one stood.
// Its group, and every command it marked, is what the search from the
// line's first command gave, on each line, limited and not, with a Python
// file read as a launch and not. Break: go on from the command after the
// hit when the stage has none (advance past a start at or over the stage's
// end), and a later launch finds no command.
func TestW73_L13_LaunchGroupKeepsItsPlaceAndAnswersAsBefore(t *testing.T) {
	marks := func(p *lineParser) []string {
		var out []string
		for _, s := range p.simples {
			out = append(out, fmt.Sprintf("%d:%d:%d", s.start, s.op, s.runner))
		}
		return out
	}
	groups := 0
	for _, cmd := range launchLines {
		for _, limited := range []bool{false, true} {
			for _, py := range []bool{false, true} {
				got, want := parsedLine(t, cmd, py), parsedLine(t, cmd, py)
				if len(got.runners) != 0 {
					t.Fatalf("%q names a runner; launchGroup is not asked of it", cmd)
				}
				g, ok := got.launchGroup(limited)
				wg, wok := launchGroupRescan(want, limited)
				if g != wg || ok != wok || len(got.runners) != len(want.runners) {
					t.Errorf("launchGroup(%v) of %q (py %v) = %d, %v with %d group(s), want %d, %v with %d",
						limited, cmd, py, g, ok, len(got.runners), wg, wok, len(want.runners))
					continue
				}
				if !slices.Equal(marks(got), marks(want)) {
					t.Errorf("launchGroup(%v) of %q (py %v) marked %v, want %v", limited, cmd, py, marks(got), marks(want))
				}
				if !ok {
					continue
				}
				groups++
				if a, b := got.runners[g], want.runners[wg]; !slices.Equal(a.starts, b.starts) || a.last != b.last {
					t.Errorf("launchGroup(%v) of %q (py %v): starts %v last %d, want %v last %d",
						limited, cmd, py, a.starts, a.last, b.starts, b.last)
				}
			}
		}
	}
	if groups < len(launchLines) {
		t.Errorf("%d group(s) over %d lines: the lines do not ask launchGroup for much", groups, len(launchLines))
	}
}

// TestW73_L13_SimpleCommandsRiseInTheOrderTheyAreParsed is what the kept
// place rests on: the parser appends each simple command as it goes forward
// over the tokens, so their starts rise, a compound's and a loop's commands
// among them.
func TestW73_L13_SimpleCommandsRiseInTheOrderTheyAreParsed(t *testing.T) {
	for _, cmd := range launchLines {
		p := parsedLine(t, cmd, true)
		for i := 1; i < len(p.simples); i++ {
			if p.simples[i].start <= p.simples[i-1].start {
				t.Errorf("%q: simple command %d starts at token %d, not after command %d at %d",
					cmd, i, p.simples[i].start, i-1, p.simples[i-1].start)
			}
		}
	}
}

// TestW73_L13_ALineOfManyLaunchesReadsItsPrintedStatus: the whole reading,
// over a line of two hundred launches, answers as it does over one.
func TestW73_L13_ALineOfManyLaunchesReadsItsPrintedStatus(t *testing.T) {
	cmd := strings.Repeat("./t.sh; ", 200) + `echo "EXIT=$?"`
	if code, ok := LaunchPrintedStatus("Bash", bashInput(t, cmd), []byte("EXIT=3\n")); code != 3 || !ok {
		t.Errorf("LaunchPrintedStatus over 200 launches = %d, %v, want 3, true", code, ok)
	}
}
