// Package readers is the one table of the agents whose sessions this program
// can read from disk: where each keeps them and what reads them. A caller goes
// over All and names no agent, so an agent is added here and nowhere else.
package readers

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/trace/claudecode"
	"github.com/altrace-dev-role/rashomon/internal/trace/codex"
	"github.com/altrace-dev-role/rashomon/internal/trace/cursor"
	"github.com/altrace-dev-role/rashomon/internal/trace/gemini"
)

// Reader is one agent's sessions.
type Reader struct {
	// Agent is the agent's name as its events carry it (events.Agent.Name).
	Agent string
	// Roots are the folders under a home that the agent keeps sessions in, there
	// or not. An agent told by its own environment to keep them elsewhere is not
	// followed.
	Roots func(home string) []string
	// Read sends a session file's steps to fn, with what each call ran, named and
	// changed, and returns how many lines it stepped over as too long. A file may
	// name no session and no directory: those fields of a step are then "".
	Read func(r io.Reader, fn func(trace.Step)) (skipped int, err error)

	// files are the patterns, below a root, of the files that are each one
	// session. A root holds other files too: a second copy of a session, a
	// subagent's record, a repository the agent worked in.
	files []string
}

// All is every agent there is a reader for, a fresh slice each call.
func All() []Reader {
	return []Reader{
		{Agent: "claude-code", Roots: under(".claude/projects"), Read: claudecode.ReadContent, files: []string{"*/*.jsonl"}},
		{Agent: "codex", Roots: under(".codex/sessions"), Read: codex.ReadContent, files: []string{"*/*/*/rollout-*.jsonl"}},
		// The flat form is the older one.
		{Agent: "cursor", Roots: under(".cursor/projects"), Read: cursor.ReadContent,
			files: []string{"*/agent-transcripts/*.jsonl", "*/agent-transcripts/*/*.jsonl"}},
		// Beside each transcript_full.jsonl is a transcript.jsonl of the same
		// conversation.
		{Agent: "gemini", Roots: under(".gemini/antigravity/brain", ".gemini/antigravity-cli/brain", ".gemini/antigravity-ide/brain"),
			Read: gemini.ReadContent, files: []string{"*/.system_generated/logs/transcript_full.jsonl"}},
	}
}

// under is the folders rel below a home.
func under(rel ...string) func(string) []string {
	return func(home string) []string {
		out := make([]string, len(rel))
		for i, r := range rel {
			out[i] = filepath.Join(home, filepath.FromSlash(r))
		}
		return out
	}
}

// Sessions is the agent's session files under home, in name order by root. A
// root that is not there has none. One that is there and does not open is an
// error, returned with what the others have: no sessions found would say that
// there are none. A folder further down that does not open is passed over.
func (r Reader) Sessions(home string) ([]string, error) {
	var out []string
	var errs []error
	for _, root := range r.Roots(home) {
		if _, err := os.ReadDir(root); err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, err)
			}
			continue
		}
		var found []string
		for _, pattern := range r.files {
			// Below the root alone: a home's own name may read as a pattern.
			names, err := fs.Glob(os.DirFS(root), pattern)
			if err != nil {
				return nil, err
			}
			found = append(found, names...)
		}
		slices.Sort(found)
		for _, name := range found {
			out = append(out, filepath.Join(root, filepath.FromSlash(name)))
		}
	}
	return out, errors.Join(errs...)
}
