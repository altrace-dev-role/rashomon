package store

import (
	"os"
	"path/filepath"
)

// LockSettings takes the lock a person's verbs share over the files under
// root that hold what they decided: config.json's switches (UpdateConfig) and
// the trust bindings (`spec trust`, `graph knowledge trust` and their undo).
// A verb takes it after its question is answered, reads the file again under
// it and applies the one change that was approved, so a trust that waited at
// the terminal never writes back a binding untrusted meanwhile. The sidecar
// is config.lock, already there and already named in the inventory.
//
// One hook takes it: the plugin's own SessionStart, for a session whose person
// has yet to be recorded as agreeing to this build (pluginConsent,
// consent.Append). It waits the whole budget (lockBudget), as a verb does, and on
// ErrLockTimeout records nothing and says nothing; the next session start asks
// again. The wait is not cut short for it: a verb holds the lock only while it
// writes, so a hook that waits at all is one that is about to get it.
func LockSettings(root string) (release func(), err error) {
	return LockPath(filepath.Join(root, FileConfigLock))
}

// LockPath takes the store's exclusive lock on the file at path, creating it
// 0600 if it is absent, waiting at most the store's lock budget, and returns
// ErrLockTimeout when that runs out.
//
// It is for a caller beside the store that does a load-modify-save of a file
// of its own: the project baseline, which a report render and a `forget
// --host` both rewrite. The path is a sidecar lock file, not the data file,
// because such a save renames a new file over the data file, and a lock held
// on the inode it replaced would guard nothing. release unlocks and closes.
func LockPath(path string) (release func(), err error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	unlock, _, err := lockCounted(f, lockBudget)
	if err != nil {
		f.Close() //nolint:errcheck // the lock error is what matters
		return nil, err
	}
	return func() {
		unlock()
		f.Close() //nolint:errcheck // a lock file: nothing was written to it
	}, nil
}
