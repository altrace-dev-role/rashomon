package store

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The check by file state's tables (internal/treestate): one per gate run's
// end, and one per gate run's call taken before it ran, each a file in the
// run directory named FileTreeStatePrefix and 16 hex digits, a keyed digest
// the hook takes of the call's tool use id, so no path and no id is ever a
// file name here. A table holds keyed digests of paths with a size and a
// time each, never a path. Written without a sync, as the blast-read
// markers are: a crash that loses one leaves its gate read as today, by its
// record alone.
const FileTreeStatePrefix = "tree-state-"

// TreeStateTempPrefix is the start of the name a table's write leaves
// between writing and renaming it into place.
const TreeStateTempPrefix = ".tree-state-"

// treeStateDigestLen is the hex digits after FileTreeStatePrefix.
const treeStateDigestLen = 16

// IsTreeStateFile reports whether name is a table's file name: the prefix
// and 16 lower-case hex digits.
func IsTreeStateFile(name string) bool {
	d, ok := strings.CutPrefix(name, FileTreeStatePrefix)
	if !ok || len(d) != treeStateDigestLen {
		return false
	}
	for i := 0; i < len(d); i++ {
		if c := d[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// WriteTreeState puts data under the session's name, replacing what was
// there: written to a temporary name and renamed, so a reader sees the old
// table or the new one whole.
func (s *Store) WriteTreeState(sessionID, name string, data []byte) error {
	if err := s.opened(); err != nil {
		return err
	}
	if !IsTreeStateFile(name) {
		return os.ErrInvalid
	}
	dir := s.RunDir(sessionID)
	tmp, err := os.CreateTemp(dir, TreeStateTempPrefix+"*")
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
	return os.Rename(tmp.Name(), filepath.Join(dir, name))
}

// ReadTreeState is the session's table under name, read to at most limit
// bytes; more than limit is an error, as a missing file is.
func (s *Store) ReadTreeState(sessionID, name string, limit int64) ([]byte, error) {
	if err := s.opened(); err != nil {
		return nil, err
	}
	if !IsTreeStateFile(name) {
		return nil, os.ErrInvalid
	}
	f, err := os.Open(filepath.Join(s.RunDir(sessionID), name))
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

// RemoveTreeState removes the session's table under name; a name
// IsTreeStateFile refuses, and a missing file, remove nothing.
func (s *Store) RemoveTreeState(sessionID, name string) {
	if s.opened() == nil && IsTreeStateFile(name) {
		_ = os.Remove(filepath.Join(s.RunDir(sessionID), name))
	}
}

// TreeStateNames is the session's table names, in directory order.
func (s *Store) TreeStateNames(sessionID string) []string {
	if s.opened() != nil {
		return nil
	}
	entries, err := os.ReadDir(s.RunDir(sessionID))
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && IsTreeStateFile(e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names
}

// ForgetTablesWith has forget remove, with a call's records, the tables
// names gives for it (treestate.FileName under the store's key, one per
// role), so no table outlives the call it was taken for. The store cannot
// derive a table's name; the forget command sets this, and unset, forget
// leaves the tables as before.
func (s *Store) ForgetTablesWith(names func(toolUseID string) []string) { s.tableNames = names }

// dropTables removes from the run folder dir the tables of each call forget
// removed (ForgetTablesWith); a name IsTreeStateFile refuses, and a missing
// file, remove nothing. The run's failed scripts go whole with any call
// forget removed: their file names a script by its line's digest, not by its
// call, so which entries were the call's is not known.
func (s *Store) dropTables(dir string, doomed map[string]bool) {
	if len(doomed) > 0 {
		_ = os.Remove(filepath.Join(dir, FileFailedScripts))
	}
	if s.tableNames == nil {
		return
	}
	for id := range doomed {
		if id == "" {
			continue
		}
		for _, name := range s.tableNames(id) {
			if IsTreeStateFile(name) {
				_ = os.Remove(filepath.Join(dir, name))
			}
		}
	}
}
