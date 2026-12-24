// Package readers is the one table of the agents whose sessions this program
// can read from disk: where each keeps them and what reads them. A caller goes
// over All and names no agent, so an agent is added here and nowhere else.
package readers

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/linescan"
	"github.com/altrace-dev-role/rashomon/internal/report"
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
	// Compactions reads the compactions of a session file, one for each. It is
	// nil for an agent whose file marks none, which is not to say it had none.
	Compactions func(r io.Reader) ([]trace.Compaction, error)

	// cut is bytes every record Compactions reads holds as the agent writes
	// it, so a file with none of them is not handed to Compactions (the
	// package's Compactions); nil where no bytes mark one, and it always is.
	cut []byte

	// files are the patterns, below a root, of the files that are each one
	// session. A root holds other files too: a second copy of a session, a
	// subagent's record, a repository the agent worked in.
	files []string
	// folder is the name of the folder under a root that the sessions of a
	// directory are in, nil for an agent whose folders do not say. A dash in it
	// may have been a slash, so two directories can share one.
	folder func(dir string) string
}

// All is every agent there is a reader for, a fresh slice each call.
func All() []Reader {
	return []Reader{
		{Agent: "claude-code", Roots: under(".claude/projects"), Read: claudecode.ReadContent, files: []string{"*/*.jsonl"},
			Compactions: claudecode.Compactions, cut: claudecode.CompactionMark(), folder: dashed},
		{Agent: "codex", Roots: under(".codex/sessions"), Read: codex.ReadContent, files: []string{"*/*/*/rollout-*.jsonl"},
			Compactions: codex.Compactions, cut: codex.CompactionMark()},
		// The flat form is the older one.
		{Agent: "cursor", Roots: under(".cursor/projects"), Read: cursor.ReadContent,
			files:  []string{"*/agent-transcripts/*.jsonl", "*/agent-transcripts/*/*.jsonl"},
			folder: func(dir string) string { return strings.TrimLeft(dashed(dir), "-") }},
		// Beside each transcript_full.jsonl is a transcript.jsonl of the same
		// conversation.
		{Agent: "gemini", Roots: under(".gemini/antigravity/brain", ".gemini/antigravity-cli/brain", ".gemini/antigravity-ide/brain"),
			Read: gemini.ReadContent, files: []string{"*/.system_generated/logs/transcript_full.jsonl"}},
	}
}

// Compactions reads the compactions of a session file whose agent is not
// known: those of the first agent whose reader finds any, nil where none does.
// The file is read once for the bytes each agent marks a compaction with
// (Reader.cut), and then by the reader of an agent whose bytes it holds and by
// no other. One agent's reader decodes every line of a file, so asked of each
// agent's reader in turn, a long session of another agent's was decoded whole
// to find nothing; a file that marks no compaction is now read once and
// decoded by none.
func Compactions(f io.ReadSeeker) ([]trace.Compaction, error) {
	all := All()
	held := make([]bool, len(all))
	sc := linescan.New(f, report.TranscriptInitialBuffer, report.TranscriptMaxLine)
	for sc.Scan() {
		for i, r := range all {
			held[i] = held[i] || r.Compactions != nil && bytes.Contains(sc.Bytes(), r.cut)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	for i, r := range all {
		if !held[i] {
			continue
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		if cuts, err := r.Compactions(f); err != nil || len(cuts) > 0 {
			return cuts, err
		}
	}
	return nil, nil
}

// dashed is dir with a dash for every byte that is not a letter or a digit.
func dashed(dir string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, dir)
}

// place is the folder file is in below the first of the agent's roots that
// holds it, "" for a file of none.
func (r Reader) place(home, file string) string {
	for _, root := range r.Roots(home) {
		if rel, ok := strings.CutPrefix(file, root+string(filepath.Separator)); ok {
			first, _, _ := strings.Cut(rel, string(filepath.Separator))
			return first
		}
	}
	return ""
}

// Named reports whether the folder of file, one of Sessions', is the one the
// agent keeps dir's own sessions in, and could hold a session of a directory
// below dir. An agent whose folders say nothing could hold either and names
// neither. It opens no file.
func (r Reader) Named(home, file, dir string) (own, below bool) {
	if r.folder == nil {
		return false, true
	}
	name, at := r.folder(dir), r.place(home, file)
	return at == name, strings.HasPrefix(at, name+"-")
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
