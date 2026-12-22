package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/rootio"
)

// beforeSetupWrite runs just before graph index creates the configuration it
// inferred, with the root: a variable so a test can put a racing writer's
// file on the name between the read that found none and the create.
var beforeSetupWrite = func(string) {}

// maxLeftNamed is how many left-out paths graph index names, one to a line;
// past it one line counts the rest.
const maxLeftNamed = 20

// setup is the configuration graph index builds root under, and what it
// still owes the disk: inf is nil when a file at the configuration's name
// supplied cfg, and is what graphWriteConfig writes when index.Infer did.
type setup struct {
	cfg index.Config
	inf *index.Inferred
}

// graphConfig is the configuration graph index builds root under, and it
// writes nothing. When root has a configuration file, or anything at its
// name that index.ReadConfig refuses, it is ReadConfig's answer. When nothing
// is there, index.Infer infers one: each unit is named with the manifest and
// rule it came from, each path left out is named up to maxLeftNamed, and the
// configuration is the one the file would hold, which is inf.Config: Infer
// sets the service map and the knowledge list to an empty map and an empty
// slice, not nil, and a read of the file's "{}" and "[]" gives the same, as
// the units' module lists are empty or full, never nil. That a read of the
// inferred bytes equals inf.Config is held by
// TestInferredBytesReadAsTheInferredConfig in internal/graph/index; if it
// ever did not, graphIndex would build a second time under the file's read,
// and the index would still be the file's. A unit-less or over-cap
// inference is an error and nothing is written.
// The disk is written by graphWriteConfig, only after the index has been
// built under this configuration, so an index that cannot be built leaves
// nothing behind.
// The person-typed `rashomon graph` reaches here through graphIndex, and so
// does the plugin's sync hook (syncRoot), only at a git root with no index,
// no .rashomon/graph.json and no first-run record.
func graphConfig(root string, stdout io.Writer) (setup, error) {
	cfg, err := index.ReadConfig(root)
	if !errors.Is(err, fs.ErrNotExist) {
		return setup{cfg: cfg}, err
	}
	inf, err := index.Infer(root)
	for _, u := range inf.Units {
		fmt.Fprintf(stdout, "inferred unit %s (%s) from %s: %s\n", shown(u.Path), u.Lang, shown(u.From), u.Rule)
	}
	for _, l := range inf.Left[:min(len(inf.Left), maxLeftNamed)] {
		fmt.Fprintf(stdout, "left out %s: %s\n", shown(l.Path), shown(l.Why))
	}
	if n := len(inf.Left) - maxLeftNamed; n > 0 {
		fmt.Fprintf(stdout, "left out %d more path(s)\n", n)
	}
	if err != nil {
		return setup{}, err
	}
	return setup{cfg: inf.Config, inf: &inf}, nil
}

// graphWriteConfig writes what graphConfig inferred, once the index has been
// built under it: .rashomon/.gitignore is created where nothing is at that
// name, through no link, as the configuration is (graph.EnsureIgnore); it
// stays if the configuration's create is then refused, and where it cannot
// be made, nothing is created. The configuration is created by
// rootio.CreateFile, which writes only where nothing is at the name and
// through no link, so a person's file, or a racing writer's, is read and
// never overwritten; then the file is read back as any configuration is, and
// that is the configuration it returns, which graphIndex builds again under
// when it is not the one the index was built under. The bool is true only
// when this run created the file, and stays true with an error from reading
// it back, so a file this run made is one graphUnwrite can take back; it is
// never true for a file that was already there.
func graphWriteConfig(root string, inf *index.Inferred, stdout io.Writer) (index.Config, bool, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return index.Config{}, false, err
	}
	defer r.Close() //nolint:errcheck // the root holds no write of its own
	if err := graph.EnsureIgnore(r); err != nil {
		return index.Config{}, false, err
	}
	beforeSetupWrite(root)
	err = rootio.CreateFile(r, filepath.FromSlash(index.ConfigFile), 0o644, index.MaxConfigBytes, func(w io.Writer) error {
		_, err := w.Write(inf.Bytes)
		return err
	})
	var left *rootio.LeftError
	switch {
	case errors.Is(err, fs.ErrExist):
		cfg, rerr := index.ReadConfig(root)
		if errors.Is(rerr, fs.ErrNotExist) {
			return cfg, false, fmt.Errorf("%w; it is a link to nothing, and rashomon writes no file through a link", err)
		}
		fmt.Fprintf(stdout, "not written: %s appeared before the write; reading it\n", index.ConfigFile)
		return cfg, false, rerr
	case errors.As(err, &left):
		fmt.Fprintf(stdout, "warning: %s was left beside the configuration; remove it\n", shown(filepath.ToSlash(left.Temp)))
	case err != nil:
		return index.Config{}, false, err
	}
	fmt.Fprintf(stdout, "wrote %s: %d unit(s); review it, then commit it\n", index.ConfigFile, len(inf.Units))
	siblingLine(root, stdout)
	cfg, err := index.ReadConfig(root)
	return cfg, true, err
}

// graphUnwrite takes back the configuration graphWriteConfig created, when
// the index that was to stand beside it could not be saved. The run has said
// it wrote the file, and the plugin's hook has not yet recorded that it did;
// taking the file back leaves the root as the run found it, so the next run
// is a first run again and writes, indexes and records as one. It removes
// the file only while it is still a regular file holding want, the bytes this
// run wrote, so a file anyone changed since is left as it is; and it is
// called only for a file this run created, never for one that was there
// before. The result is cause with one clause saying what became of the
// file, so the error stays the one that stopped the run (errors.Is,
// errors.As). .rashomon/.gitignore stays, as graphWriteConfig says.
func graphUnwrite(root string, want []byte, cause error) error {
	r, err := os.OpenRoot(root)
	if err != nil {
		return fmt.Errorf("%w; %s, written by this run, could not be taken back: %v", cause, index.ConfigFile, err)
	}
	defer r.Close() //nolint:errcheck // the root holds no write of its own
	name := filepath.FromSlash(index.ConfigFile)
	ours, err := rootHolds(r, name, want)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return cause
	case err != nil:
		return fmt.Errorf("%w; %s, written by this run, could not be read to take it back: %v", cause, index.ConfigFile, err)
	case !ours:
		return fmt.Errorf("%w; %s changed after this run wrote it, so it is left as it is", cause, index.ConfigFile)
	}
	if err := r.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w; %s, written by this run, could not be removed: %v", cause, index.ConfigFile, err)
	}
	return fmt.Errorf("%w; the index was not saved, so %s, written by this run, was removed again", cause, index.ConfigFile)
}

// rootHolds is whether name, under r, is a regular file holding exactly want.
// It reads at most one byte more than want, so a file of any size costs
// little.
func rootHolds(r *os.Root, name string, want []byte) (bool, error) {
	fi, err := r.Lstat(name)
	if err != nil {
		return false, err
	}
	if !fi.Mode().IsRegular() || fi.Size() != int64(len(want)) {
		return false, nil
	}
	f, err := r.Open(name)
	if err != nil {
		return false, err
	}
	defer f.Close() //nolint:errcheck // a read-only handle
	got, err := io.ReadAll(io.LimitReader(f, int64(len(want))+1))
	if err != nil {
		return false, err
	}
	return bytes.Equal(got, want), nil
}

// siblingLine prints, on the run that wrote an inferred configuration, how
// many other git repositories sit beside root and the command that indexes
// them together with it (SIBLINGS1); nothing when none does. It names no
// repository: the agent may run the verb, and a name would reach the model.
// The command's directory is one shell word (shellWord), so it pastes back
// whole when the path holds a space; a path holding a character that does
// not print stays Go-quoted, as shown has it, and is never printed raw.
func siblingLine(root string, stdout io.Writer) {
	parent, n := index.Siblings(root)
	word := shown(parent)
	if word == parent {
		word = shellWord(parent)
	}
	switch {
	case n == 1:
		fmt.Fprintf(stdout, "graph: 1 other git repository sits beside this one in %s; `rashomon graph index %s` indexes them together in one graph.\n", shown(parent), word)
	case n > 1:
		fmt.Fprintf(stdout, "graph: %d other git repositories sit beside this one in %s; `rashomon graph index %s` indexes them together in one graph.\n", n, shown(parent), word)
	}
}
