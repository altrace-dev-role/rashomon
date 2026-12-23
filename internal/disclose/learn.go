package disclose

import "github.com/altrace-dev-role/rashomon/internal/learn"

// learnFiles is the inventory's rows for the lesson ledger (card P6): the
// learner's key, each project's state files and manifest, the lock a write
// of them takes, and the temporary files their writes leave. Like bodiesFiles, they sit apart from
// defaultFiles for Law 10.
func learnFiles() []FileRule {
	project := func(name, purpose, holds, never string) FileRule {
		return FileRule{Base: learn.DirLearn, Pattern: "*/" + name, Mode: "0600", Purpose: purpose, Holds: holds,
			NeverHolds: never, RemovedBy: "purge", Owner: "learn"}
	}
	return []FileRule{
		{
			Base:       learn.DirLearn,
			Pattern:    learn.FileKey,
			Mode:       "0600",
			Purpose:    "the key state.sum is made with, written when a lesson is first saved",
			Holds:      "32 random bytes",
			NeverHolds: "anything about a call, a session or a lesson",
			RemovedBy:  "purge",
			Owner:      "learn",
		},
		project(learn.FileLessons, "the project's lessons, read by `rashomon learn`",
			"each lesson's id, tier, text, when it entered and when it was last approved, and when the lessons were last quarantined",
			"a command, a tool's output or a session id"),
		project(learn.FileLabels, "what each fire of a lesson came to, from which its tier is computed; at most 16 MiB, and a row that would pass it is not written",
			"per fire: the lesson's id, the session's id, the time and confirmed, refuted or unresolved; and, once the learning step writes it, yes or no for whether the lesson's words are in the project's instruction files",
			"a command, a tool's output or a lesson's text"),
		project(learn.FileActive, "the approved lessons recap gives the agent with a prompt, under 64 KiB",
			"each approved lesson's id, tier, text, when it entered and when it was approved, and whether the lessons are quarantined",
			"a lesson no person approved"),
		project(learn.FileSum, "tamper evidence, not secrecy: an HMAC over the three files above, so a write rashomon did not make is detected and sends every lesson back to proposed, unless the writer can also read the store key (the same limit as spec trust); label rows a stopped command left after the last signed save are dropped and named instead",
			"one hex digest", "anything about a call, a session or a lesson"),
		project(learn.FileLock, "the lock a learn command takes while it changes this project's lessons, so two commands at two terminals change them one after the other; its content is never read",
			"nothing (zero bytes)", "anything about a call, a session or a lesson"),
		project(learn.FileEpisodes, "the failures found in the project's Claude Code transcripts and what fixed each, written when you run a learn command that reads them; at most 16 MiB, and a row that would pass it is not written",
			"per episode: its keys, the session and the places in it, the failed command with its values masked, the words and paths of the fix and the fix's diff, cut at 8 KiB",
			"a prompt, the agent's messages, a tool's whole output or a value shaped like a secret"),
		project(learn.FileEffects, "what a lesson's notes did to later sessions, as numbers, written when you run a learn command that measures them; at most 1 MiB",
			"counts and rates by lesson, by arm and by period", "any text of a session"),
		project(learn.FileMarks, "how far each transcript has been read, so that the next read starts there; at most 256 KiB",
			"each transcript's path, size and offset", "any text of a session"),
		{
			Base:       learn.DirLearn,
			Pattern:    "*/" + learn.DirRequests + "/*.json",
			Mode:       "0600",
			Purpose:    "what a model step is asked about one lesson, written when you run `rashomon learn propose`; rashomon sends it nowhere; at most 4 MiB for the folder",
			Holds:      "the lesson's episodes and the words of its template, checked for the shape of a secret",
			NeverHolds: "a prompt, the agent's messages, a tool's whole output or a value shaped like a secret",
			RemovedBy:  "purge",
			Owner:      "learn",
		},
		{
			Base:       learn.DirLearn,
			Pattern:    "*/" + learn.DirResponses + "/*.json",
			Mode:       "0600",
			Purpose:    "the answer your own agent wrote to a request, read by `rashomon learn ingest`; at most 4 MiB for the folder",
			Holds:      "the words proposed for one lesson",
			NeverHolds: "a value shaped like a secret",
			RemovedBy:  "purge",
			Owner:      "learn",
		},
		{
			Base:       learn.DirLearn,
			Pattern:    "*/" + learn.DirRequests + "/.*.json.tmp-*",
			Mode:       "0600",
			Purpose:    "a request's or an answer's replacement; present only for the instant between the write and the rename, or after a crash in between",
			Holds:      "what the file it replaces is about to hold",
			NeverHolds: "anything that file never holds",
			RemovedBy:  "the write that made it (renamed over the file); purge",
			Owner:      "learn",
		},
		{
			Base:       learn.DirLearn,
			Pattern:    "*/" + learn.DirResponses + "/.*.json.tmp-*",
			Mode:       "0600",
			Purpose:    "a request's or an answer's replacement; present only for the instant between the write and the rename, or after a crash in between",
			Holds:      "what the file it replaces is about to hold",
			NeverHolds: "anything that file never holds",
			RemovedBy:  "the write that made it (renamed over the file); purge",
			Owner:      "learn",
		},
		{
			Base:       learn.DirSources,
			Pattern:    "*/*",
			Mode:       "as the person made it",
			Purpose:    "review, ticket and wiki text of the project that a person or a program of theirs places under sources/<project>, at any depth, for a learn command to read; rashomon reads these files and never writes them; at most 64 MiB",
			Holds:      "what the person placed there",
			NeverHolds: "anything rashomon wrote",
			RemovedBy:  "purge",
			Owner:      "learn",
		},
		{
			Base:       learn.DirLearn,
			Pattern:    "." + learn.FileKey + ".tmp-*",
			Mode:       "0600",
			Purpose:    "the key's replacement; present only for the instant between the write and the rename, or after a crash in between",
			Holds:      "what key is about to hold",
			NeverHolds: "anything about a call, a session or a lesson",
			RemovedBy:  "the write that made it (renamed over key); purge",
			Owner:      "learn",
		},
		project(".*.tmp-*", "a state file's replacement; present only for the instant between the write and the rename, or after a crash in between",
			"what the file it replaces is about to hold", "anything that file never holds"),
	}
}
