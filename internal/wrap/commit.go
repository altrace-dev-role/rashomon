package wrap

import (
	"fmt"
	"io"

	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/events/payload"
	"github.com/altrace-dev-role/rashomon/internal/gad"
)

// maxDiff bounds the staged diff read.
const maxDiff = 64 << 20

// EnforceVar is the variable a hook that stops commits (AddPreCommit with
// enforce) sets to "1" for the check it starts. The check then ends with
// status 1 for a staged change it could not read (ErrDiff) too: a change that
// can be made too large or too odd to read would else pass the hook unjudged
// (W7-Audit M7). A check started any other way stops nothing it could not
// read.
const EnforceVar = "RASHOMON_WRAP_ENFORCE"

// PreCommitCheck judges a staged change before it is a commit. staged is the
// output of git with StagedDiff's arguments, run in the root: git's account of
// the change, and no agent's.
//
// It runs no gate and has seen no command, so the rules about those are
// undecided. Each staged path is one event, then the commit is one that is
// declared and has not landed.
func PreCommitCheck(o Options, staged io.Reader) (Report, error) {
	root, err := rootOf(o.Root)
	if err != nil {
		return Report{}, err
	}
	o.Root = root
	b, err := io.ReadAll(io.LimitReader(staged, maxDiff+1))
	if err != nil {
		return Report{}, fmt.Errorf("%w: %w", ErrDiff, err)
	}
	if len(b) > maxDiff {
		return Report{}, fmt.Errorf("%w: over %d bytes", ErrDiff, maxDiff)
	}
	at := Moment{Head: head(root), At: o.now()().UnixMilli()}
	w := newWatch(o, at.Head)
	cs, err := w.staged(b)
	if err != nil {
		return Report{}, err
	}
	rec := record{o: o}
	for i := range cs {
		cs[i].seq = rec.add(events.ActLanded, "", at.At, cs[i].body(root))
	}
	rd := reading{by: gad.ByGit, point: atCommit, changes: cs}
	rd.stop = rec.add(events.ActDeclared, "", at.At, payload.Body{Cwd: root, Call: &payload.Call{Tool: "shell", Class: "exec", Command: "git commit"}})
	rep, err := w.report(rec, rd)
	if err != nil {
		return Report{}, err
	}
	rep.Before, rep.After = at, at
	rep.Limits = []string{
		"A change is counted whoever staged it: an agent or a person.",
		"Only what is staged was read. The rest of the working tree was not.",
		"No command was seen and no gate was run, so the rules about those are undecided.",
		"A commit made with --no-verify, or by a tool that runs no hooks, is not seen at all.",
	}
	return rep, nil
}
