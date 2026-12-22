// Package disclose is the inventory of everything rashomon installs, writes,
// reads, prints and may say to the agent, and the one source every
// user-facing statement of it is rendered from: the consent screen, the
// README's machine section and `rashomon status`.
//
// It exists because a tool that installs hooks into an editor and adds text
// to an agent's context is the kind of tool people get warned about, and the
// defence is that nothing it does is undisclosed: a capability that is not in
// this inventory cannot ship (TRU-1, TRU-23), and a screen rendered from the
// inventory cannot drift from what the binary does. Technical spec 7.2.2;
// Archive 80.3.2.
//
// Contract only (P-07): the types and the scope version. P-21 fills Files.
// Entries -- moving install.Events onto the inventory -- is NOT part of
// P-21: an Entries row needs Why, Prints and Owner text per event, and
// Prints names the output gate's own vocabulary ("nothing" | "user" |
// "user+model", 7.2.5), which does not exist in this tree yet. Entries stays
// owned by the PR that builds the output gate; see Default's doc.
package disclose

import (
	"errors"
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/recap"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// ScopeVersion is bumped on a new capability class, and when the screen
// newly names something the record holds. The consent a user gave is
// recorded against it, so a build that can do a new kind of thing, says it
// keeps what an earlier screen did not name, or promises the model a new kind
// of content, shows the screen again rather than riding on an older yes.
// 5: the screen names the time each hook event first ran in a session (the
// fired-<event> marker, #148), says an approved lesson reaches the agent with
// a prompt (#156), and names the on and off switches the record keeps in
// config.json, with a project's directory for a project's switch (#160).
// alpha.1 shipped 4, so 5 also covers the briefing after a compaction, which
// quotes the person's earlier instructions to the agent while the record keeps
// only each quote's length and keyed digest (COMPACT-SLOT1).
// Before 6, a later card of the same release named its content under 5
// and did not bump: the platform graph's facts the
// agent's note now gives, a named symbol's package and direct callers at a
// prompt and the untested changed packages at the next one (PW1b-ON-230
// step 3); after an edit, the packages that call the edited one, read in
// memory from the platform graph file (ARCH-INLINE1); the symbols sidecar
// pgraph writes beside its log, each symbol's file, line and doc sentence
// (W-M1.2), and the repository graph `rashomon graph index` writes from the
// sidecars and the origin url in .git/config and each prompt reads in
// memory (W-M1.4; docs/autosteer/PLAN.md); and, where the session's content
// is kept, the brief for the first edit in each unit a prompt's selection
// lies in, written under the store's graph directory with no word of the
// prompt (W-M2.3 hook half, D12).
// 6 adds the session's content kept under the store's graph directory
// where the consent on file is at record scope v5 (ruling 15, W-M2.11 step
// 1d): for each Write, Edit or MultiEdit of a Go file in an indexed
// repository, what the file declares, in one session log per repository,
// and at each prompt the conflict base each such edit is checked against,
// beside the unit briefs. It is a capability class of its own, so a yes to
// 5 does not cover it (SessionContentScope). 6 also names three kinds in
// the session's record: plan_check for an accepted plan checked against the
// spec's path rules (W-M2.6; any record scope, rule ids in the clear) and,
// where the content is kept, unitbrief_miss and conflict_check for each such
// edit (W-M2.3, W-M2.4).
// 6 also says, before its release, that the go tool pgraph runs loads the
// packages the code imports and that the names of their functions and types
// a call or an embed reaches go to .pgraph: a correction of the words, with
// no new read.
// 7 adds two reads at the end of a reply that wrote a file and when a
// session's ledger is printed: where a repository graph is in reach, its
// configuration and the origin url from the repository's git files, read
// in memory to name the unit each written file lies in, storing neither
// (W-M3.1).
// From 7 on, every change to the screen's words moves the version: builds
// from main are installed and consented to between tags, so an unreleased
// version is not private. Each version's words are pinned by their digest
// (TestScopeText_PinnedToItsVersion).
// 8 changes the words: the repository's id drops an empty or default port
// too, and a relative origin gives the path's hash
// (baseline.NormalizeOrigin); the graph index paragraph says when
// `rashomon graph index` writes .rashomon/graph.json; the paragraph for a
// session that starts or is cleared says what a /clear keeps in the store's
// clear directory and when it is removed; and a paragraph of its own says
// the answers on file are kept unsigned, where a program that runs as the
// user can change them (CONSENT-GATE1).
// 9 changes the words: the KEPT paragraph names, for each edit in an
// indexed repository of a file in a language the index of that repository
// was built to read (6 to 8 named a Go file alone), each declaration with
// its kind (a class among them), its line and the number of parameters it
// takes, the line and number of arguments of each call, the names the file
// takes from each import, and the module of the file; the read-in-memory
// list adds, after an edit, the repository graph and the edited file (up
// to 1 MiB), to name the functions that call the edited one; the
// never-stored paragraph says edits for Go edits and symbols for Go
// symbols; the unit brief is read after an edit of a file in a language
// the index reads; the short screen says each edit for each Go edit; and
// the plugin's description names such an edit.
// 10 changes the words: the graph index paragraph says rashomon reads the
// Go and Python files at or under the units the configuration declares, as
// an inferred unit may now be one .py file, and that over 64 KiB it leaves
// units out, each named, until the configuration fits, and writes nothing
// when it would still be over (PYUNITS1); and the paragraph for a session
// that starts or is cleared says that, in a project whose root holds a
// Python manifest, the test command is also read from the names of the
// files under that root (PYGATE1).
// 11 changes the words: the paragraph for a session that starts or is
// cleared says, when the project's root holds a Go or Python manifest, how
// many directories hold files of that language, in place of the names of
// the Go package directories (BRIEF-PY); the records row says the
// checkpoint keeps up to 64 claims of the agent's final message (A-r3);
// and the paragraph for the graph index names the reads of
// .rashomon/graph.json at a Python file's edit and at a plan check.
// 12 is not used on this line: it is left to the fourth pull request of
// the transcript-learning design in pull request 379 (comments 7249222067
// and 7249233260 on 379), not to 379 itself, which is a design draft and
// changes no words; when this line joins main, the joined words take the
// next number free above both.
// 13 changes the words: the graph index paragraph says that, on the run
// that writes an inferred .rashomon/graph.json in a repository whose root
// holds .git, it looks for .rashomon/graph.jsonl in the directory above
// and, when none is there, lists up to 256 of its entries and checks each
// directory among them for a .git directory, to print how many other git
// repositories sit beside the repository, naming none (SIBLINGS1).
// 14 changes the words: the graph index paragraph no longer says that no
// hook writes the graph. With the plugin, while the consent on file covers
// this version, a hook at session start and at each reply's end finds the
// git root at or above the working directory, other than the home
// directory or the file system root; with no index at it or up to four above, it writes
// .rashomon/graph.json there as graph index does and builds the graph,
// unless the store records that a hook wrote that file and it is gone;
// with an index at it, it builds the graph again when HEAD moves. The
// store keeps a file per such root, and the paragraph for a session that
// starts or is cleared says the block shows once that the file was
// written (FIRSTRUN1).
// 15 changes the words: the paragraph for a session that starts or is
// cleared says that when the project's root holds no build manifest of any
// language (a Makefile alone does not count), the block counts the
// directories that hold Python files; the brief asks pylite's row 4 test
// (lang.BareRoot) whether the root holds none (BRIEF-BARE).
// 16 changes the words: the paragraph on the hooks' budget says that
// session start can add about 1 s more after a compaction or a resume of a
// long session, while rashomon reads its transcript (CTX-COMPACT1).
// 17 changes the words: the graph index paragraph says that, of the strings
// in a Python file, the graph holds only table names, each the plain name a
// string in capitals that stands as a value names after FROM, JOIN,
// INSERT's INTO or UPDATE, with its line, as a table the function around
// the string, or the file, writes or reads; and its lists of what the
// prompt's selection tells the agent and of what a unit brief holds name
// tables, each with the functions and files that write it and read it and
// the ids of the lessons that apply to it (TABLE LINKS).
// 18 changes the words: the paragraph on the end of a turn says that the
// line says which checks passed and the counts while the summary is on,
// the counts only when they differ from those a line last showed in the
// session, and that with it off a done claim the record does not show
// still prints, with what the record shows (ENDLINE1).
// 19 changes the words: the records file's entry and the paragraphs on what
// a yes keeps and what is never stored say that, at record scope v5, a gate
// run's record keeps the number its test runner's summary line printed
// beside each of the closed list's words and no other part of the output
// (gate_counts); the short screen's NEVER STORED line says the same and no
// longer that rashomon keeps what it concluded; and the records file's
// entry names after_run and writes tree_skipped as 0 when the walk skipped
// none (STORE-SCHEMA11).
// 20 changes the words (screen 20; rulings 134, 135, 158, 159, 217 and
// 240): the paragraphs on what a yes keeps and what is read name every
// command that builds or checks the project as one class, the start_shown
// bit, the closed word for why a check's output was not read with a phrase
// for each of its six words, the table of the project's files at record
// scope v5 and the test command read from the project's files; the graph
// paragraph says that the hook removes .rashomon/graph.jsonl where
// .rashomon/graph.json is gone and leaves a linked .rashomon as it is, that
// .rashomon/.gitignore is written where none is, and that knowledge rows
// reach the agent only after a person trusts them; the paragraph on what
// it never writes, the end-of-turn line and the short screen take their
// ruled words; and an update of the plugin prints the lines of the update
// block (UpdateLines).
// 21 changes the words and the inventory (the learning release): a paragraph
// in the lessons section and a line on the short screen name what a
// `rashomon learn` command keeps and reads (episodes, labels with the
// leakage flag, effects, mining marks, requests and responses, sources, and
// the count of other hooks), where it is kept, its caps, the secret check
// each value passes and that `rashomon purge` removes it; the never-stored
// paragraph and the short screen's line name that as their one exception;
// and an update of the plugin prints the lines of the update block for it.
// 22 changes the words (the 1.2 review of 12-21, findings F1 and F2; nothing
// more is read): the paragraph on where the test command is read says that
// it is also read when a request names a file or a name from the code, or
// follows a turn that claimed done with no check, as 1.2 did; the lessons
// paragraph says that `rashomon learn replay` and `rashomon audit` read the
// transcripts of every project on this machine, as 1.2 did (audit since
// 1.0), names the before count `rashomon audit --keep` keeps in seed.json,
// as 1.0 did, and says that `rashomon purge` leaves the text a person puts
// under sources/; the inventory gains the rows of seed.json, its temporary
// file and the install key's temporary file, all written since 1.0; and an
// update of the plugin prints a line for each read and for seed.json
// (rulings 133 and 159 set the practice).
// Pinned by TRU-8.
const ScopeVersion = 22

// ErrNotImplemented is returned by stubs that a later PR fills.
var ErrNotImplemented = errors.New("disclose: not implemented in this build")

// Inventory is the whole disclosure, as JSON and as the input to every
// rendering.
type Inventory struct {
	Version      string          `json:"version"`
	ScopeVersion int             `json:"scope_version"`
	Entries      []HookEntry     `json:"entries"`
	Files        []FileRule      `json:"files"`
	SettingsKeys []SettingsWrite `json:"settings_writes"`
	Outputs      []OutputRule    `json:"outputs"`
	NeverEmit    []Forbidden     `json:"never_emit"`
	NeverWrite   []string        `json:"never_write"`
	Switches     []Switch        `json:"switches"`
	EnvVars      []EnvVar        `json:"env_vars"`
	Paragraphs   []Paragraph     `json:"screen_paragraphs"`
	Units        []UnitParagraph `json:"units"`
}

// HookEntry is one hook rashomon installs into Claude Code's settings.
type HookEntry struct {
	Event      string `json:"event"`
	Matcher    string `json:"matcher,omitempty"`
	Subcommand string `json:"subcommand"`
	TimeoutS   int    `json:"timeout_s"`
	Why        string `json:"why"`
	// Prints is what the entry's process may write to stdout: "nothing",
	// "user" or "user+model". The output gate (7.2.5) enforces it.
	Prints string `json:"prints"`
	Owner  string `json:"owner"`
}

// OutputRule is one field one event may carry, with its audience and whether
// the user-facing mirror of a model-facing field has been verified live.
type OutputRule struct {
	Event          string   `json:"event"`
	Field          string   `json:"field"`
	Audience       string   `json:"audience"` // "user" | "model"
	MirrorVerified bool     `json:"mirror_verified"`
	MirrorSource   string   `json:"mirror_source"`
	Templates      []string `json:"template_ids"`
}

// FileRule is one path rashomon may create under its store or elsewhere,
// what it holds, what it never holds and who removes it.
type FileRule struct {
	Base       string `json:"base"`
	Pattern    string `json:"pattern"`
	Mode       string `json:"mode"`
	Purpose    string `json:"purpose"`
	Holds      string `json:"holds"`
	NeverHolds string `json:"never_holds"`
	RemovedBy  string `json:"removed_by"`
	Owner      string `json:"owner"`
}

// SettingsWrite is one JSON pointer in one settings file rashomon writes.
type SettingsWrite struct {
	File    string `json:"file"`
	JSONPtr string `json:"json_ptr"`
	Writer  string `json:"writer"`
}

// Forbidden is one output field rashomon never emits on one event. Except is
// set on one row only: the non-zero-exit row's scoped exception (7.2.5).
type Forbidden struct {
	Event  string `json:"event"`
	Field  string `json:"field"`
	Why    string `json:"why"`
	Except string `json:"except,omitempty"`
}

// Switch is one user-settable switch, with the command that sets it, where
// it is stored, and whether it ratchets. Tech spec 7.2.4 had an expansion
// need a terminal and a reduction not; the owner reversed that for
// reductions (R33, 2026-10-31), so setting a switch either way refuses an
// agent session (internal/selfguard). No inventory row sets Ratchet today.
type Switch struct {
	Name    string `json:"name"`
	Default string `json:"default"`
	Command string `json:"command"`
	Stored  string `json:"stored"`
	Ratchet bool   `json:"ratchet"`
}

// EnvVar is one environment variable rashomon reads.
type EnvVar struct {
	Name     string `json:"name"`
	Effect   string `json:"effect"`
	TestOnly bool   `json:"test_only"`
}

// Paragraph is one paragraph of the consent screen, owned by the layer whose
// capability it discloses, citing the inventory rows it is rendered from.
type Paragraph struct {
	Owner string `json:"owner"`
	Text  string `json:"text"`
	Cite  string `json:"cite"`
}

// Sections of the inventory's print, in order (7.2.8).
const (
	SectionInstalled    = "INSTALLED"
	SectionConsent      = "CONSENT"
	SectionSwitches     = "SWITCHES"
	SectionStored       = "STORED"
	SectionHookCost     = "HOOK COST"
	SectionSaid         = "SAID TO THE AGENT"
	SectionNeverWritten = "NEVER WRITTEN BY RASHOMON"
	SectionRemove       = "REMOVE"
)

// Default is the build's inventory.
//
// P-21 fills Files: every path ANY package that writes under a store root
// creates -- not only internal/store's own, but internal/recap's and
// internal/baseline's, which write beside it -- read from each package's
// own exported names rather than copied as literal strings, so a renamed or
// added file shows up here by construction instead of by someone
// remembering to update a second list (TRU-23).
//
// Paragraphs is the consent screen's text (paragraphs.go). The other
// sections -- Entries, Outputs, SettingsKeys, NeverEmit, NeverWrite,
// Switches, EnvVars -- are owned by later PRs (output gate, disclose/status
// CLI) and are empty until each lands.
//
// An empty section here is "not yet described", not "this build does
// nothing" -- and that distinction currently lives only in this comment, not
// in the type: Default returns a nil error whether a section is genuinely
// empty or not yet owned, so a future consumer (a consent screen, `watch`)
// cannot tell "fully described, zero rows" from "undescribed" by looking at
// the Inventory alone. No caller does that today, so it is not yet a
// behaviour gap, only a sharp edge the next caller needs to know about.
func Default() (Inventory, error) {
	return Inventory{
		ScopeVersion: ScopeVersion,
		// One call per line: each card that adds inventory adds one line here, so
		// two of them merge instead of conflicting on a nested append.
		Files: slices.Concat(
			defaultFiles(),
			firedFiles(),
			blastReadFiles(),
			learnFiles(),
			specFiles(),
			knowTrustFiles(),
			evidenceFiles(),
			configFiles(),
			continuityFiles(),
			overlayRunFiles(),
			unitBriefFiles(),
			sessionContentFiles(),
			clearFiles(),
			firstRunFiles(),
			seedKeptFiles(),
			installKeyTempFiles(),
		),
		Paragraphs: defaultParagraphs(),
		Units:      defaultUnits(),
	}, nil
}

// defaultFiles is the FileRule for every path any package that writes under
// a store root creates -- internal/store's own, plus internal/recap's and
// internal/baseline's, which write beside it rather than through it. Base is
// a path relative to the store root; Pattern is the file name within it, or
// a glob when the base itself varies per session (runs/<session>/...) or per
// project (baseline/<key>.json).
//
// Three files hold a destination's identity and nothing else about it: a
// host named in records.ndjson travels in the clear because the report has
// to show it to be useful, but forgetting a host must make the hostname
// LEAVE the store's bytes while still letting later forgets and the report's
// suppression recognise it again -- which is what the keyed digest in
// gaps.ndjson and forgotten-hosts.ndjson is for (store/gaps.go, HostDigest).
// baseline/<key>.json is the exception that proves the rule rather than a
// fourth instance of it: it is the one file here that holds hostnames in the
// clear, by design, because a novelty baseline has no later-forget path to
// protect against yet (ForgetFile exists but nothing calls it from a user
// command in this tree) and a keyed digest cannot answer "which host is new"
// without the plaintext to compare.
func defaultFiles() []FileRule {
	rules := append([]FileRule{
		{
			Base:       "",
			Pattern:    store.FileInstallKey,
			Mode:       "0600",
			Purpose:    "the per-install key everything else here digests keyed with",
			Holds:      "32 bytes from crypto/rand, written once",
			NeverHolds: "a hostname, a path, or any call's content",
			RemovedBy:  "purge",
			Owner:      "store",
		},
		{
			Base:       "",
			Pattern:    store.FileInstallMeta,
			Mode:       "0600",
			Purpose:    "the install's identity and the schema version it writes, and what watch found and changed, which detach and purge put back",
			Holds:      "install_id, created_at_unix_ms, schema_version; once watch has run, settings_existed, the sha256 of settings.json before and after watch, the directories watch created, and the work tree a confirmed store root sits in",
			NeverHolds: "a hostname or any call's content",
			RemovedBy:  "purge",
			Owner:      "store",
		},
		{
			// SetRootInWorkTree writes the new record under this name and
			// renames it over install.json (internal/store).
			Base:       "",
			Pattern:    "." + store.FileInstallMeta + ".tmp-*",
			Mode:       "0600",
			Purpose:    "install.json's replacement; present only for the instant between the write and the rename, or after a crash in between",
			Holds:      "what install.json is about to hold",
			NeverHolds: "a hostname or any call's content",
			RemovedBy:  "the write that made it (renamed over install.json); purge",
			Owner:      "store",
		},
	}, runSegmentFiles()...)
	return append(rules, append([]FileRule{
		{
			Base:       "",
			Pattern:    store.FileRecordingPaused,
			Mode:       "0600",
			Purpose:    "the marker that recording is paused machine-wide, and since when",
			Holds:      "one Unix-millisecond timestamp",
			NeverHolds: "anything else",
			RemovedBy:  "rashomon resume; purge",
			Owner:      "store",
		},
		{
			Base:       "",
			Pattern:    store.FileResolvedCap,
			Mode:       "0600",
			Purpose:    "the size cap the last hook call resolved, so status shows the cap eviction runs with rather than the one its own environment would resolve",
			Holds:      "the cap in bytes, and, when the cap variable was not a byte count, one line quoting the value it held and naming the default that applied",
			NeverHolds: "a hostname or any call's content",
			RemovedBy:  "purge",
			Owner:      "store",
		},
		{
			Base:       "",
			Pattern:    recap.StateFileName,
			Mode:       "0600",
			Purpose:    "recap's own bookkeeping: the last turn it evaluated, whether that evaluation was healthy, and which (session, prompt) pairs it has already spoken or checked, so a replayed turn is not announced twice; the counts behind the last AutoSteer clause a line printed, so the clause prints only when they change; the prompt of a session's last turn end that raised the done flag, and digests of the evidence that flag judged, so the next prompt tells the agent once and the note and the flag are each said once per evidence; and, for a session whose last turn edited files without running the project's test command, what the next prompt's note says",
			Holds:      "a Unix-millisecond timestamp, a health flag, and session/prompt ids; a short string of the last printed clause's counts and up to three 16-hex-digit digests per session; for such a session, the turn end's record seq, the test runner's name and the name of the file the command was read from -- never a tool call's content",
			NeverHolds: "a tool call's content",
			RemovedBy:  "purge",
			Owner:      "recap",
		},
		{
			// writeState writes recap.json by temp-then-rename beside it
			// (internal/recap/state.go), one uniquely named temp file per
			// write, not under the store's runs/ tree, so it is a
			// root-level sibling like recap.json rather than a run-segment
			// pattern.
			Base:       "",
			Pattern:    recap.StateTempPrefix + "*",
			Mode:       "0600",
			Purpose:    "recap.json's own temp-then-rename write target; present only for the instant between the write and the rename, or after a crash in between",
			Holds:      "the same fields recap.json holds",
			NeverHolds: "a tool call's content",
			RemovedBy:  "the write that made it (renamed over recap.json); the next recap write, once it is a minute old; purge",
			Owner:      "recap",
		},
		{
			// recap.StateTempName: the one shared temp name builds through
			// v1.1.0 wrote, which a store written by one of them may still
			// hold. Nothing writes it now.
			Base:       "",
			Pattern:    recap.StateTempName,
			Mode:       "0600",
			Purpose:    "recap.json's temp-then-rename write target in builds through v1.1.0; present only after such a build crashed between the write and the rename",
			Holds:      "the same fields recap.json holds",
			NeverHolds: "a tool call's content",
			RemovedBy:  "purge",
			Owner:      "recap",
		},
		{
			Base:       baseline.DirName,
			Pattern:    baseline.FilePattern,
			Mode:       "0600",
			Purpose:    "one project's novelty baseline: every host any of its sessions has named, kept outside the evictable run store so eviction cannot make an old host look new again",
			Holds:      "every host this project's sessions have named, IN THE CLEAR, with the session and timestamp that first named each",
			NeverHolds: "a tool call's content, or anything about a host beyond its name and when it was first named",
			RemovedBy:  "purge",
			Owner:      "baseline",
		},
		{
			Base:       baseline.DirName,
			Pattern:    baseline.LockName,
			Mode:       "0600",
			Purpose:    "the lock every load-modify-save of a baseline takes, so a render and a forget cannot each save a copy loaded before the other's change",
			Holds:      "nothing: it is empty, and only the lock on it matters",
			NeverHolds: "anything",
			RemovedBy:  "purge",
			Owner:      "baseline",
		},
		{
			Base:       "",
			Pattern:    store.FileGaps,
			Mode:       "0600",
			Purpose:    "one record per removal a forget made",
			Holds:      "the reason, the time window, the count removed, and -- for a host-scoped forget -- the host's keyed digest",
			NeverHolds: "the removed content, or the host name a host-scoped forget removed",
			RemovedBy:  "purge",
			Owner:      "store",
		},
		{
			Base:       "",
			Pattern:    store.FileConsent,
			Mode:       "0600",
			Purpose:    "every consent you gave: one record per line, appended when you answer y to the consent screen or a notice counts as shown, and read by every layer before it records or adds a note",
			Holds:      "the scope and disclosure versions agreed to, the record scope, whether notes were on, a SHA-256 of the exact text shown, this binary's version and SHA-256, how the consent was given, and when",
			NeverHolds: "the text shown, or anything about a session",
			RemovedBy:  "compaction at 64 KiB to the latest record per way of giving it and per scope version; purge",
			Owner:      "consent",
		},
		{
			// compact writes the compacted file under this name beside
			// consent.json and renames it over it (internal/consent).
			Base:       "",
			Pattern:    "." + store.FileConsent + ".tmp-*",
			Mode:       "0600",
			Purpose:    "consent.json's compaction target; present only for the instant between the write and the rename, or after a crash in between",
			Holds:      "the records consent.json keeps",
			NeverHolds: "the text shown, or anything about a session",
			RemovedBy:  "the compaction that wrote it (renamed over consent.json); purge",
			Owner:      "consent",
		},
		{
			Base:       "",
			Pattern:    store.FileHarnesses,
			Mode:       "0600",
			Purpose:    "per harness and surface switches; watch writes whether Agent SDK programs are recorded, from the consent screen's second question",
			Holds:      "a version, and per surface whether it records (on or paused) and whether it steers",
			NeverHolds: "anything about a session or a call",
			RemovedBy:  "purge",
			Owner:      "consent",
		},
		{
			// WriteSDKAnswer writes the new file under this name and
			// renames it over harnesses.json (internal/consent).
			Base:       "",
			Pattern:    "." + store.FileHarnesses + ".tmp-*",
			Mode:       "0600",
			Purpose:    "harnesses.json's replacement; present only for the instant between the write and the rename, or after a crash in between",
			Holds:      "what harnesses.json is about to hold",
			NeverHolds: "anything about a session or a call",
			RemovedBy:  "the write that made it (renamed over harnesses.json); purge",
			Owner:      "consent",
		},
		{
			Base:       "",
			Pattern:    store.FileForgottenHosts,
			Mode:       "0600",
			Purpose:    "every host a `forget --host` has ever named, kept so a later report still suppresses it and a repeat forget recognises it",
			Holds:      "the host's keyed digest (HMAC-SHA256 under the install key)",
			NeverHolds: "the host name",
			RemovedBy:  "purge",
			Owner:      "store",
		},
		{
			Base:       "",
			Pattern:    store.FileHarnessCounts,
			Mode:       "0600",
			Purpose:    "how often a hook entry stood down because the agent harness calling it was not the one this install is for, written only by the entry that stood down",
			Holds:      "a version; per harness pair, a count per day for at most 30 days, when it last stood down and the evidence kinds that decided it; a keyed digest of each counted session, at most 256, so a session counts once",
			NeverHolds: "a session id in the clear, a path, or anything about a call",
			RemovedBy:  "purge",
			Owner:      "store",
		},
		{
			// RecordHarnessMismatch locks this sidecar, never the data file,
			// so the data file can be replaced by rename under the lock.
			Base:       "",
			Pattern:    store.FileHarnessCountsLock,
			Mode:       "0600",
			Purpose:    "the lock harness_counts.json's writer takes; its content is never read",
			Holds:      "nothing",
			NeverHolds: "anything",
			RemovedBy:  "purge",
			Owner:      "store",
		},
		{
			Base:       "",
			Pattern:    "." + store.FileHarnessCounts + ".rashomon-*",
			Mode:       "0600",
			Purpose:    "harness_counts.json's replacement; present only for the instant between the write and the rename, or after a crash in between",
			Holds:      "what harness_counts.json is about to hold",
			NeverHolds: "a session id in the clear, a path, or anything about a call",
			RemovedBy:  "the write that made it (renamed over harness_counts.json); purge",
			Owner:      "store",
		},
	}, append(recordScopeFiles(), append(indexFiles(), append(bodiesFiles(), labFiles()...)...)...)...)...)
}

// runSegmentFiles is defaultFiles' run segment, the files under
// runs/<session>, in inventory order (split out under Law 10, card
// STALE-NUDGE1, when the stale marker joined it).
func runSegmentFiles() []FileRule {
	const runSegment = store.DirRuns + "/<session>"
	return append([]FileRule{
		{
			Base:       runSegment,
			Pattern:    store.FileRecords,
			Mode:       "0600",
			Purpose:    "the append-only, totally ordered record of one session's declared and executed tool calls",
			Holds:      "tool name, program, verb class, argc, hosts and ssh_hosts the call named, the runner a test or build line ran in the words of the binary's own list (runner_name) and the stage of its pipe that hid the exit status (masked_by), each one of a closed set of words the binary ships and never a word of the command, transcript path, permission mode, agent type, file label, whether the call named rashomon's store root (one bit, D173b), whether the hook could not read where its line started because of a leading cd it does not read (location_unread, one bit, present only when true), whether one of its line's commands launches a script or a shell that may run a test (launch, one bit, present only when true), whether the start of a test, build, lint, type check or scan line is shown: no leading cd or pushd step, or every such step read and its directory one this user could enter when the hook looked (start_shown, one bit, present only when true), for a line on which a stage runs after its test or build runner's pipeline, or, where it names no runner, after the pipeline of its first command that launches, how many of the paths the line may write those later stages name, whether one of them may write a path it does not name and whether one runs a program whose writes no word of the line names (after_run: a count and two bits, never a path or a word of the line; null on every other line), rule match, outcome, exit code and timing, and keyed digests of its working directory and its shape; where a call matched a forbid_command rule of the spec it was judged against, a spec_event with the rule's id, the content digest of the spec file that declared it, the hook event and the seq the call's execution landed at; where a call matched the after pattern of an order rule of that spec, an after_hit with the same four, its exit status, whether it ran in the foreground, the keyed digest of its working directory and one bit for a line that may run the after program but does not show it, no command text; where a Bash call's line was read for an order rule of that spec, a then_check with the rule's id, the content digest of the spec file that declared it, the seq the call's execution landed at and one word for whether the line runs the rule's then (yes, no or maybe), no command text; where an accepted plan was checked against the spec's path rules, a plan_check with the seq the plan's call landed at, the id of each rule that covered a path the plan names, in the clear, three counts (the distinct paths a rule covered, how many of them the project did not hold yet, and the path and rule pairs) and keyed digests of those paths, never a path or a word of the plan; where the session's content is kept, for an edit of a file in a language the index reads whose unit's brief could not be given, a unitbrief_miss with the seq the edit landed at, a keyed digest of the unit's id and one word for why (absent, stale or refused); where the session's content is kept, for an edit of a file in a language the index reads checked against its prompt's conflict base, a conflict_check with the seq the edit landed at, the graph's commit, a keyed digest of the edited file and, for each conflict the edit leaves, its kind and its rule's id in the clear, a keyed digest of its identity, and its unit and its subject (a symbol or file) as global ids with the unit's path; for a command run in the background, an outcome_join when its end is announced: the call's id, ok or failed and its exit code, never the announcement's description or output path; at record scope v5 only, the scope every consent from this build records, its working directory, its project root, the file path an edit names, the files a shell line may write (written_paths) and, in each turn end's checkpoint, the project root the turn was checked against and, for each check whose project root is not the turn's, that check's root (project_root), and for each repository root in which a call of the session wrote with no check counting there run after that write, the root, the seq of the last such write and one bit for whether any such write named its file (written), in the clear, and the SHA-256 of the file an edit names as the call left it (content_sha256), and for a test or build line run in the foreground whose call ended with no error, the SHA-256 of its table of the project's files (tree_state; see tree-state-*), the count of folders that table's walk could not read and skipped (tree_skipped, 0 when it skipped none) and one word for whether the call itself moved a listed file (call_state: same or moved), and, where a test runner's summary line with counts decided how a call's output reads, the number that line printed beside each of the words " + countWordsText() + ", 0 for a word it did not print, and no other part of the output (gate_counts), which record scope v4, a store with no consent from this build, withholds. The checkpoint keeps up to 64 claims of the agent's final message, each as the message it was read from (final_message at a turn end), its class, strict or loose, its verdict, the ids of the gates it was read against, and a keyed hash of its sentence, never its text. Each turn end's checkpoint also keeps how many such roots its size limit left out (written_omitted) and one word for why one may be missing: no_consent, no_project, oversize or incomplete (written_unknown). A done claim is kept on a complete Stop whether the gates or the expected evidence read it, as at v1.0-AutoSteer. Each turn end's checkpoint also keeps, for each check whose last run passed, how the files that run covers stood at that turn end: one word for that run's tree against the turn end's (tree's bound: met, held, own, foreign or unknown) and, where the run's table of the project's files was read, how many listed files had changed and how many were gone, how many of each git ignores, how many folders the run's walk, the turn end's walk and either walk skipped, and one bit for whether the run's record says the call itself moved no listed file (tree's state), never a file's name or SHA-256; and, once, the word for the row of the end line it printed (stop's row), for the test command read from the project's files where no spec names one, a keyed digest of its words and directory, never a word of it, one bit for whether the project's index had learned a test check and one for whether the command was waiting on its first pass (stop's inferred), and one bit for whether the project's index held any entry (stop's indexed). The checkpoint's size limit may leave a list out, as at the release",
			NeverHolds: "file contents, prompts, any part of a tool response or other tool output beyond the numbers gate_counts keeps at record scope v5, a call's other arguments in the clear, a Bash command's text (this build leaves the command field null at every record scope), or a spec file's text, paths or patterns (of a spec, only its digest and its rules' ids)",
			RemovedBy:  "forget --since, --before or --host; size-cap eviction; purge",
			Owner:      "store",
		},
		{
			Base:       runSegment,
			Pattern:    store.FileSpill,
			Mode:       "0600",
			Purpose:    "an execution or terminal record the ordered append lock could not place in time",
			Holds:      "the same fields records.ndjson holds, unordered",
			NeverHolds: "file contents, prompts, any part of a tool response or other tool output beyond the numbers gate_counts keeps at record scope v5, a call's other arguments in the clear, a Bash command's text (this build leaves the command field null at every record scope), or a spec file's text, paths or patterns (of a spec, only its digest and its rules' ids)",
			RemovedBy:  "forget --since, --before or --host; size-cap eviction; purge",
			Owner:      "store",
		},
		{
			Base:       runSegment,
			Pattern:    store.FileSteer,
			Mode:       "0600",
			Purpose:    "one line per steer decision in the session, delivered or not, appended under the run's lock",
			Holds:      "the pattern, its level, channel and arm, the hook event, the Claude Code version and the channel's verified floor and exclusions, the once-per-session notice the line printed, if any, and, on a later line of its own, whether Claude Code's transcript showed a delivered note (seen, absent or unreadable; never the transcript's content), the seqs of the records it rests on, the slot values its message bound, and on a delivered or flagged line the message text shown (except a request's preflight note at record scope v4, which keeps a count of the paths it named and keyed digests of them, and except the briefing after Claude Code compacts the conversation, which quotes your earlier instructions to the agent word for word; the record keeps only each quote's length and a keyed digest, never your words), each capped at 2,048 bytes",
			NeverHolds: "a tool call's arguments or response beyond the slot values a message names",
			RemovedBy:  "size-cap eviction, with its run; purge. forget --since, --before and --host do not rewrite it",
			Owner:      "store",
		},
		{
			Base:       runSegment,
			Pattern:    store.FileCoverage,
			Mode:       "0600",
			Purpose:    "the configuration state resolved for the session",
			Holds:      "phase, hook outcome, and the session's own working directory",
			NeverHolds: "a tool call's content",
			// Coverage records stay through a forget on purpose (store/gaps.go:
			// "Coverage records stay: they describe whether the run could be
			// trusted"): ForgetWindow never opens coverage.ndjson. What does
			// remove it is a whole run directory going, which eviction and
			// purge both do.
			RemovedBy: "size-cap eviction; purge",
			Owner:     "store",
		},
		{
			Base:       runSegment,
			Pattern:    store.FileProbe,
			Mode:       "0600",
			Purpose:    "a liveness marker for the session's hook entries",
			Holds:      "one Unix-millisecond timestamp",
			NeverHolds: "anything else",
			RemovedBy:  "size-cap eviction; purge",
			Owner:      "store",
		},
		{
			Base:       runSegment,
			Pattern:    store.FileSeq,
			Mode:       "0600",
			Purpose:    "the session's last allocated record sequence number",
			Holds:      "one integer",
			NeverHolds: "anything else",
			RemovedBy:  "size-cap eviction; purge",
			Owner:      "store",
		},
		{
			Base:       runSegment,
			Pattern:    store.FileLockWait,
			Mode:       "0600",
			Purpose:    "the longest any one hook call of the session waited for the store's locks",
			Holds:      "one integer, in milliseconds, rounded up; absent until a call has waited",
			NeverHolds: "anything else",
			RemovedBy:  "size-cap eviction; purge",
			Owner:      "store",
		},
		{
			Base:       runSegment,
			Pattern:    store.FileStaleArmed,
			Mode:       "0600",
			Purpose:    "a hint that a gate ran since the last edit the session's steer step judged for stale evidence",
			Holds:      "nothing; present after a gate run, removed by the next judged edit",
			NeverHolds: "anything",
			RemovedBy:  "the steer step; size-cap eviction; purge",
			Owner:      "store",
		},
	}, append(treeStateFiles(runSegment), append(noticeFiles(runSegment), specNoneFiles(runSegment)...)...)...)
}

// indexFiles is the inventory's rows for the project index the Stop hook's
// recap reads and writes (verify.IndexPath, card 2.4), and its replacement,
// then the checkpoint file's (checkpointFiles) and the passed file's
// (passedFiles). Like recordScopeFiles, they sit apart from defaultFiles for
// Law 10.
func indexFiles() []FileRule {
	const base = verify.DirName + "/" + verify.ProjectsDir
	return append([]FileRule{
		{
			Base:       base,
			Pattern:    baseline.FilePattern,
			Mode:       "0600",
			Purpose:    "one project's index of the test and build commands its sessions have run, so a command two sessions ran in thirty days is required before a turn reads verified",
			Holds:      "the project's directory in the clear and, per command family, a keyed digest of its runner's words, a keyed digest of the directory it ran in, its kind, how many sessions ran it, the last of them by session id, and when it was first and last seen",
			NeverHolds: "a command's arguments or output, or anything about a call beyond its family",
			RemovedBy:  "eviction of the least recently seen families at 64 KiB; purge",
			Owner:      "verify",
		},
		{
			Base:       base,
			Pattern:    "." + baseline.FilePattern + ".tmp-*",
			Mode:       "0600",
			Purpose:    "a project index's replacement; present only for the instant between the write and the rename, or after a crash in between",
			Holds:      "what the project index is about to hold",
			NeverHolds: "a command's arguments or output, or anything about a call beyond its family",
			RemovedBy:  "the write that made it (renamed over the index); purge",
			Owner:      "verify",
		},
	}, append(checkpointFiles(), passedFiles()...)...)
}

// recordScopeFiles is the inventory's rows for the record_scope marker and
// its replacement, which internal/consent writes beside consent.json for
// the hook to read. They sit apart from defaultFiles, whose length Law 10
// holds where it is (test/acceptance's ratchet).
func recordScopeFiles() []FileRule {
	return []FileRule{
		{
			// Every consent write removes it, appends to consent.json and
			// writes it again from consent.json's answer (internal/consent);
			// the hook reads it on every call (internal/store).
			Base:       "",
			Pattern:    store.FileRecordScope,
			Mode:       "0600",
			Purpose:    "the record scope consent.json names, kept beside it so a hook call reads one word instead of parsing consent.json; no marker means the v4 shape, without paths or command text",
			Holds:      "v4 or v5",
			NeverHolds: "anything else",
			RemovedBy:  "every consent write, which writes it again after; purge",
			Owner:      "consent",
		},
		{
			Base:       "",
			Pattern:    "." + store.FileRecordScope + ".tmp-*",
			Mode:       "0600",
			Purpose:    "record_scope's replacement; present only for the instant between the write and the rename, or after a crash in between",
			Holds:      "v4 or v5",
			NeverHolds: "anything else",
			RemovedBy:  "the write that made it (renamed over record_scope); purge",
			Owner:      "consent",
		},
		{
			// Every consent write removes it, appends to consent.json and
			// writes it again from consent.json's answer, and every session
			// start puts it right (internal/consent, internal/hook).
			Base:       "",
			Pattern:    store.FileSteerDisclosure,
			Mode:       "0600",
			Purpose:    "the highest steering disclosure consent.json holds, kept beside it so a hook call reads one number instead of parsing consent.json; no marker means no consent to steering, so a note is shown to you as a flag and not sent to the agent",
			Holds:      "a non-negative integer, the highest steer disclosure version consented to",
			NeverHolds: "anything else",
			RemovedBy:  "every consent write, which writes it again after; purge",
			Owner:      "consent",
		},
		{
			Base:       "",
			Pattern:    "." + store.FileSteerDisclosure + ".tmp-*",
			Mode:       "0600",
			Purpose:    "steer_disclosure's replacement; present only for the instant between the write and the rename, or after a crash in between",
			Holds:      "a non-negative integer",
			NeverHolds: "anything else",
			RemovedBy:  "the write that made it (renamed over steer_disclosure); purge",
			Owner:      "consent",
		},
	}
}
