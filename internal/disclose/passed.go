package disclose

import (
	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// passedFiles is the inventory's rows for when a project's test command
// read from the names of its files first passed, which the Stop that sees
// it writes in a file beside the project index (verify.PassedPath, card
// PYGATE1), and its replacement. They sit in a file of their own for Law 10.
func passedFiles() []FileRule {
	const base = verify.DirName + "/" + verify.PassedDir
	return []FileRule{
		{
			Base:       base,
			Pattern:    baseline.FilePattern,
			Mode:       "0600",
			Purpose:    "when one project's test command read from the names of its files first passed, so the Stop requires that command from then on",
			Holds:      "one Unix-millisecond timestamp (first_pass_unix_ms), the time of the Stop that first saw a run of that command pass; its name carries the project's directory, cut to its last 80 characters, as the project index's file name does",
			NeverHolds: "the command, its output, any other run, or anything else about a call",
			RemovedBy:  "purge",
			Owner:      "verify",
		},
		{
			Base:       base,
			Pattern:    "." + baseline.FilePattern + ".tmp-*",
			Mode:       "0600",
			Purpose:    "a passed file's replacement; present only for the instant between the write and the rename, or after a crash in between",
			Holds:      "what the passed file is about to hold; its name carries the project's directory as the passed file's name does",
			NeverHolds: "the command, its output, any other run, or anything else about a call",
			RemovedBy:  "the write that made it (renamed over the passed file); purge",
			Owner:      "verify",
		},
	}
}
