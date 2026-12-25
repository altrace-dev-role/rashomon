package codex

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// Verdict is what the text of an answer says about how the call ended. The zero
// Verdict is no verdict: it is not a success.
type Verdict struct {
	// Exit is the command's exit status, nil when the text gives none.
	Exit *int
	// Failed: the text says the call did not succeed.
	Failed bool
	// Running: the command had not ended when the answer was written.
	Running bool
	// Denied says who refused the call.
	Denied trace.Denial
	// Error is the kind of tool error.
	Error trace.ToolError
}

// headerLines bounds the header Codex writes over a command's output.
const headerLines = 8

// Judge reads the verdict out of an answer's text: the exit status in the
// header over a command's output, the one in the JSON apply_patch answers with,
// or the opening Codex writes when a tool could not do what it was asked. A
// command's own output is never read, so a command that prints another
// program's exit status is not judged by it.
func Judge(text string) Verdict { return judge("", text) }

// judge is Judge of the answer to a call that ran command, "" for one that is
// not known.
func judge(command, text string) Verdict {
	if _, exit, ok := wrapped(text); ok {
		return Verdict{Exit: exit, Failed: exit != nil && *exit != 0}
	}
	if v, ok := header(text); ok {
		return v
	}
	return refused(command, text)
}

func header(text string) (v Verdict, ok bool) {
	n := 0
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		if n++; n > headerLines {
			return Verdict{}, false
		}
		if line == "Output:" {
			return v, true
		}
		if strings.HasPrefix(line, "Process running with session ID ") {
			v.Running = true
		}
		for _, opening := range []string{"Exit code: ", "Process exited with code "} {
			if s, found := strings.CutPrefix(line, opening); found {
				if code, err := strconv.Atoi(s); err == nil {
					v.Exit, v.Failed = &code, code != 0
				}
			}
		}
	}
	return Verdict{}, false
}

// wrapped reads the JSON object apply_patch answers with: its words, and the
// exit status beside them.
func wrapped(text string) (output string, exit *int, ok bool) {
	if !strings.HasPrefix(text, "{") {
		return "", nil, false
	}
	var w struct {
		Output   *string `json:"output"`
		Metadata struct {
			ExitCode *int `json:"exit_code"`
		} `json:"metadata"`
	}
	if json.Unmarshal([]byte(text), &w) != nil || w.Output == nil {
		return "", nil, false
	}
	return *w.Output, w.Metadata.ExitCode, true
}

// refusalLen is how much of an answer is read for the words of a refusal; what
// follows can quote the file or the command.
const refusalLen = 400

// reason is where the reason of a refusal starts in an answer. Codex writes the
// command before it, "exec_command failed for `CMD`: REASON", and a command may
// hold any words, those of a refusal and of a sign that ends one ("`: ") too. A
// reason may hold that sign as well, so the command ends at the first one after
// its own words, which Codex may write with the shell it ran them by around
// them. Where the command is not known, or not written as it was sent, what
// stands before the last sign is not read for a reason, and an answer with no
// sign has none.
func reason(command, text string) string {
	if strings.HasPrefix(text, "exec_command failed for `") || strings.HasPrefix(text, "write_stdin failed for `") {
		i := strings.LastIndex(text, "`: ")
		if at := strings.Index(text, command); command != "" && at >= 0 {
			if end := strings.Index(text[at+len(command):], "`: "); end >= 0 {
				i = at + len(command) + end
			}
		}
		if i < 0 {
			return ""
		}
		text = text[i+len("`: "):]
	}
	return text[:min(len(text), refusalLen)]
}

// refused reads the opening of an answer to a call Codex could not carry out.
// The words of a refusal by the person or by the approval settings are Codex's
// source's; the rest were read in real rollouts.
func refused(command, text string) Verdict {
	t := text[:min(len(text), refusalLen)]
	v := Verdict{Failed: true}
	switch {
	case strings.HasPrefix(t, "apply_patch verification failed: "):
		switch {
		case strings.Contains(t, "Failed to find expected lines"), strings.Contains(t, "Failed to find context"):
			v.Error = trace.ErrorEditNotFound
		case strings.Contains(t, "Failed to read file"):
			v.Error = trace.ErrorNoSuchFile
		case strings.Contains(t, "invalid patch"), strings.Contains(t, "invalid hunk"):
			v.Error = trace.ErrorBadInput
		}
	case strings.HasPrefix(t, "failed to parse function arguments"):
		v.Error = trace.ErrorBadInput
	case strings.HasPrefix(t, "exec_command failed"), strings.HasPrefix(t, "write_stdin failed"), strings.HasPrefix(t, "patch rejected"):
		switch why := reason(command, text); {
		case strings.Contains(why, "approval settings"):
			v.Denied = trace.DeniedByRule
		case strings.Contains(why, "rejected by user"):
			v.Denied = trace.DeniedByPerson
		case strings.Contains(why, "SandboxDenied"):
			v.Denied = trace.DeniedOther
		}
	default:
		return Verdict{}
	}
	return v
}
