package graph

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/rootio"
)

// IgnoreFile is the git ignore file rashomon creates in a repository's
// .rashomon folder, and IgnoreLines what it holds (rulings 53, 77 and 217
// item 6): the index, which every save heads with the commit of HEAD, so a
// tracked one changes after each commit; the imported rows, read from files
// the person names, which may sit outside git; and the temporary files a
// write cut short leaves beside its target, .<name>.tmp-<random> (rootio's
// temporaries). graph.json is not named: the person reviews and commits it.
// The file does not name itself, so a team commits it once beside
// graph.json.
const (
	IgnoreFile  = ".rashomon/.gitignore"
	IgnoreLines = "graph.jsonl\nknowledge/\n.*.tmp-*\n"
)

// maxIgnoreRead caps the read of IgnoreFile for IgnoresKnowledge.
const maxIgnoreRead = 64 << 10

// EnsureIgnore creates IgnoreFile under r, holding IgnoreLines, where nothing
// is at that name. The writer of graph.json calls it after its own refusals
// and before its create, on both routes, typed and hook. It goes through no
// link, as that create goes through none: a .rashomon that is a link, even
// to a directory inside r, refuses it, and nothing is made where the link
// points (SETUP1 R4). ensureIgnore says the rest.
func EnsureIgnore(r *os.Root) error {
	return ensureIgnore(r, filepath.FromSlash(IgnoreFile))
}

// EnsureIgnoreBeside is EnsureIgnore for the writers that replace a file
// under .rashomon, the index save (SaveFile) and the rows' write
// (knowledge.WriteFile). Their replace follows a relative link at .rashomon
// that stays inside r and refuses any other (WS1 I10 and I1), and the
// ignore file goes where that replace goes, so it sits beside the files it
// names. .rashomon is made where it is missing, as the replace would make
// it, and opened through r, which refuses an absolute link and one that
// leaves r.
func EnsureIgnoreBeside(r *os.Root) error {
	dir := filepath.Dir(filepath.FromSlash(IgnoreFile))
	if err := r.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("%s: %w", filepath.Join(r.Name(), dir), err)
	}
	d, err := r.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Join(r.Name(), dir), err)
	}
	defer d.Close() //nolint:errcheck // the root holds only a directory handle
	return ensureIgnore(d, filepath.Base(IgnoreFile))
}

// ensureIgnore creates name under at, holding IgnoreLines, with rootio's
// CreateFile, which writes only where nothing is at name and publishes the
// whole file or none. A file, a directory or a link at name, a dangling one
// included, is left as it is and is no error: a file already there stands,
// never changed, whatever it names. A temporary left beside the whole file
// (*rootio.LeftError) is no error either: the file holds its three lines,
// and the third names the temporary. Any other error is returned, and the
// caller writes nothing after it, so no index and no row is written where
// its ignore file could not be; a file created before a write that is then
// refused or fails stays.
func ensureIgnore(at *os.Root, name string) error {
	err := rootio.CreateFile(at, name, 0o644, int64(len(IgnoreLines)), func(w io.Writer) error {
		_, err := io.WriteString(w, IgnoreLines)
		return err
	})
	var left *rootio.LeftError
	if err == nil || errors.Is(err, fs.ErrExist) || errors.As(err, &left) {
		return nil
	}
	return err
}

// IgnoresKnowledge reports whether IgnoreFile under root holds the line
// knowledge/ (trailing spaces and a carriage return cut), as IgnoreLines
// writes it: the predicate of the import's note (ruling 53). It reads
// through a root opened at root, under maxIgnoreRead; a file that does not
// read, or is not a regular file, is no, so the note is not printed. It
// reads that one line only: a later line that undoes it, or a row git
// already tracks, is not read.
func IgnoresKnowledge(root string) bool {
	r, err := os.OpenRoot(root)
	if err != nil {
		return false
	}
	defer r.Close() //nolint:errcheck // read only
	b, err := rootio.ReadRegular(r, filepath.FromSlash(IgnoreFile), maxIgnoreRead)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.TrimRight(line, " \r") == "knowledge/" {
			return true
		}
	}
	return false
}
