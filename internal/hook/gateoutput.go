package hook

import (
	"bytes"
	"encoding/json"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/hookio"
	"github.com/altrace-dev-role/rashomon/internal/jsonscan"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// gateOutputBudget is how long after its capture starts a gate run's output
// may still be read. The hook holds no time bound of its own (handle.go), so
// this is the tech spec's figure (2.2.3): a capture past it records unread,
// budget, and the execution lands as it would have.
const gateOutputBudget = 50 * time.Millisecond

// streamKeys are the keys of a Bash tool_response that hold its output, in the
// order they are read: both, unless stdout already says the run failed.
var streamKeys = jsonscan.NewKeySet("stdout", "stderr")

// The reasons a gate run's output is unread (store.GateOutput.Reason), the
// words of gateout.Reasons.
const (
	unreadBudget   = gateout.ReasonBudget
	unreadTooLarge = gateout.ReasonTooLarge
	unreadDecode   = gateout.ReasonDecode
)

// gateKind is the kind gateout.Classify takes for a gate run's shape, whose
// words are the runner kinds': the runner's list, else the kind whose status
// is hidden, else test for a line of class test.
func gateKind(s *shape.Shape) string {
	switch {
	case s.RunnerKind != nil:
		return *s.RunnerKind
	case s.StatusMasked != nil && *s.StatusMasked != shape.MaskedNone:
		return *s.StatusMasked
	case s.VerbClass == shape.VerbTest:
		return shape.RunnerTest
	}
	return ""
}

// checkKind reports a runner kind that checks the code and runs no test: lint,
// typecheck or scan.
func checkKind(kind string) bool {
	return kind == shape.RunnerLint || kind == shape.RunnerTypecheck || kind == shape.RunnerScan
}

// programOf is the program gateout's tables are keyed by: the table's own word
// for the runner the line launched (gateout.ProgramFor: pytest for `python3 -m
// pytest`, go for `go test`), else path.Base of the line's program word, or
// nothing where the shape could not name one. The first word of a line names
// the interpreter and not the runner, so keyed by it a piped `python3 -m
// pytest` read as unattributable before a byte of its output was looked at
// (D229, MASKED-OUTCOME1).
func programOf(s *shape.Shape) string {
	program, runner := "", ""
	if s.Program != nil {
		program = *s.Program
	}
	if s.RunnerName != nil {
		runner = *s.RunnerName
	}
	return gateout.ProgramFor(program, runner)
}

// gateOutput classifies a gate run's output (2.2.3, 2.2.10) and returns only
// what survives it: the three closed words and the counts of the summary line
// that decided them (gateout.Output). A build kind, a check kind whose
// program no row reads (gateout.ReadsCheck: flake8, semgrep), or a test kind
// whose program no table knows, is decided without reading anything. Otherwise
// the text is a failure event's error after its first line, which is the exit
// code's (exitCode), or else the response's stdout and its stderr, the worse
// of what the two say (worse; jest prints its summary there). Both decode into
// one buffer local to this call, sized by the spans and capped at
// gateout.MaxScanBytes, so a response of any size costs at most that much:
// past the cap the output is unread, too_large. A capture already past
// deadline reads nothing, and an output that does not decode is unread too.
func gateOutput(in *hookio.Payload, failure bool, kind, program string, deadline time.Time, now func() time.Time) gateout.Output {
	out, _ := gateOutputStated(in, failure, kind, program, deadline, now, false)
	return out
}

// gateOutputStated is gateOutput's read and, where stated is set, what the
// classified text's lines state of their run's time (gateout.Stated,
// readOutputStated); the zero Stated where stated is not set or nothing was
// read. The facts are returned and never kept: the post hook compares them
// with the call's duration and drops them.
func gateOutputStated(in *hookio.Payload, failure bool, kind, program string, deadline time.Time, now func() time.Time, stated bool) (gateout.Output, gateout.Stated) {
	if out := gateout.Classify(kind, program, nil); out.Kind == "unattributable" || kind != shape.RunnerTest && !gateout.ReadsCheck(kind, program) {
		return out, gateout.Stated{}
	}
	if now().After(deadline) {
		return unread(unreadBudget), gateout.Stated{}
	}
	var src [2]jsonscan.Span
	if failure {
		src[0] = in.Spans[hookio.Error]
	} else if jsonscan.Field(in.Raw, in.Spans[hookio.ToolResponse], streamKeys, src[:]) != nil {
		return unread(unreadDecode), gateout.Stated{}
	}
	n := 0
	for _, s := range src {
		if s.Kind == jsonscan.String {
			n += int(s.Len)
		}
	}
	return readOutputStated(in.Raw, src, failure, kind, program, make([]byte, 0, min(n, gateout.MaxScanBytes)), stated, deadline, now)
}

// delegateReadsPass reports that the output, read under a delegate's own row
// (program: make, npm, yarn, pnpm), is a pass. The wrapper read of a build
// target counts only the rows a signature line signs, so a target that ran
// its tests and then failed reads there as the tests' pass; the delegate's
// read also counts every row with no signature, the delegate's own failure
// marker among them (gateout.signedRows), and it counts everything the
// wrapper read counts. A clean run reads summary_pass in both. A pass may not
// rest on a read that did not happen: one that comes back unread, past the
// budget or not decoded, is no pass, and neither is any kind but summary_pass.
// The facts are not asked for: the kind is all this reads.
func delegateReadsPass(in *hookio.Payload, failure bool, program string, deadline time.Time, now func() time.Time) bool {
	out, _ := gateOutputStated(in, failure, shape.RunnerTest, program, deadline, now, false)
	return out.Kind == "summary_pass"
}

// readOutput decodes each string span of src into buf, the second unless the
// first says the run failed, classifies each as the output of a run of kind,
// and keeps the worse of the two (worse): a pass on stdout does not outrank a
// failure on stderr. A second stream that cannot be read leaves the output
// unread, whatever the first said, since a failure may stand in it. Every byte
// of buf is cleared before it returns, so neither a panic value nor a later read
// of the heap finds the output; buf is never held past this call.
//
// buf's capacity is the bound: a span that decodes past it was longer than
// the cap, too_large, unless the cap is below gateout.MaxScanBytes, where
// buf was sized by the spans' encoded lengths and only invalid UTF-8, each
// byte of which decodes to three, outgrows them -- an output that does not
// decode as text.
func readOutput(raw []byte, src [2]jsonscan.Span, failure bool, kind, program string, buf []byte) gateout.Output {
	out, _ := readOutputStated(raw, src, failure, kind, program, buf, false, time.Time{}, nil)
	return out
}

// readOutputStated is readOutput's read and, where stated is set, what the
// lines of the text that gave its words state of their run's time
// (gateout.ClassifyStatedWithin), read before buf is cleared, so the facts are
// of the same bytes the words are and no byte outlives the call. The zero
// Stated for an unread output or where stated is not set.
//
// deadline and now are the capture's budget (gateOutputBudget), which the
// scan itself is held to (gateout.ClassifyWithin): gateOutputStated asks the
// clock before the read, and a megabyte no row matches, which a wrapper's or a
// delegate's read takes to every row, went on for as long as it took. A
// stream whose read the budget ended leaves the output unread, budget,
// whatever the other said, as one that cannot be read does: a failure may
// stand in it. A nil now holds the read to no time (readOutput).
func readOutputStated(raw []byte, src [2]jsonscan.Span, failure bool, kind, program string, buf []byte, stated bool, deadline time.Time, now func() time.Time) (gateout.Output, gateout.Stated) {
	defer clear(buf[:cap(buf)])
	out := gateout.Classify(kind, program, nil)
	var facts gateout.Stated
	for i, s := range src {
		if i > 0 && out.Kind == "summary_fail" {
			break // nothing the second stream says is worse
		}
		if s.Kind != jsonscan.String {
			continue
		}
		text, truncated, err := jsonscan.Head(raw, s, cap(buf)-len(buf), buf[len(buf):])
		switch {
		case err != nil, truncated && cap(buf) < gateout.MaxScanBytes:
			return unread(unreadDecode), gateout.Stated{}
		case truncated:
			return unread(unreadTooLarge), gateout.Stated{}
		}
		buf = buf[:len(buf)+len(text)]
		if failure {
			_, text, _ = bytes.Cut(text, []byte{'\n'})
		}
		var next gateout.Output
		var nextFacts gateout.Stated
		if stated {
			next, nextFacts = gateout.ClassifyStatedWithin(kind, program, text, deadline, now)
		} else {
			next = gateout.ClassifyWithin(kind, program, text, deadline, now)
		}
		if next.Kind == "unread" && next.Reason != nil && *next.Reason == unreadBudget {
			return next, gateout.Stated{}
		}
		if i == 0 || worse(&next, &out) {
			out, facts = next, nextFacts
		}
	}
	return out, facts
}

// printedOutput is the gate_output of a masked runner whose line printed its
// exit status (STATUS-PROBE, shape.PrintedStatus): printed_pass for a status
// of 0, printed_fail for any other, with ok false where the line prints none
// of its runner's or the output does not say it once. It reads the response's
// stdout only, where echo writes, decoded into a buffer local to this call,
// capped at gateout.MaxScanBytes and cleared before it returns; past the cap,
// past the deadline, or on an output that does not decode, it reads nothing.
// The command is read in memory, as shape.Derive reads it, and dropped: no
// word of it and no digit of the status survive.
func printedOutput(in *hookio.Payload, toolName string, toolInput json.RawMessage, deadline time.Time, now func() time.Time) (store.GateOutput, bool) {
	if now().After(deadline) {
		return store.GateOutput{}, false
	}
	var src [2]jsonscan.Span
	if jsonscan.Field(in.Raw, in.Spans[hookio.ToolResponse], streamKeys, src[:]) != nil || src[0].Kind != jsonscan.String {
		return store.GateOutput{}, false
	}
	buf := make([]byte, 0, min(int(src[0].Len), gateout.MaxScanBytes))
	defer clear(buf[:cap(buf)]) // the printed text, as readOutput clears its own
	text, truncated, err := jsonscan.Head(in.Raw, src[0], cap(buf), buf)
	if err != nil || truncated {
		return store.GateOutput{}, false
	}
	code, ok := shape.PrintedStatus(toolName, toolInput, text)
	if !ok {
		return store.GateOutput{}, false
	}
	if code == 0 {
		return store.GateOutput{Kind: gateout.KindPrintedPass, Parser: gateout.ParserExitStatus}, true
	}
	return store.GateOutput{Kind: gateout.KindPrintedFail, Parser: gateout.ParserExitStatus}, true
}

// launchPrintedFail reports a line that names no runner and printed a failing
// exit status for the script or target it launched (shape.LaunchPrintedStatus):
// the post hook then keeps a wrapper's pass read as unread,
// pass_and_printed_fail (gateout.PassAndPrintedFail). It reads the response's
// stdout only, where echo writes, as printedOutput reads it: decoded into a
// buffer local to this call, capped at gateout.MaxScanBytes and cleared
// before it returns; past the cap, past the deadline, or on an output that
// does not decode, it reports false and the read stands. Only the bit leaves:
// no word of the command and no digit of the status survive.
func launchPrintedFail(in *hookio.Payload, toolName string, toolInput json.RawMessage, deadline time.Time, now func() time.Time) bool {
	if now().After(deadline) {
		return false
	}
	var src [2]jsonscan.Span
	if jsonscan.Field(in.Raw, in.Spans[hookio.ToolResponse], streamKeys, src[:]) != nil || src[0].Kind != jsonscan.String {
		return false
	}
	buf := make([]byte, 0, min(int(src[0].Len), gateout.MaxScanBytes))
	defer clear(buf[:cap(buf)]) // the printed text, as readOutput clears its own
	text, truncated, err := jsonscan.Head(in.Raw, src[0], cap(buf), buf)
	if err != nil || truncated {
		return false
	}
	code, ok := shape.LaunchPrintedStatus(toolName, toolInput, text)
	return ok && code != 0
}

// launchLimitFired reports a line that put a time limit on the script or shell
// it launched (shape.LaunchLimit), whose exit status is not that launch's own
// (a pipe's tail, a list's last item), and whose call lasted until the limit
// or has no length (limitFired): the post hook then keeps a wrapper's pass
// read as unread, no_summary (gateout.NoSummary). The command is read in
// memory and dropped; only the bit leaves.
func launchLimitFired(toolName string, toolInput json.RawMessage, duration *int64) bool {
	limit, owns, ok := shape.LaunchLimit(toolName, toolInput)
	return ok && !owns && limitFired(limit, duration)
}

// notRunOutput reports a success event's line whose runners the shell never
// found (shape.NotRun), read from the response's stdout and stderr, each
// decoded into a buffer local to this call, capped at gateout.MaxScanBytes
// and cleared before it returns; past the cap, past the deadline, or on an
// output that does not decode, it reports false and the call keeps its
// runner.
func notRunOutput(in *hookio.Payload, toolName string, toolInput json.RawMessage, deadline time.Time, now func() time.Time) bool {
	if now().After(deadline) {
		return false
	}
	var src [2]jsonscan.Span
	if jsonscan.Field(in.Raw, in.Spans[hookio.ToolResponse], streamKeys, src[:]) != nil {
		return false
	}
	n := 0
	for _, s := range src {
		if s.Kind == jsonscan.String {
			n += int(s.Len)
		}
	}
	buf := make([]byte, 0, min(n, gateout.MaxScanBytes))
	defer clear(buf[:cap(buf)]) // the output, as readOutput clears its own
	var streams [2][]byte
	for i, s := range src {
		if s.Kind != jsonscan.String {
			continue
		}
		text, truncated, err := jsonscan.Head(in.Raw, s, cap(buf)-len(buf), buf[len(buf):])
		if err != nil || truncated {
			return false
		}
		streams[i] = text
		buf = buf[:len(buf)+len(text)]
	}
	return shape.NotRun(toolName, toolInput, streams[0], streams[1])
}

func unread(reason string) gateout.Output {
	return gateout.Output{GateOutput: store.GateOutput{Kind: "unread", Reason: &reason}}
}
