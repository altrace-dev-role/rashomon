package store

import (
	"io"
	"os"
	"path/filepath"
)

// FileFailedScripts is a run's names for the scripts its failed calls ran
// (internal/hook's RecordFailedScript, which holds the format and its bounds):
// a hint a note names a failed command by, never a record. Losing it leaves a
// note that names the program instead.
const FileFailedScripts = "failed-scripts.json"

// FailedScriptsTempPrefix is the start of the name a write of it leaves
// between writing and renaming it into place.
const FailedScriptsTempPrefix = ".failed-scripts-"

// failedScriptsPath is the file's path for a session under root. The session
// id comes from outside this program, so it goes through segment as every run
// directory's name does: an id that is not a plain path element is a digest of
// itself, and names no directory above runs/.
func failedScriptsPath(root, sessionID string) string {
	return filepath.Join(root, DirRuns, segment(sessionID), FileFailedScripts)
}

// WriteFailedScripts puts data in the session's file, replacing what was
// there: written to a temporary name and renamed, so a reader sees the old
// file or the new one whole. It is written without a sync, as the tree-state
// tables are, and makes no directory: a session with no run has no failure.
func WriteFailedScripts(root, sessionID string, data []byte) error {
	path := failedScriptsPath(root, sessionID)
	tmp, err := os.CreateTemp(filepath.Dir(path), FailedScriptsTempPrefix+"*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone after the rename; best effort otherwise
	if err := tmp.Chmod(fileMode); err != nil {
		tmp.Close() //nolint:errcheck // the chmod error is what matters
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close() //nolint:errcheck // the write error is what matters
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// ReadFailedScripts is the session's file, read to at most limit bytes; more
// than limit is an error, as a missing file and one that is no regular file
// are.
func ReadFailedScripts(root, sessionID string, limit int64) ([]byte, error) {
	path := failedScriptsPath(root, sessionID)
	if info, err := os.Lstat(path); err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read only
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, os.ErrInvalid
	}
	return b, nil
}
