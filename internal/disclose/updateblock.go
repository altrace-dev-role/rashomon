package disclose

// The update block (rulings 45, 51, 52, 56 and 57; screen 20). At the
// plugin's first session after an update, where the highest screen on file
// is below this build's, plain lines say what this build keeps or reads
// beyond the screen on file, above the pointer to the full list. A first
// enable prints none, and a second session prints none: it is a notice, not
// a new yes.
//
// The table is keyed by the thing kept or read: one entry per inventory item,
// record field or act new since screen 9, the 1.0 tag's, each with the first
// screen that names it and its class. A LINE entry carries a line of the
// block; a COVERED entry is named by words a person on an earlier screen
// already read; an OWN STATE entry is rashomon's record of its own work. Two
// entries may share a line; each distinct line prints once, in table order
// (ruling 56). A store on screen N gets the line of each entry whose first
// screen is above N. The walk in updateblock_test.go fails for an item new
// since screen 9 that has no entry here.

// UpdateHeader is the block's first line.
const UpdateHeader = "rashomon was updated and now does more than when you enabled it:"

// UpdateClass is how an entry reaches a person whose yes is to an earlier
// screen (ruling 56).
type UpdateClass string

// The closed set of UpdateClass values.
const (
	UpdateLine     UpdateClass = "LINE"
	UpdateCovered  UpdateClass = "COVERED"
	UpdateOwnState UpdateClass = "OWN STATE"
)

// UpdateKind is what an entry's Key names.
type UpdateKind string

// The closed set of UpdateKind values. The first six are the inventory's
// rows, keyed as InventoryKeys keys them; KindField is a JSON path of a kept
// record, keyed as the walk's recordPaths writes it, which covers the fields
// under it; KindAct is a read, or a kept item no row or record path reaches,
// entered by its ruling.
const (
	KindFile     UpdateKind = "file"
	KindHook     UpdateKind = "hook"
	KindSettings UpdateKind = "settings"
	KindOutput   UpdateKind = "output"
	KindSwitch   UpdateKind = "switch"
	KindEnv      UpdateKind = "env"
	KindField    UpdateKind = "field"
	KindAct      UpdateKind = "act"
)

// UpdateEntry is one row of the update block's table.
type UpdateEntry struct {
	Kind UpdateKind
	// Key names the item: an inventory key, a record path, or for KindAct a
	// short name of the act.
	Key string
	// First is the first screen that names the item.
	First int
	Class UpdateClass
	// Gap marks a wording gap: a tagged release kept or read the item and its
	// screen did not name it, and a later screen names it with nothing more
	// read (rulings 133 and 159 for 1.0, screen 22 for 1.2). A 1.0 gap's Key
	// is on the screen-9 side; a later release's gaps are acts, which the
	// walk does not hold to that side, and so is a 1.0 gap whose file the 1.0
	// inventory had no row for (audit-keep, screen 22): its files' entries
	// are new to the inventory, not gaps, and share the act's line.
	Gap bool
	// Line is the block's line, for a LINE entry.
	Line string
	// Cite is the ruling that sets the entry, and for COVERED the screen words
	// that name it.
	Cite string
}

// The block's lines, in its order: line 1 first (ruling 52), the removal
// line after it (ruling 217 item 9), ruling 57's lines 2 to 8, the line of
// ruling 134, the one line the two 1.0 gaps of rulings 133 and 159 share,
// then ruling 217 items 1 and 6 and ruling 240 item 4, the learning
// release's lines (screen 21), and the one line the two 1.2 wording gaps
// share and the 1.0 one of `rashomon audit --keep` (screen 22). Each fits 80
// columns. Screen 22 put two pairs of entries on one line each (the 1.0 gaps,
// the 1.2 gaps) and the learning release's read and keep on one, so that the
// whole block, a blank row and the question fit one 24-row terminal with a
// row to spare (TestCSH1_AnOlderConsentIsShownWhatChangedUnderTheShortScreen).
const (
	lineRashomonFolder = "- writes a .rashomon folder, holding its graph, in a Git repository you work in"
	lineRemovesIndex   = "- removes .rashomon/graph.jsonl where .rashomon/graph.json is gone"
	lineListsFiles     = "- lists your project's files at each test run; keeps sizes and times, no names"
	lineSummaryCounts  = "- keeps the numbers a test summary line prints (passed, failed), no other output"
	lineAfterTests     = "- keeps a count and two bits about what runs after the tests on a command line"
	lineSQLNames       = "- keeps SQL table names found in Python strings in the graph, sent to the agent"
	linePythonNames    = "- reads file names under a Python project's root: test command, folder counts"
	linePythonGraph    = "- reads .rashomon/graph.json in memory around an edit of a Python file"
	lineParentFolder   = "- lists up to 256 entries of the folder above a repository, once, storing none"
	lineStartShown     = "- keeps a bit: the hook saw where a build or check would start"
	lineChecksAndWhy   = "- names type checks, build tool targets and why output went unread; 1.0 did too"
	lineTestDigest     = "- keeps a digest of the test command read from your files, and up to three bits"
	lineIgnoreFile     = "- writes .rashomon/.gitignore naming graph.jsonl, knowledge/ and temp files"
	lineTrusted        = "- keeps the id, repository folder and files of each trusted .rashomon row"
	lineLearnReadsKeep = "- learn reads transcripts, instruction files; keeps failures, lessons, numbers"
	lineLearnModelStep = "- keeps up to 4 MiB of what a model step is asked and your agent answers"
	lineLearnSources   = "- reads review, ticket and wiki text you put under sources/, up to 64 MiB"
	lineLearnHooks     = "- keeps how many other hooks run for each event and a digest of each command"
	lineSetupAndReplay = "- reads test setup at a request; learn replay reads all transcripts; 1.2 did too"
	lineAuditKeep      = "- audit reads them too, and --keep stores counts and folder paths; 1.0 did too"
)

// updateEntries is the table, in the block's order. Entries that are not a
// LINE follow the LINE entries; their order prints nothing. A COVERED or OWN
// STATE entry prints nothing, so its First moves no line.
var updateEntries = []UpdateEntry{
	{Kind: KindAct, Key: "rashomon-folder", First: 14, Class: UpdateLine, Line: lineRashomonFolder, Cite: "rulings 52 and 57"},
	{Kind: KindFile, Key: "graph/firstrun/*", First: 14, Class: UpdateLine, Line: lineRashomonFolder, Cite: "ruling 56: the hook-wrote record rides the .rashomon line"},
	{Kind: KindAct, Key: "remove-graph-jsonl", First: 20, Class: UpdateLine, Line: lineRemovesIndex, Cite: "ruling 217 item 9"},
	{Kind: KindFile, Key: "runs/<session>/tree-state-*", First: 20, Class: UpdateLine, Line: lineListsFiles, Cite: "rulings 56, 57 and 79"},
	{Kind: KindFile, Key: "runs/<session>/.tree-state-*", First: 20, Class: UpdateLine, Line: lineListsFiles, Cite: "rulings 56, 57 and 79: the table's temporary file"},
	{Kind: KindAct, Key: "gate-counts", First: 19, Class: UpdateLine, Line: lineSummaryCounts, Cite: "ruling 57"},
	{Kind: KindField, Key: "Declaration.shape.after_run", First: 20, Class: UpdateLine, Line: lineAfterTests, Cite: "rulings 56 and 57"},
	{Kind: KindAct, Key: "sql-table-names", First: 17, Class: UpdateLine, Line: lineSQLNames, Cite: "ruling 57"},
	{Kind: KindAct, Key: "python-root-names", First: 10, Class: UpdateLine, Line: linePythonNames, Cite: "ruling 57"},
	{Kind: KindAct, Key: "python-folder-counts", First: 15, Class: UpdateLine, Line: linePythonNames, Cite: "ruling 57"},
	{Kind: KindAct, Key: "graph-json-python-edit", First: 11, Class: UpdateLine, Line: linePythonGraph, Cite: "ruling 57"},
	{Kind: KindAct, Key: "parent-folder-list", First: 13, Class: UpdateLine, Line: lineParentFolder, Cite: "ruling 57"},
	{Kind: KindField, Key: "Declaration.start_shown", First: 20, Class: UpdateLine, Line: lineStartShown, Cite: "ruling 134"},
	{Kind: KindAct, Key: "type-check-and-launcher-output", First: 20, Class: UpdateLine, Gap: true, Line: lineChecksAndWhy, Cite: "rulings 133 and 134"},
	{Kind: KindAct, Key: "unread-reason-word", First: 20, Class: UpdateLine, Gap: true, Line: lineChecksAndWhy, Cite: "ruling 159; screen 22 puts it on the line of the other 1.0 gap of screen 20"},
	{Kind: KindField, Key: "Checkpoint.stop.inferred", First: 20, Class: UpdateLine, Line: lineTestDigest, Cite: "rulings 214 item 4 and 217 item 1"},
	{Kind: KindField, Key: "Checkpoint.stop.indexed", First: 20, Class: UpdateLine, Line: lineTestDigest, Cite: "ruling 217 item 1: the index bit"},
	{Kind: KindAct, Key: "ignore-file", First: 20, Class: UpdateLine, Line: lineIgnoreFile, Cite: "ruling 217 item 6"},
	{Kind: KindFile, Key: "/knowledge-trust.json", First: 20, Class: UpdateLine, Line: lineTrusted, Cite: "ruling 240 item 4"},
	{Kind: KindFile, Key: "/.knowledge-trust.json.tmp-*", First: 20, Class: UpdateLine, Line: lineTrusted, Cite: "ruling 240 item 4: the trust file's temporary file"},
	{Kind: KindField, Key: "KnowBinding", First: 20, Class: UpdateLine, Line: lineTrusted, Cite: "ruling 240 item 4: a trusted row's binding, held in knowledge-trust.json"},
	{Kind: KindAct, Key: "learn-reads", First: 21, Class: UpdateLine, Line: lineLearnReadsKeep, Cite: "screen 21: what a learn command reads"},
	{Kind: KindFile, Key: "learn/*/episodes.ndjson", First: 21, Class: UpdateLine, Line: lineLearnReadsKeep, Cite: "screen 21: the fixed failures; screen 22 puts what learn keeps on the line of what it reads"},
	{Kind: KindFile, Key: "learn/*/effects.json", First: 21, Class: UpdateLine, Line: lineLearnReadsKeep, Cite: "screen 21: numbers"},
	{Kind: KindFile, Key: "learn/*/marks.json", First: 21, Class: UpdateLine, Line: lineLearnReadsKeep, Cite: "screen 21: numbers"},
	{Kind: KindFile, Key: "learn/*/requests/*.json", First: 21, Class: UpdateLine, Line: lineLearnModelStep, Cite: "screen 21"},
	{Kind: KindFile, Key: "learn/*/responses/*.json", First: 21, Class: UpdateLine, Line: lineLearnModelStep, Cite: "screen 21"},
	{Kind: KindFile, Key: "learn/*/requests/.*.json.tmp-*", First: 21, Class: UpdateLine, Line: lineLearnModelStep, Cite: "screen 21: a request's temporary file"},
	{Kind: KindFile, Key: "learn/*/responses/.*.json.tmp-*", First: 21, Class: UpdateLine, Line: lineLearnModelStep, Cite: "screen 21: an answer's temporary file"},
	{Kind: KindFile, Key: "sources/*/*", First: 21, Class: UpdateLine, Line: lineLearnSources, Cite: "screen 21"},
	{Kind: KindAct, Key: "learn-hook-count", First: 21, Class: UpdateLine, Line: lineLearnHooks, Cite: "screen 21: the covariate, kept in the session's record"},
	{Kind: KindAct, Key: "test-setup-at-prompt", First: 22, Class: UpdateLine, Gap: true, Line: lineSetupAndReplay, Cite: "screen 22: a 1.2 wording gap, the read of the test setup at a request that names a path or a name from the code, or that follows an unchecked done (cmd/rashomon/preflight.go)"},
	{Kind: KindAct, Key: "replay-every-project", First: 22, Class: UpdateLine, Gap: true, Line: lineSetupAndReplay, Cite: "screen 22: a 1.2 wording gap, the read of every project's transcripts by learn replay (cmd/rashomon/learn_replay.go); on the line of the other 1.2 gap"},
	{Kind: KindAct, Key: "audit-keep", First: 22, Class: UpdateLine, Gap: true, Line: lineAuditKeep, Cite: "screen 22: a 1.0 wording gap, the read of every project's transcripts by `rashomon audit` (cmd/rashomon/audit.go, auditFold) and the before count its --keep keeps (auditKeep; internal/seed/kept.go)"},
	{Kind: KindFile, Key: "/seed.json", First: 22, Class: UpdateLine, Line: lineAuditKeep, Cite: "screen 22: the audit-keep act's file, written since 1.0, with no row in the 1.0 tag's inventory, so the walk holds it new"},
	{Kind: KindFile, Key: "/.seed.json.tmp-*", First: 22, Class: UpdateLine, Line: lineAuditKeep, Cite: "screen 22: the audit-keep act's temporary file, as seed.json"},

	{Kind: KindField, Key: "Checkpoint.gates.project_root", First: 10, Class: UpdateCovered, Cite: `ruling 56; screen 5's "the working directory, the project root, the file an edit names and the files a shell line may write, in the clear"`},
	{Kind: KindField, Key: "Checkpoint.gates.tree", First: 19, Class: UpdateCovered, Cite: `rulings 214 item 4 and 217 item 5 (words table A8: no screen word moves); "At each turn end: the state of each test or build check"`},
	{Kind: KindField, Key: "Checkpoint.stop", First: 19, Class: UpdateCovered, Cite: `rulings 214 item 4 and 217 item 5: the Stop's pins (RC-8), which hold the row word below and the test command's digest and bits entered above; "At each turn end: the state of each test or build check"`},
	{Kind: KindField, Key: "Checkpoint.stop.row", First: 19, Class: UpdateCovered, Cite: `ruling 25 and the pm's item 14 of 12-02 (words table A8); "At each turn end: the state of each test or build check"`},
	{Kind: KindField, Key: "Checkpoint.written", First: 19, Class: UpdateCovered, Cite: `rulings 38, 40, 97, 181 and 183 item 4 (words table A8); "the project root, the file an edit names and the files a shell line may write, in the clear"`},
	{Kind: KindField, Key: "Checkpoint.written_omitted", First: 19, Class: UpdateCovered, Cite: `rulings 181 and 183 item 4 (words table A8); "the project root, the file an edit names and the files a shell line may write, in the clear"`},
	{Kind: KindField, Key: "Checkpoint.written_unknown", First: 19, Class: UpdateCovered, Cite: `rulings 181 and 183 item 4 (words table A8); "the project root, the file an edit names and the files a shell line may write, in the clear"`},
	{Kind: KindField, Key: "Config.edit_marks", First: 19, Class: UpdateCovered, Cite: `a switch the person sets by hand; screen 5's "Your on and off switches (config.json)"`},
	{Kind: KindField, Key: "Passed.first_pass_unix_ms", First: 10, Class: UpdateOwnState, Cite: "ruling 79: the first-pass time file"},
	{Kind: KindFile, Key: "verify/passed/*.json", First: 10, Class: UpdateOwnState, Cite: "ruling 79: the first-pass time file"},
	{Kind: KindFile, Key: "verify/passed/.*.json.tmp-*", First: 10, Class: UpdateOwnState, Cite: "ruling 79: the first-pass time file's temporary file"},
	{Kind: KindFile, Key: "runs/<session>/notice-held-*", First: 20, Class: UpdateOwnState, Cite: "ruling 56's class: a marker that a line printed, holding nothing"},
	{Kind: KindFile, Key: "runs/<session>/notice-knowledge-wrote", First: 20, Class: UpdateOwnState, Cite: "ruling 56's class: a marker that a line printed, holding nothing"},
	{Kind: KindFile, Key: "runs/<session>/notice-no-start", First: 21, Class: UpdateOwnState, Cite: "ruling 56's class: a marker that a line printed, holding nothing"},
	{Kind: KindFile, Key: "runs/<session>/notice-outside-*", First: 11, Class: UpdateOwnState, Cite: "ruling 56's class: a marker that a line printed, holding nothing"},
	{Kind: KindFile, Key: "/.install.key.tmp-*", First: 22, Class: UpdateOwnState, Cite: "screen 22: the install key's temporary file, written since 1.0, with no row in the 1.0 tag's inventory; it holds the key, nothing about a session"},
}

// UpdateEntries is a copy of the update block's table, in its order.
func UpdateEntries() []UpdateEntry {
	return append([]UpdateEntry(nil), updateEntries...)
}

// UpdateLines is the block a store whose highest screen on file is onFile
// is shown: the header, then the line of each LINE entry whose first screen
// is above onFile, each distinct line once, in table order. It is nil where
// no line is owed, so a store on this build's screen, or above it, is shown
// nothing.
func UpdateLines(onFile int) []string {
	var lines []string
	seen := map[string]bool{}
	for _, e := range updateEntries {
		if e.Class != UpdateLine || e.First <= onFile || seen[e.Line] {
			continue
		}
		seen[e.Line] = true
		lines = append(lines, e.Line)
	}
	if lines == nil {
		return nil
	}
	return append([]string{UpdateHeader}, lines...)
}
