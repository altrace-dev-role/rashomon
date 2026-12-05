package graph

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
)

// The first-run records (FIRSTRUN1): one file per git root the plugin's
// graph sync hook wrote .rashomon/graph.json at, and the lock a hook run
// holds beside it while it builds that root's graph, both under
// <store>/graph/firstrun. cmd/rashomon's graph sync writes them through
// FirstRunRecord and purge reads them through IsFirstRunName, one list for
// the writer and purge (D8).

// FirstRunSubdir is the directory under StoreDir that holds the first-run
// records. A record is named by the SHA-256 digest of its root's path, so
// its name holds no path; the file holds "new" until the block at session
// start has shown its line, then "shown". It is under the store's graph
// directory, which purge removes.
const FirstRunSubdir = "firstrun"

// FirstRunLockExt is what a root's lock adds to the name of its record.
const FirstRunLockExt = ".lock"

// FirstRunRecord is the path of the first-run record for the git root root
// under the store root storeRoot.
func FirstRunRecord(storeRoot, root string) string {
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(storeRoot, StoreDir, FirstRunSubdir, hex.EncodeToString(sum[:]))
}

// IsFirstRunName is whether name is one FirstRunRecord can end in, or that
// name with FirstRunLockExt added: 64 lowercase hex, then ".lock" or
// nothing.
func IsFirstRunName(name string) bool {
	digest := strings.TrimSuffix(name, FirstRunLockExt)
	if len(digest) != 2*sha256.Size || digest != strings.ToLower(digest) {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil
}
