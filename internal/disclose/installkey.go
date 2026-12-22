package disclose

import "github.com/altrace-dev-role/rashomon/internal/store"

// installKeyTempFiles is the inventory's row for the temporary file the
// install key's first write leaves (store's createExclusive: a temporary
// file, a sync, then a link to install.key). purge has taken it since 1.0;
// no inventory before screen 22 had its row. Like labFiles, it sits apart
// from defaultFiles for Law 10.
func installKeyTempFiles() []FileRule {
	return []FileRule{{
		Base:       "",
		Pattern:    "." + store.FileInstallKey + ".tmp-*",
		Mode:       "0600",
		Purpose:    "install.key's first write; present only for the instant between the write and the link that names it install.key, or after a crash in between",
		Holds:      "the key install.key is about to hold",
		NeverHolds: "a hostname, a path, or any call's content",
		RemovedBy:  "the write that made it (removed once linked as install.key); purge",
		Owner:      "store",
	}}
}
