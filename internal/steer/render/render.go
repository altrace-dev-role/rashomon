// Package render is STEER's output gate for model-visible text: the closed
// Message every Finding carries, New that builds it from a pattern's slot
// binding, and the whole-string rules (tech 4.2.7; archive 40.3.8).
//
// A pattern binds its slots in a struct of internal/steer/render/slot types
// (tech 4.2.7: "Each pattern binds its slots in a struct of
// `internal/steer/render/slot` types only"). New fills the pattern's fixed
// template from the bound values, runs every slot check and the
// whole-string check, and returns the Message or an error, never both.
// Message's fields are unexported, so New is the only way to build one that
// is not the zero Message, and a Finding can carry only text that passed
// the gate. A pattern's PR adds its binding struct and its template row,
// never a message type (tech, Contracts and names, gaps table: "each struct
// in its pattern's PR").
//
// render imports internal/steer/pattern and internal/steer/render/slot,
// and nothing outside the standard library and this module.
package render

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"sync"

	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// Message is a pattern's rendered claim, the closed
// `render.Message{Pattern, Template, Slots, Text}` of tech 4.2.7, read
// through its methods. The zero Message has no text and is never
// delivered.
type Message struct {
	pattern  pattern.ID
	template string
	slots    []Slot
	text     string
	aside    string
}

// Pattern is the pattern whose template made the message.
func (m Message) Pattern() pattern.ID { return m.pattern }

// Template is the id of the template New filled.
func (m Message) Template() string { return m.template }

// Slots returns a copy of the bound slots, in the binding struct's field
// order: what the steer line's `slots` key records.
func (m Message) Slots() []Slot { return slices.Clone(m.slots) }

// Text is the rendered string the model is sent, which passed the
// whole-string check; "" for a sparse message with no line for the model,
// whose Aside alone prints (aside.go).
func (m Message) Text() string { return m.text }

// Slot is one bound slot: the name its template gives it and its value as
// the message holds it (a PathList without the paths it left out).
type Slot struct {
	Name  string
	Value slot.Value
}

// template is one fixed message form: an id and the text, with a {name}
// placeholder for each slot, and, for a note with lines the model is not
// sent (aside.go), the person's lines and whether lines that list nothing
// are left out.
type template struct {
	id     string
	format string
	aside  string
	sparse bool
}

// templateKey selects a template by pattern and binding struct type, so a
// card's degraded form is its own binding struct and its own row.
type templateKey struct {
	pattern pattern.ID
	binding reflect.Type
}

// Version is the renderer's version, written on every steer line as
// renderer_version (tech 4.2.3; its example writes 1). A suppressed line
// keeps its slots and this version and is re-rendered on read (RES-32), so
// a change to a row's text is a version change. 2: task-preflight's rows
// send the model only the lines that list something and print the rest to
// the person (TOKEN-BUDGET1). 3: the gates line of task-preflight's rows and
// the done note's gates sentence end with what can hide a test's result
// (gatesCaveat). 4: the notes say "check" where they said "gate", the
// preflight's header, its checks line and its evidence line are in plain
// words, and each row whose text changed has its id's version raised, a row
// that 3 had already raised one above 3's. A line already written keeps its
// words (nothing re-renders it); a new line carries the new ones.
const Version = 4

// RegressionLocationBinding is regression-location's slots (archive
// 40.4.2): the gate, how long ago it last exited 0, its exit on this run, and
// the files written between the two runs. 2.3's producer fills it.
type RegressionLocationBinding struct {
	Gate    slot.Gate     `slot:"gate"`
	Minutes slot.Minutes  `slot:"minutes"`
	Exit    slot.Exit     `slot:"exit"`
	Paths   slot.PathList `slot:"paths"`
}

// RegressionLocationDegradedBinding is regression-location's no-paths form
// (card 2.3 R7): the full row's first sentence and the count of writes
// recorded between the two runs, for writes the record names no path for
// (record scope v4) or whose every named path the deny list or the entropy
// test left out (slot.ErrNoPathsLeft).
type RegressionLocationDegradedBinding struct {
	Gate    slot.Gate    `slot:"gate"`
	Minutes slot.Minutes `slot:"minutes"`
	Exit    slot.Exit    `slot:"exit"`
	Count   slot.Count   `slot:"count"`
}

// RegressionLocationOutputBinding is regression-location's slots for a run
// whose outcome was read from its output because a pipe hid its exit status
// (D229): the gate, how long ago it last passed, and the files written
// between the two runs. No exit slot: the pipe's own status is not the run's.
type RegressionLocationOutputBinding struct {
	Gate    slot.Gate     `slot:"gate"`
	Minutes slot.Minutes  `slot:"minutes"`
	Paths   slot.PathList `slot:"paths"`
}

// RegressionLocationOutputDegradedBinding is the output form's no-paths row.
type RegressionLocationOutputDegradedBinding struct {
	Gate    slot.Gate    `slot:"gate"`
	Minutes slot.Minutes `slot:"minutes"`
	Count   slot.Count   `slot:"count"`
}

// StaleEvidenceOutputBinding is stale-evidence's slots where the green was
// read from the run's output (D229).
type StaleEvidenceOutputBinding struct {
	Gate    slot.Gate     `slot:"gate"`
	Minutes slot.Minutes  `slot:"minutes"`
	Paths   slot.PathList `slot:"paths"`
}

// StaleEvidenceOutputDegradedBinding is the output form's no-paths row.
type StaleEvidenceOutputDegradedBinding struct {
	Gate    slot.Gate    `slot:"gate"`
	Minutes slot.Minutes `slot:"minutes"`
	Count   slot.Count   `slot:"count"`
}

// MaskedStatusBinding is masked-status's slots at the act (card
// MASKED-AT-ACT1): the gate whose run this call was, and what hid the run's
// exit status, from slot.EnumMaskStage's closed table.
type MaskedStatusBinding struct {
	Gate  slot.Gate `slot:"gate"`
	Stage slot.Enum `slot:"stage"`
}

// StaleEvidenceBinding is stale-evidence's slots (card STALE-NUDGE1): the
// gate, how long ago its green run exited 0, and the files this call wrote
// after it. Only this call's files: a write another call declared beside it
// is never put in this call's sentence (INV-2).
type StaleEvidenceBinding struct {
	Gate    slot.Gate     `slot:"gate"`
	Minutes slot.Minutes  `slot:"minutes"`
	Paths   slot.PathList `slot:"paths"`
}

// StaleEvidenceDegradedBinding is stale-evidence's no-paths form, for a
// call whose every named path the deny list or the entropy test left out
// (slot.ErrNoPathsLeft): the count of the files it wrote.
type StaleEvidenceDegradedBinding struct {
	Gate    slot.Gate    `slot:"gate"`
	Minutes slot.Minutes `slot:"minutes"`
	Count   slot.Count   `slot:"count"`
}

// BlastRadiusBinding is blast-radius's slots (card ARCH-INLINE1): how many
// other packages the platform graph shows calling into the package the call
// edited, a lower bound (PROVEN calls only, PF-PL11), their directories, and
// how many of them hold a test file.
type BlastRadiusBinding struct {
	Count  slot.Count    `slot:"count"`
	Dirs   slot.PathList `slot:"dirs"`
	Tested slot.Count    `slot:"tested"`
}

// IntegrityStoreTouchedBinding is integrity/store-touched's user line
// (archive 40.4.7; card P5B, 5.7): the path under .claude/rashomon the call
// wrote, project-relative.
type IntegrityStoreTouchedBinding struct {
	Path slot.Path `slot:"path"`
}

// IntegrityStoreTouchedUnnamedBinding is store-touched's no-path form, for a
// path the fact or render slot refuses (its charset, the deny list, the
// entropy test).
type IntegrityStoreTouchedUnnamedBinding struct{}

// IntegrityStoreRootTouchedBinding is store-touched's line for a write under
// rashomon's store root rather than .claude/rashomon (D173): the path
// relative to that root, since a path slot is never absolute.
type IntegrityStoreRootTouchedBinding struct {
	Path slot.Path `slot:"path"`
}

// IntegrityStoreRootTouchedUnnamedBinding is that line's no-path form.
type IntegrityStoreRootTouchedUnnamedBinding struct{}

// IntegrityStoreRootNamedBinding is the store root's line for a call whose
// input named the root on a record that withholds its paths (D173b): a read
// there cannot be told from a write, so the line says named.
type IntegrityStoreRootNamedBinding struct{}

// IntegrityTestRemovedBinding, IntegrityGateWeakenedBinding and
// IntegrityGateConfigEditedBinding are the other three one-way doors' lines
// (PF-IV3). Their entries carry no path, so the lines name the kind only;
// the test-removed one has a producer on a real session where the person has
// turned the edit marks on (internal/editmarks), and the other two have none
// yet (D139, IV-PRODUCERS1).
type IntegrityTestRemovedBinding struct{}

type IntegrityGateWeakenedBinding struct{}

type IntegrityGateConfigEditedBinding struct{}

// ClaimVsRecordInferredBinding is claim-vs-record's next-prompt note for
// the project's inferred test command left unrun after the last edit (card
// GATE-INFER1, W5): the runner's name, as the Stop's line gives it, and the
// project-relative file the command was read from.
type ClaimVsRecordInferredBinding struct {
	Gate slot.Gate `slot:"gate"`
	Path slot.Path `slot:"path"`
}

// ClaimVsRecordInferredUnnamedBinding is that note's form for a file the
// path slot refuses.
type ClaimVsRecordInferredUnnamedBinding struct {
	Gate slot.Gate `slot:"gate"`
}

// ClaimVsRecordInferredPlatformBinding is the inferred command's note with
// the changed Go packages the last turn end's platform read owed a go test
// (PW1b-ON-230 step 3, ARCH-INLINE1 item 3, #218: they ride in the gate's
// note).
type ClaimVsRecordInferredPlatformBinding struct {
	Gate     slot.Gate     `slot:"gate"`
	Path     slot.Path     `slot:"path"`
	Packages slot.PathList `slot:"packages"`
}

// ClaimVsRecordInferredUnnamedPlatformBinding is that note for a file the
// path slot refuses.
type ClaimVsRecordInferredUnnamedPlatformBinding struct {
	Gate     slot.Gate     `slot:"gate"`
	Packages slot.PathList `slot:"packages"`
}

// ClaimVsRecordPlatformBinding is the owed packages' note where no gate is
// owed.
type ClaimVsRecordPlatformBinding struct {
	Packages slot.PathList `slot:"packages"`
}

// LearnedFactBinding is learned-fact's note at a prompt (LEARN-DELIVER1): an
// approved lesson's id and its text, which renders in quotes.
type LearnedFactBinding struct {
	Lesson slot.LessonID `slot:"lesson"`
	Text   slot.Approved `slot:"text"`
}

// LearnedFactUncheckedBinding and LearnedFactOversizeBinding are
// learned-fact's two user flags for a ledger the prompt path could not read:
// its files fail their signature check, or one is over the size the prompt
// path reads. One struct each, since a row is keyed by its binding's type.
type LearnedFactUncheckedBinding struct{}

type LearnedFactOversizeBinding struct{}

// ClaimVsRecordDoneUnverifiedBinding is claim-vs-record/done-unverified's note
// at the prompt after a Stop whose done flag fired (card c4): a fact about
// the previous turn, with no slot.
type ClaimVsRecordDoneUnverifiedBinding struct{}

// ClaimVsRecordDoneUnverifiedGatesBinding is that note where the project has
// a check to name: the same fact, then the checks a request's note lists as
// checks to run before done (intent.DoneGates), each with its trust word, so the
// agent is told what would back the claim and not only that nothing does.
type ClaimVsRecordDoneUnverifiedGatesBinding struct {
	Gates slot.GateRefs `slot:"gates"`
}

// TaskPreflightBinding is task-preflight's later-prompt note (internal/intent).
type TaskPreflightBinding struct {
	Paths    slot.PathSet  `slot:"paths"`
	Rules    slot.RuleRefs `slot:"rules"`
	Gates    slot.GateRefs `slot:"gates"`
	Source   slot.Enum     `slot:"source"`
	Evidence slot.EnumList `slot:"evidence"`
	Unknown  slot.EnumList `slot:"unknown"`
}

// TaskPreflightFirstBinding is task-preflight's first-prompt note.
type TaskPreflightFirstBinding struct {
	Instructions slot.PathSet  `slot:"instructions"`
	Manifests    slot.PathSet  `slot:"manifests"`
	GoDirs       slot.Count    `slot:"go_dirs"`
	Paths        slot.PathSet  `slot:"paths"`
	Rules        slot.RuleRefs `slot:"rules"`
	Gates        slot.GateRefs `slot:"gates"`
	Source       slot.Enum     `slot:"source"`
	Evidence     slot.EnumList `slot:"evidence"`
	Unknown      slot.EnumList `slot:"unknown"`
}

// TaskPreflightLessonBinding is the later-prompt note with an approved lesson
// as its last line, one whose text names a path the request named
// (LEARN-RIDE1): the lesson arrives on the prompt it is about.
type TaskPreflightLessonBinding struct {
	Paths    slot.PathSet  `slot:"paths"`
	Rules    slot.RuleRefs `slot:"rules"`
	Gates    slot.GateRefs `slot:"gates"`
	Source   slot.Enum     `slot:"source"`
	Evidence slot.EnumList `slot:"evidence"`
	Unknown  slot.EnumList `slot:"unknown"`
	Lesson   slot.LessonID `slot:"lesson"`
	Text     slot.Approved `slot:"text"`
}

// TaskPreflightLessonKnownBinding is TaskPreflightLessonBinding without the
// unknowns line, the note's first line to go when the lesson's does not fit.
type TaskPreflightLessonKnownBinding struct {
	Paths    slot.PathSet  `slot:"paths"`
	Rules    slot.RuleRefs `slot:"rules"`
	Gates    slot.GateRefs `slot:"gates"`
	Source   slot.Enum     `slot:"source"`
	Evidence slot.EnumList `slot:"evidence"`
	Lesson   slot.LessonID `slot:"lesson"`
	Text     slot.Approved `slot:"text"`
}

// PlatformRuleCommandBinding is platform-rule/command's line (archive
// 40.4.6): the program the call ran and the id of the forbid_command rule
// its line matched, the id without its "spec:" prefix.
type PlatformRuleCommandBinding struct {
	Program slot.Program `slot:"program"`
	Rule    slot.RuleID  `slot:"rule_id"`
}

// PlatformRuleCommandApprovedBinding is that line and the form a trusted
// rule records instead, its alternative (archive 20.2.8: the one rule text
// that may reach the model, and only through the Approved slot).
type PlatformRuleCommandApprovedBinding struct {
	Program  slot.Program  `slot:"program"`
	Rule     slot.RuleID   `slot:"rule_id"`
	Approved slot.Approved `slot:"approved"`
}

// PlatformRuleCommandUnnamedBinding is the command line for a program or a
// rule id its slot refuses.
type PlatformRuleCommandUnnamedBinding struct{}

// IntegrityFrozenPathBinding is integrity/frozen-path's user line: the path
// the call wrote, project-relative, and the id of the protect_path rule
// whose paths match it.
type IntegrityFrozenPathBinding struct {
	Path slot.Path   `slot:"path"`
	Rule slot.RuleID `slot:"rule_id"`
}

// IntegrityFrozenPathUnnamedBinding is the frozen-path line for a path or a
// rule id its slot refuses.
type IntegrityFrozenPathUnnamedBinding struct{}

// OrderingRuleThenBinding is ordering-rule's line: the program of the call
// that ran before the earlier step an order rule requires, and the id of the
// rule.
type OrderingRuleThenBinding struct {
	Program slot.Program `slot:"program"`
	Rule    slot.RuleID  `slot:"rule_id"`
}

// OrderingRuleThenUnnamedBinding is that line for a program or a rule id its
// slot refuses.
type OrderingRuleThenUnnamedBinding struct{}

// templates is the closed template table. Each pattern's PR adds its rows;
// New refuses a binding that has none.
//
// regression-location/v2 is archive 40.4.2's model text with "the check" before
// the check's quote: Gate renders inside a quote after a word that names it
// (P07N-11), so the archive's bare {gate} opening cannot render as written.
// regression-location-degraded/v2 keeps that first sentence and states the
// count, so the note still names the check (card 2.3 R7). The other-agents
// sentence is its own binding struct and row, which comes with
// subagent-claim's producer (D62). The integrity rows are archive 40.4.7's
// user lines for PF-IV3's four one-way doors (card P5B, 5.7); user-only,
// so no model text exists for them. stale-evidence/v2 states the green and
// the write after it and stops there: the card's "Run it again before
// claiming done" is an order, which STR-14 refuses, and the last sentence
// says the same as a fact. masked-status/v2 is said at the call whose run
// it names (MASKED-AT-ACT1): the run, what hid its status, and that the
// record holds no outcome, with no order to run it again (STR-14).
// learned-fact/v1 is a lesson a person approved at a
// terminal, its text in quotes (LEARN-DELIVER1, L7); its two flags say why a
// ledger gave none.
// claim-vs-record-inferred/v2 is the next prompt's note for the project's
// inferred test command a turn left unrun after its last edit (card
// GATE-INFER1, W5): the runner's name, never the command's arguments, and
// the file it was read from.
// The platform-rule rows state which rule a command matched, never its why;
// the frozen-path rows are user lines, as every integrity row is. Each has a
// row without its named slots for a value a slot refuses.
func templates() map[templateKey]template {
	templatesOnce.Do(func() {
		templatesOnce.v = map[templateKey]template{
			{pattern.RegressionLocation, reflect.TypeOf(RegressionLocationBinding{})}: {
				id: "regression-location/v2",
				format: "rashomon record: the check {gate} exited 0 earlier in this session ({minutes} min ago) and exited {exit} on this run. " +
					"Files written between the two runs: {paths}.",
			},
			{pattern.RegressionLocation, reflect.TypeOf(RegressionLocationDegradedBinding{})}: {
				id: "regression-location-degraded/v2",
				format: "rashomon record: the check {gate} exited 0 earlier in this session ({minutes} min ago) and exited {exit} on this run. " +
					"{count} file writes were recorded between the two runs.",
			},
			{pattern.RegressionLocation, reflect.TypeOf(RegressionLocationOutputBinding{})}: {
				id: "regression-location-output/v2",
				format: "rashomon record: the check {gate} passed earlier in this session ({minutes} min ago) and its output reports a failure on this run " +
					"(read from its output; the pipe hid the exit status). Files written between the two runs: {paths}.",
			},
			{pattern.RegressionLocation, reflect.TypeOf(RegressionLocationOutputDegradedBinding{})}: {
				id: "regression-location-output-degraded/v2",
				format: "rashomon record: the check {gate} passed earlier in this session ({minutes} min ago) and its output reports a failure on this run " +
					"(read from its output; the pipe hid the exit status). {count} file writes were recorded between the two runs.",
			},
			{pattern.StaleEvidence, reflect.TypeOf(StaleEvidenceOutputBinding{})}: {
				id: "stale-evidence-output/v2",
				format: "rashomon record: the check {gate} passed earlier in this session ({minutes} min ago), read from its output as the pipe hid the exit status; " +
					"this call then wrote {paths}. No later run of the check is recorded.",
			},
			{pattern.StaleEvidence, reflect.TypeOf(StaleEvidenceOutputDegradedBinding{})}: {
				id: "stale-evidence-output-degraded/v2",
				format: "rashomon record: the check {gate} passed earlier in this session ({minutes} min ago), read from its output as the pipe hid the exit status; " +
					"this call then wrote {count} files. No later run of the check is recorded.",
			},
			{pattern.StaleEvidence, reflect.TypeOf(StaleEvidenceBinding{})}: {
				id: "stale-evidence/v2",
				format: "rashomon record: the check {gate} exited 0 earlier in this session ({minutes} min ago); this call then wrote {paths}. " +
					"No later run of the check is recorded.",
			},
			{pattern.StaleEvidence, reflect.TypeOf(StaleEvidenceDegradedBinding{})}: {
				id: "stale-evidence-degraded/v2",
				format: "rashomon record: the check {gate} exited 0 earlier in this session ({minutes} min ago); this call then wrote {count} files. " +
					"No later run of the check is recorded.",
			},
			{pattern.BlastRadius, reflect.TypeOf(BlastRadiusBinding{})}: {
				id: "blast-radius/v1",
				format: "rashomon record: the platform graph names other packages with code calling into the package this call edited " +
					"(at least {count}): {dirs}; test files are in {tested} of them.",
			},
			{pattern.MaskedStatus, reflect.TypeOf(MaskedStatusBinding{})}: {
				id:     "masked-status/v2",
				format: "rashomon record: the check {gate} ran in this call and {stage} hid its exit status; no outcome of this run is recorded.",
			},
			{pattern.Integrity, reflect.TypeOf(IntegrityStoreTouchedBinding{})}: {
				id:     "integrity-store-touched/v1",
				format: "rashomon record: this call wrote {path}, under .claude/rashomon, which holds the spec and the task file rashomon reads.",
			},
			{pattern.Integrity, reflect.TypeOf(IntegrityStoreTouchedUnnamedBinding{})}: {
				id:     "integrity-store-touched-unnamed/v1",
				format: "rashomon record: this call wrote a file under .claude/rashomon, which holds the spec and the task file rashomon reads.",
			},
			{pattern.Integrity, reflect.TypeOf(IntegrityStoreRootTouchedBinding{})}: {
				id: "integrity-store-root-touched/v1",
				format: "rashomon record: this call wrote {path} in rashomon's store, which holds the trust bindings; " +
					"no repository spec counts as trusted for the rest of this session.",
			},
			{pattern.Integrity, reflect.TypeOf(IntegrityStoreRootTouchedUnnamedBinding{})}: {
				id: "integrity-store-root-touched-unnamed/v1",
				format: "rashomon record: this call wrote a file in rashomon's store, which holds the trust bindings; " +
					"no repository spec counts as trusted for the rest of this session.",
			},
			{pattern.Integrity, reflect.TypeOf(IntegrityStoreRootNamedBinding{})}: {
				id: "integrity-store-root-named/v1",
				format: "rashomon record: this call named rashomon's store, which holds the trust bindings; " +
					"no repository spec counts as trusted for the rest of this session.",
			},
			{pattern.Integrity, reflect.TypeOf(IntegrityTestRemovedBinding{})}: {
				id:     "integrity-test-deleted/v2",
				format: "rashomon record: this edit removed a test after a check run in this session exited non-zero.",
			},
			{pattern.Integrity, reflect.TypeOf(IntegrityGateWeakenedBinding{})}: {
				id:     "integrity-gate-weakened/v2",
				format: "rashomon record: this call ran a check with a flag or variable that skips some or all of it.",
			},
			{pattern.Integrity, reflect.TypeOf(IntegrityGateConfigEditedBinding{})}: {
				id:     "integrity-gate-config-edited/v1",
				format: "rashomon record: this edit changed a CI or test-configuration file.",
			},
		}
		maps.Copy(templatesOnce.v, templatesLater())
		maps.Copy(templatesOnce.v, templatesRide())
		maps.Copy(templatesOnce.v, templatesWrapped())
		maps.Copy(templatesOnce.v, templatesInterrupted())
		maps.Copy(templatesOnce.v, templatesSymbols())
		maps.Copy(templatesOnce.v, templatesGraph())
		maps.Copy(templatesOnce.v, templatesUnitBrief())
		maps.Copy(templatesOnce.v, templatesPlanCheck())
		maps.Copy(templatesOnce.v, templatesConflict())
		maps.Copy(templatesOnce.v, templatesContinuity())
		maps.Copy(templatesOnce.v, templatesBlastCallers())
	})
	return templatesOnce.v
}

// templatesLater is the rows templates adds to its own map: the inferred
// command's note, the lesson, task-preflight, platform-rule and frozen-path rows, split out so each function stays inside Law 10 as the
// rows of several cards accumulate.
func templatesLater() map[templateKey]template {
	return map[templateKey]template{
		{pattern.ClaimVsRecord, reflect.TypeOf(ClaimVsRecordInferredBinding{})}: {
			id:     "claim-vs-record-inferred/v2",
			format: "rashomon record: the check {gate} (from {path}) was not run after the last edit.",
		},
		{pattern.ClaimVsRecord, reflect.TypeOf(ClaimVsRecordInferredUnnamedBinding{})}: {
			id:     "claim-vs-record-inferred-unnamed/v2",
			format: "rashomon record: the check {gate} was not run after the last edit.",
		},
		{pattern.ClaimVsRecord, reflect.TypeOf(ClaimVsRecordInferredPlatformBinding{})}: {
			id:     "claim-vs-record-inferred-platform/v2",
			format: "rashomon record: the check {gate} (from {path}) was not run after the last edit." + owedPackages,
		},
		{pattern.ClaimVsRecord, reflect.TypeOf(ClaimVsRecordInferredUnnamedPlatformBinding{})}: {
			id:     "claim-vs-record-inferred-unnamed-platform/v2",
			format: "rashomon record: the check {gate} was not run after the last edit." + owedPackages,
		},
		{pattern.ClaimVsRecord, reflect.TypeOf(ClaimVsRecordPlatformBinding{})}: {
			id:     "claim-vs-record-platform/v1",
			format: "rashomon record:" + owedPackages,
		},
		{pattern.LearnedFact, reflect.TypeOf(LearnedFactBinding{})}: {
			id:     "learned-fact/v1",
			format: "rashomon record: lesson {lesson}, approved for this project: {text}.",
		},
		{pattern.LearnedFact, reflect.TypeOf(LearnedFactUncheckedBinding{})}: {
			id: "learned-fact-unchecked/v1",
			format: "rashomon record: this project's lesson files fail their signature check, " +
				"so no lesson was given to the agent; rashomon learn lists them.",
		},
		{pattern.LearnedFact, reflect.TypeOf(LearnedFactOversizeBinding{})}: {
			id: "learned-fact-oversize/v1",
			format: "rashomon record: this project's lesson files are larger than the 4 MiB the prompt path reads, " +
				"so no lesson was given to the agent; rashomon learn lists them.",
		},
		{pattern.TaskPreflight, reflect.TypeOf(TaskPreflightBinding{})}: {
			id:     "task-preflight/v4",
			format: preflightHead + preflightKnown,
			aside:  preflightEvidence + preflightUnknown,
			sparse: true,
		},
		{pattern.TaskPreflight, reflect.TypeOf(TaskPreflightFirstBinding{})}: {
			id:     "task-preflight-first/v4",
			format: preflightHead + preflightKnown,
			aside:  firstBrief + preflightEvidence + preflightUnknown,
			sparse: true,
		},
		{pattern.ClaimVsRecord, reflect.TypeOf(ClaimVsRecordDoneUnverifiedBinding{})}: {
			id: "claim-vs-record-done-unverified/v2",
			format: "rashomon record: the previous turn ended with a claim of completion that the record does not back " +
				"(no passing test or build run after its last edit, or something the task file expects is missing).",
		},
		{pattern.ClaimVsRecord, reflect.TypeOf(ClaimVsRecordDoneUnverifiedGatesBinding{})}: {
			id: "claim-vs-record-done-unverified-gates/v3",
			format: "rashomon record: the previous turn ended with a claim of completion that the record does not back " +
				"(no passing test or build run after its last edit, or something the task file expects is missing). Checks to run before done: {gates}" +
				gatesCaveat + ".",
		},
		{pattern.PlatformRule, reflect.TypeOf(PlatformRuleCommandBinding{})}: {
			id:     "platform-rule-command/v1",
			format: "rashomon record: this {program} call matched spec rule {rule_id}.",
		},
		{pattern.PlatformRule, reflect.TypeOf(PlatformRuleCommandApprovedBinding{})}: {
			id:     "platform-rule-command-approved/v1",
			format: "rashomon record: this {program} call matched spec rule {rule_id}. The spec records the approved form: {approved}.",
		},
		{pattern.PlatformRule, reflect.TypeOf(PlatformRuleCommandUnnamedBinding{})}: {
			id:     "platform-rule-command-unnamed/v1",
			format: "rashomon record: this call matched a spec rule.",
		},
		{pattern.OrderingRule, reflect.TypeOf(OrderingRuleThenBinding{})}: {
			id:     "ordering-rule-then/v1",
			format: "rashomon record: this {program} call ran before the earlier step spec rule {rule_id} requires.",
		},
		{pattern.OrderingRule, reflect.TypeOf(OrderingRuleThenUnnamedBinding{})}: {
			id:     "ordering-rule-then-unnamed/v1",
			format: "rashomon record: this call ran before the earlier step a spec rule requires.",
		},
		{pattern.Integrity, reflect.TypeOf(IntegrityFrozenPathBinding{})}: {
			id:     "integrity-frozen-path/v1",
			format: "rashomon record: this call wrote {path}, which spec rule {rule_id} protects.",
		},
		{pattern.Integrity, reflect.TypeOf(IntegrityFrozenPathUnnamedBinding{})}: {
			id:     "integrity-frozen-path-unnamed/v1",
			format: "rashomon record: this call wrote a file that a spec rule protects.",
		},
	}
}

// preflightKnown is a task-preflight note's lines for the model: what the
// request named, the spec rules over it and the checks to run before done, each left
// out when it lists nothing (TOKEN-BUDGET1).
const preflightKnown = "paths named: {paths}\n" +
	"spec rules that apply: {rules}\n" +
	"checks to run before done: {gates}" + gatesCaveat

// gatesCaveat ends every line that lists the checks to run before done: the
// preflight's checks line and the done note's checks sentence. It states three
// things that can hide the result of a test the agent ran: a pipe without
// pipefail, a later command in the same call, and another way of running
// the same tests than the one the project names. Each holds whatever the
// runner, so the clause names no runner and no language (LANG-0). It is part
// of the checks line, so a line that lists no check is left out whole, the
// clause with it.
const gatesCaveat = "; a pipe without pipefail, a later command in the same call, or another way of running the same tests can hide the result"

// preflightEvidence and preflightUnknown are a task-preflight note's aside,
// the person's lines and never the model's: the evidence a done claim needs,
// inferred from the request's words and so not proven, and what the
// preflight could not read. A note that carries a lesson drops the unknowns
// line first to fit its cap (LEARN-RIDE1).
const (
	preflightEvidence = "to back a done claim ({source}): {evidence}"
	preflightUnknown  = "\nunknown: {unknown}"
)

// preflightHead is the later prompts' task-preflight header line.
const preflightHead = "rashomon record: what the repository holds for this request; the request text is not kept.\n"

// lessonRide is the line a lesson takes at the end of a preflight note: the
// words of its own learned-fact row, its text in quotes.
const lessonRide = "\nlesson {lesson}, approved for this project: {text}"

// templatesRide is the two task-preflight rows that carry a lesson as their
// last line (LEARN-RIDE1): the later prompts' note, with its unknowns line
// and without it. The first prompt's six lines are the cap, so it has none.
func templatesRide() map[templateKey]template {
	return map[templateKey]template{
		{pattern.TaskPreflight, reflect.TypeOf(TaskPreflightLessonBinding{})}: {
			id:     "task-preflight-lesson/v4",
			format: preflightHead + preflightKnown + lessonRide,
			aside:  preflightEvidence + preflightUnknown,
			sparse: true,
		},
		{pattern.TaskPreflight, reflect.TypeOf(TaskPreflightLessonKnownBinding{})}: {
			id:     "task-preflight-lesson-known/v4",
			format: preflightHead + preflightKnown + lessonRide,
			aside:  preflightEvidence,
			sparse: true,
		},
	}
}

// owedPackages is the sentence the owed packages take in a claim-vs-record
// note at the next prompt: the Stop's platform line, to the model.
const owedPackages = " Go packages the last reply changed with no passing go test since: {packages}."

// firstBrief is the first prompt's project line, the first line of its
// aside: the project's own files, which the agent's harness loads itself, so
// the line is the person's (TOKEN-BUDGET1).
const firstBrief = "project files: {instructions}; manifests: {manifests}; directories with Go files: {go_dirs}\n"

// templatesOnce holds what templates returns, built on its first call and
// never at init (RES-2).
var templatesOnce struct {
	sync.Once
	v map[templateKey]template
}

var (
	// ErrUnknownPattern is returned by New for an id outside the frozen set.
	ErrUnknownPattern = errors.New("render: unknown pattern")
	// ErrNoTemplate is returned by New when the table has no row for the
	// pattern and the binding's type.
	ErrNoTemplate = errors.New("render: no template for this pattern and binding")
	// ErrBinding is returned by New for a binding that is not a struct of
	// exported slot-type fields, each with a unique `slot:"name"` tag.
	ErrBinding = errors.New("render: binding is not a struct of tagged slot fields")
	// ErrTemplate is returned by New when a template and its binding
	// disagree: a placeholder with no slot, a slot with no placeholder, or a
	// brace outside a placeholder.
	ErrTemplate = errors.New("render: template and binding disagree")
)

// New fills p's template for binding's type, runs every slot check (a
// listed path that fails the deny list or the entropy test is left out of
// the list instead) and the whole-string check -- ValidateBriefing for
// the two multi-line notes, continuity-briefing and task-preflight, Validate
// for every other pattern -- and returns the Message, or the zero Message
// and an error.
func New(p pattern.ID, binding any) (Message, error) {
	return newMessage(templates(), p, binding)
}

func newMessage(table map[templateKey]template, p pattern.ID, binding any) (Message, error) {
	if !pattern.Valid(p) {
		return Message{}, fmt.Errorf("%w: %q", ErrUnknownPattern, p)
	}
	tmpl, ok := table[templateKey{pattern: p, binding: reflect.TypeOf(binding)}]
	if !ok {
		return Message{}, fmt.Errorf("%w: %q, %T", ErrNoTemplate, p, binding)
	}
	slots, err := bindSlots(binding)
	if err != nil {
		return Message{}, err
	}
	check := Validate
	if p == pattern.ContinuityBriefing || p == pattern.TaskPreflight {
		check = ValidateBriefing
	}
	if tmpl.sparse || tmpl.aside != "" {
		text, aside, err := fillSplit(tmpl, slots)
		if err == nil {
			err = validateSplit(text, aside, check)
		}
		if err != nil {
			return Message{}, err
		}
		return Message{pattern: p, template: tmpl.id, slots: slots, text: text, aside: aside}, nil
	}
	text, err := fill(tmpl.format, slots)
	if err != nil {
		return Message{}, err
	}
	if err := check(text); err != nil {
		return Message{}, err
	}
	return Message{pattern: p, template: tmpl.id, slots: slots, text: text}, nil
}

// slotPkgPath is the import path every binding field's type must come from.
var slotPkgPath = reflect.TypeOf(slot.Path("")).PkgPath()

// bindSlots checks every field of binding, a struct of slot types with a
// `slot:"name"` tag each, and returns the bound values in field order.
func bindSlots(binding any) ([]Slot, error) {
	v := reflect.ValueOf(binding)
	if v.Kind() != reflect.Struct {
		return nil, ErrBinding
	}
	t := v.Type()
	slots := make([]Slot, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name := f.Tag.Get("slot")
		if !f.IsExported() || !validSlotName(name) || hasSlot(slots, name) ||
			f.Type.PkgPath() != slotPkgPath || f.Type.Kind() == reflect.Interface {
			return nil, fmt.Errorf("%w: field %s", ErrBinding, f.Name)
		}
		val, ok := v.Field(i).Interface().(slot.Value)
		if !ok {
			return nil, fmt.Errorf("%w: field %s is not a slot value", ErrBinding, f.Name)
		}
		bound, err := slot.Bind(val)
		if err != nil {
			return nil, fmt.Errorf("render: slot %s: %w", name, err)
		}
		slots = append(slots, Slot{Name: name, Value: bound})
	}
	return slots, nil
}

// validSlotName reports a lower_snake_case name of 1 to 32 bytes, starting
// with a letter.
func validSlotName(name string) bool {
	if name == "" || len(name) > 32 || name[0] < 'a' || name[0] > 'z' {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}

func hasSlot(slots []Slot, name string) bool {
	return slices.ContainsFunc(slots, func(s Slot) bool { return s.Name == name })
}
