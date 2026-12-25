package gateinfer

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The package's bounded reads of a project's files, moved here from
// gateinfer.go unchanged (Law 10): a directory's entries, a file's kind by
// one Lstat, its lines through one MaxLine buffer, and a JSON manifest whole
// up to MaxJSON, as the package doc's Cost names them.

// readDir is the entries of the directory root/dir in name order, listed
// at most n+1 at a time until it ends: over is more than n entries, which
// are not returned, and ok false a directory that could not be opened or
// listed.
func readDir(root, dir string, n int) (es []os.DirEntry, over, ok bool) {
	f, err := os.Open(filepath.Join(root, filepath.FromSlash(dir)))
	if err != nil {
		return nil, false, false
	}
	defer f.Close()
	for len(es) <= n {
		more, err := f.ReadDir(n + 1 - len(es))
		es = append(es, more...)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, false, false
		}
	}
	if len(es) > n {
		return nil, true, true
	}
	slices.SortFunc(es, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return es, false, true
}

// regular reports a regular file at root/rel, by one Lstat.
func regular(root, rel string) bool {
	fi, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil && fi.Mode().IsRegular()
}

// exists reports a regular file or directory at root/rel, by one Lstat.
func exists(root, rel string) bool {
	_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

// open is the regular file root/rel, by one Lstat and one open.
func open(root, rel string) (*os.File, bool) {
	p := filepath.Join(root, filepath.FromSlash(rel))
	if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() {
		return nil, false
	}
	f, err := os.Open(p)
	return f, err == nil
}

// scan feeds each line of the regular file root/rel, of its first MaxRead
// bytes, to each until each returns false: stopped says it did, and ok that
// the lines each saw were read, false for no such file, a read error or a
// line over MaxLine. A line the bound cut short is not fed: in a file longer
// than MaxRead the bytes after the last newline are the start of a line and
// not the line, and `go test ./...` torn from `go test ./... | tee log` would
// read as a command the file does not run.
func scan(root, rel string, each func(line string) bool) (stopped, ok bool) {
	stopped, _, ok = scanCut(root, rel, each)
	return stopped, ok
}

// scanCut is scan, with cut: the file is longer than MaxRead, so the lines
// each saw are not all of it, and what a reader still holds of a command
// that goes on over lines is not the whole command.
func scanCut(root, rel string, each func(line string) bool) (stopped, cut, ok bool) {
	f, ok := open(root, rel)
	if !ok {
		return false, false, false
	}
	defer f.Close()
	// One byte past the bound tells a file that ends at it from a longer one.
	in := &io.LimitedReader{R: f, N: MaxRead + 1}
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 4<<10), MaxLine)
	sc.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		advance, line, err := bufio.ScanLines(data, atEOF)
		if atEOF && in.N == 0 && advance == len(data) && !bytes.HasSuffix(data, []byte("\n")) {
			return advance, nil, bufio.ErrFinalToken
		}
		return advance, line, err
	})
	for sc.Scan() {
		if !each(sc.Text()) {
			return true, false, true
		}
	}
	return false, in.N == 0, sc.Err() == nil
}

// readJSON is the regular file root/rel whole when it is at most MaxJSON
// bytes, for jsonscan, which reads a document whole; a larger one is unknown.
func readJSON(root, rel string) ([]byte, bool) {
	f, ok := open(root, rel)
	if !ok {
		return nil, false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxJSON+1))
	return b, err == nil && len(b) <= MaxJSON
}
