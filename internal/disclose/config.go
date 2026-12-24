package disclose

import "github.com/altrace-dev-role/rashomon/internal/store"

// configFiles is the inventory's rows for the settings file `rashomon summary
// on|off` and `rashomon steer off|on` write (cards REPORT1a, FUN-16 and
// STEER-CLI1) and the keys a person sets by hand (edit_marks, W-M3.7, #207;
// continue_untested and steer_headless), the lock its writers take, and the temporary file its write leaves. Like
// firedFiles, it sits apart from defaultFiles for Law 10.
func configFiles() []FileRule {
	return []FileRule{
		{
			Base:    "",
			Pattern: store.FileConfig,
			Mode:    "0600",
			Purpose: "the person's switches: whether the end-of-turn line prints its value line (`rashomon summary on|off`), whether the notes print (`rashomon steer off|on`) and whether lessons are learned and given (`rashomon learn off|on`), each for you or for one project; and whether edit marks are kept (the key edit_marks, which you set by hand to on and no command writes). " +
				"Two more keys a person sets by hand: continue_untested, which set to false keeps the end of a turn from sending the agent back once; and steer_headless, which you set by hand to true and no command writes, and which gives the agent of claude -p, an Agent SDK program you record, or a run under CI the notes an attended session's agent gets. " +
				"With edit_marks set to on, an Edit or MultiEdit that ended ok, of a .go or .py file whose path contains test, spec or e2e, keeps in that call's record a mark holding table ids and line counts, and never a byte of the edit: " +
				"for each of eight kinds of line (a test's definition, a skip, an expected failure or an assertion, as Go and Python spell them) whose count the edit raises or lowers, the kind's id and the net number of lines of it, with the basis word edit_delta and the table's version; an edit that moves no count keeps none. " +
				"Set to any other quoted word, no mark is kept, and the record of an edit that would have kept one says only switched_off; set to an empty one, it reads as absent. " +
				"Absent, every switch is at its default: the line, the notes and the learner are on, and the edit marks are off, so no mark is kept, and notes in a session nobody watches are off; where this file does not read, none is kept either",
			Holds:      "each switch's name and its on or off value; for a project's switch, the project's directory, as the person's working directory named it",
			NeverHolds: "a prompt, a session id, or anything about a call",
			RemovedBy:  "purge",
			Owner:      "store",
		},
		{
			// UpdateConfig locks this sidecar, never config.json, which is
			// replaced by rename under the lock.
			Base:       "",
			Pattern:    store.FileConfigLock,
			Mode:       "0600",
			Purpose:    "the lock config.json's writer takes; its content is never read",
			Holds:      "nothing",
			NeverHolds: "anything",
			RemovedBy:  "purge",
			Owner:      "store",
		},
		{
			Base:       "",
			Pattern:    "." + store.FileConfig + ".tmp-*",
			Mode:       "0600",
			Purpose:    "config.json's replacement; present only for the instant between the write and the rename, or after a crash in between",
			Holds:      "what config.json is about to hold",
			NeverHolds: "a prompt, a session id, a path, or anything about a call",
			RemovedBy:  "the write that made it (renamed over config.json); purge",
			Owner:      "store",
		},
	}
}
