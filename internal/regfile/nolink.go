package regfile

import (
	"errors"
	"io/fs"
	"os"
)

// ErrReplaced is what ReadNoLink's error matches under errors.Is when the
// file it opened is not the one its Lstat found: the name was given to
// another file, or removed, between the check and the open.
var ErrReplaced = errors.New("replaced between its check and its open")

// ReadNoLink is the whole of the regular file at path, refused over max
// bytes, for a file a link must not lead to: git opens its ignore files
// with O_NOFOLLOW and reads a linked one as absent. It Lstats path and
// refuses a link or anything not a regular file before any open, so no
// device or pipe is opened by name, as a *fs.PathError (Op "open")
// wrapping ErrNotRegular. A missing path is the Lstat's own error,
// matching fs.ErrNotExist, and no later step gives that match: a name gone
// by the open is ErrReplaced. The rest is readNoLinkAt. It is the form of
// pgraph's readCapped (pgraph/cmd/pgraph/readcapped.go) in this module,
// with O_NOFOLLOW added; a change to one is a change to both. O_NOFOLLOW
// guards the last name only: a folder above it swapped for a link is
// still followed.
//
// Cost: one Lstat, then readNoLinkAt's open, fstat and read.
func ReadNoLink(path string, max int64) ([]byte, error) {
	lfi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !lfi.Mode().IsRegular() {
		return nil, &fs.PathError{Op: "open", Path: path, Err: ErrNotRegular}
	}
	return readNoLinkAt(path, max, lfi)
}

// readNoLinkAt reads path as ReadNoLink does, given lfi, the Lstat that
// found it a regular file. The open does not wait (O_NONBLOCK) and does not
// follow a link at the last name where the platform has O_NOFOLLOW, so a
// link put there after the Lstat fails the open. The descriptor must be the
// file lfi describes (os.SameFile), or the read is refused wrapping
// ErrReplaced; ReadCappedFrom then refuses anything not regular and any
// size over max, and reads.
func readNoLinkAt(path string, max int64, lfi fs.FileInfo) ([]byte, error) {
	f, fi, err := openInfo(path, oNoFollow)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		err = &fs.PathError{Op: "open", Path: path, Err: ErrReplaced}
	case err == nil && !os.SameFile(lfi, fi):
		err = &fs.PathError{Op: "open", Path: path, Err: ErrReplaced}
	}
	if f, err = unlessRefused(f, err); err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only
	return ReadCappedFrom(f, path, fi, max)
}

// openInfo is openNonblocking and f.Stat of the descriptor it opened: the
// fs.FileInfo os.SameFile compares, which the fstat Open reads on the stack
// does not make. A Stat that fails leaves f open beside its error, for
// unlessRefused to close.
func openInfo(path string, extra int) (*os.File, fs.FileInfo, error) {
	f, err := openNonblocking(path, extra)
	if err != nil {
		return nil, nil, err
	}
	fi, err := f.Stat()
	return f, fi, err
}
