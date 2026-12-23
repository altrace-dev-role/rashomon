// Package wrap observes a session from outside it, for an agent that has no
// lifecycle hooks: one told things over MCP, or a command-line agent. It reads
// the working tree before and after a command (WrapRun), or git's own account
// of a staged change (PreCommitCheck), judges the rules and gates that bind
// against what it read, and gives what it saw as canonical events and as D
// (internal/gad). It has no input for an agent's account of itself.
//
// What it can and cannot say:
//
//   - It sees the run's window and not a hand. A person who edits during the
//     run is in the difference too.
//   - It compares two moments. A file changed and put back between them is not
//     seen.
//   - It runs as the same user as the agent, so an agent set on it could forge
//     the journal of commands. It is a witness, not a sandbox.
//   - A reading that did not cover everything a rule names can report a break
//     and never a hold (gad.Observation.Partial).
//
// It starts no process and opens no socket (H-17, TRU-40): the program is
// started by the caller's Launch, or by the script WrapperScript writes.
package wrap

import (
	"time"

	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Options is what a run is observed with.
type Options struct {
	// Root is the project's root, an absolute path.
	Root string
	// Repo is the repository's graph id, "" when it has none.
	Repo    string
	Session string
	Agent   events.Agent
	// Spec and Rows are G as the caller read them. They are kept from before
	// the run, so an agent that edits the rules is judged by the old ones.
	Spec *spec.Compiled
	Rows []knowledge.Row
	// Skip are root-relative paths left out, the caller's own files.
	Skip []string
	// Lang is the language of a file, by its root-relative path. Without it a
	// rule that names languages is undecided.
	Lang func(rel string) (name string, ok bool) `json:"-"`
	// Conflicts reads the graph's conflicts that the change to these files
	// made: one that was there before is not the run's, and the caller is the
	// only one that can tell. Without it the rules only the graph can judge are
	// undecided.
	Conflicts func(changed []string) ([]verify.ConflictRow, error) `json:"-"`
	Limits    Limits
	Now       func() time.Time `json:"-"`
	// State is the folder a run's own folder is made in, "" for the system's
	// temporary one.
	State string
	// Path is the PATH the run gets after the shims, "" for this process's.
	Path string
}

func (o Options) now() func() time.Time {
	if o.Now == nil {
		return time.Now
	}
	return o.Now
}

// Limits bound a reading of the tree. A zero field is its default.
type Limits struct {
	Files int           // files in the tree, 200,000
	Bytes int64         // bytes of one file read, 32 MiB
	Time  time.Duration // one reading of the tree, a minute
}

func (l Limits) orDefault() Limits {
	if l.Files == 0 {
		l.Files = 200_000
	}
	if l.Bytes == 0 {
		l.Bytes = 32 << 20
	}
	if l.Time == 0 {
		l.Time = time.Minute
	}
	return l
}
