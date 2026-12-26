package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/altrace-ai/rashomon/internal/platform"
)

// executablePath is os.Executable: a variable so a test can name the binary.
var executablePath = os.Executable

// notSyncedError is a graph index that could not be built for want of a pgraph
// sync, in the words a person can act on: the sync's lines (notSyncedWords),
// then the one that needs none. It unwraps to the build's own error,
// so errors.Is(err, platform.ErrNotSynced) holds. Its words are made when it
// is printed, not when it is made: the plugin's sync hook swallows this
// error, and then nothing looks up where the binary is.
// It says nothing of what was or was not written: graph knowledge import
// reaches a build after it has written the rows it imports.
type notSyncedError struct {
	root string
	err  error
}

func (e *notSyncedError) Unwrap() error { return e.err }

func (e *notSyncedError) Error() string {
	return notSyncedWords(e.root, os.Args[0], pgraphFound()) +
		"\nOr index it now from its source, with no pgraph and no call proven:\n  " +
		typedName(os.Args[0]) + " graph index " + flagSource + " " + pathWord(e.root)
}

// indexError is err as graph index reports a failed build: a missing pgraph
// sync is a notSyncedError, and any other error is itself.
func indexError(root string, err error) error {
	if errors.Is(err, platform.ErrNotSynced) {
		return &notSyncedError{root: root, err: err}
	}
	return err
}

// pgraphName is the file the pgraph program is called on this system.
func pgraphName() string {
	if runtime.GOOS == "windows" {
		return "pgraph.exe"
	}
	return "pgraph"
}

// pgraphBeside is the full path of the pgraph file that sits in the directory
// of the running binary, where install.sh puts it, or "" when none is there.
func pgraphBeside() string {
	exe, err := executablePath()
	if err != nil {
		return ""
	}
	p := filepath.Join(filepath.Dir(exe), pgraphName())
	if fi, err := os.Stat(p); err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	return p
}

// pgraphOnPath is the full path of the pgraph a shell would start by its bare
// name: the first regular file of that name, one that may be run, in the
// directories PATH lists, or "" when there is none. It reads the directories
// itself, since this binary links no package that starts a process (H-17). A
// directory PATH gives as empty or relative is passed over, as os/exec does:
// what is there depends on where the person stands when they type the line.
func pgraphOnPath() string {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		p := filepath.Join(dir, pgraphName())
		fi, err := os.Stat(p)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		if runtime.GOOS == "windows" || fi.Mode().Perm()&0o111 != 0 {
			return p
		}
	}
	return ""
}

// pgraphFound is the word to run pgraph by: the path of the one beside this
// binary, else the bare name where PATH has one, else "".
func pgraphFound() string {
	if p := pgraphBeside(); p != "" {
		return p
	}
	if pgraphOnPath() != "" {
		return "pgraph"
	}
	return ""
}

// notSyncedWords is what a person is told when the index cannot be built
// because pgraph has not synced the repository: why, in plain words, and
// the lines to type, each as typed. started is the name this program was
// started by, which is the word to run it again by (typedName); beside is the
// word to run pgraph by where it is on this machine (pgraphFound), or "". With
// it, the lines are its sync of root and the same graph index again. With
// none, pgraph is not on this machine as far as rashomon can tell, so the
// first line installs it, as the docs do, and the sync is by its bare name.
// A path is one shell word, as the sibling line has it (pathWord).
func notSyncedWords(root, started, beside string) string {
	var b strings.Builder
	b.WriteString("Go code is read through pgraph, and pgraph has not synced this repository, so no index was built.\n")
	again := typedName(started) + " graph index " + pathWord(root)
	if beside != "" {
		b.WriteString("Type these two lines, in this order:\n")
		b.WriteString("  " + pathWord(beside) + " sync " + pathWord(root) + "\n")
	} else {
		b.WriteString("pgraph is not beside rashomon. Type these three lines, in this order:\n")
		b.WriteString("  " + platform.PgraphInstall + "\n")
		b.WriteString("  pgraph sync " + pathWord(root) + "\n")
	}
	b.WriteString("  " + again)
	return b.String()
}

// pathWord is p as one word a shell takes back whole: as shown prints it
// when it holds a character that does not print, which stays Go-quoted and is
// never printed raw, else as shellWord quotes it.
func pathWord(p string) string {
	if w := shown(p); w != p {
		return w
	}
	return shellWord(p)
}
