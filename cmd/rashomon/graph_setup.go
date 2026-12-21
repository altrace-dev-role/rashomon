package main

import (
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

// graphConfig is the configuration graph index builds root under. When root
// has a configuration file, or anything at its name that index.ReadConfig
// refuses, it is ReadConfig's answer and nothing is written. When nothing is
// there, index.Infer infers one: each unit is named with the manifest and
// rule it came from, each path left out is named up to maxLeftNamed, and the
// file is created by rootio.CreateFile, which writes only where nothing is
// at the name and through no link, so a person's file, or a racing
// writer's, is read and never overwritten; then the file is read back as
// any configuration is. A unit-less or over-cap inference writes nothing.
// Before the create, .rashomon/.gitignore is created where nothing is at
// that name, through no link, as the create goes through none
// (graph.EnsureIgnore); it stays if the create is then refused, and where
// it cannot be made, nothing is created.
// The person-typed `rashomon graph` reaches here through graphIndex, and so
// does the plugin's sync hook (syncRoot), only at a git root with no index,
// no .rashomon/graph.json and no first-run record.
func graphConfig(root string, stdout io.Writer) (index.Config, error) {
	cfg, err := index.ReadConfig(root)
	if !errors.Is(err, fs.ErrNotExist) {
		return cfg, err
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
		return index.Config{}, err
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return index.Config{}, err
	}
	defer r.Close() //nolint:errcheck // the root holds no write of its own
	if err := graph.EnsureIgnore(r); err != nil {
		return index.Config{}, err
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
			return cfg, fmt.Errorf("%w; it is a link to nothing, and rashomon writes no file through a link", err)
		}
		fmt.Fprintf(stdout, "not written: %s appeared before the write; reading it\n", index.ConfigFile)
		return cfg, rerr
	case errors.As(err, &left):
		fmt.Fprintf(stdout, "warning: %s was left beside the configuration; remove it\n", shown(filepath.ToSlash(left.Temp)))
	case err != nil:
		return index.Config{}, err
	}
	fmt.Fprintf(stdout, "wrote %s: %d unit(s); review it, then commit it\n", index.ConfigFile, len(inf.Units))
	siblingLine(root, stdout)
	return index.ReadConfig(root)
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
