package disclose

import "github.com/altrace-dev-role/rashomon/internal/seed"

// seedKeptFiles is the inventory's rows for the before count `rashomon audit
// --keep` writes (card SEED1-KEEP, since 1.0) and the temporary file its
// replace leaves. No inventory before screen 22 had them: TRU23's walk
// covers the files of the writers it calls, and seed.WriteKept was not one
// (the 1.2 review of 12-21). Like labFiles, they sit apart from defaultFiles
// for Law 10.
func seedKeptFiles() []FileRule {
	const never = "a word of a prompt or of a transcript, a command, or a file's content"
	return []FileRule{
		{
			Base:       "",
			Pattern:    seed.KeptFile,
			Mode:       "0600",
			Purpose:    "the before count `rashomon audit --keep` keeps when you type it outside an agent session: what you corrected your agent for in the days before rashomon was set up, so a later count has a before to be fewer than; the brief reads it back",
			Holds:      "when it was kept and the days it counts; for the machine and for up to 100 projects, each named by its folder's path in the clear (the nearest folder holding .git, else the session's working directory), the number of sessions and tool calls, the corrections by kind, and, for up to 50 kinds of correction for the machine and 10 for a project, each a kind and a class of what was corrected, how often and in how many sessions, every kind and class named by an id from a closed list the binary ships; up to 256 KiB",
			NeverHolds: never,
			RemovedBy:  "purge",
			Owner:      "seed",
		},
		{
			Base:       "",
			Pattern:    "." + seed.KeptFile + ".tmp-*",
			Mode:       "0600",
			Purpose:    "seed.json's replacement; present only for the instant between the write and the rename, or after a crash in between",
			Holds:      "what seed.json is about to hold",
			NeverHolds: never,
			RemovedBy:  "the write that made it (renamed over seed.json); purge",
			Owner:      "seed",
		},
	}
}
