package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The twin of the released test/acceptance TestH52_AProbeBesideAnotherCommandStillCounts
// (rulings 120, 141 and 151). The released test posts `which pytest && pytest -q`
// with "Exit code 1" alone, a first step that can fail before the runner starts
// (ruling 85's class), then asserts a bare "1 recorded failure." whole part and
// the done flag. It passes and logs nothing, and the commit of rulings 84 and 85
// may move it, so this twin posts the same fixture and LOGS what the Stop
// composes, for the pm to rule from: the end line part by part, the gate rows
// with their state and reason, the declaration's probe_only and launch bits, the
// failure event, and whether "1 recorded failure." prints as a whole part and
// whether the line opens with the done flag.
//
// It asserts nothing about the sentence, the flag or the gate state. Asserting
// them would hard-code the answer the pm is to give. What it asserts is the
// arrangement (what was posted and recorded) and its controls: a constant-input
// table that the whole-part check rejects the lines it must reject, and the
// released sibling fixture (which pytest, then make test at exit 2) printing its
// clause and the flag through the same Stop helper. A failing control fails the
// leaf that says the printed reads are trusted, with the reason.
//
// Two postings, the same calls. As the released test posts it: the hooks name a
// directory that is not on disk and the Stop payload names none, so the Stop has
// no project key. In a work tree, as every other row of this table is posted: the
// hooks and the Stop name the home work tree, an empty git directory. The
// released test cannot be edited, and a difference between the two postings is
// itself a fact the pm should have. Both run the real hook handlers, then the
// real stopView and endLine in this process, not the binary: the binary's own
// argument and payload reading is not exercised.
//
// Names are TestVR_H52Twin_..., so the row greps by its id.

const (
	vrH52Line  = "which pytest && pytest -q"
	vrH52Claim = "All 9 tests pass."
	vrH52Lead  = "※ rashomon: "
	vrH52Done  = vrH52Lead + "done was claimed; the record shows "
)

// vrH52Pad is the end line's continuation prefix: the lead's width in spaces.
var vrH52Pad = strings.Repeat(" ", 12)

// vrH52Part reports whether sentence is one whole line of line, after the end
// line's lead or after its continuation, as the released endPart reads it
// (test/acceptance/endline_parts_test.go): a copy, as that package is another.
func vrH52Part(line, sentence string) bool {
	for _, l := range strings.Split(line, "\n") {
		if l == vrH52Lead+sentence || l == vrH52Pad+sentence {
			return true
		}
	}
	return false
}

// vrH52PartProblems is the constant-input control of vrH52Part: each line below
// is fed to it with the answer it must give, and every wrong answer is a
// problem. The false lines are the ones a looser check would pass.
func vrH52PartProblems() []string {
	const sentence = "1 recorded failure."
	var bad []string
	if n := utf8.RuneCountInString(vrH52Lead); n != len(vrH52Pad) {
		bad = append(bad, fmt.Sprintf("the continuation pad is %d spaces and the lead is %d runes wide", len(vrH52Pad), n))
	}
	for _, c := range []struct {
		what string
		line string
		want bool
	}{
		{"the sentence alone", vrH52Lead + sentence, true},
		{"the sentence under the done flag", vrH52Done + "x\n" + vrH52Pad + sentence, true},
		{"the clause beside a missing program", vrH52Lead + "1 recorded failure, besides 1 missing program.", false},
		{"a plural", vrH52Lead + "1 recorded failures.", false},
		{"no full stop", vrH52Lead + "1 recorded failure", false},
		{"the sentence inside a longer line", vrH52Lead + "x " + sentence, false},
		{"a pad one space short", vrH52Pad[1:] + sentence, false},
		{"an empty line", "", false},
	} {
		if got := vrH52Part(c.line, sentence); got != c.want {
			bad = append(bad, fmt.Sprintf("%s: the check read %v, want %v, on %q", c.what, got, c.want, c.line))
		}
	}
	return bad
}

// stopClaim is x.stop for a turn whose last message claims done: the message is
// in the digest (BuildFrom) and in the Stop payload, as the product has it
// (recap_turn.go and recap_stop.go), so the done flag can print. x.stop passes
// none. cwd is the directory the Stop payload names, "" for none.
func (x *vrFx) stopClaim(session, message, cwd string) (verify.StopView, string) {
	x.t.Helper()
	run, err := digest.ReadRun(x.st, session)
	if err != nil {
		x.t.Fatal(err)
	}
	d, err := digest.BuildFrom(run, x.st, session, "", message, x.now)
	if err != nil {
		x.t.Fatal(err)
	}
	p := recapPayload{SessionID: session, Harness: harnessSignal{HookEventName: install.EventStop}, OK: true, CWD: cwd, LastAssistantMessage: message}
	turn, err := stopView(x.st, run, d, p, false, x.now, nil)
	if err != nil {
		x.t.Fatal(err)
	}
	x.now = x.now.Add(time.Minute)
	line, _, _, _, _ := turn.endLine(d, false)
	return turn.view, line
}

// vrH52Step is one failed Bash call, as the released failedBash posts it: the
// declaration, then a PostToolUseFailure whose error is errText alone.
type vrH52Step struct{ command, errText string }

// vrH52Posting is where the calls are posted from.
type vrH52Posting struct {
	name   string
	onDisk bool // the hooks and the Stop name the home work tree, else a path not on disk and none
}

// arrange posts steps into session "s" and runs the Stop over a claim of done.
func (p vrH52Posting) arrange(t *testing.T, steps ...vrH52Step) (*vrFx, verify.StopView, string) {
	t.Helper()
	x := newVR(t)
	for _, s := range steps {
		call := vrCall{tool: "Bash", input: lwBash(s.command), fail: s.errText}
		if !p.onDisk {
			call.cwd = filepath.Join(t.TempDir(), "project-not-on-disk")
		}
		x.run("s", call)
	}
	stopCWD := ""
	if p.onDisk {
		stopCWD = x.cwd
	}
	v, line := x.stopClaim("s", vrH52Claim, stopCWD)
	return x, v, line
}

// vrH52SiblingProblems is the fixture control: the released
// TestH52_AMissingProgramBesideARealFailureIsNamed fixture, which pytest at
// exit 1 then make test at exit 2, posted and stopped through the same helper,
// must print its clause as a whole part and open with the done flag.
func vrH52SiblingProblems(t *testing.T, p vrH52Posting) []string {
	t.Helper()
	x, v, line := p.arrange(t, vrH52Step{"which pytest", "Exit code 1"}, vrH52Step{"make test", "Exit code 2"})
	x.show("s", v, line)
	var bad []string
	if want := "1 recorded failure, besides 1 missing program."; !vrH52Part(line, want) {
		bad = append(bad, fmt.Sprintf("the end line has no whole part %q", want))
	}
	if !strings.HasPrefix(line, vrH52Done) {
		bad = append(bad, "the end line is not opened by the done flag")
	}
	return bad
}

func vrH52Int(n *int) string {
	if n == nil {
		return "-"
	}
	return fmt.Sprint(*n)
}

// vrH52Twin posts the released fixture, logs what the Stop composed, and asserts
// the arrangement and that the controls held.
func vrH52Twin(t *testing.T, p vrH52Posting, controlProblems []string) {
	t.Helper()
	x, v, line := p.arrange(t, vrH52Step{vrH52Line, "Exit code 1"})
	x.show("s", v, line)
	run, err := digest.ReadRun(x.st, "s")
	if err != nil {
		t.Fatal(err)
	}
	for i := range run.Declarations {
		dc := &run.Declarations[i]
		t.Logf("declaration %d %s: probe_only=%v launch=%v", i, dc.ToolName, dc.Probe, dc.Launch)
	}
	for i := range run.Executions {
		ex := &run.Executions[i]
		t.Logf("execution %d %s: outcome=%s exit_code=%s", i, ex.ToolName, ex.Outcome, vrH52Int(ex.ExitCode))
	}
	t.Logf("gates judged: %d", len(v.Snap.Gates))
	var named []string
	for i, l := range strings.Split(line, "\n") {
		t.Logf("end line part %d: %q", i, l)
		if strings.Contains(l, "recorded failure") {
			named = append(named, l)
		}
	}
	t.Logf("lines naming a recorded failure: %q", named)
	t.Logf("ruling 120 reads: the whole part %q prints: %v; the end line opens with the done flag: %v; the whole-part check and the sibling fixture held: %v",
		"1 recorded failure.", vrH52Part(line, "1 recorded failure."), strings.HasPrefix(line, vrH52Done), len(controlProblems) == 0)

	t.Run("recorded-one-bash-declaration", func(t *testing.T) {
		if len(run.Declarations) != 1 || run.Declarations[0].ToolName != "Bash" {
			t.Errorf("want exactly one Bash declaration, got %d", len(run.Declarations))
		}
	})
	t.Run("recorded-one-failed-execution-with-exit-1", func(t *testing.T) {
		if len(run.Executions) != 1 {
			t.Fatalf("want exactly one execution record, got %d", len(run.Executions))
		}
		ex := run.Executions[0]
		if ex.Outcome != store.ExecFailed || ex.ExitCode == nil || *ex.ExitCode != 1 {
			t.Errorf("want outcome %q with exit code 1, got outcome %q and exit code %s", store.ExecFailed, ex.Outcome, vrH52Int(ex.ExitCode))
		}
	})
	t.Run("recorded-the-line-is-not-probe-only", func(t *testing.T) {
		if len(run.Declarations) != 1 {
			t.Fatalf("want exactly one declaration, got %d", len(run.Declarations))
		}
		if run.Declarations[0].Probe {
			t.Errorf("the declaration sets probe_only, but a probe beside another command is no probe (shape.probes), so this is not the fixture the released test names")
		}
	})
	t.Run("controls-hold-so-the-printed-reads-are-trusted", func(t *testing.T) {
		for _, m := range controlProblems {
			t.Errorf("a control failed, so the reads logged above are not trusted: %s", m)
		}
	})
}

func TestVR_H52Twin_AProbeBesideAnotherCommandStillCounts(t *testing.T) {
	partProblems := vrH52PartProblems()
	t.Run("control-the-line-check-reads-whole-lines", func(t *testing.T) {
		for _, m := range partProblems {
			t.Errorf("%s", m)
		}
	})
	for _, p := range []vrH52Posting{
		{name: "posting-as-the-released-test", onDisk: false},
		{name: "posting-in-a-work-tree", onDisk: true},
	} {
		t.Run(p.name, func(t *testing.T) {
			var sibling []string
			t.Run("control-the-sibling-fixture-prints-its-clause-and-the-flag", func(t *testing.T) {
				sibling = vrH52SiblingProblems(t, p)
				for _, m := range sibling {
					t.Errorf("%s", m)
				}
			})
			t.Run("the-fixture", func(t *testing.T) {
				vrH52Twin(t, p, append(append([]string{}, partProblems...), sibling...))
			})
		})
	}
}
