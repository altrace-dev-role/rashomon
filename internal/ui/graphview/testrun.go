package graphview

import (
	"encoding/json"

	"github.com/altrace-ai/rashomon/internal/gateout"
	"github.com/altrace-ai/rashomon/internal/shape"
	"github.com/altrace-ai/rashomon/internal/trace"
)

// shellTool is the tool name internal/shape reads a shell line under.
const shellTool = "Bash"

// testRun says whether the call's exit status will be that of a test run: a
// runner the verifier knows, not hidden behind a pipe and not left running.
// The agent's payload is handed to internal/shape unread, which speaks its
// words.
func testRun(c *trace.CallStep) bool {
	return c.Class == trace.ActExec && shape.Derive(c.Tool, c.Input, nil).VerbClass == shape.VerbTest && !shape.AskedBackground(c.Input)
}

// ClassifyPassedTests is the indexes in steps of the results that show a test
// run passed: by the run's own exit status, or, where the line hides that
// status behind a pipe, a later command or a wrapper, by what the run printed,
// read by the rules the recorder reads it by (internal/gateout). A result that
// failed, or whose command had not ended, shows no pass, and neither does a
// hidden status with nothing printed that says how the run went: that run is
// unknown, not passed.
//
// It reads ResultStep.Output, so it is asked before that is let go of.
func ClassifyPassedTests(steps []trace.Step) map[int]bool {
	passed := map[int]bool{}
	calls := map[string]*trace.CallStep{}
	for i, s := range steps {
		if s.Call != nil && s.Call.Class == trace.ActExec {
			calls[s.Call.ID] = s.Call
		}
		if s.Result == nil || s.Result.Failed || s.Result.Running {
			continue
		}
		c := calls[s.Result.CallID]
		if c == nil || shape.AskedBackground(c.Input) {
			continue
		}
		if testRun(c) || printedPass(c.Command, s.Result.Output) {
			passed[i] = true
		}
	}
	return passed
}

// printedPass reports that output, the answer to a line that ended well, says
// the tests the line ran passed. The line is read as a shell's whatever the
// agent calls its tool, since every agent's command is one.
func printedPass(line, output string) bool {
	if line == "" || output == "" {
		return false
	}
	input, err := json.Marshal(map[string]string{"command": line})
	if err != nil {
		return false
	}
	s, text := shape.Derive(shellTool, input, nil), []byte(output)
	if !shape.GateRun(s.RunnerDigest, s.StatusMasked, s.VerbClass) {
		return shape.WrapperRun(shellTool, s.HookLaunch(), s.RunnerDigest, s.StatusMasked, s.VerbClass) && wrapperPass(input, text)
	}
	hidden := shape.StatusHidden(s.StatusMasked)
	if code, ok := shape.PrintedStatus(shellTool, input, text); hidden && ok {
		// The status the line hid and then printed: a test runner's 0 is its
		// pass, and a build's says nothing of the tests it may have run.
		if code != 0 || testKind(&s) {
			return code == 0
		}
	}
	program := programOf(&s)
	delegate := gateout.Delegated(program)
	switch {
	case testKind(&s):
		out := gateout.Classify(shape.RunnerTest, program, text)
		if hidden && truncatedPipe(&s, delegate || gateout.PerUnit(out.Parser)) {
			return false
		}
		return summaryPass(out) && !(hidden && cutShort(input, delegate || gateout.PerUnit(out.Parser)))
	case delegate:
		// A target that builds may run the tests too (make check). A runner's
		// own lines say so, and where the target's status is hidden its own
		// words must not say it failed after them.
		if hidden && truncatedPipe(&s, true) {
			return false
		}
		return wrapperRead(text) && !(hidden && (cutShort(input, true) || !summaryPass(gateout.Classify(shape.RunnerTest, program, text))))
	}
	return false
}

// testKind reports a line whose runner is a test runner.
func testKind(s *shape.Shape) bool {
	switch {
	case s.RunnerKind != nil:
		return *s.RunnerKind == shape.RunnerTest
	case s.StatusMasked != nil && *s.StatusMasked != shape.MaskedNone:
		return *s.StatusMasked == shape.MaskedTest
	}
	return s.VerbClass == shape.VerbTest
}

// programOf is the word internal/gateout's tables know the line's runner by.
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

// cutShort reports a hidden run under a time limit whose pass may be only the
// part the limit let through. A transcript does not say how long a call took,
// so a limit is taken to have fired.
func cutShort(input json.RawMessage, parts bool) bool {
	if !parts {
		return false
	}
	_, limited := shape.RunnerLimit(shellTool, input)
	return limited
}

// wrapperPass is printedPass for a line that starts a script no runner list
// names: a runner's lines say it passed, the script's own printed status does
// not say otherwise, and no limit may have cut it.
func wrapperPass(input json.RawMessage, text []byte) bool {
	if code, ok := shape.LaunchPrintedStatus(shellTool, input, text); ok && code != 0 {
		return false
	}
	if _, owns, limited := shape.LaunchLimit(shellTool, input); limited && !owns {
		return false
	}
	return wrapperRead(text)
}

func wrapperRead(text []byte) bool {
	out := gateout.Classify(shape.RunnerTest, gateout.Wrapper, text)
	return gateout.Runner(out.Parser) && summaryPass(out)
}

// truncatedPipe reports a hidden per-unit or delegated run whose pipe stage
// drops lines before the end (tail, head, grep, etc.), so an earlier failure
// may have been clipped before the summary we read (matching verify.tailedPerUnit).
func truncatedPipe(s *shape.Shape, parts bool) bool {
	return parts && s.MaskedBy != nil && (*s.MaskedBy == "tail" || !shape.MaskedByKeeps(*s.MaskedBy))
}

func summaryPass(out gateout.Output) bool { return out.Kind == "summary_pass" }
