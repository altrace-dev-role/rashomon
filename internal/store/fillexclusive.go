package store

import "os"

// fillExclusive is the rest of createExclusive's fallback, on a filesystem
// without link(2): content written to f, the file the fallback has just
// created at path, and synced; it closes f.
//
// A write that fails leaves a part of content at path, or none of it, under
// a name every later create finds taken (fs.ErrExist) and every reader finds
// malformed once it stops settling (settleAttempts): the store would not
// open again until a person removed the file. So the part is removed, best
// effort, and the next caller makes the file anew. No reader can have taken
// a part as the file, since a part does not read as one.
//
// A sync that fails removes nothing: the whole content is at path by then,
// and a reader may already hold it as the install's identity or key, which a
// file made in its place would not match.
func fillExclusive(f *os.File, path string, content []byte) error {
	if _, err := f.Write(content); err != nil {
		f.Close()       //nolint:errcheck // the write error is what matters
		os.Remove(path) //nolint:errcheck // best effort: the write's error is the one to report
		return err
	}
	defer f.Close() //nolint:errcheck // the sync below reports the write failure
	return syncFull(f)
}
