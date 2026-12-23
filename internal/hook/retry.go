package hook

import (
	"errors"

	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// failedBash reports a Bash call that ran, failed and landed: the one call
// that can raise identical-retry. A call the person stopped did not fail, and
// an exit of 126 or 127 is a command the shell could not start, whose fix is
// its spelling.
func (p *Post) failedBash() bool {
	return p.event == FailureEvent && p.landedSeq > 0 && p.toolName == "Bash" && !p.backgrounded && !p.interrupted &&
		(p.exitCode == nil || *p.exitCode != 126 && *p.exitCode != 127)
}

// retry is identical-retry's finding for this call, read from run: the line
// it ran also failed before, with no passing run of it between. The script it
// ran is kept for a later note first, whatever this call raises
// (RecordFailedScript), at record scope v5 only: v4 keeps no path in the
// clear, and its notes name the program.
func (p *Post) retry(run *store.Run) (steer.Finding, bool) {
	if run == nil || !p.failedBash() {
		return steer.Finding{}, false
	}
	line, again := verify.RetryAt(run, p.toolUseID, p.landedSeq)
	script := ""
	if p.scopeV5 {
		if script = scriptOf(p.toolName, p.toolInput, p.cwd); script != "" {
			RecordFailedScript(p.st.Root(), p.sessionID, p.ranDigest(run), script)
		}
	}
	if !again {
		return steer.Finding{}, false
	}
	m, ok := retryMessage(line, script)
	if !ok {
		return steer.Finding{}, false
	}
	n := len(line.Failures)
	priority, _ := pattern.Priority(pattern.IdenticalRetry)
	f := steer.Finding{Pattern: pattern.IdenticalRetry, Key: line.Digest, Priority: priority, MaxLevel: steer.LevelNudge,
		StopForm: steer.StopFormNone, Message: m, Evidence: []int64{line.Failures[n-2], line.Failures[n-1]},
		AfterSeq: p.landedSeq, AgentID: p.agentID}
	return f, f.Check() == nil
}

// ranDigest is the digest this call's execution was recorded under, the key
// verify reads its line by; "" where the record holds none.
func (p *Post) ranDigest(run *store.Run) string {
	for i := len(run.Executions) - 1; i >= 0; i-- {
		if e := &run.Executions[i]; e.Seq != nil && *e.Seq == p.landedSeq {
			return e.ExecutedDigest
		}
	}
	return ""
}

// retryMessage is line's note, by its script where one is named, else by its
// program; false where neither can be said. A program whose other line passed
// since is not named: "no passing run" would be false of it.
func retryMessage(line verify.FailedLine, script string) (render.Message, bool) {
	count, calls := slot.Count(len(line.Failures)), slot.Count(line.Unnamed)
	list := slot.NewPathList(line.Written, line.Unnamed)
	var writes, unnamed, none any
	switch {
	case script != "":
		s := slot.Path(script)
		writes = render.IdenticalRetryScriptWritesBinding{Script: s, Count: count, Paths: list}
		unnamed = render.IdenticalRetryScriptUnnamedBinding{Script: s, Count: count, Calls: calls}
		none = render.IdenticalRetryScriptBinding{Script: s, Count: count}
	case line.Program != "" && !line.ProgramPassed:
		p := slot.Program(line.Program)
		writes = render.IdenticalRetryProgramWritesBinding{Program: p, Count: count, Paths: list}
		unnamed = render.IdenticalRetryProgramUnnamedBinding{Program: p, Count: count, Calls: calls}
		none = render.IdenticalRetryProgramBinding{Program: p, Count: count}
	default:
		return render.Message{}, false
	}
	b := none
	switch {
	case len(line.Written) > 0:
		b = writes
	case line.Unnamed > 0:
		b = unnamed
	}
	m, err := render.New(pattern.IdenticalRetry, b)
	if errors.Is(err, slot.ErrNoPathsLeft) {
		// Every path written reads as a secret: the calls are counted, never
		// said to be none.
		line.Unnamed += len(line.Written)
		line.Written = nil
		return retryMessage(line, script)
	}
	return m, err == nil
}
