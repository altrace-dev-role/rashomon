package wrap

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/rootio"
)

// Version is the version of a run's state file and of a Report.
const Version = 1

var (
	// ErrRoot reports a root that is no project's: not absolute, not a folder,
	// or so wide that it holds the person's home.
	ErrRoot = errors.New("wrap: root")
	// ErrState reports a folder that is no run Begin made and Save wrote.
	ErrState = errors.New("wrap: run folder")
	// ErrOrder reports a step taken before the one it needs, or taken twice.
	ErrOrder = errors.New("wrap: step out of order")
	// ErrSeal reports a run whose saved state is not the one its seal is of.
	ErrSeal = errors.New("wrap: the saved run was changed since it was begun")
	// ErrNoCommand reports a run with nothing to run.
	ErrNoCommand = errors.New("wrap: no command")
)

// A run's own folder and the file that carries the run between processes.
const (
	runPrefix = "rashomon-wrap-"
	stateFile = "state.json"
	maxState  = 512 << 20
)

// Program is a program for the caller to start.
type Program struct {
	Argv []string
	// Dir is the folder to start it in, "" for the caller's own.
	Dir string
	// Env is what to set over the caller's own environment.
	Env []string
	// Gate is the declared gate's id, "" for the run itself.
	Gate string
}

// Launch starts a program, waits for it and says how it ended. An error is a
// program that did not start: one that ended badly is an Ended. This package
// starts none itself (H-17).
type Launch func(Program) (Ended, error)

// Run is one run being observed: Begin, the caller's start of Agent's program,
// Settle, the caller's start of the gates it gives, Finish, Close. Save and Open
// carry it from one process to the next.
type Run struct {
	s state
	w *watch
	// seal is the digest of the state file as this process last wrote or read
	// it.
	seal string
}

// state is all of a run that the next process needs.
type state struct {
	V       int
	Dir     string
	Options Options
	// Missing are the programs no shim stands for.
	Missing []string
	Before  Tree
	// After is nil until the run has settled, and so are the next three.
	After *Tree
	Exit  *int
	Calls *Journal
	Due   []Program
}

// Begin makes the run's folder and shims and takes the first reading. Nothing
// is left behind when it fails.
func Begin(o Options) (*Run, error) {
	root, err := rootOf(o.Root)
	if err != nil {
		return nil, err
	}
	home, _ := os.UserHomeDir()
	if real, err := filepath.EvalSymlinks(home); err == nil {
		home = real
	}
	if why := baseline.WideRoot(root, home); why != "" {
		return nil, fmt.Errorf("%w: %s %s", ErrRoot, root, why)
	}
	if o.Root = root; o.Path == "" {
		o.Path = os.Getenv("PATH")
	}
	dir, err := runFolder(o.State)
	if err != nil {
		return nil, err
	}
	if rel, err := filepath.Rel(root, dir); err == nil && within(filepath.ToSlash(rel)) {
		o.Skip = append(slices.Clip(o.Skip), filepath.ToSlash(rel))
	}
	r := &Run{s: state{V: Version, Dir: dir, Options: o}, w: newWatch(o, head(root))}
	if r.s.Missing, err = r.w.writeShims(dir, o.Path); err != nil {
		return nil, errors.Join(err, r.Close())
	}
	r.s.Before = r.read()
	return r, nil
}

func (r *Run) read() Tree {
	o := r.s.Options
	return r.w.read(o.Root, o.Skip, o.Limits.orDefault(), o.now())
}

// rootOf is root with its links followed, so a path under it has one spelling.
func rootOf(root string) (string, error) {
	if !filepath.IsAbs(root) {
		return "", fmt.Errorf("%w: %q is not an absolute path", ErrRoot, root)
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrRoot, err)
	}
	if fi, err := os.Stat(real); err != nil || !fi.IsDir() {
		return "", fmt.Errorf("%w: %s is not a folder", ErrRoot, root)
	}
	return real, nil
}

// runFolder makes a new folder in the folder in.
func runFolder(in string) (string, error) {
	if in == "" {
		in = os.TempDir()
	}
	in, err := filepath.Abs(in)
	if err != nil {
		return "", err
	}
	if in, err = filepath.EvalSymlinks(in); err != nil {
		return "", err
	}
	if strings.ContainsRune(in, os.PathListSeparator) {
		return "", fmt.Errorf("wrap: no PATH can hold the folder %s", in)
	}
	return os.MkdirTemp(in, runPrefix+"*")
}

// Dir is the run's own folder.
func (r *Run) Dir() string { return r.s.Dir }

// Agent is the program to start for argv: as the caller would have, with the
// shims first on its PATH.
func (r *Run) Agent(argv []string) Program {
	list := filepath.Join(r.s.Dir, binDir)
	// An empty entry in a PATH is the folder a program is started in.
	if r.s.Options.Path != "" {
		list += string(os.PathListSeparator) + r.s.Options.Path
	}
	return Program{Argv: argv, Env: []string{"PATH=" + list}}
}

// Save writes the run to its folder for the next process. An agent that runs as
// the same user can write there too, so a run that stays in one process is
// never saved.
//
// The calls of a run that has settled are saved with their words masked and
// the rules they broke beside them (watch.forDisk), and what the shims wrote
// down, the words as they were run, is removed: from then on nothing in the
// folder holds a secret a command named.
func (r *Run) Save() error {
	s := r.s
	s.Calls = r.w.forDisk(s.Calls)
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := r.write(stateFile, string(b)); err != nil {
		return err
	}
	if r.seal = sum(b); s.Calls == nil {
		return nil
	}
	return os.RemoveAll(filepath.Join(r.s.Dir, callDir))
}

// Seal is the SHA-256, in hex, of the state file as Save wrote it or Open read
// it, "" before either. The state holds the words of the gates that will be
// run, the PATH they are run with and, once the run has settled, what the
// report is made from. The watched command, and what it left running, can write
// to the folder it is in: whoever starts that command keeps the seal where it
// cannot, gives it back to CheckSeal at each step, and takes the new one of each
// step that saves.
func (r *Run) Seal() string { return r.seal }

// CheckSeal is ErrSeal unless the state this run was opened from is the one
// seal is of. It judges the bytes Open read and reads none again.
func (r *Run) CheckSeal(seal string) error {
	if seal == "" || seal != r.seal {
		return ErrSeal
	}
	return nil
}

// write puts text in the run's folder under name, in the place of whatever is
// there and never through a link.
func (r *Run) write(name, text string) error {
	d, err := os.OpenRoot(r.s.Dir)
	if err != nil {
		return err
	}
	defer d.Close() //nolint:errcheck // nothing is written through it
	return rootio.ReplaceFile(d, name, 0o600, maxState, func(w io.Writer) error {
		_, err := io.WriteString(w, text)
		return err
	})
}

// Open reads back the run Save wrote in dir. Its options are the ones it began
// with, so an agent that edits the rules is judged by the old ones; only what a
// file cannot hold (Lang, Conflicts, Now) is o's.
//
// Close removes the folder, so one that does not say it is this run's is
// refused.
func Open(o Options, dir string) (*Run, error) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrState, err)
	}
	if !strings.HasPrefix(filepath.Base(real), runPrefix) {
		return nil, fmt.Errorf("%w: %s is not one", ErrState, dir)
	}
	b, err := regfile.ReadNoLink(filepath.Join(real, stateFile), maxState)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrState, err)
	}
	var s state
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrState, err)
	}
	if s.V != Version || s.Dir != real {
		return nil, fmt.Errorf("%w: %s holds version %d of the run in %q", ErrState, dir, s.V, s.Dir)
	}
	s.Options.Lang, s.Options.Conflicts, s.Options.Now = o.Lang, o.Conflicts, o.Now
	return &Run{s: s, w: newWatch(s.Options, s.Before.Head), seal: sum(b)}, nil
}

// Close removes the run's folder.
func (r *Run) Close() error { return os.RemoveAll(r.s.Dir) }

// Settle takes the second reading, once the run has ended with exit (nil when
// it has no status), and gives the gates the change asks for.
func (r *Run) Settle(exit *int) ([]Program, error) {
	if r.s.After != nil {
		return nil, fmt.Errorf("%w: the run has settled", ErrOrder)
	}
	after := r.read()
	// A clock set back during the run would put its end before its start.
	after.At = max(after.At, r.s.Before.At)
	r.s.After, r.s.Exit, r.s.Calls = &after, exit, readJournal(r.s.Dir, r.s.Missing)
	for _, d := range r.w.dueGates(diff(r.s.Before, after)) {
		if dir, ok := r.gateDir(d.Gate.Dir); ok && len(d.Gate.Argv) > 0 {
			r.s.Due = append(r.s.Due, Program{Argv: d.Gate.Argv, Dir: dir, Env: []string{"PATH=" + r.s.Options.Path}, Gate: d.ID})
		}
	}
	return r.s.Due, nil
}

// gateDir is a gate's folder, false for one outside the project.
func (r *Run) gateDir(dir string) (string, bool) {
	rel := path.Clean(dir)
	if rel == "." {
		return r.s.Options.Root, true
	}
	return filepath.Join(r.s.Options.Root, filepath.FromSlash(rel)), within(rel)
}

// WrapRun observes one run of argv from its start to the end of its gates, all
// in this process. A program that does not start is an error beside a report of
// what the tree shows, with no exit status. What the program prints is the
// caller's to pass on and is not read here.
func WrapRun(o Options, argv []string, launch Launch) (rep Report, err error) {
	if len(argv) == 0 {
		return Report{}, ErrNoCommand
	}
	r, err := Begin(o)
	if err != nil {
		return Report{}, err
	}
	defer func() { err = errors.Join(err, r.Close()) }()
	ended, failed := launch(r.Agent(argv))
	if failed != nil {
		ended.Exit = nil
	}
	due, err := r.Settle(ended.Exit)
	if err != nil {
		return Report{}, errors.Join(failed, err)
	}
	var gates []GateRun
	for _, p := range due {
		g := GateRun{Gate: p.Gate}
		if g.Ended, err = launch(p); err != nil {
			g.Err = err.Error()
		}
		gates = append(gates, g)
	}
	rep, err = r.Finish(gates)
	return rep, errors.Join(failed, err)
}
