package disclose

import (
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// knowTrustFiles is the inventory's rows for the knowledge rows a person
// trusted (`rashomon graph knowledge trust`, internal/hook knowtrust.go):
// the bindings file under the store root, signed under spec-trust.key
// (specFiles), its replacement, and the prompt's markers in each run
// directory that it has named a held row, one per form, repository and row,
// and that the session wrote under the store, so no row was sent. Like
// specFiles, they sit apart from defaultFiles for Law 10.
func knowTrustFiles() []FileRule {
	const runSegment = store.DirRuns + "/<session>"
	return []FileRule{
		{
			Base:    "",
			Pattern: knowledge.TrustFile,
			Mode:    "0600",
			Purpose: "the knowledge rows of a repository a person trusted at a terminal, so each is sent to the agent; " +
				"a row whose words or the files it applies to changed matches none",
			Holds: "per trusted row: its repository's directory, its id and the files it applies to, in the clear; " +
				"a digest of its index record and one of its words; when it was trusted; an HMAC over them under spec-trust.key",
			NeverHolds: "a row's words, or anything about a call",
			RemovedBy:  "`rashomon graph knowledge untrust`; purge",
			Owner:      "graph",
		},
		{
			Base:       "",
			Pattern:    "." + knowledge.TrustFile + ".tmp-*",
			Mode:       "0600",
			Purpose:    "knowledge-trust.json's replacement; present only for the instant between the write and the rename, or after a crash in between",
			Holds:      "what knowledge-trust.json is about to hold",
			NeverHolds: "a row's words, or anything about a call",
			RemovedBy:  "the write that made it (renamed over knowledge-trust.json); purge",
			Owner:      "graph",
		},
		{
			Base:    runSegment,
			Pattern: store.FileNoticeHeldPrefix + "*",
			Mode:    "0600",
			Purpose: "one per knowledge row the prompt named as held until it is trusted, per form of the line and repository; " +
				"says the session has printed that row's line",
			Holds:      "nothing; its name ends in the first 16 hex digits of the sha256 of the form, the repository's directory and the row's id, which keeps the name safe, not secret",
			NeverHolds: "anything",
			RemovedBy:  "size-cap eviction, with its run; purge",
			Owner:      "store",
		},
		{
			Base:       runSegment,
			Pattern:    store.FileNoticeKnowWrote,
			Mode:       "0600",
			Purpose:    "says the session has printed its one line that no knowledge row was sent because the session wrote under the store",
			Holds:      "nothing; present once that line has printed",
			NeverHolds: "anything",
			RemovedBy:  "size-cap eviction, with its run; purge",
			Owner:      "store",
		},
	}
}
