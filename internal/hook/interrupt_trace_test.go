package hook

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/graph/graphtest"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// Row T88 (rulings 157 to 159). The failure event reader drops the text up to
// its first newline, so each payload's error is a head line and then the body
// a gate reads.
const (
	t88Head = "interrupted by a signal"

	// The bodies. A trace is what go prints for a run a signal stopped: the
	// signal and then a package FAIL line, bare, "[build failed]" or "[setup
	// failed]". A verdict line is one only a failing run prints.
	t88TracePkg   = "signal: interrupt\nFAIL\tm\t0.512s\n"
	t88TraceBare  = "signal: interrupt\nFAIL\n"
	t88TraceBuild = "# m\nm/a.go:3:9: undefined: G\nFAIL\tm [build failed]\n"
	t88TraceSetup = "m/a.go:3:8: package nosuch is not in std\nFAIL\tm [setup failed]\n"
	t88TraceMixed = "ok  \tm/a\t0.004s\nsignal: interrupt\nFAIL\tm/b\t0.512s\n"
	t88FailLine   = "--- FAIL: TestNew (0.00s)\n    b_test.go:7: got 2, want 3\n"
	t88Killed     = "*** Test killed with quit: ran too long (10m0s).\n"
)

// t88Land lands the post of command ending in a failure event whose body is
// body, interrupted or not, and returns its execution. The outcome is checked
// on the way: a row that did not reach the outcome it names would be read for
// nothing.
func t88Land(t *testing.T, command, body string, interrupt bool) store.Execution {
	t.Helper()
	head, want := "Exit code 1", store.ExecFailed
	if interrupt {
		head, want = t88Head, store.ExecInterrupted
	}
	x := go1Post(t, FailureEvent, command, map[string]any{"error": head + "\n" + body, "is_interrupt": interrupt})
	if x.Outcome != want {
		t.Fatalf("%s: the record's outcome is %q, want %q: the arrangement did not reach the interrupt", command, x.Outcome, want)
	}
	return x
}

// The three places the hook reads a call's output, as a command each: a gate
// run's first read (a bare runner, a delegate's test target), the re-read of a
// delegate's build target, and a wrapper's.
var t88Sites = []struct{ site, command string }{
	{"a bare go test", "go test ./..."},
	{"a delegate's test target", "make test"},
	{"a delegate's build target", "make check"},
	{"a wrapper", "bash scripts/test.sh"},
}

// TestT88_TheTraceOfAnInterruptIsKeptUnreadAtEverySite: on a call the hook
// read is_interrupt true, a go failing summary whose text holds no line only a
// failing run prints is kept unread, interrupt_trace, under go's word and with
// no counts, wherever the hook read it; where a line states a verdict
// (--- FAIL, or the go tool's Test killed) the read keeps its failing summary.
// Break: leave one site out (the build re-read, the wrapper's), read a verdict
// by another word, or read the trace for every package FAIL line.
func TestT88_TheTraceOfAnInterruptIsKeptUnreadAtEverySite(t *testing.T) {
	for _, s := range t88Sites {
		t.Run(s.site, func(t *testing.T) {
			for _, c := range []struct{ name, body string }{
				{"the package line", t88TracePkg},
				{"two packages, one passing", t88TraceMixed},
			} {
				x := t88Land(t, s.command, c.body, true)
				wantGateOutput(t, x, "unread", "go", "interrupt_trace")
				if x.GateCounts != nil {
					t.Errorf("%s: gate_counts %+v kept with the trace, want none", c.name, *x.GateCounts)
				}
			}
			for _, c := range []struct{ name, body string }{
				{"a failure line before the trace", t88FailLine + t88TracePkg},
				{"the go tool's killed line before the trace", t88Killed + t88TracePkg},
			} {
				wantGateOutput(t, t88Land(t, s.command, c.body, true), "summary_fail", "go", "")
			}
		})
	}
}

// TestT88_EveryPackageFailLineOfAGoRunIsATraceWithNoVerdict: the bare, the
// "[build failed]" and the "[setup failed]" package lines are no verdict, so a
// bare go test interrupted with only one of them is kept as the trace.
func TestT88_EveryPackageFailLineOfAGoRunIsATraceWithNoVerdict(t *testing.T) {
	for _, c := range []struct{ name, body string }{
		{"the package line", t88TracePkg},
		{"a bare FAIL", t88TraceBare},
		{"a [build failed] line", t88TraceBuild},
		{"a [setup failed] line", t88TraceSetup},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantGateOutput(t, t88Land(t, "go test ./...", c.body, true), "unread", "go", "interrupt_trace")
		})
	}
}

// TestT88_ATraceIsTheReadOfAnInterruptAlone: the controls of the rows above.
// The same bodies on a call no interruption ended keep their failing summary,
// at each site, and so do the exits of the stopped-run rows (124, 137, 143:
// is_interrupt is false); another runner's failing summary on an interrupted
// call keeps its read too, as the row names the go row only.
func TestT88_ATraceIsTheReadOfAnInterruptAlone(t *testing.T) {
	for _, s := range t88Sites {
		for _, body := range []string{t88TracePkg, t88TraceMixed, t88TraceBuild, t88TraceSetup} {
			x := t88Land(t, s.command, body, false)
			wantGateOutput(t, x, "summary_fail", "go", "")
		}
	}
	x := t88Land(t, "python3 -m pytest", "1 failed, 2 passed in 0.12s\n", true)
	wantGateOutput(t, x, "summary_fail", "pytest", "")
}

// TestT88_TracedInterruptNeedsAllFourOfItsConditions: tracedInterrupt is true
// only for an interrupted call, whose read is a failing summary, of go's row,
// with no verdict line. Each of the four is flipped alone.
func TestT88_TracedInterruptNeedsAllFourOfItsConditions(t *testing.T) {
	out := func(kind, parser string) gateout.Output {
		return gateout.Output{GateOutput: store.GateOutput{Kind: kind, Parser: parser}}
	}
	for _, c := range []struct {
		name        string
		out         gateout.Output
		verdict     bool
		interrupted bool
		want        bool
	}{
		{"all four", out("summary_fail", "go"), false, true, true},
		{"the call was not interrupted", out("summary_fail", "go"), false, false, false},
		{"a verdict line was read", out("summary_fail", "go"), true, true, false},
		{"another runner's row read it", out("summary_fail", "pytest"), false, true, false},
		{"a fail line, not a summary", out("fail_line", "go"), false, true, false},
		{"a passing summary", out("summary_pass", "go"), false, true, false},
		{"already unread", out("unread", "go"), false, true, false},
	} {
		if got := tracedInterrupt(c.out, gateout.Stated{Verdict: c.verdict}, c.interrupted); got != c.want {
			t.Errorf("%s: tracedInterrupt = %v, want %v", c.name, got, c.want)
		}
	}
}

// t88Tracer is a reader of a language this build does not wire, one that
// states "pytest" as the parser word of the summary an interrupt leaves.
type t88Tracer struct{ graphtest.NoOverlay }

func (t88Tracer) InterruptTraceParser() string { return "pytest" }

// TestT88_TheRegistryNamesTheRunnerAndTheHookNamesNone: tracedInterrupt asks
// the registry the overlay writer builds which parser word is the trace of an
// interrupt (lang.InterruptTracer), and writes no runner's name itself. With
// the registry this build wires, go's word is one and pytest's is not; with an
// empty registry no word is, so the same interrupted go summary is no trace;
// with a stand-in reader that states "pytest" registered, that word is one.
// Break: compare the parser with "go" in the hook again (the empty registry
// row and the stand-in row both fail).
func TestT88_TheRegistryNamesTheRunnerAndTheHookNamesNone(t *testing.T) {
	old := overlayWire
	t.Cleanup(func() { overlayWire = old })
	standIn := func() *lang.Registry {
		r := index.Wire()
		r.Register(t88Tracer{})
		return r
	}
	for _, c := range []struct {
		name   string
		wire   func() *lang.Registry
		parser string
		want   bool
	}{
		{"this build's registry, go", index.Wire, "go", true},
		{"this build's registry, pytest", index.Wire, "pytest", false},
		{"an empty registry, go", func() *lang.Registry { return &lang.Registry{} }, "go", false},
		{"a stand-in that states pytest, pytest", standIn, "pytest", true},
		{"a stand-in that states pytest, go", standIn, "go", true},
		{"a stand-in that states pytest, cargo", standIn, "cargo", false},
	} {
		overlayWire = c.wire
		out := gateout.Output{GateOutput: store.GateOutput{Kind: "summary_fail", Parser: c.parser}}
		if got := tracedInterrupt(out, gateout.Stated{}, true); got != c.want {
			t.Errorf("%s: tracedInterrupt = %v, want %v", c.name, got, c.want)
		}
	}
}
