package hook

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/fault"
	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/hookio"
	"github.com/altrace-dev-role/rashomon/internal/jsonscan"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// PostPayload is the PostToolUse hook input, reduced to the fields an
// execution record is built from.
//
// There is deliberately no tool_response field. That field is tool output --
// what a file held, what a command printed -- and holding it as a value would
// put that content into memory this program controls, from where a panic
// value or a log line carries it to Claude Code's debug log. The payload is
// walked once into spans (hookio.Intake) and no field here is filled from
// the response's span. Two things are read from it, and neither is held:
// backgroundedCall reads, for Bash only, whether two keys are present, as
// bits on their spans, so the task id is never a value here; and gateOutput
// reads the output of a gate run, the call shape.GateRun names, and of a
// wrapper's call, the one shape.WrapperRun names, for a runner's signature
// (WRAPPER-RUN1) -- stdout, then stderr where stdout gives no summary, or a
// failure event's error after its first line -- decoded into a buffer local
// to that call, at most gateout.MaxScanBytes of it, cleared before it
// returns; and, where a gate run's line hid its runner's status,
// printedOutput reads its stdout the same way for the status the line
// printed (STATUS-PROBE). What survives is gate_output's three closed words,
// for a wrapper only where a runner's row read it; no other call's output is
// read at all.
//
// tool_input IS held, as a subslice of the payload, for the executed digest:
// the post-rewrite input is the only evidence a rewriting hook leaves
// anywhere, and only its digest survives this function. Of the text an edit
// writes, internal/editmarks counts markers and, under a forbid_code rule at
// record scope v5, verify counts the rule's matches (codeRules), both in
// memory; internal/shape reads the rest. A canary test sweeps the
// store, both report renders and both hook streams for its contents.
type PostPayload struct {
	SessionID string
	ToolName  string
	ToolUseID string

	// HookEventName is what makes one subcommand serve two events (v2).
	// PostToolUse and PostToolUseFailure carry the same shape and are
	// dispatched here rather than by two separate installed command lines,
	// because two command lines would be two places for the attribution and
	// panic-barrier discipline to drift apart.
	HookEventName string

	// Error is the head of the failure message, at most errorHeadBytes, and
	// it is the ONE field on this path that comes close to content. It is
	// read and never stored: only a parsed integer exit code survives this
	// function.
	Error string

	// IsInterrupt distinguishes a user interrupt from a command that failed
	// on its own. Measured on Claude Code 2.1.258: present on the failure
	// event, false for an ordinary non-zero exit.
	IsInterrupt *bool

	// DurationMS is the client's own measurement of the call.
	DurationMS *int64

	// ToolInput is the input as it ACTUALLY RAN, after any hook rewrote it.
	ToolInput json.RawMessage

	// CWD is carried onto the coverage record so the project key is present
	// on every phase rather than only the two the probe writes.
	CWD string

	// PromptID, AgentID and PermissionMode are read for the steer step only
	// (card 2.3 R5): the prompt a note is budgeted against, the subagent the
	// call ran in, and whether anyone is there to approve. The execution
	// record is unchanged; its declaration carries all three.
	PromptID       string
	AgentID        string
	PermissionMode string
}

// errorHeadBytes is how much of a failure message is unescaped. The exit
// code is on its first line and nothing here reads past the head, so a long
// message never becomes a long string (RES-6).
const errorHeadBytes = 8 << 10

// from fills pl from an intake. A field of the wrong type fails the whole
// payload before any field is used, as the struct decode did.
func (pl *PostPayload) from(in *hookio.Payload) error {
	if err := in.Strs(hookio.Into(hookio.SessionID, &pl.SessionID), hookio.Into(hookio.ToolName, &pl.ToolName),
		hookio.Into(hookio.ToolUseID, &pl.ToolUseID), hookio.Into(hookio.HookEventName, &pl.HookEventName),
		hookio.Into(hookio.CWD, &pl.CWD), hookio.Into(hookio.PromptID, &pl.PromptID), hookio.Into(hookio.AgentID, &pl.AgentID),
		hookio.Into(hookio.PermissionMode, &pl.PermissionMode)); err != nil {
		return err
	}
	var err error
	if pl.IsInterrupt, err = in.Bool(hookio.IsInterrupt); err != nil {
		return err
	}
	if pl.DurationMS, err = in.Int(hookio.DurationMS); err != nil {
		return err
	}
	switch s := in.Spans[hookio.Error]; s.Kind {
	case jsonscan.Absent, jsonscan.Null:
	case jsonscan.String:
		head, _, herr := jsonscan.Head(in.Raw, s, errorHeadBytes, make([]byte, 0, errorHeadBytes))
		if herr != nil {
			return herr
		}
		pl.Error = string(head)
	default:
		return hookio.ErrType
	}
	pl.ToolInput = in.Value(hookio.ToolInput)
	return nil
}

// FailureEvent is the hook event name Claude Code fires instead of
// PostToolUse when a tool call ends badly.
//
// Measured on 2.1.258: a failing Bash call fires this event and NOT
// PostToolUse, carrying error: "Exit code 1", is_interrupt: false and
// duration_ms, with no tool_response. Subscribing to PostToolUse alone is
// therefore not a partial view of failures, it is a complete absence of them:
// every failed call would have a declaration and no execution, which is the
// same shape as a call the user denied.
const FailureEvent = "PostToolUseFailure"

// Post captures one PostToolUse invocation and then closes it out.
//
// It is split in two for the same reason Handler is: Close runs on paths where
// Capture did not return normally, and a single function cannot promise that
// about its own panic. Like a Handler, it is for one invocation, used by one
// goroutine.
type Post struct {
	st  *store.Store
	now func() time.Time
	// lockWaits is Handler.lockWaits.
	lockWaits time.Duration
	// capExec is Handler.capDecl for the execution record.
	capExec func(*store.Execution) bool

	sessionID string
	toolUseID string
	cwd       string
	// sp is the spec the steer step discovered for this call (DiscoverSpec),
	// nil for none or before the step runs (card 3.1 (c)).
	sp *spec.Compiled
	// withheld is Handler.withheld for the execution record.
	withheld bool

	// What the steer step reads (card 2.3 R5): the payload's prompt, agent,
	// permission mode and event, the seq the execution landed at in the
	// ordered stream (0 when it spilled or did not land), whether it
	// carried a runner digest, whether its line launches a script or a build
	// (Shape.HookLaunch), whether its tool input names
	// .claude/rashomon (storeNamed; card P5B, 5.7), and a success event's
	// call as the stale trigger reads its writes (writtenCall; card
	// STALE-NUDGE1).
	promptID       string
	agentID        string
	permissionMode string
	event          string
	landedSeq      int64
	landedRunner   bool
	landedLaunch   bool
	landedRed      bool
	landedHidden   bool
	landedStore    bool
	// landed is the landed edit the overlay writer kept at this post, of a
	// .go file or of a file whose reader states its edits kept (lang.Kept),
	// its index root, path and group (LandedOverlay); landedKept is whether
	// it kept one.
	landed      LandedGoEdit
	landedKept  bool
	landedWrite writtenCall
	// gate is the overlay writer's gate at this post (keptGate), which the
	// unit-brief read takes (LandedGoEdit); zero where the writer did not run.
	gate keptGate
	// toolName and toolInput are the call's, kept for the spec's rules
	// (ruleCall), which read the input only when a discovered rule reads
	// what it names.
	toolName  string
	toolInput json.RawMessage
	// codeChecks are the forbid_code rules judge read the call against and
	// found clean, which Steer keeps whatever else the call raised
	// (keepCodeChecks): rule ids and digests, never the text.
	codeChecks []verify.RuleHit
	// scopeV5 is the call's record scope at v5, the one the blast-radius
	// note may name directories at (card ARCH-INLINE1).
	scopeV5 bool
	// startSource is a SessionStart call's source (startup, resume, clear or
	// compact), the second half of that event's channel row (StartContextAt);
	// "" on every other event.
	startSource string
	// exitCode and backgrounded are how the call ended, kept for the
	// after_hit an order rule's After call leaves (ruleCall): the parsed
	// status of a failure (nil where none was stated), and whether a success
	// event's command was still running in the background.
	exitCode     *int
	backgrounded bool
	// errHead and interrupted are a failure event's error text, its first
	// errorHeadBytes, and whether the person stopped the call: what a learned
	// lesson's trigger reads of how a call failed (Call). Both are held in
	// memory for the invocation and written nowhere.
	errHead     string
	interrupted bool
}

// NewPost builds a Post. now is injectable for the same reason it is on
// Handler: a test pins the clock and compares two records byte for byte.
func NewPost(st *store.Store, now func() time.Time) *Post {
	return &Post{st: st, now: now, lockWaits: LockWaitTotal, capExec: store.CapExecution,
		sessionID: store.UnattributedSession}
}

// Capture reads one payload and writes the execution record -- or, for a
// payload that names no session, none at all; see the guard below.
//
// stdin is bounded exactly as the declaration path bounds it. Of the response
// only the presence of backgroundTaskId and backgroundedByUser is read, for a
// Bash call (backgroundedCall), and a gate run's or a wrapper's output,
// bounded and dropped (gateOutput), but the whole of it does arrive: an
// unbounded read of a payload carrying a hundred megabytes of tool output is a
// runtime fatal error, which recover cannot catch and which exits 2.
func (p *Post) Capture(in io.Reader) error {
	p.prologue()
	payload, err := hookio.Intake(in)
	if err != nil {
		if s, cwd, ok := refusedSession(err); ok {
			p.sessionID, p.cwd = s, cwd
		}
		return err
	}
	return p.capture(payload)
}

// CapturePayload is Capture for a caller that already has a parsed
// *hookio.Payload in hand -- see Handler.CapturePayload's doc, which this
// mirrors exactly.
func (p *Post) CapturePayload(payload *hookio.Payload) error {
	p.prologue()
	return p.capture(payload)
}

// prologue is Capture and CapturePayload's shared setup; see Handler.
// prologue's doc, which this mirrors exactly.
func (p *Post) prologue() {
	p.st.LimitLockWaits(p.lockWaits)
	fault.Inject(fault.PointPostStart)
}

// capture is Capture and CapturePayload's shared body.
func (p *Post) capture(payload *hookio.Payload) error {
	var pl PostPayload
	if err := pl.from(payload); err != nil {
		return err
	}

	// Attribute before anything else can fail, as the declaration path does.
	p.sessionID = attribute(pl.SessionID)
	p.withheld = len(pl.SessionID) > store.MaxIDBytes
	p.toolUseID = store.CapID(pl.ToolUseID)
	p.cwd = pl.CWD
	p.promptID, p.agentID, p.permissionMode, p.event = pl.PromptID, pl.AgentID, pl.PermissionMode, pl.HookEventName

	fault.Inject(fault.PointPostParsed)

	// A payload that names no session writes NO execution record: not ok, not
	// anything else in its place.
	//
	// Outcome is decided by which event fired -- PostToolUse is ok,
	// PostToolUseFailure is failed -- and that pairing was measured on
	// Claude Code, which sends session_id with every hook. A payload without
	// one came from something else, and nothing says the pairing holds there.
	// Cursor is the documented case -- per its documentation; nobody has run
	// Cursor against this recorder. It runs these hooks from
	// ~/.claude/settings.json, names a conversation_id instead, and
	// documents its postToolUse as "called after successful tool execution",
	// beside a postToolUseFailure of its own that its Claude-format mapping
	// omits. So a Cursor command that fails reaches this path as PostToolUse
	// or not at all, and nobody has measured which. The guard is right
	// either way: if a failure arrives here, ok is false; if only successes
	// do, ok is true by a rule read in another product's documentation, not
	// measured, and an outcome is the one thing this path records only on
	// measurement. Recording ok -- which this path did -- is the default
	// Execution.Outcome's own comment forbids: a call whose ending nobody
	// observed, claimed to have worked.
	//
	// Nothing is written in its place, and an outcome of "failed" would be no
	// better: the event pairing is the only evidence this path has, and it is
	// the part that does not hold for this payload. What remains is the
	// declaration the PreToolUse half left in the unattributed bucket -- the
	// report counts those as calls that arrived without a session id -- and
	// the coverage record Close writes for this invocation, so the post still
	// leaves a trace that it ran.
	if pl.SessionID == "" {
		return nil
	}

	// start is also when a gate run's output read begins its budget.
	start := p.now()
	rec := store.Execution{
		Type:          store.TypeExecution,
		SchemaVersion: store.SchemaVersion,
		RecordedAtMS:  start.UnixMilli(),
		ToolUseID:     pl.ToolUseID,
		SessionID:     p.sessionID,
		ToolName:      pl.ToolName,
		Outcome:       store.ExecOK,
		DurationMS:    positive(pl.DurationMS),
		RulesVersion:  shape.RulesVersion,
	}
	rec.Writer = Writer
	// Derived through the same function the declaration path uses, with the
	// same per-install key, or the two digests would never be comparable. An
	// absent tool_input leaves it empty rather than digesting nothing, because
	// the digest of an empty input is a real value that would compare unequal
	// to every declaration and report every such call as rewritten.
	//
	// The same Derive gives the masking of the line as it ran, which a
	// rewriting hook may have changed from the declaration's, and the
	// fields that decide whether its output is read (below).
	var s shape.Shape
	if len(pl.ToolInput) > 0 {
		s = shape.Derive(pl.ToolName, pl.ToolInput, p.st.Key())
		rec.ExecutedDigest = s.Digest
		rec.StatusMasked, rec.RunnerDigest, rec.RunnerKind = s.StatusMasked, s.RunnerDigest, s.RunnerKind
		rec.RunnerName, rec.MaskedBy = s.RunnerName, s.MaskedBy
		if pl.HookEventName != FailureEvent {
			p.landedWrite = writtenCall{pl.ToolName, pl.ToolInput, s.VerbClass == shape.VerbWrite, s.MayWrite}
		}
	}
	if pl.HookEventName == FailureEvent {
		rec.Outcome = store.ExecFailed
		rec.IsInterrupt = pl.IsInterrupt
		rec.ExitCode = exitCode(pl.Error)
		if pl.IsInterrupt != nil && *pl.IsInterrupt {
			rec.Outcome = store.ExecInterrupted
		}
	}
	// A failure event means the command ended or its launch failed, so it was
	// never moved to the background, whatever its payload carries.
	//
	// A call asked to run in the background is a launch whether or not its
	// response says so (row T87): its class is the program's own, a test run
	// for a bare test command, so the bit is what keeps its ok outcome, which
	// is the launch's, from pairing with a real run as passing. The flag is the
	// one the shape already read from this input; nothing of it is kept but
	// this bit.
	if pl.ToolName == "Bash" && pl.HookEventName != FailureEvent {
		rec.Backgrounded = backgroundedCall(payload) || shape.AskedBackground(pl.ToolInput)
	}
	p.readGateOutput(&rec, payload, &pl, &s, start)
	// The content of the file a named write names, as the call left it: the
	// tree a later gate run is bound to (card P5A, D140). A digest of content,
	// so it is read only where record_scope v5 keeps it.
	scope := recordScope(p.st)
	p.scopeV5 = scope == store.RecordScopeV5
	if scope == store.RecordScopeV5 {
		rec.ContentSHA256 = writtenSHA(&pl)
	}
	// The check by file state's table of a gate run's end (item 10), on its
	// own budget after the output's; and of a wrapper's whose output a
	// runner's row read (item 11a), so a stash or a change after it reads
	// as a direct run's does. At record scope v5 only, as content_sha256 is
	// (TREEGATE1).
	wrapper := shape.WrapperRun(pl.ToolName, s.HookLaunch(), s.RunnerDigest, s.StatusMasked, s.VerbClass)
	p.takeRunTable(&rec, &pl, s.RunnerDigest != nil, wrapper, p.scopeV5)
	fillEditMarks(&rec, p.st, pl.HookEventName, pl.ToolName, pl.CWD, pl.ToolInput)
	// The record-scope gate, then the caps, as on the declaration path
	// (store.GateExecution; REC-52).
	store.GateExecution(&rec, scope)
	if p.capExec(&rec) {
		p.withheld = true
	}
	p.toolName, p.toolInput = pl.ToolName, pl.ToolInput
	if pl.HookEventName == FailureEvent {
		p.errHead, p.interrupted = pl.Error, pl.IsInterrupt != nil && *pl.IsInterrupt
	}
	p.exitCode, p.backgrounded = rec.ExitCode, rec.Backgrounded
	p.landedHidden = hiddenRun(&rec)
	seq, err := p.st.LandExecution(rec)
	p.landedSeq, p.landedRunner, p.landedStore = seq, rec.RunnerDigest != nil, storeNamed(pl.ToolInput, p.st.Root())
	p.landedLaunch = s.HookLaunch()
	p.writeOverlay()
	p.landedRed = redRead(&rec)
	return landed(err, &p.withheld)
}

// readGateOutput is capture's read of the call's output into rec, where s,
// the line as it ran, is a gate run or a wrapper's (below); the read's
// budget (gateOutputBudget) runs from start, when the record began.
func (p *Post) readGateOutput(rec *store.Execution, payload *hookio.Payload, pl *PostPayload, s *shape.Shape, start time.Time) {
	// A gate run's output, read, classified and dropped: three closed words
	// survive (card GATEOUT-WIRE1). A line that names no runner and may run
	// one -- a script, a shell, or a launcher's build target (`make check`,
	// `npm run test:unit`), whose output a build kind never reads -- is read
	// the same way for a runner's signature, and its words are kept only
	// where a runner's row read it (WRAPPER-RUN1). Any other Bash call's is
	// read for a failing summary alone (readOtherRun).
	failure, deadline := pl.HookEventName == FailureEvent, start.Add(gateOutputBudget)
	if shape.GateRun(s.RunnerDigest, s.StatusMasked, s.VerbClass) {
		kind, program := gateKind(s), programOf(s)
		// A delegate's output (make, npm) holds whatever its steps print, a
		// log an earlier run left among them: where a runner's row read it
		// and its lines state a run longer than the call took, it is kept
		// unread, longer_than_call, as a wrapper's is (longerThanCall), on
		// the first read of a test-kind line and on a build-kind line's
		// re-read alike. A run whose line names its runner is never
		// compared: its output is its own run's.
		//
		// A call the record keeps as interrupted (its failure event carried
		// is_interrupt true) is read for its lines' verdict as well: where go's
		// row read a failing summary and no line only a failing run prints, every
		// failing line in the output is one the interruption could have caused,
		// and the read is kept unread, interrupt_trace (tracedInterrupt).
		delegate := gateout.Delegated(program)
		interrupted := rec.Outcome == store.ExecInterrupted
		// A success event in the foreground whose line hid its runner's
		// status: the call's exit says nothing of the run's, so a read of a
		// pass is asked what the hidden status may have cost it, by the
		// delegate's own rows (below) and by a time limit (after them).
		hiddenOK := pl.HookEventName != FailureEvent && !rec.Backgrounded && shape.StatusHidden(s.StatusMasked)
		out, facts := gateOutputStated(payload, failure, kind, program, deadline, p.now, delegate || interrupted)
		switch {
		case delegate && gateout.Runner(out.Parser) && longerThanCall(facts, pl.DurationMS):
			out = gateout.LongerThanCall(out.Parser)
		case tracedInterrupt(out, facts, interrupted):
			out = gateout.InterruptTrace(out.Parser)
		}
		if kind == shape.RunnerBuild && delegate {
			if w, wf := gateOutputStated(payload, failure, shape.RunnerTest, gateout.Wrapper, deadline, p.now, true); gateout.Runner(w.Parser) {
				switch {
				case longerThanCall(wf, pl.DurationMS):
					w = gateout.LongerThanCall(w.Parser)
				case tracedInterrupt(w, wf, interrupted):
					w = gateout.InterruptTrace(w.Parser)
				case hiddenOK && w.Kind == "summary_pass" && !delegateReadsPass(payload, failure, program, deadline, p.now):
					// The wrapper read signs a pass by a runner's lines alone, and
					// the target's own marker (`make: *** [check] Error 1`) is no
					// runner's: a target that ran its tests and then failed, behind
					// a pipe, reads as that pass (rules version 29). The delegate's
					// own read counts its marker as well, and a pass stands only
					// where that read is a pass too.
					w = gateout.NoSummary(w.Parser)
				}
				out = w
			}
		} else if !hiddenOK && s.VerbClass == shape.VerbPackage && (kind == shape.RunnerBuild || kind == shape.RunnerLint) && out.Kind == "no_summary" {
			if w, wf := gateOutputStated(payload, failure, shape.RunnerTest, gateout.Wrapper, deadline, p.now, true); gateout.Runner(w.Parser) && w.Kind != "empty_run" {
				switch {
				case longerThanCall(wf, pl.DurationMS):
					w = gateout.LongerThanCall(w.Parser)
				case tracedInterrupt(w, wf, interrupted):
					w = gateout.InterruptTrace(w.Parser)
				}
				out = w
			}
		}
		rec.GateOutput, rec.GateCounts = &out.GateOutput, out.Counts
		// A line that hid its runner's status and whose shell found none of
		// its runners (`python -m pytest | tail` with no python, which ends
		// 0 and prints only that): no runner ran, so the call is kept as one
		// that names none -- status_masked none, no runner, no gate_output --
		// and neither passes nor fails a gate (shape.NotRun). Asked only where
		// the output gave no summary.
		if hiddenOK && out.Kind == "no_summary" && notRunOutput(payload, pl.ToolName, pl.ToolInput, deadline, p.now) {
			none := shape.MaskedNone
			rec.StatusMasked, rec.RunnerDigest, rec.RunnerKind, rec.RunnerName, rec.MaskedBy = &none, nil, nil, nil, nil
			rec.GateOutput, rec.GateCounts = nil, nil
			hiddenOK = false
		}
		// A line that hid its runner's status behind a time limit (`timeout
		// 60 go test ./... | tail -20`) and whose output read as a pass of a
		// per-unit runner, or of any runner where the line names a delegate
		// (`timeout 60 npm test 2>&1 | tail`, whose script ran pytest and
		// then a step the limit cut: pytest's pass is a step's, and npm
		// prints nothing of the step) (rules version 29). timeout's own 124
		// is lost behind the pipe, and a per-unit runner cut half way has
		// printed "ok" for the packages it finished, so the pass may be those
		// units' and not the run's. Where the call lasted until the limit, or
		// its length is not known (limitFired), the read is kept as one that
		// states no outcome: no_summary under the runner's word, no counts.
		// After the not-run read, which a pass is never asked, and before
		// the printed status, which replaces a read that states no outcome
		// (keepsRead): a status the line printed after the cut says the
		// limit did not fire. The tests that cost nothing come first, and
		// the line is tokenized only for a pass of a per-unit runner or of
		// a delegate's.
		if hiddenOK && out.Kind == "summary_pass" && (delegate || gateout.PerUnit(out.Parser)) {
			if limit, ok := shape.RunnerLimit(pl.ToolName, pl.ToolInput); ok && limitFired(limit, pl.DurationMS) {
				out = gateout.NoSummary(out.Parser)
				rec.GateOutput, rec.GateCounts = &out.GateOutput, out.Counts
			}
		}
		// A line that hid its runner's status and then printed it (`make
		// check; echo "EXIT: $?"`): the printed status is the run's exit
		// status (STATUS-PROBE). Only on a success event in the foreground: a
		// failure's exit is the line's own, and a backgrounded call's output
		// is the launch's. A printed pass never replaces a read that states an
		// outcome or was refused as longer than the call, on a test-kind line
		// or where a runner's row took it from a build-kind delegate's re-read
		// (keepsRead); a printed failure replaces any read. Where the read is
		// kept, the call ended 0 and the line printed 0, so the printed status
		// is the one the same line with no echo ends with, and the call is
		// kept as that line is: status_masked none, no masked_by, the runner
		// kept, its read deciding as that line's does. Under a refusal only a
		// test-kind line keeps its status masked: it is the test run, and its
		// outcome is not known either way (verify's testLonger). A build-kind
		// delegate's outcome is its exit status, which the refused test log
		// says nothing of (verify's buildLonger).
		if hiddenOK {
			if printed, ok := printedOutput(payload, pl.ToolName, pl.ToolInput, start.Add(gateOutputBudget), p.now); ok {
				kept := keepsRead(kind, delegate, rec.GateOutput, printed)
				switch {
				case kept == keptNone:
					rec.GateOutput = &printed
					rec.GateCounts = nil
				case kept == keptBuild || !gateout.Longer(rec.GateOutput):
					none := shape.MaskedNone
					rec.StatusMasked, rec.MaskedBy = &none, nil
				}
			}
		}
	} else if shape.WrapperRun(pl.ToolName, s.HookLaunch(), s.RunnerDigest, s.StatusMasked, s.VerbClass) && !rec.Backgrounded {
		// A call in the background is not read: its output is the launch's, and
		// whatever a runner's row reads there is not the end of the run the
		// launch started, so no words are kept and no gate binds them.
		//
		// A wrapper's output whose runner's lines state a run longer than
		// the call took is a log an earlier run left (`cat`, `tail`), and no
		// run of this call: it is kept unread, longer_than_call, under the
		// runner's word, so no gate binds it, and the stated times go no
		// further than this branch. A failing line that states no time or
		// one that fits is the call's own failure, and the read stands
		// (longerThanCall). pytest's and go's lines only.
		//
		// A pass read on a line that printed its launch's exit status, not 0
		// (`bash run-tests.sh; echo "EXIT: $?"` whose script ran a passing
		// pytest and exited 1): the summary says passed and the launch failed,
		// so it is kept unread, pass_and_printed_fail, under the runner's word,
		// and no gate binds it. Only on a success event, as a hidden runner's
		// printed status is read: a failure's exit is the line's own. A
		// printed 0, a failing read and a line that names a runner are left
		// as they are.
		//
		// A pass read on a line that put a time limit on its launch (`timeout
		// 60 ./run-tests.sh | tail -20`) whose status is not the launch's own
		// is kept unread too, no_summary under the runner's word (rules
		// version 29): the pipe or the list's last command ended 0 whether the
		// script passed or the limit cut it, and the summary may be the part
		// the limit let through. Where the call lasted until the limit, or its
		// length is not known (limitFired). A line that ends with the launch
		// is its own status, and a success there is its 0. After the printed
		// status, which says more.
		if out, facts := gateOutputStated(payload, failure, shape.RunnerTest, gateout.Wrapper, deadline, p.now, true); gateout.Runner(out.Parser) {
			switch {
			case longerThanCall(facts, pl.DurationMS):
				out = gateout.LongerThanCall(out.Parser)
			case tracedInterrupt(out, facts, rec.Outcome == store.ExecInterrupted):
				out = gateout.InterruptTrace(out.Parser)
			case !failure && out.Kind == "summary_pass" &&
				launchPrintedFail(payload, pl.ToolName, pl.ToolInput, deadline, p.now):
				out = gateout.PassAndPrintedFail(out.Parser)
			case !failure && out.Kind == "summary_pass" &&
				launchLimitFired(pl.ToolName, pl.ToolInput, pl.DurationMS):
				out = gateout.NoSummary(out.Parser)
			}
			rec.GateOutput, rec.GateCounts = &out.GateOutput, out.Counts
		}
	} else if pl.ToolName == "Bash" && !rec.Backgrounded {
		p.readOtherRun(rec, payload, pl, deadline)
	}
}

// readOtherRun is readGateOutput's read of a call whose line names no runner
// and launches nothing a list of ours knows (env CI=1 go test, docker exec, a
// git hook; rules version 31). It keeps a runner's failing summary and nothing
// else: a pass in words nobody can read is no gate's pass, and a read refused
// or not done says nothing of a run this line does not claim. So the words of
// a line can cost a pass and never give one. A line that only shows text is
// not read, since an old log is not a run (shape.ShowsText).
//
// The order is the cost: a scan of the raw bytes, which most calls end at,
// then the line's words, then the output decoded.
func (p *Post) readOtherRun(rec *store.Execution, payload *hookio.Payload, pl *PostPayload, deadline time.Time) {
	failure := pl.HookEventName == FailureEvent
	span := payload.Spans[hookio.ToolResponse]
	if failure {
		span = payload.Spans[hookio.Error]
	}
	if !gateout.MayHoldFailure(span.Raw(payload.Raw)) || shape.ShowsText(pl.ToolName, pl.ToolInput) {
		return
	}
	out, facts := gateOutputStated(payload, failure, shape.RunnerTest, gateout.Wrapper, deadline, p.now, true)
	if out.Kind != "summary_fail" || !gateout.Runner(out.Parser) || longerThanCall(facts, pl.DurationMS) ||
		tracedInterrupt(out, facts, rec.Outcome == store.ExecInterrupted) {
		return
	}
	rec.GateOutput, rec.GateCounts = &out.GateOutput, out.Counts
}

// redRead reports a call whose output read red, the call the steer step
// treats as a failure event's: a success-event runner call whose status a
// pipe hid and whose output read summary_fail or a fail_line
// (MASKED-OUTCOME1), or a call with no runner whose kept read -- kept only
// where a runner signed its output (WRAPPER-RUN1) -- is its runner's failing
// summary, at either event: a wrapped run is red by its summary alone, as
// verify reads it (WRAPPER-RED-STEP1). An interrupted call whose failing
// summary is only the trace of the interruption is kept unread
// (gateout.InterruptTrace) and so is no red here; one that kept its failing
// summary holds a line only a failing run prints. It is a hint: verify's
// readsOutput, wrapped and regressedHere decide whether the red counts, so a
// kind the table reads but verify does not decide on raises nothing.
func redRead(rec *store.Execution) bool {
	if rec.GateOutput == nil {
		return false
	}
	k := rec.GateOutput.Kind
	if rec.RunnerDigest == nil {
		return k == "summary_fail"
	}
	return rec.Outcome == store.ExecOK && rec.StatusMasked != nil && (k == "summary_fail" || k == "fail_line")
}

// hiddenRun reports a success-event runner call in the foreground whose line
// hid the runner's status (shape.StatusHidden), the call masked-status is
// said at (MASKED-AT-ACT1). A hint, as redRead is: verify's masked() decides,
// so a run whose output's summary or printed status says how it ended raises
// nothing and costs the run's read, as a failure event's post does.
func hiddenRun(rec *store.Execution) bool {
	return rec.Outcome == store.ExecOK && rec.RunnerDigest != nil && !rec.Backgrounded && shape.StatusHidden(rec.StatusMasked)
}

// backgroundedCall reports a Bash call whose PostToolUse fired while the
// command was still running in the background, so that its outcome is the
// launch's and not the command's. Measured on Claude Code 2.1.280, a command
// moved to the background when it reached its timeout and one launched with
// run_in_background both fire PostToolUse, and the response carries
// backgroundTaskId (the timeout case timedOutAfterMs as well); a foreground
// call carries neither. A Ctrl+B background is recognised only if Claude Code
// marks it with backgroundTaskId or backgroundedByUser, which was not
// measured; backgroundedByUser is read the same way as the task id.
//
// It reads two presence bits on spans, true when a key carries anything but
// null or false, and the task id is never copied. stdout and stderr are not
// touched here: gateOutput is the one reader of those (readGateOutput). A response that is not an object is a
// foreground call: the flag is set only on evidence.
func backgroundedCall(in *hookio.Payload) bool {
	var bits [2]jsonscan.Span
	if jsonscan.Field(in.Raw, in.Spans[hookio.ToolResponse], backgroundKeys, bits[:]) != nil {
		return false
	}
	return bits[0].Set() || bits[1].Set()
}

// backgroundKeys are the two keys backgroundedCall reads, matched as the
// struct that once decoded them matched them: in any case.
var backgroundKeys = jsonscan.NewFoldKeySet("backgroundTaskId", "backgroundedByUser")

// exitCodePrefix is the whole of what is parsed out of a failure message.
//
// The message is the only field on this path that can carry a fragment of what
// a command printed, so what leaves this function is an integer or nothing.
// Matching a fixed prefix rather than searching the message means a command
// whose OUTPUT happens to contain the words "Exit code 137" cannot put a
// number into the record.
const exitCodePrefix = "Exit code "

// exitCode parses the process exit status out of a failure message.
//
// Returns nil rather than 0 for every shape it does not recognise. Zero is an
// exit status that means success, so writing it for "no code was stated" would
// record the opposite of what happened -- and this record's whole purpose is to
// say that the call did not succeed.
//
// Only the first line is read. Measured on Claude Code 2.1.285, a command that
// printed anything fails with "Exit code 2\n<its output>", and reading the
// whole remainder as the number dropped the code from every such failure. The
// output after the newline is never looked at.
func exitCode(msg string) *int {
	if !strings.HasPrefix(msg, exitCodePrefix) {
		return nil
	}
	// Only the first line is read; whether a newline was found does not
	// matter, since a message with none is all first line.
	first, _, _ := strings.Cut(msg[len(exitCodePrefix):], "\n")
	digits := strings.TrimSpace(first)
	if digits == "" {
		return nil
	}
	n, err := strconv.Atoi(digits)
	if err != nil || n == 0 {
		return nil
	}
	return &n
}

// positive returns d only when it is a duration we actually have. A zero or
// negative duration is not a measurement, and recording 0 would claim a call
// took no time rather than that nobody timed it.
func positive(d *int64) *int64 {
	if d == nil || *d <= 0 {
		return nil
	}
	return d
}

// limitFired reports a time limit of limitMS that may have stopped the run a
// call held: the call lasted at least the limit, or its length is not known
// (positive), so nothing says the limit held. A limit that fired always makes
// the call at least that long, so the margin runs toward refusing: a call that
// ended up to gateout.StatedMarginMS under its limit is refused as well, which
// covers only the two clocks, each of which rounds to whole milliseconds. Not
// longerThanCall's rule, which compares nothing where the length is not known.
func limitFired(limitMS int64, duration *int64) bool {
	took := positive(duration)
	return took == nil || limitMS-gateout.StatedMarginMS <= *took
}

// longerThanCall reports a read that is no run of the call, by what its lines
// state (gateout.Stated) against the call's duration. A time past the call by
// more than gateout.StatedMarginMS is over; exactly the margin is the call's
// own run. A failing line is dropped only where its time is over, so a read
// with a failing line that states no time, or one whose time fits, is a
// failing run as it reads, and nothing is refused. Where no failing line
// stands -- none was read, or every one stated a time over -- any stated time
// over refuses the read, the dropped failing lines' among them. A call with
// no duration (positive) compares nothing and reads as it did before.
func longerThanCall(facts gateout.Stated, duration *int64) bool {
	took := positive(duration)
	if took == nil {
		return false
	}
	if facts.Failing {
		return !facts.FailUntimed && pastCall(facts.FailLeast, *took)
	}
	return pastCall(facts.Most, *took)
}

// tracedInterrupt reports a read that is the trace of an interruption and no
// failing run (gateout.ReasonInterruptTrace): the call is kept as interrupted,
// go's row read a failing summary, and no line in the text is one only a
// failing run prints (gateout.Stated.Verdict). go ends a test binary or a
// build that a signal stopped with its package FAIL line, bare, "[build
// failed]" or "[setup failed]", so every failing line in such an output could
// have been caused by the interruption. Only a row whose language states it
// is read this way, by the registry (lang.InterruptTracer, go's resolver):
// another runner's failing summary stays the read it is, and so does a call no
// interruption ended, whatever it printed (the exits 124, 137 and 143). The
// cheap tests come first, so the registry is built only for an interrupted
// call whose read is a failing summary and which printed no verdict line.
func tracedInterrupt(out gateout.Output, facts gateout.Stated, interrupted bool) bool {
	// The registry is last: wiredRegistry builds index.Wire() on every call.
	return interrupted && out.Kind == "summary_fail" && !facts.Verdict && wiredRegistry().TracesInterrupt(out.Parser)
}

// readKept is keepsRead's answer: the printed status replaces the read, or
// the read stands as a test-kind or check-kind line's, or as a build-kind
// delegate's re-read by a runner's row.
type readKept int

const (
	keptNone readKept = iota
	keptTest
	keptBuild
)

// keepsRead reports whether a printed status leaves a gate run's read
// standing, and as whose (`make test; echo "EXIT: $?"`, `tox; echo "EXIT:
// $?"`, `make check; echo "EXIT: $?"`). A printed status stands in for the
// exit status the line hid, and for nothing its output said: a printed 0
// replaces a read that states no outcome (no_summary, unattributable, unread
// for budget, too_large or decode), and keeps one that states an outcome
// (summary_pass, summary_fail, fail_line, empty_run), as the same line with
// no echo whose call ended 0 keeps it. It keeps a read refused as longer than
// the call took (gateout.Longer), a delegate's target that printed an
// earlier run's log: its output is no run's, so its 0 is the delegate's and
// vouches for no test. That holds on a test-kind line (keptTest), on a lint,
// typecheck or scan line (checkKind, keptTest too: a ruff that said "Found 3
// errors." failed, whatever 0 the line printed), and on a build-kind line that
// names a delegate where a runner's row read the output (keptBuild): such a
// read is capture's re-read with the runner table, since gateout.Runner is false for a delegate's own word. A build-kind line that
// names no delegate is never re-read, and a printed status replaces its build
// kind's read. A printed failure is the run's own and replaces any read.
func keepsRead(kind string, delegate bool, read *store.GateOutput, printed store.GateOutput) readKept {
	if printed.Kind != gateout.KindPrintedPass || read == nil {
		return keptNone
	}
	var kept readKept
	switch {
	case kind == shape.RunnerTest, checkKind(kind):
		kept = keptTest
	case kind == shape.RunnerBuild && delegate && gateout.Runner(read.Parser):
		kept = keptBuild
	default:
		return keptNone
	}
	switch read.Kind {
	case "summary_pass", "summary_fail", "fail_line", "empty_run":
		return kept
	}
	if gateout.Longer(read) {
		return kept
	}
	return keptNone
}

// pastCall reports stated, a time a line states, past took, the call's
// duration, by more than gateout.StatedMarginMS. stated is never negative,
// so the subtraction cannot wrap where a duration near int64's top would.
func pastCall(stated, took int64) bool {
	return stated-gateout.StatedMarginMS > took
}

// Close writes the coverage record for this invocation. There is no terminal
// record to write: an execution record is not an entry that something later
// closes, it is the close.
func (p *Post) Close(sig *Signals, captureErr error) {
	reason := closeReason(captureErr)
	if sig.Delivered() {
		reason = store.ReasonTerminatedBySignal
	}
	if reason == "" && p.withheld {
		reason = store.ReasonRecordOversize
	}

	// A post-phase coverage record that cannot be written is read as its
	// absence, as on the call phase (H-10).
	_ = p.st.AppendCoverage(BuildCoverage(p.st, p.sessionID, store.PhasePost, reason, p.cwd, p.now()))
}
