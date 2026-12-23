package disclose

import "github.com/altrace-dev-role/rashomon/internal/store"

// failedScriptFiles is the inventory's rows for a run's failed scripts, kept
// at record scope v5 only, then its write's temp name; apart from
// runSegmentFiles for Law 10 as specNoneFiles is.
func failedScriptFiles(runSegment string) []FileRule {
	const never = "a command's text, its other arguments, its output, a file's contents or a path outside the project"
	return []FileRule{
		{
			Base:       runSegment,
			Pattern:    store.FileFailedScripts,
			Mode:       "0600",
			Purpose:    "the script each failed command line of the session ran, so a later note can name the script that failed rather than its interpreter",
			Holds:      "at record scope v5 only, for up to 64 failed command lines, the keyed digest of the line and the path in the project, in the clear, of the script it ran, which is a word of that line",
			NeverHolds: never,
			RemovedBy:  "a newer failure past the 64 lines or 16 KiB kept; forget --since, --before or --host, whole, where it removes a call of the session; size-cap eviction, with its run; purge",
			Owner:      "store",
		},
		{
			Base:       runSegment,
			Pattern:    store.FailedScriptsTempPrefix + "*",
			Mode:       "0600",
			Purpose:    "the failed scripts' temp-then-rename write target; present only between the write and the rename, or after a crash in between",
			Holds:      "the same fields " + store.FileFailedScripts + " holds",
			NeverHolds: never,
			RemovedBy:  "the write that made it (renamed over its file, or removed when the write fails); size-cap eviction, with its run; purge",
			Owner:      "store",
		},
	}
}
