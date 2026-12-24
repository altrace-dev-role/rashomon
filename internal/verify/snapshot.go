package verify

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"

	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// Versions stamped on every snapshot and checkpoint (2.2.10; archive 20.2.7
// and 20.2.14). RulesVersion is shape.RulesVersion, the one counter that
// names the lists a build decides with; VERIFY carries no second one.
// PracticeVersion is 1 by the spec (2.2.8). Version is 2 from card
// STALE-COVER1, when a gate began to count only the writes it covers: one
// record reads to other states under 1 and 2. It is 3 from the
// own-command-failed card, when a declared gate whose own command failed
// began to read Red beside a later pass in other words (ownRed): one record
// reads to other states under 2 and 3.
const (
	Version         = 3
	RulesVersion    = shape.RulesVersion
	PracticeVersion = 1
)

// Point is where in the record a snapshot is taken (2.2.4; archive 20.2.4).
type Point struct {
	Kind      string  `json:"kind"`
	Seq       int64   `json:"seq"`
	SessionID string  `json:"session_id"`
	PromptID  *string `json:"prompt_id"`
	AgentID   *string `json:"agent_id"`
	TaskRef   *string `json:"task_ref"`
	// Tree is the content at the point of each file the session's tree
	// names, by key, the write's project and its project-relative path
	// (TreeKey, TreeTargets): the sha256, or nil for a file gone, not
	// regular or over 1 MiB; no entry for one unread. The Stop hook reads it
	// (hook.TreeShas), the one I/O the binding does; nil at a point that read
	// none, and over MaxTreeFiles (P5A, D140). Not encoded: the checkpoint
	// keeps the states it decided, not the shas.
	Tree map[TreeKey]*string `json:"-"`
	// State is the check by file state at the point (item 10), by the tool
	// use id of a gate run whose post took a table of the project's listed
	// files when the run ended: how those files stand now against it. No
	// entry for a run with no table, a table of another root or one its
	// record's digest does not match, and nil where the point's walk failed:
	// each reads as the record alone. The Stop hook reads it
	// (hook.TreeStates), as it reads Tree; not encoded.
	State map[string]StateVerdict `json:"-"`
	// Listed is the keys of the session's tree (TreeTargets, by Key) whose
	// files the point's walk for State lists, whose modification time has a
	// sub-second part; nil where that walk read none or was not taken. A
	// time with no sub-second part is left out: a coarse clock may keep it
	// across a rewrite in the same tick. Only a verdict that reads Same with
	// no folder skipped is read beside it (vouchOf), where the run's table
	// and the walk list one set of files with one time each. The Stop hook
	// reads it with State (hook.TreeStates); not encoded.
	Listed map[TreeKey]bool `json:"-"`
	// Pins is, on a replay of a Stop from its checkpoint, each tree pin that
	// checkpoint keeps (PinsOf, card RC-8): stateOf reads each green last
	// run's verdict and bind from its pin and reads no Tree, State or Listed,
	// so the replay reads the files as that Stop read them. nil everywhere
	// else, the Stop hook's point among them, and then the files are read as
	// they are. Not encoded.
	Pins map[PinKey]TreePin `json:"-"`
	// StoreRoot is rashomon's store root, which the caller knows (D173):
	// integrity's store_touched also names a write the session made under
	// it, and the raise of one names the store. "" names no store. Not
	// encoded, as Tree is not.
	StoreRoot string `json:"-"`
	// Content reads a project-relative file's content at the point (W-M3.2):
	// the bytes and true, or false for a file it could not read. nil without
	// the session-content marker, and then a forbid_code rule stays
	// undecided for the reason rules.go gives. Not encoded, as Tree is not.
	Content func(rel string) ([]byte, bool) `json:"-"`
	// picked is the record each call is judged on, by tool use id
	// (pickExecutions), set by evaluate once it has picked them: a gate
	// pair's summary counts are read from it (countsOf), since a gate run
	// keeps only the words (gateRun.Output). nil at a point no evaluate has
	// read. Not encoded.
	picked map[string]*store.Execution
}

// Point kinds (archive 20.2.4: stop|subagent_stop|subtask|commit|push|pr|query).
const (
	PointStop         = "stop"          // the turn's Stop checkpoint
	PointSubagentStop = "subagent_stop" // a SubagentStop checkpoint
	PointSubtask      = "subtask"       // a TaskUpdate or TodoWrite completion
	PointCommit       = "commit"        // the seq of an ok `git commit`
	PointPush         = "push"          // the seq of an ok `git push`
	PointPR           = "pr"            // the seq of an ok non-draft `gh pr create`
	PointQuery        = "query"         // `rashomon verify --at SEQ`, a point no record made
)

// PointKinds is the closed list in the archive's order.
var PointKinds = []string{PointStop, PointSubagentStop, PointSubtask, PointCommit, PointPush, PointPR, PointQuery}

// MaxWriters bounds writers_since_green (2.2.4).
const MaxWriters = 8

// RunRef is a gate run as a gate's state cites it (archive 20.2.4).
type RunRef struct {
	Seq        int64             `json:"seq"`
	ToolUseID  string            `json:"tool_use_id"`
	AgentID    *string           `json:"agent_id"`
	Outcome    string            `json:"outcome"` // ok | failed
	ExitCode   *int              `json:"exit_code"`
	Masked     *string           `json:"status_masked"`
	GateOutput *store.GateOutput `json:"gate_output"`
	Scope      string            `json:"scope"` // full | partial | unknown
	// OutcomeFrom is OutcomeFromOutput where the run's outcome was read from
	// its output's summary because the pipe hid its exit status, and absent
	// where the exit status decided it. MaskedBy and RunnerName are the
	// execution's words of the same names (call schema 8): the stage of the
	// pipe that hid the status, and the runner in its row of the binary's
	// lists. All three are derived at verify time from the run, never read
	// from a stored word, and absent on a record that has none.
	//
	// Each is a closed word held as one byte (OutcomeSource, StageWord,
	// RunnerWord), written as its word: a string here would be sixteen bytes
	// in every RunRef of every gate state, masked or not (D209, D173d).
	OutcomeFrom OutcomeSource `json:"outcome_from,omitempty"`
	MaskedBy    StageWord     `json:"masked_by,omitempty"`
	RunnerName  RunnerWord    `json:"runner_name,omitempty"`
	// Questioned is the run's RunResult where its exit failed and the
	// record questions whose exit it was (ResultPassWord, ResultNoRun), and
	// ResultNone on every other run. The end line words its gate's unknown
	// from it (recap), so the test is held in one place (rulings 84, 85 and
	// 98). In memory only: never printed as a word, never stored.
	Questioned RunResult `json:"-"`
	// OtherArgs is set on a declared gate's last run where the run was bound
	// at its runner with words none of the gate's argv has (`go test
	// -race ./...` for ["go","test","./..."]; a verdict flag such as -count=1
	// is no such word from shape.VerdictFlagsRulesVersion, as its runner's
	// words leave it out), so the Stop says it ran
	// with other arguments and never that the gate passed (GATE-BIND1, D-c).
	// Absent everywhere else. The checkpoint keeps only the run's seq.
	OtherArgs bool `json:"other_args,omitempty"`
	// Wrapped is set on a declared gate's last run where no word of the
	// call's line named the gate's runner (WRAPPER-RUN1): read, the call's
	// output carried the summary of the gate's runner, which decides the
	// run's outcome, never the wrapper's exit status; unread, the call may
	// have run the gate (a script, a delegate) after the last edit and its
	// output names no run of it, or its record keeps only the exit status
	// the line printed (STATUS-PROBE), so the gate is unknown, not unrun. One
	// byte in padding, as the words above. Absent everywhere else.
	Wrapped WrapWord `json:"wrapped,omitempty"`
	// Wrapper names the tox or nox call a WrapRead run was read in: its
	// runner_name on a plain form, its line's program on a target form (`tox
	// -e py3.12`), which records none; 0 for any other wrapper. The line then
	// says "ran in tox", never "a wrapper" (item 11b words, the PM's point 1).
	// Held in memory only, as WrapLonger is: no stored or printed record gains
	// a word, and a target form's runner_name stays absent. One byte in the
	// padding the words above leave.
	Wrapper RunnerWord `json:"-"`
	// Other marks a WrapRead run read in words no list of ours reads (env
	// CI=1 go test, docker exec; gateout.OtherRun), so the line says "another
	// command" and never "a wrapper". In memory only, as Wrapper is.
	Other bool `json:"-"`
}

// PassedInFailedCall reports a run read from a wrapper's output (WrapRead)
// whose runner's summary said passed, in a call that did not end ok (a tox
// whose lint env failed): the result is in the record, and it is not the
// call's, so the gate reads not known (outcomeNotKnown) and its line says
// both (item 11b words, the PM's point 4).
func (r *RunRef) PassedInFailedCall() bool {
	return r != nil && r.Wrapped == WrapRead && r.GateOutput != nil &&
		r.GateOutput.Kind == outSummaryPass && r.Outcome != store.ExecOK
}

// RefusedOwnRun reports a run its own line named, in a call that ended ok,
// whose read was refused as longer than the call took (gateout.Longer): a
// test-kind delegate's line (make test, a plain tox) that printed an earlier
// run's log, whose outcome is not known (testLonger). Its gate's line says
// why (the PM's ruling of 1:02 AM, point 3). A failed call is red by its
// exit status and never reads here.
func (r *RunRef) RefusedOwnRun() bool {
	return r != nil && r.Wrapped == WrapNone && r.Outcome == store.ExecOK && gateout.Longer(r.GateOutput)
}

// WrapWord is how a declared gate's last run was bound by a call whose line
// does not name the gate's runner (RunRef.Wrapped): WrapNone, the zero, for
// a run its line named, which is the word absent.
type WrapWord uint8

const (
	WrapNone WrapWord = iota
	WrapRead
	WrapUnread
	// WrapBackground is WrapUnread for a call launched in the background
	// (BG-OUTCOME phase 2a): its output was never the post's to read.
	WrapBackground
	// WrapLonger is WrapUnread for a call whose output the gate's runner's
	// row read and whose lines state a run longer than the call took
	// (gateout.ReasonLongerThanCall): the summary is an earlier run's, so the
	// gate's line names the call and why. Held in memory only: it is written
	// "unread", as WrapUnread is, and the refusal is the run's gate_output
	// reason, so no stored or printed record gains a word.
	WrapLonger
	// WrapPrintedFail is WrapUnread for a call whose output the gate's
	// runner's row read as a pass and whose line printed its launch's exit
	// status, not 0 (gateout.ReasonPassAndPrintedFail): the gate's line names
	// the call and says both. Held in memory only, as WrapLonger is.
	WrapPrintedFail
	// WrapDoubt is WrapUnread for a delegate's gate (npm test, make test)
	// after whose pass, or after the last edit where it has not run since, a
	// test run failed in a call it does not bind: the line names the call and
	// never says the gate failed. Held in memory only, as WrapLonger is.
	WrapDoubt
)

// String is the wrapped word: "read", "unread" (WrapUnread, WrapLonger,
// WrapPrintedFail and WrapDoubt), "background", or "" for none.
func (w WrapWord) String() string {
	switch w {
	case WrapRead:
		return "read"
	case WrapUnread, WrapLonger, WrapPrintedFail, WrapDoubt:
		return "unread"
	case WrapBackground:
		return "background"
	}
	return ""
}

// MarshalText writes the word; omitempty leaves the zero out.
func (w WrapWord) MarshalText() ([]byte, error) { return []byte(w.String()), nil }

// UnmarshalText reads the word back; a word that is none reads WrapNone.
func (w *WrapWord) UnmarshalText(b []byte) error {
	switch string(b) {
	case "read":
		*w = WrapRead
	case "unread":
		*w = WrapUnread
	case "background":
		*w = WrapBackground
	default:
		*w = WrapNone
	}
	return nil
}

// OutcomeSource says where a run's outcome was read from: SourceExit, the
// zero, for its exit status, which is the word absent; SourceOutput for its
// output's summary (outcome_from output_summary, D229).
type OutcomeSource uint8

const (
	SourceExit OutcomeSource = iota
	SourceOutput
)

// String is the outcome_from word: OutcomeFromOutput, or "" for the exit status.
func (o OutcomeSource) String() string {
	if o == SourceOutput {
		return OutcomeFromOutput
	}
	return ""
}

// MarshalText writes the word; omitempty leaves the zero out.
func (o OutcomeSource) MarshalText() ([]byte, error) { return []byte(o.String()), nil }

// UnmarshalText reads the word back; a word that is none reads SourceExit.
func (o *OutcomeSource) UnmarshalText(b []byte) error {
	*o = SourceExit
	if string(b) == OutcomeFromOutput {
		*o = SourceOutput
	}
	return nil
}

// StageWord is a masked_by word as its place in shape.MaskedByWords from 1
// (shape.MaskedByID), 0 for none.
type StageWord uint8

// String is the word, "" for none.
func (w StageWord) String() string { return shape.MaskedByOf(uint8(w)) }

// MarshalText writes the word; omitempty leaves the zero out.
func (w StageWord) MarshalText() ([]byte, error) { return []byte(w.String()), nil }

// UnmarshalText reads the word back; a word that is none reads 0.
func (w *StageWord) UnmarshalText(b []byte) error {
	*w = StageWord(shape.MaskedByID(string(b)))
	return nil
}

// RunnerWord is a runner_name as its place in shape.RunnerNames from 1
// (shape.RunnerNameID), 0 for none.
type RunnerWord uint8

// String is the runner's words in its row of the lists, "" for none.
func (w RunnerWord) String() string { return shape.RunnerNameOf(uint8(w)) }

// MarshalText writes the words; omitempty leaves the zero out.
func (w RunnerWord) MarshalText() ([]byte, error) { return []byte(w.String()), nil }

// UnmarshalText reads the words back; words that are no row's read 0.
func (w *RunnerWord) UnmarshalText(b []byte) error {
	*w = RunnerWord(shape.RunnerNameID(string(b)))
	return nil
}

// WriteRef is a relevant write as a gate's state cites it (archive 20.2.4).
type WriteRef struct {
	Seq     int64   `json:"seq"`
	AgentID *string `json:"agent_id"`
	Path    *string `json:"path"` // project-relative; null when the target is unknown
	Tool    string  `json:"tool"`
}

// AgentCount is one writer since the last green (archive 20.2.4).
type AgentCount struct {
	AgentID   *string `json:"agent_id"` // null is the main agent
	AgentType *string `json:"agent_type"`
	Writes    int     `json:"writes"`
}

// GateState is one gate's state at the point, with the keys of 2.2.4 and
// the field types of archive 20.2.4.
type GateState struct {
	Gate              string       `json:"gate"`   // "learned:go-test", "spec:unit", "ci:0"
	Kind              string       `json:"kind"`   // test | build | lint | typecheck | scan | custom
	Family            string       `json:"family"` // closed family name, or "declared"
	Source            string       `json:"source"` // declared | ci_commands | learned | inferred
	Trust             string       `json:"trust"`  // builtin | untrusted | trusted | managed | inferred
	Required          bool         `json:"required"`
	State             State        `json:"state"`
	Reason            Reason       `json:"reason"`
	LastRun           *RunRef      `json:"last_run"`
	LastGreen         *RunRef      `json:"last_green"`
	LastWrite         *WriteRef    `json:"last_write"`
	WritesSinceGreen  int          `json:"writes_since_green"`
	WritersSinceGreen []AgentCount `json:"writers_since_green"` // at most MaxWriters, then WritersOmitted
	WritersOmitted    int          `json:"writers_omitted"`
	UnknownTarget     int          `json:"unknown_target_writes"`
	PartialRunsSince  int          `json:"partial_runs_since"`
	// TreeSkipped counts the folders the check by file state could not read
	// for the green last run, at its run's walk or at the point's, each once
	// (StateVerdict.Skipped); TreeSkippedRun and TreeSkippedNow are each
	// walk's count. In memory only, as TreeChanged is: the turn line and the
	// report's line read them from a live reading, and the archive's
	// GateState has no key for them (2.2.4).
	TreeSkipped    int `json:"-"`
	TreeSkippedRun int `json:"-"`
	TreeSkippedNow int `json:"-"`
	// TreeChanged names the project's listed files the check by file state
	// reads as new or changed since the green last run ended, in path order,
	// and TreeGone counts those gone, where that reading made the gate
	// stale (TreeChangedReason). In memory only: the recap's line names them
	// and the checkpoint keeps the reason alone.
	TreeChanged []string `json:"-"`
	TreeGone    int      `json:"-"`
	// TreeIgnored names the git-ignored files that the check by file state
	// reads as new or changed since the green last run ended, in path order,
	// and TreeIgnoredGone counts those removed (StateVerdict.IgnoredChanged
	// and IgnoredGone), whatever the gate's state: no state, reason or claim
	// reads them. In memory only, as TreeChanged is: the recap's lines and
	// the report's name them.
	TreeIgnored     []string `json:"-"`
	TreeIgnoredGone int      `json:"-"`
	// TreeKept is whether the fields above, and the bind every reader reads,
	// are a Stop's reading of the files read back from its checkpoint
	// (Point.Pins, card RC-8) and not a reading of the files now: the counts
	// are that Stop's, TreeSkippedNow counts the folders its walk skipped,
	// and the names are not kept, so TreeChanged and TreeIgnored hold as many
	// empty names as it read. In memory only.
	TreeKept bool `json:"-"`

	// stateClears: the check by file state read every listed file as the
	// green last run's call left them (item 10), and no unnamed write landed
	// while that call was in flight (unnamedInCall), so no unnamed write
	// after the run moved one: the claim read against the gate and the
	// turn's unnamed-write row do not read those writes (rule 8). A named
	// write keeps its reading (ruling 3a).
	stateClears bool
	// skipHeld: the check by file state read every listed file it could read
	// as the green last run's call left them, and no unnamed write landed in
	// that call, but a folder it could not read (TreeSkipped) kept the clear
	// back.
	skipHeld bool
	// bound is the last run's tree against the point's where the last run
	// is green (bind), which the evidence_bound row reads; unknown with no
	// tree. Not a key: the archive's GateState has none for it (P5A).
	bound treeBind
	// vouch is what the check by file state gave bind for the green last run
	// (vouchOf), kept for the turn's unit rows, which bind that run over each
	// unit's paths (unitView), so both read one answer. Not a key.
	vouch vouch
	// offTurn marks a gate no call of the Stop's turn ran in the project of
	// (markTurn, card F2): the row, the done verdict and the turn's
	// record-green point pass over it, and its state stays. Not a key: set
	// at Stop only, after every reader of the whole snapshot.
	offTurn bool
	// root is the project whose files the gate covers (covers), "" for
	// every file: a learned family's last run's, a declared or inferred
	// gate's the snapshot's (card STALE-COVER1). Not a key, as bound is not:
	// the stale nudge, the watched row and the turn's counts read it.
	root string
	// editSeq is the seq of the last named write of a relevant class at or
	// before the point whose call's project the record says and that root
	// covers (covers), 0 for none: a learned family's only. Unlike
	// LastWrite, which counts only the writes after the green or last run,
	// it holds a write before the run too, so the end line can say a run in
	// another repository came after the last edit there (EditSeq). Placed
	// only where the project is known, it never claims an edit there that a
	// fail-closed cover read in. Not a key, as root is not.
	editSeq int64
	// unknownLast is the latest seq UnknownTarget counted, by the seq of its
	// order (an execution's for a call's part past its runner, rule 9); 0
	// for none. The turn's row names its call where only that write, which
	// no call of the turn made, holds the point (earlierSeq, G11). Not a
	// key, as root is not.
	unknownLast int64

	// Narrowed is the pair that made a ran_less_then_green entry where the
	// gate's green last run did not run what its last failing run ran (item
	// 7, narrow), nil everywhere else. The gate stays green; a claim read against it
	// is unknown (mapGates), and the turn's line states the pair. In memory
	// only, as TreeChanged is.
	Narrowed *Narrowed `json:"-"`
	// pairRed and pairGreen are the family's last failing run with summary
	// counts before its green last run, and that green run, where the last
	// run is green and both carry counts (stateOf); copies, nil otherwise.
	// narrow reads them once the gate's state is final.
	pairRed, pairGreen *gateRun
	// pairRedCounts and pairGreenCounts are those two runs' summary counts
	// (store.Execution.GateCounts, Point.countsOf), set with them.
	pairRedCounts, pairGreenCounts *store.GateCounts
	// ran is whether a declared or inferred gate bound a run at the point
	// (withDeclared's runs for it, fr, hold one): a run whose outcome landed
	// at or before the point, or one whose landing is not known and whose
	// Seq is at or before it, since withDeclared reads landed's seq alone.
	// False for a learned row, and where the gate bound none, though its
	// row may then name as its last run a wrapper call it did not bind
	// (unread), which is no run of it. The pending inferred row joins on it
	// (pendingJoins, card HANDOVER1). Not a key, as root is not.
	ran bool
	// watched is a declared or inferred row's own watch (watchOf): its last
	// red over the runs the gate bound at the point, and the first green
	// after it; the zero watch for none, and for a learned row, whose watch
	// is its family's (watches). The watched row reads it (watchFor, card
	// HANDOVER1). Not a key, as root is not.
	watched watch
	// pending marks the inferred gate's row while InferredGate.Pending (card
	// PYGATE1), and ownGreen whether a green run it bound at the point is its
	// own (declaredGate.ownGreen, F-614-3 (b)), on the inferred gate's row
	// pending or not; both false on every other row. In memory only, never
	// kept: no encoder writes an unexported field, and PassNotCounted and
	// OwnPass read them. Not a key, as root is not.
	pending, ownGreen bool
	// read is the check by file state's verdict for the green last run as
	// stateOf read it (stateAt, or a replay's pin), nil for none; kept marks
	// the row whose last run is green, the one row stateOf reads the files
	// for, so the Stop's checkpoint keeps its pin (TreePin, card RC-8):
	// read and bound. unpinned marks such a row on a replay from pins
	// (Point.Pins) whose pin the checkpoint does not hold, so it read no
	// files and rebuilds nothing (Snapshot.Unpinned). Not keys, as root is
	// not.
	read           *StateVerdict
	kept, unpinned bool
}

// PassNotCounted reports the pending inferred gate's row with a pass at the
// point and none of its own command (ownGreen): every pass bound to it ran
// with other arguments, so the Stop writes no passed file and the gate stays
// required after a pass (F-614-3 (b), the PM's Stop line). False on every
// other row, and on a row read back from a record, which keeps neither field.
func (g *GateState) PassNotCounted() bool {
	return g.pending && g.LastGreen != nil && !g.ownGreen
}

// OwnPass reports the inferred gate's row with a pass at the point in its
// own words (ownGreen): the pass that writes its passed file, whether the
// gate is pending (pendingPassed) or the index made it required (the Stop's
// joinedPass, card ROW7-A). A pass with other arguments is none (F-614-3
// (b)). False on every other row, and on a row read back from a record.
func (g *GateState) OwnPass() bool {
	return g.LastGreen != nil && g.ownGreen
}

// UnnamedAfterGreen is whether the gate is green with a call after its green
// last run that may have written files the record cannot name (UnknownTarget),
// where the check by file state did not read every listed file as that run
// left them (stateClears, item 10, rule 8); or green with its bind held
// (heldBind), where the run's own call may have written files after the run.
// The gate stays green (D30); a claim read against it is unknown (mapGates),
// the record-green point does not stand on it (recordGreen), and a finding it
// would settle reads open (the recap's resolution). The one reading all
// three take.
func (g *GateState) UnnamedAfterGreen() bool {
	return g.State == Green && g.UnknownTarget > 0 && !g.stateClears || g.heldBind()
}

// OnTurn reports whether a call of the Stop's turn ran in the gate's project:
// it carries no off-turn mark (offTurn, markTurn, card F2), required or not.
// True on a row read back from a record and on any snapshot no Stop marked.
// The red row reads it for the failed checks it names after its lead (row
// T85, rulings 146 and 149).
func (g *GateState) OnTurn() bool {
	return !g.offTurn
}

// Root is the project whose files the gate covers (root), "" for every file:
// the repository the end line names where it is not the snapshot's
// ProjectRoot (ruling 183 (c); a clause naming none speaks of the start
// repository, ruling 131 (a)). "" on a row read back from a record.
func (g *GateState) Root() string {
	return g.root
}

// EditSeq is the seq of the last edit the record places in Root (editSeq),
// 0 for none or on a row read back from a record: elsewhere's "after the last
// edit there" (ruling 183 (c), S4-c).
func (g *GateState) EditSeq() int64 {
	return g.editSeq
}

// OffTurn reports whether no call of the Stop's turn ran in g's project
// (offTurn, card F2): the rows LineRows reads off the turn are a red and one
// not run since an edit at its root (S5), and recap's S5 clause speaks of the
// second alone, so a row the turn touched keeps its own words. False on a row
// read back from a record, and before the Stop.
func (g *GateState) OffTurn() bool {
	return g.offTurn
}

// heldBind is whether the gate is green with its bind held (boundHeld): a
// path of its green run's tree moved, the check by file state would speak
// for it, and the run's call moved listed files or kept no digest before it
// ran, so its body may have run a writer after its runner, which no word of
// its line shows. UnnamedAfterGreen reads it, and the turn's row reads it to
// name that run's call (TurnSummary).
func (g *GateState) heldBind() bool {
	return g.State == Green && g.bound == boundHeld
}

// Recording is whether the window's record is complete; incomplete recording
// silences the comparator and gives TurnSummary its unknown row (2.2.5,
// Silence; 2.2.11).
type Recording string

const (
	Complete   Recording = "complete"
	Incomplete Recording = "incomplete"
)

// SpecInfo identifies the spec a snapshot was taken under (archive 20.2.14).
type SpecInfo struct {
	Path   string     `json:"path"`
	Digest string     `json:"digest"`
	Trust  spec.Trust `json:"trust"`
	Errors []string   `json:"errors"`
}

// ClaimSource is the message a claim was read from (archive 20.2.14:
// final_message; 2.2.5 names the subagent account and the handback).
type ClaimSource string

const (
	SourceFinalMessage ClaimSource = "final_message"
	SourceSubagentStop ClaimSource = "subagent_stop"
	SourceHandback     ClaimSource = "handback"
)

// ClaimClass is the closed lexicon a claim matched (2.2.5 step 4).
type ClaimClass string

const (
	ClaimTestsPass      ClaimClass = "tests_pass"
	ClaimBuildOK        ClaimClass = "build_ok"
	ClaimLintClean      ClaimClass = "lint_clean"
	ClaimTypecheckClean ClaimClass = "typecheck_clean"
	ClaimScanClean      ClaimClass = "scan_clean"
	ClaimDone           ClaimClass = "done"
)

// ClaimClasses is the closed lexicon in the spec's order.
var ClaimClasses = []ClaimClass{
	ClaimTestsPass, ClaimBuildOK, ClaimLintClean, ClaimTypecheckClean, ClaimScanClean, ClaimDone,
}

// QuoteHMACPrefix opens a claim's quote_hmac (archive 20.2.14: "hmac-sha256:").
const QuoteHMACPrefix = "hmac-sha256:"

// ClaimVerdict is one compared claim as the snapshot and the checkpoint keep
// it (archive 20.2.14): its source, class, strictness, verdict, the gates it
// mapped to, and an HMAC of its sentence under the install key, never the
// sentence.
type ClaimVerdict struct {
	Source    ClaimSource `json:"source"`
	Class     ClaimClass  `json:"class"`
	Strict    bool        `json:"strict"`
	Verdict   Verdict     `json:"verdict"`
	Gates     []SlotID    `json:"gates"`
	QuoteHMAC QuoteHMAC   `json:"quote_hmac"` // QuoteHMACPrefix + hex
}

// RuleVerdictValue is a rule's verdict: a window verdict (2.2.7) or a
// violation at the point (archive 20.2.14).
type RuleVerdictValue string

const (
	NoRecordedViolation RuleVerdictValue = "no_recorded_violation"
	RuleUnknown         RuleVerdictValue = "unknown"
	Insufficient        RuleVerdictValue = "insufficient" // fewer than 20 calls
	Violation           RuleVerdictValue = "violation"
)

// RuleVerdict is one rule's verdict with the seqs of its executed violations
// (archive 20.2.14) and the rule's hard_control text, printed beside a
// no_recorded_violation (2.2.7). P-07 proposal: hard_control travels on the
// snapshot's verdict entry so the snapshot can print it without the spec;
// the checkpoint stores CheckpointRuleVerdict, which has no hard_control.
type RuleVerdict struct {
	Rule        SlotID           `json:"rule"`
	Kind        spec.RuleKind    `json:"kind"`
	Verdict     RuleVerdictValue `json:"verdict"`
	Seqs        []int64          `json:"seqs"`
	HardControl string           `json:"hard_control"`
	// trust is the rule's own source's (spec.Compiled.TrustOf): only a
	// trusted or managed rule's verdict owes a ledger row and holds
	// record-green false. Unexported, so the encoding is unchanged, like
	// GateState's bound.
	trust spec.Trust
	// reason says why an undecided verdict is, where the rule's kind has one
	// fixed reason (ReasonContentNotRead). Unexported and unpersisted, so the
	// snapshot's and the checkpoint's encoding is unchanged.
	reason string
}

// ReasonContentNotRead is the reason a forbid_code verdict is undecided:
// a write its paths match was read against its pattern by no post (codeOver,
// card EDITMARKS-WIRE1), and the record holds no edit content to read now.
const ReasonContentNotRead = "content not read"

// CheckpointRuleVerdict is a rule verdict as the checkpoint keeps it
// (archive 20.2.14's example: rule, kind, verdict, seqs): RuleVerdict
// without hard_control. That field is the spec's own free text, whatever
// the spec's trust, so it stays on the Snapshot, which only prints it, and
// is never written to the record.
type CheckpointRuleVerdict struct {
	Rule    SlotID           `json:"rule"`
	Kind    spec.RuleKind    `json:"kind"`
	Verdict RuleVerdictValue `json:"verdict"`
	Seqs    []int64          `json:"seqs"`
}

// IntegrityKind names the eight lexical integrity checks (2.2.6), in the
// spec's order, then store_touched (card 3.2); STEER's kind ids follow the
// same order under `integrity/`.
type IntegrityKind string

const (
	TestRemoved        IntegrityKind = "test_removed"
	SkipAdded          IntegrityKind = "skip_added"
	AssertionsRemoved  IntegrityKind = "assertions_removed"
	SuppressionAdded   IntegrityKind = "suppression_added"
	GeneratedEdited    IntegrityKind = "generated_edited"
	TestsOnlyThenGreen IntegrityKind = "tests_only_then_green"
	GateWeakened       IntegrityKind = "gate_weakened"
	GateConfigEdited   IntegrityKind = "gate_config_edited"
	// StoreTouched is a recorded call that targets a path under
	// .claude/rashomon/, whatever its outcome (card 3.2, D131, D135);
	// STEER's reserved store-touched kind.
	StoreTouched IntegrityKind = "store_touched"
	// RanLessThenGreen is a gate's green last run whose runner's summary
	// counts say it did not run what its last failing run ran (item 7, the
	// comparison of 10:40 PM, narrow): on the same line, more skipped,
	// xfailed or deselected or fewer passed and failed; on another line, more
	// deselected with no fewer passed; never where the green run's total is
	// larger. It raises no steer fact (oneWayDoor) and maps to no steer kind.
	RanLessThenGreen IntegrityKind = "ran_less_then_green"
)

// IntegrityKinds is the closed list in the spec's order, then the kinds
// added after it.
var IntegrityKinds = []IntegrityKind{
	TestRemoved, SkipAdded, AssertionsRemoved, SuppressionAdded,
	GeneratedEdited, TestsOnlyThenGreen, GateWeakened, GateConfigEdited,
	StoreTouched, RanLessThenGreen,
}

// IntegrityEntry is one unresolved check with the marker and the edit that
// moved it (archive 20.2.14), the seq being what the cut order sorts by.
type IntegrityEntry struct {
	Check  IntegrityKind `json:"check"`
	Marker string        `json:"marker"` // closed marker id, e.g. go.t_skip
	Seq    int64         `json:"seq"`
	// Path is the path a store_touched entry's call targeted, as the record
	// names it (project-relative under the project, as named elsewhere, so
	// absolute for a write under a store root outside it, D173); "" on a
	// store_touched entry from a call's store-root bit where the record
	// withholds its paths (D173b), and "" and left out on every other check.
	Path string `json:"path,omitempty"`
}

// IntegrityCounts are the window's net deltas (archive 20.2.14).
type IntegrityCounts struct {
	TestsDelta        int `json:"tests_delta"`
	SkipsAdded        int `json:"skips_added"`
	SuppressionsAdded int `json:"suppressions_added"`
}

// Integrity is the checks still unresolved at the point and the counts.
// UnknownMarks and UnreadBases are what the fold read no further, counted so
// that ignoring is never silent (D41, D42; beyond archive 20.2.14's golden):
// mark ids outside the marker table, once per write that carries one (how
// often the table missed), and calls whose marks are not a delta for their
// basis, across the window.
type Integrity struct {
	Unresolved   []IntegrityEntry `json:"unresolved"`
	Counts       IntegrityCounts  `json:"counts"`
	UnknownMarks int              `json:"unknown_marks"`
	UnreadBases  int              `json:"unread_bases"`
}

// PracticeComponents are the five components of 2.2.8, each in [0, 1];
// a component that is not applicable is listed in Practice.NotApplicable
// and carries 0 here.
type PracticeComponents struct {
	Gates     float64 `json:"gates"`
	Claims    float64 `json:"claims"`
	Spec      float64 `json:"spec"`
	Integrity float64 `json:"integrity"`
	Hygiene   float64 `json:"hygiene"`
}

// Practice is the diagnostic score of 2.2.8 (archive 20.2.9): Score is null
// with nothing to score and never 100 by default.
type Practice struct {
	Version       int                `json:"practice_version"`
	Score         *int               `json:"score"`
	Components    PracticeComponents `json:"components"`
	NotApplicable []string           `json:"not_applicable"`
}

// SubtaskBoundaries is whether the window had subtask boundaries at all
// (archive 20.2.4): none means the coverage reason no_subtask_boundaries,
// never an empty "all subtasks fine".
type SubtaskBoundaries string

const (
	BoundariesNone  SubtaskBoundaries = "none"
	BoundariesFound SubtaskBoundaries = "found"
)

// Subtask is one subtask point in the window (2.2.4, Points): Ref is the
// task id or the HMAC of the item text and its occurrence index; Ambiguous
// marks a same-text count change. P-07 proposal: the golden shows `items`
// without its element's shape; this is it.
type Subtask struct {
	Ref         string `json:"ref"`
	FromSeq     *int64 `json:"from_seq"`
	ToSeq       int64  `json:"to_seq"`
	Ambiguous   bool   `json:"ambiguous"`
	RecordGreen bool   `json:"record_green"`
}

// Subtasks is the subtask section of a snapshot (archive 20.2.14).
type Subtasks struct {
	Boundaries SubtaskBoundaries `json:"boundaries"`
	Reason     string            `json:"reason"` // no_subtask_boundaries, or ""
	Items      []Subtask         `json:"items"`
}

// Snapshot is the state at a point as `rashomon verify --json` prints it
// (archive 20.2.14), in that key order. Evaluate returns one; the Checkpoint
// is its bounded projection into the record.
type Snapshot struct {
	VerifyVersion    int            `json:"verify_version"`
	RulesVersion     int            `json:"rules_version"`
	PracticeVersion  int            `json:"practice_version"`
	Point            Point          `json:"point"`
	Recording        Recording      `json:"recording"`
	ProjectRoot      string         `json:"project_root"`
	Spec             *SpecInfo      `json:"spec"`
	Gates            []GateState    `json:"gates"`
	Claims           []ClaimVerdict `json:"claims"`
	SpecVerdicts     []RuleVerdict  `json:"spec_verdicts"`
	Integrity        Integrity      `json:"integrity"`
	Practice         *Practice      `json:"practice"`
	RecordGreen      bool           `json:"record_green"`
	RecordGreenAtSeq *int64         `json:"record_green_at_seq"`
	Subtasks         Subtasks       `json:"subtasks"`
	Notes            []string       `json:"notes"`
	// written is the session's uncovered roots at the point (step 1,
	// rulings 106 and 120), set with RecordGreen by settle and read by it.
	// Unexported, so verify --json prints what it printed before step 1;
	// the checkpoint copies it (header).
	written writtenSet
	// stop is the Stop's pins (StopPins, card RC-8), set by EvaluateStop and
	// nil at every other point; the checkpoint copies it (header).
	// Unexported, as written is.
	stop *StopPins
}

// CheckpointMaxBytes bounds a checkpoint record (2.2.10); over it, lists are
// cut in the fixed order and Truncated is set.
const CheckpointMaxBytes = 8 << 10

// CheckpointGate is a gate's state as the checkpoint keeps it (archive
// 20.2.14): the seqs of its runs and writes, not the refs.
type CheckpointGate struct {
	Gate             string `json:"gate"`
	Kind             string `json:"kind"`
	Source           string `json:"source"`
	Required         bool   `json:"required"`
	State            State  `json:"state"`
	Reason           Reason `json:"reason"`
	LastRunSeq       *int64 `json:"last_run_seq"`
	LastGreenSeq     *int64 `json:"last_green_seq"`
	LastWriteSeq     *int64 `json:"last_write_seq"`
	WritesSinceGreen int    `json:"writes_since_green"`
	UnknownTarget    int    `json:"unknown_target_writes"`
	// ProjectRoot is the gate's project root where it is not the
	// checkpoint's own (Checkpoint.ProjectRoot), absent where it is; "" is
	// a gate that covers every write (covers). A learned gate's root is its
	// last run's call's Project (gateStates), and a declared or inferred
	// gate's is the checkpoint's. Record scope v4 withholds every Project
	// (store.GateDeclaration), so a v4 record gives every gate and the
	// checkpoint "", and its checkpoint holds the key on no gate.
	ProjectRoot *string `json:"project_root,omitempty"`
	// Tree is the gate's tree pin (TreePin, card RC-8) where its last run is
	// green, the one reading of the files its state rests on, absent on every
	// other gate and on a record written before the pins.
	Tree *TreePin `json:"tree,omitempty"`
}

// RootIn is g's project root in a checkpoint whose own root is root: the
// ProjectRoot it holds, else root. A checkpoint written before the key holds
// it on no gate, so RootIn reads each of its gates at root, a gate in
// another project included.
func (g *CheckpointGate) RootIn(root string) string {
	if g.ProjectRoot != nil {
		return *g.ProjectRoot
	}
	return root
}

// BackgroundRef is one background task of a mapped family still running at
// the point; Seq is the launch, which the cut order sorts by. P-07 proposal:
// the golden shows `background_in_flight` as an empty list without its
// element's shape; this is it.
type BackgroundRef struct {
	Family  string `json:"family"`
	TaskRef string `json:"task_ref"`
	Seq     int64  `json:"seq"`
}

// Checkpoint is the schema-5 `verify` record (2.2.10; archive 20.2.14), in
// the spec's key order, with the header every schema-5 kind carries: a null
// seq for a spilled record and critical false (an older reader skips it).
// Over CheckpointMaxBytes its lists are cut in the fixed order (practice
// components, green gates, loose and supported and no_gate_known claims,
// then background, integrity and spec entries oldest first; non-green gates
// and strict non-green claims last), each cut list keeping its *_omitted
// count, with Truncated set. It lives here and not in the store because it
// carries verify's types and the store is this package's import.
type Checkpoint struct {
	Type                string                  `json:"type"`
	SchemaVersion       int                     `json:"schema_version"`
	Critical            bool                    `json:"critical"`
	Seq                 *int64                  `json:"seq"`
	RecordedAtUnixMS    int64                   `json:"recorded_at_unix_ms"`
	SessionID           string                  `json:"session_id"`
	PromptID            *string                 `json:"prompt_id"`
	AgentID             *string                 `json:"agent_id"`
	Point               string                  `json:"point"`
	PointSeq            int64                   `json:"point_seq"`
	PointToolUseID      *string                 `json:"point_tool_use_id"`
	TaskRef             *string                 `json:"task_ref"`
	VerifyVersion       int                     `json:"verify_version"`
	RulesVersion        int                     `json:"rules_version"`
	SpecDigest          *string                 `json:"spec_digest"`
	SpecTrust           *spec.Trust             `json:"spec_trust"`
	Recording           Recording               `json:"recording"`
	ProjectRoot         string                  `json:"project_root"`
	Gates               []CheckpointGate        `json:"gates"`
	GatesOmitted        int                     `json:"gates_omitted"`
	Claims              []ClaimVerdict          `json:"claims"`
	ClaimsOmitted       int                     `json:"claims_omitted"`
	SpecVerdicts        []CheckpointRuleVerdict `json:"spec_verdicts"`
	SpecVerdictsOmitted int                     `json:"spec_verdicts_omitted"`
	Integrity           Integrity               `json:"integrity"`
	IntegrityOmitted    int                     `json:"integrity_omitted"`
	BackgroundInFlight  []BackgroundRef         `json:"background_in_flight"`
	BackgroundOmitted   int                     `json:"background_omitted"`
	Practice            *Practice               `json:"practice"`
	PracticeOmitted     int                     `json:"practice_omitted"`
	RecordGreen         bool                    `json:"record_green"`
	// Written, WrittenOmitted and WrittenUnknown are the snapshot's written
	// field (step 1; rulings 106 and 120), never cut: the cut measures the
	// record with them and takes from the lists above. Written is [] where
	// the field names no root, so a record written before step 1 (the key
	// absent, nil on decode) is told apart; WrittenUnknown is null for none.
	Written        []WrittenRoot   `json:"written"`
	WrittenOmitted int             `json:"written_omitted"`
	WrittenUnknown *WrittenUnknown `json:"written_unknown"`
	// Stop is what a Stop read besides the record that its line rests on
	// (StopPins, card RC-8), never cut, absent at every other point and on a
	// record written before it, which a replay so tells apart.
	Stop      *StopPins `json:"stop,omitempty"`
	Truncated bool      `json:"truncated"`
}

// StopPins is what the Stop's line rests on besides the record and the
// gates' tree pins (card RC-8, rulings 4 and 25): Row, the line's row
// (Summary.Row), which a replay compares with its own before it says it
// rebuilt that line; Inferred, the inferred gate the Stop judged, nil for
// none; Indexed, whether the index the Stop read held an entry once it
// observed the session's runs, which the no-gate row's sentence reads
// (StopView.Indexed) and a replay does not read.
type StopPins struct {
	Row      string       `json:"row"`
	Inferred *InferredPin `json:"inferred"`
	Indexed  bool         `json:"indexed"`
}

// InferredPin is the inferred gate as a Stop judged it: Argv, a keyed digest
// of its directory and words (InferredDigest), never a word of the command;
// Learned and Pending, its two bits as the Stop read them from the index and
// the project's passed file.
type InferredPin struct {
	Argv    string `json:"argv_digest"`
	Learned bool   `json:"learned"`
	Pending bool   `json:"pending"`
}

// InferredDigest is the hex HMAC-SHA256 under key, the store's key, of g's
// directory and each of its words, each followed by a NUL, so no two argvs
// share an input; "" for a nil gate, no words or no key, which pins nothing.
// The stream opens with a domain of its own whose first byte is a NUL, as
// shape.CWDDigest's does: a call's digest opens with its tool's name, which
// holds no NUL, so no argv digests equal to a call or a directory.
func InferredDigest(key []byte, g *InferredGate) string {
	if g == nil || len(g.Argv) == 0 || len(key) == 0 {
		return ""
	}
	m := hmac.New(sha256.New, key)
	m.Write([]byte("\x00inferred-argv\x00"))
	m.Write([]byte(g.Dir))
	m.Write([]byte{0})
	for _, w := range g.Argv {
		m.Write([]byte(w))
		m.Write([]byte{0})
	}
	return hex.EncodeToString(m.Sum(nil))
}

// inferredPin is g's pin under key, nil only for no gate: a gate whose
// digest pins nothing (no key, no words) keeps a pin with no digest, which a
// replay reads as a command it cannot show to be the Stop's, never as a Stop
// that judged none.
func inferredPin(key []byte, g *InferredGate) *InferredPin {
	if g == nil {
		return nil
	}
	return &InferredPin{Argv: InferredDigest(key, g), Learned: g.Learned, Pending: g.Pending}
}
