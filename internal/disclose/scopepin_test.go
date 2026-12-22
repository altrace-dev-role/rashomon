package disclose

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// scopeTextPins is the digest of the screen's words at each ScopeVersion,
// scopeTextDigest's hex. A change to the words moves ScopeVersion and adds
// that version's row here in the same commit; a row is never edited.
var scopeTextPins = map[int]string{
	// 6 is the words release v1.2.0-alpha.2 ships. Main changed the words
	// under 6 more than once before that release, so this row does not show
	// that the words never changed under 6: the pin starts here.
	6: "a6d718c1610ab656f4cf78fc5273017ab950ea312ecc2167371dd82ba5c861e5",
	// 7 adds the Stop's reads of a repository graph's configuration and
	// origin url, at the end of a reply that wrote a file and when a
	// session's ledger is printed.
	7: "2e78aba87f99fd4efe291f31aef30449a0a68860980a6536327465d3e4e83d9b",
	// 8 corrects the repository id's words (an empty or default port, a
	// relative origin), says when graph index writes .rashomon/graph.json
	// and what a /clear keeps, and adds the consent-file limit
	// (CONSENT-GATE1).
	8: "de69ee193c572b2b5db9bb9a63af89a7182c0ebc9b79524dc2ba37c164a29096",
	// 9 names in the KEPT paragraph the edits of a file in any language
	// the index of a repository reads, each declaration's and each call's
	// line and count, and the module of the file; adds the repository
	// graph read after an edit; and says symbols for Go symbols.
	9: "e9d177c98ccf5f549049d480d71529cd3a4c8252e42bcefe2991a4a3c646aac8",
	// 10 says the graph index reads the Go and Python files at or under
	// the declared units and leaves units out, each named, over 64 KiB
	// (PYUNITS1), and that in a project whose root holds a Python manifest
	// the test command is also read from the names of the files under that
	// root (PYGATE1).
	10: "3bee38c16b021286d3b95a2cafa4478c4375111875f50b93a1490dfedb727547",
	// 11 names how many directories hold files of the project's language,
	// and the paragraph for the graph index names the reads of
	// .rashomon/graph.json at a Python file's edit and at a plan check.
	11: "a0134f055d9ef42b8bc0aa0a380192ae504ea48ede0c77971cd67695bd3329f2",
	// 12 is left to pull request 379.
	// 13 says that graph index, when it writes .rashomon/graph.json at a
	// root that holds .git, counts the other git repositories beside it and
	// prints the command that indexes them together, printing no name and
	// storing nothing (SIBLINGS1).
	13: "45f460d8da0bca03fe9fcd331adc4be8b9bd8735c652ad2c70572889054346d7",
	// 14 says that with the plugin a hook at session start and at each
	// reply's end writes and refreshes the repository graph at the git root
	// with no typed command, and that the block at session start says once
	// that a hook wrote .rashomon/graph.json (FIRSTRUN1).
	14: "3fe555e58f435b126c0a06e54e54390b0373911a98780027f0915dc9546d53a2",
	// 15 says that the block at session start counts the directories
	// holding Python files when the root holds no build manifest of any
	// language, a Makefile alone not counting (BRIEF-BARE).
	15: "99e89ab726db5fb3d5e488d2ae986b3664653d28263538c290a0abe214256feb",
	// 16 says, in the paragraph on the hooks' budget, that session start
	// can add about 1 s more after a compaction or a resume of a long
	// session, while rashomon reads its transcript (CTX-COMPACT1).
	16: "6c1465ada315d4e55680387426aba8e1577728fd8ddd7a1e7a19d8b22f1566b2",
	// 17 says that, of the strings in a Python file, the graph index writes
	// only table names, and that the prompt's selection and a unit brief name
	// each table with the functions and files that write it and read it and
	// the ids of the lessons that apply to it (TABLE LINKS).
	17: "bf88dc15be32fe5f5cd4a891992d501132982e0db8aaab8795fd1a696cb31e54",
	// 18 says that the line at a turn's end says which checks passed and the
	// counts while the summary is on, the counts only when they differ from
	// those a line last showed in the session, and that with it off a done
	// claim the record does not show still prints, with what the record
	// shows (ENDLINE1).
	18: "1e9919f3c48efca267f3054dcca83e5d7f439fcfac91106ff7ef43cb76853ba0",
	// 19 says that, at record scope v5, a gate run's record keeps the number
	// its test runner's summary line printed beside each of the closed
	// list's words and no other part of the output, and the short screen's
	// NEVER STORED line says the same (STORE-SCHEMA11).
	19: "4e8f728ca2339f53f19811bb5523e3fd1365ccbd7d7e500288a1539fcab6c0d6",
	// 20 names the commands of the kinds it reads by class, the word kept for
	// why a check's output was not read, the start bit, at record scope v5 the
	// table of the project's files and what runs after the runner, the test
	// command read from the project's files, the .rashomon ignore file and the
	// removal of a lone graph.jsonl, and that knowledge rows reach the agent
	// only once trusted (rulings 217 and 240).
	20: "2f91efa177a4b17b806b5986c6d8d705500048f5f2e9fdab9ede3bb8f5a7fb03",
	// 21 names what a learn command reads and keeps: the failures and their
	// fixes, the lessons, labels with the leakage flag, numbers, mining
	// marks, the model step's requests and responses, sources and the count
	// of other hooks; the secret check, the caps and purge; and says the
	// never-stored paragraph and the short screen's line have that one
	// exception.
	21: "d6141c3d669e34578d9daf24ec486e793b9d7b00e09d938e52a00bbae79fa265",
	// 22 names the reads 1.2 made that screen 21 did not: the test setup
	// read when a request names a file or a name from the code or follows a
	// turn which claimed done with no check, and the read of every project's
	// transcripts by learn replay; gives audit a paragraph of its own, as 1.0
	// did it: its read of every project, the count its --keep keeps in
	// seed.json, and the block at a session's start and `rashomon brief`
	// that read it back; and says that purge leaves the text a person puts
	// under sources/.
	22: "dda4820305b1dfcb76be18c333b3e76a3fb82881ee47d8af576b7628d7eaa8b9",
}

// scopeTextDigest is the sha256 of every screen paragraph and unit
// paragraph, in order, each field kept apart by a separator no text holds.
func scopeTextDigest(t *testing.T) string {
	t.Helper()
	inv, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, p := range inv.Paragraphs {
		b.WriteString(p.Owner + "\x1f" + p.Cite + "\x1f" + p.Text + "\x1e")
	}
	b.WriteString("\x1d")
	for _, u := range inv.Units {
		b.WriteString(u.Owner + "\x1f" + u.Unit + "\x1f" + u.Cite + "\x1f" + u.Text + "\x1e")
	}
	s := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(s[:])
}

// TestScopeText_PinnedToItsVersion: the screen's words digest to their
// ScopeVersion's pin, so a sentence added or changed under an unchanged
// version fails here by name.
func TestScopeText_PinnedToItsVersion(t *testing.T) {
	got := scopeTextDigest(t)
	pin, ok := scopeTextPins[ScopeVersion]
	if !ok || pin == "" {
		t.Fatalf("no pin for version %d; the screen's words digest to %s", ScopeVersion, got)
	}
	if got != pin {
		t.Errorf("text changed under version %d: digest %s, pin %s; move ScopeVersion and add its pin", ScopeVersion, got, pin)
	}
}
