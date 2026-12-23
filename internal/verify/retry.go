package verify

import (
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// Repeated failures of one command line, read from the record alone: what
// identical-retry says after a failure (RetryAt) and what subtask-gate says
// before a push or a pull request (Unrecovered). A line is one keyed digest of
// the input as it ran, in one directory; no text of a command is read here,
// since none is recorded.

// FailedLine is one command line whose runs failed with no passing run of the
// same line after the first of them.
type FailedLine struct {
	// Digest is the line's keyed digest, which the script name is kept under.
	Digest string
	// Program is the line's recorded program, "" for none.
	Program string
	// Class is the line's verb class (shape's vocabulary).
	Class string
	// Failures are the seqs the failed runs' executions landed at, ascending.
	Failures []int64
	// ProgramPassed reports another line of the same program that passed after
	// the first of Failures, so "no passing run" is false of the program where
	// it is true of the line.
	ProgramPassed bool
	// Written are the paths written between the last two failures, as the
	// record names them, and Unnamed the calls there that may have written a
	// file it cannot name. RetryAt alone fills them.
	Written []slot.Path
	Unnamed int
}

// triedLine is one Bash call that ended in the foreground, as the two readers
// here order it.
type triedLine struct {
	id      string
	seq     int64
	digest  string
	cwd     string
	program string
	class   string
	passed  bool
}

// same reports two runs of one line: the same digest in the same directory.
func (r triedLine) same(o triedLine) bool { return r.digest == o.digest && r.cwd == o.cwd }

// triedLines is run's foreground Bash calls that passed or failed, in the order
// their executions landed, up to and including seq limit. A call left out says
// neither: a probe, one still running in the background, one the person
// stopped, one whose execution is not in the ordered stream, and an exit of
// 126 or 127, which the shell gives for a command it could not start.
func triedLines(run *store.Run, picked map[string]*store.Execution, limit int64) []triedLine {
	var out []triedLine
	for i := range run.Declarations {
		d := &run.Declarations[i]
		if d.ToolName != "Bash" || d.Probe {
			continue
		}
		e := picked[d.ToolUseID]
		if e == nil || e.Seq == nil || *e.Seq > limit || e.Backgrounded {
			continue
		}
		passed := e.Outcome == store.ExecOK
		if !passed && !failedToPass(e) {
			continue
		}
		r := triedLine{id: d.ToolUseID, seq: *e.Seq, digest: d.Shape.Digest, cwd: d.CWDDigest, class: d.Shape.VerbClass, passed: passed}
		if e.ExecutedDigest != "" {
			r.digest = e.ExecutedDigest
		}
		if r.digest == "" {
			continue
		}
		if d.Shape.Program != nil {
			r.program = *d.Shape.Program
		}
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b triedLine) int { return int(a.seq - b.seq) })
	return out
}

// failedToPass reports an execution that ran and failed: not one the person
// stopped, and not one the shell could not start.
func failedToPass(e *store.Execution) bool {
	return e.Outcome == store.ExecFailed && (e.ExitCode == nil || *e.ExitCode != 126 && *e.ExitCode != 127)
}

// failuresTo is the line of runs[at], a failed run, with every failure of it
// since its last pass.
func failuresTo(runs []triedLine, at int) FailedLine {
	last := runs[at]
	f := FailedLine{Digest: last.digest, Program: last.program, Class: last.class}
	first := at
	for i := at; i >= 0; i-- {
		if !runs[i].same(last) {
			continue
		}
		if runs[i].passed {
			break
		}
		f.Failures = append(f.Failures, runs[i].seq)
		first = i
	}
	slices.Reverse(f.Failures)
	f.ProgramPassed = slices.ContainsFunc(runs[first:], func(r triedLine) bool { return r.passed && r.program == last.program })
	return f
}

// RetryAt is the line of the call toolUseID, whose failed execution landed at
// seq landed, when the same line also failed before it with no passing run
// between; false for any other call. It names what was written between the last
// two failures.
func RetryAt(run *store.Run, toolUseID string, landed int64) (FailedLine, bool) {
	if run == nil {
		return FailedLine{}, false
	}
	picked := pickExecutions(run)
	runs := triedLines(run, picked, landed)
	at := len(runs) - 1
	if at < 0 || runs[at].id != toolUseID || runs[at].seq != landed || runs[at].passed {
		return FailedLine{}, false
	}
	f := failuresTo(runs, at)
	if len(f.Failures) < 2 {
		return FailedLine{}, false
	}
	f.Written, f.Unnamed = writtenBetween(run, picked, f.Failures[len(f.Failures)-2], landed, toolUseID)
	return f, true
}

// Unrecovered is every line whose latest run failed, the most recent failure
// first. A line of a class that builds and runs nothing is left out: a grep
// that matched nothing and a git or gh call that was refused exit non-zero as
// an answer, and neither is work left broken.
func Unrecovered(run *store.Run, limit int64) []FailedLine {
	if run == nil {
		return nil
	}
	runs := triedLines(run, pickExecutions(run), limit)
	var out []FailedLine
	for at := len(runs) - 1; at >= 0; at-- {
		last := runs[at]
		if last.passed || answers(last.class) || slices.ContainsFunc(runs[at+1:], last.same) {
			continue
		}
		out = append(out, failuresTo(runs, at))
	}
	return out
}

// answers reports a verb class whose non-zero exit is an answer rather than
// failed work.
func answers(class string) bool {
	switch class {
	case shape.VerbRead, shape.VerbWrite, shape.VerbNetwork, shape.VerbVCS:
		return true
	}
	return false
}

// writtenBetween is the paths written strictly between two seqs, each once in
// first-write order, and the count of calls there that may have written a file
// the record cannot name: a write appendWrites cannot name, a path outside the
// slot's shape, and a call with no execution, which nothing says ran. A file
// tool that failed wrote nothing. The call self is no write between its own
// runs.
func writtenBetween(run *store.Run, picked map[string]*store.Execution, from, to int64, self string) (paths []slot.Path, unnamed int) {
	for i := range run.Declarations {
		d := &run.Declarations[i]
		e := picked[d.ToolUseID]
		if d.ToolUseID == self || d.ToolName != "Bash" && e != nil && e.Outcome != store.ExecOK {
			continue
		}
		writes, blind := appendWrites(nil, nil, d, e)
		within := func(seq int64) bool { return seq > from && seq < to }
		missed := slices.ContainsFunc(blind, within)
		for _, w := range writes {
			if w.Path == nil || !within(w.Seq) {
				continue
			}
			p := slot.Path(*w.Path)
			switch {
			case e == nil || p.ValidateShape() != nil:
				missed = true
			case !slices.Contains(paths, p):
				paths = append(paths, p)
			}
		}
		if missed {
			unnamed++
		}
	}
	return paths, unnamed
}
