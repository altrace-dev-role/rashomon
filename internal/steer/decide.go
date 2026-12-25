package steer

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The caps (tech 4.2.5, NOTE-BUDGET): 3 notes in any window of
// windowSeqs record seqs of one (session_id, prompt_id), subagents included,
// and 5 user flags printed per prompt, the rest on the turn-end line.
const (
	maxNotes = 3
	maxFlags = 5
)

// NotesPerWindow is the note cap of one window, for a reader that checks a
// steer log against the router that wrote it.
const NotesPerWindow = maxNotes

// windowSeqs is the note window W, in record seqs (NOTE-BUDGET):
// 75 tool calls of three records each by construction
// (declaration, execution, terminal). The figure comes from the record
// format, not from any run's data. A fourth record on a call, and rows with
// no call id, shorten the window in calls; that is a stated limit. The clock
// is the agent's work, read from the log, never time.
const windowSeqs = 225

// NoteWindowSeqs is the note window in record seqs, for a reader that checks
// a steer log against the router that wrote it.
const NoteWindowSeqs = windowSeqs

// patternVersion is every line's pattern_version: the spec example's value,
// with no per-pattern version table yet (card 2.2 R8, D52).
const patternVersion = 1

// channelRule is what an event's row lets a note do (card 2.2 R4), read
// from Marshal's own key table so the router and the marshaller cannot
// disagree about a row (STR-10).
type channelRule uint8

const (
	// ruleNoChannel: nothing prints. A row that takes a Decision and no
	// context has nothing to print, since v0 issues none; an event outside the
	// table fails closed.
	ruleNoChannel channelRule = iota
	// ruleContext: a note goes in additionalContext where the Client's
	// channel is verified (ContextAllowed), else it ships in shadow.
	ruleContext
	// ruleFlagOnly: the event has no model channel (Stop, PostModelSwitch),
	// so a note prints as a flag and the event is the reason.
	ruleFlagOnly
)

func ruleOf(e Event) channelRule {
	keys, ok := outputKeys()[string(e)]
	switch {
	case !ok || keys.decision && !keys.context:
		return ruleNoChannel
	case keys.context:
		return ruleContext
	}
	return ruleFlagOnly
}

// noteOnly reports an event whose systemMessage prints only beside a note or a
// decision (PreToolUse), so a flag has no way to the person there.
func noteOnly(e Event) bool { return outputKeys()[string(e)].decision }

// flagWithheld is why a flag on such an event, or any line on one with no
// channel, printed nothing: the clamp that made a note a flag, else no channel.
func flagWithheld(rule channelRule, clamp *SuppressedBy) SuppressedBy {
	if rule != ruleNoChannel && clamp != nil {
		return *clamp
	}
	return SuppressedByNoChannel
}

// channelOf is the line's channel for an event: PostToolUseFailure has none
// of its own, post serving it beside PostToolUse (tech 4.2.1); an unknown
// event has none.
func channelOf(e Event) Channel {
	switch e {
	case EventPreToolUse:
		return ChannelPreToolUse
	case EventPostToolUse, EventPostToolUseFailure:
		return ChannelPostToolUse
	case EventPostToolBatch:
		return ChannelPostToolBatch
	case EventUserPromptSubmit:
		return ChannelUserPromptSubmit
	case EventSessionStart:
		return ChannelSessionStart
	case EventSubagentStart:
		return ChannelSubagentStart
	case EventStop:
		return ChannelStop
	case EventPostModelSwitch:
		return ChannelPostModelSwitch
	}
	return ""
}

// rank is step 8's order (tech 4.2.4): priority descending, then the lower
// after_seq, then input order, a stable sort in place. Step 8's "then steer
// id" is superseded: ids are minted after the sort, so they cannot order it
// (card 2.2 R5).
func rank(findings []Finding) []Finding {
	slices.SortStableFunc(findings, func(a, b Finding) int {
		if a.Priority != b.Priority {
			return b.Priority - a.Priority
		}
		switch {
		case a.AfterSeq < b.AfterSeq:
			return -1
		case a.AfterSeq > b.AfterSeq:
			return 1
		}
		return 0
	})
	return findings
}

// ownFirst moves the findings on their own channel (ownChannel) ahead of
// the ranked candidates, stably, in place. An own-channel pattern injects
// directly and never competes (pattern.priority's doc), though it stands at
// priority 0, below every candidate: at a resumed session's first prompt the
// briefing takes the call's note, and a candidate note of the same call is
// superseded, budget_batch, its line kept (D-c, mgr 11-02).
func ownFirst(findings []Finding, event Event) []Finding {
	slices.SortStableFunc(findings, func(a, b Finding) int {
		switch own := ownChannel(a.Pattern, event); {
		case own == ownChannel(b.Pattern, event):
			return 0
		case own:
			return -1
		}
		return 1
	})
	return findings
}

// newID is a line id when the Context mints none: 32 hex characters from
// crypto/rand, the invocation id's form.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never fails (Go 1.24)
	return hex.EncodeToString(b[:])
}

// noteTexts is a note's model text and its mirror (tech 4.2.7: `※ rashomon
// told the agent: "<model text>"`, byte for byte; MirrorBriefing for the one
// multi-line note), or the reason neither may be written: a text over the
// steer log's cap is withheld (output_gate, G2), and one the renderer's
// whole-string check refuses is render_refused. Neither refusal is
// reachable through Route -- a Message comes only from render.New, already
// validated under 1,200 bytes, and its mirror is at most 1,229 bytes -- so
// both are tested here, by string (card 2.2 R7, A8).
func noteTexts(text, aside string, briefing bool) (model, user string, refused *SuppressedBy) {
	if len(text) > store.MaxSteerTextBytes {
		return "", "", reason(SuppressedByOutputGate)
	}
	mirror := render.Mirror
	if briefing {
		mirror = render.MirrorBriefing
	}
	user, err := mirror(text)
	if err != nil {
		return "", "", reason(SuppressedByRenderRefused)
	}
	user = withAside(user, aside)
	if len(user) > store.MaxSteerTextBytes {
		return "", "", reason(SuppressedByOutputGate)
	}
	return text, user, nil
}

// flagText is a flag's user text: the rendered text itself, never the
// mirror wrapper, which says the agent was told (card 2.2 R7, D50), with
// the message's aside after it; over the cap it is withheld (output_gate).
//
// Every line a person sees from a flag opens with render.AsidePrefix, the
// words that say the agent was not sent it, so a flag's text line can no
// longer pass for a delivered note's (A5). When a clamp made the flag, by
// names it and its clause follows the header on the text line, or on the
// aside's when the flag has no text. The header goes on the text's first
// line only, as the mirror's wrapper does for a briefing; the aside keeps
// its own. A flag with no text and no aside has no line, and no header.
func flagText(text, aside string, by *SuppressedBy) (user string, refused *SuppressedBy) {
	head := render.AsidePrefix + clampClause(by)
	switch {
	case text == "" && aside == "":
		return "", nil
	case text == "":
		user = head + aside
	case aside == "":
		user = head + text
	default:
		user = head + text + "\n" + render.AsidePrefix + aside
	}
	if len(user) > store.MaxSteerTextBytes {
		return "", reason(SuppressedByOutputGate)
	}
	return user, nil
}

// clampClause is the words after a flag's header that say which clamp made
// it a flag, each ending in a period and one space so the note's own words
// follow; "" for no clamp and for a reason that is none of the five clamps
// (clampReason's), which prints the header alone. A switch in a function
// rather than a table: a package-level map is built at init by every hook
// call, and the hook binary has little init room left (RES-2).
func clampClause(by *SuppressedBy) string {
	if by == nil {
		return ""
	}
	switch *by {
	case SuppressedByConfigUnreadable:
		return "config.json did not read, so notes are off. "
	case SuppressedBySteerOff:
		return "notes to the agent are off. "
	case SuppressedByConsentMissing:
		return "no agreement to notes is on file. "
	case SuppressedByBudgetPrompt:
		return "this event came with no prompt id. "
	case SuppressedByStopHookActive:
		return "a stop hook is already continuing this turn. "
	}
	return ""
}

// withAside is user with a message's aside, the lines the model is never
// sent (TOKEN-BUDGET1), after it on their own line, or the aside alone when
// user is "".
func withAside(user, aside string) string {
	switch {
	case aside == "":
		return user
	case user == "":
		return render.AsidePrefix + aside
	}
	return user + "\n" + render.AsidePrefix + aside
}

func reason(r SuppressedBy) *SuppressedBy { return &r }

// recorded is the message the finding's steer line holds: Record when the
// producer set one, else the message that prints.
func (f Finding) recorded() render.Message {
	if f.Record.Template() != "" {
		return f.Record
	}
	return f.Message
}

// recordTexts sets the line's text from the finding's Record, when it has one
// (PREFLIGHT1b): the printed texts are decided, and a record form that does
// not fit the cap suppresses the line like any text over it.
func (p *plan) recordTexts() {
	if p.f.Record.Template() == "" {
		return
	}
	var refused *SuppressedBy
	if toAgent(p.level) {
		p.recModel, p.recUser, refused = noteTexts(p.f.Record.Text(), p.f.Record.Aside(), briefing(p.f.Pattern))
	} else {
		p.recUser, refused = flagText(p.f.Record.Text(), p.f.Record.Aside(), p.by)
	}
	if refused != nil {
		p.suppress(*refused)
	}
}

// clampReason is the first clamp to flag that bites, in step order (tech
// 4.2.4 steps 2, 5 and 6; card 2.2 R3): steering off, consent not current,
// no prompt to charge (4.2.5: a missing budget counts as spent), and a Stop
// whose hook is already active. A direct finding, the briefing on its own
// event, is outside the prompt budget (4.2.5), so no prompt does not clamp
// it.
func clampReason(ctx *Context, direct bool) *SuppressedBy {
	switch {
	case ctx.ConfigUnreadable:
		return reason(SuppressedByConfigUnreadable)
	case ctx.SteerOff:
		return reason(SuppressedBySteerOff)
	case !ctx.Consent:
		return reason(SuppressedByConsentMissing)
	case ctx.PromptID == nil && !direct:
		return reason(SuppressedByBudgetPrompt)
	case ctx.Event == EventStop && ctx.StopHookActive:
		return reason(SuppressedByStopHookActive)
	}
	return nil
}

// continuesAtStop reports the one stop decide keeps at its level: a finding
// whose form is stop_continue, at a Stop, on a call whose caller asked for it
// (Context.ContinueAtStop). Its text is the Stop's continue
// (Output.StopContinue), which Claude Code hands the agent as it keeps the
// turn going. A stop on any other event, of any other form, or on a call that
// did not ask is a note, as before.
func continuesAtStop(ctx *Context, f Finding) bool {
	return ctx.ContinueAtStop && ctx.Event == EventStop && f.StopForm == StopFormStopContinue
}

// toAgent reports the levels whose text the agent is sent: a note, and the
// one stop decide keeps (continuesAtStop).
func toAgent(l Level) bool {
	return l == LevelNudge || l == LevelStop
}

// plan is one admitted finding's decision while decide makes it.
type plan struct {
	f     Finding
	key   findingKey
	level Level
	state LineState
	by    *SuppressedBy
	slots map[string]json.RawMessage
	model string
	user  string
	// recModel and recUser are the line's text when it records Finding.Record
	// rather than what printed.
	recModel, recUser string
	decide            bool // still to be decided by the budget passes
	holdout           bool // held out: neither side got the note
	armOff            bool // withheld by the finding's own arm (Finding.ArmOff)
	// direct: an own-channel pattern on its own event (ownChannel), the
	// continuity briefing at SessionStart, which tech 4.2.5 puts outside the
	// prompt budget: "1 briefing per SessionStart or SubagentStart".
	direct bool
}

func (p *plan) suppress(r SuppressedBy) {
	p.state, p.by, p.decide = LineStateSuppressed, reason(r), false
}

// holdoutEligible is the field holdout's eligible set (card 2.5 R3; tech
// 5.2.4 E): a note charge delivered, which is the call's one note, or the
// one stop decide keeps (continuesAtStop), whose text reaches the agent as a
// note's does and continues the turn besides, so a held-out session is not
// continued. Every flag is ineligible, whether its finding is one, a clamp
// made it one (clampReason: steering off, no consent, no prompt, an active
// Stop hook) or its event has no model channel (ruleFlagOnly: Stop,
// PostModelSwitch); every other stop is a nudge here (STR-20); and a line
// that did not print has nothing to hold.
func holdoutEligible(p *plan) bool {
	return p.state == LineStateDelivered && toAgent(p.level)
}

// holdOut keeps the note from both sides: the model gets nothing, and the
// user gets neither the mirror, which says the agent was told (G1), nor the
// note's text. The session's first held-out note prints the holdout notice
// instead (notice.go). The line stays delivered, so the note is charged as
// a treated session's would be and the two arms spend one budget.
func (p *plan) holdOut() {
	p.user, p.model, p.holdout = "", "", true
}

// decide is the router's pure core (card 2.2 R1): no clock, no randomness,
// no I/O. It turns the admitted findings, the prompt's counts read under
// the lock and the client c into the call's Output and one line per
// finding whose effective level is not off. One note and one flag print at
// most, and when a note prints the flag waits: a call has one systemMessage,
// and the note's mirror is the invariant (INV-5). Every line records why it
// did or did not print.
func decide(ctx *Context, c Client, admitted []Finding, have counts, mint func() string) (Output, []*Line) {
	arm := ctx.Arm
	if arm == "" {
		arm = ArmLive
	}
	attendance := ctx.Attendance
	if attendance == "" {
		attendance = AttendanceAttended
	}
	rule := ruleOf(ctx.Event)
	plans := make([]plan, 0, len(admitted))
	claimed := make(map[findingKey]bool, len(admitted))
	for _, f := range ownFirst(rank(admitted), ctx.Event) {
		level := f.MaxLevel
		if level == LevelOff {
			continue // dropped: no line, no charge (step 5)
		}
		if level == LevelStop && !continuesAtStop(ctx, f) {
			level = LevelNudge // every other stop needs a project stop setting, and no config exists (STR-20)
		}
		level = heldLevel(ctx, f, level) // after the stop clamp, so a held stop is a flag too
		p := plan{f: f, key: findingKey{string(f.Pattern), string(f.Kind), f.Key}, level: level, decide: true,
			direct: ownChannel(f.Pattern, ctx.Event)}
		if toAgent(p.level) {
			if by := clampReason(ctx, p.direct); by != nil {
				p.level, p.by = LevelFlag, by
			}
		}
		if p.level == LevelNudge && rule == ruleFlagOnly {
			p.level = LevelFlag // the event has no model channel; the event says why (D50)
		}
		if toAgent(p.level) && f.Message.Text() == "" {
			p.level = LevelFlag // nothing proven for the model: the aside prints alone (TOKEN-BUDGET1)
		}
		slots, slotErr := slotsOf(f.recorded())
		p.slots = slots
		switch {
		case rule == ruleNoChannel || p.level == LevelFlag && noteOnly(ctx.Event):
			p.suppress(flagWithheld(rule, p.by))
		case claimed[p.key]:
			p.suppress(SuppressedByBudgetPattern)
		case f.Message.Text() == "" && f.Message.Aside() == "" || slotErr != nil:
			p.suppress(SuppressedByRenderRefused)
		case p.level == LevelNudge && !ContextAllowed(string(ctx.Event), c),
			p.level == LevelStop && !ContinueAllowed(string(ctx.Event), c):
			p.suppress(SuppressedByUnverifiedChannel)
		case toAgent(p.level) && attendance == AttendanceUnattended && !ctx.Headless:
			p.suppress(SuppressedByNoMirror) // ED-9: the mirror has no reader (D51), and no opt-in waives one
		}
		claimed[p.key] = true
		if p.decide {
			var refused *SuppressedBy
			if toAgent(p.level) {
				p.model, p.user, refused = noteTexts(f.Message.Text(), f.Message.Aside(), briefing(f.Pattern))
			} else {
				p.user, refused = flagText(f.Message.Text(), f.Message.Aside(), p.by)
			}
			if refused != nil {
				p.suppress(*refused)
			}
			if refused == nil {
				p.recordTexts()
			}
		}
		plans = append(plans, p)
	}

	note, flag := charge(plans, have)
	note, flag = pairOff(plans, note, flag)
	if arm == ArmOff {
		note, flag = armOff(plans)
	}
	for i := range plans {
		if ctx.Holdout && holdoutEligible(&plans[i]) {
			plans[i].holdOut()
		}
	}
	var out Output
	switch {
	case note >= 0 && plans[note].level == LevelStop:
		out = Output{StopContinue: plans[note].model, SystemMessage: plans[note].user}
	case note >= 0:
		out = Output{AdditionalContext: plans[note].model, SystemMessage: plans[note].user}
	case flag >= 0:
		out = Output{SystemMessage: plans[flag].user}
	}
	if out != (Output{}) {
		if _, err := out.MarshalFor(string(ctx.Event), c); err != nil {
			for i := range plans {
				if plans[i].state == LineStateDelivered {
					plans[i].suppress(SuppressedByOutputGate)
				}
			}
			out = Output{}
		}
	}

	basis := mirrorVerifiedOn()[keyOf(string(ctx.Event), c)]
	lines := make([]*Line, len(plans))
	for i := range plans {
		lines[i] = lineOf(ctx, arm, attendance, c.Version, basis, &plans[i], mint())
	}
	return out, lines
}

// armOff withholds what charge delivered under arm off and nothing else: a
// shadow decision is the steer arm's, made by the same path at the same
// moment with the same inputs, and only its effect is withheld. Every other
// line keeps its own reason, and the arm_off lines are what the steer arm
// would have printed. It returns no index to print.
func armOff(plans []plan) (note, flag int) {
	for i := range plans {
		if plans[i].state == LineStateDelivered {
			plans[i].suppress(SuppressedByArmOff)
		}
	}
	return -1, -1
}

// pairOff withholds a note whose finding says its own arm is off
// (Finding.ArmOff), after charge has spent the budget on it, so the line
// is what armOff writes for the whole call: suppressed arm_off, counted by
// the window as a delivered note is, and the arms get the same later notes
// (LEARNING.md 6.1). Only a note is withheld; the index that printed is
// given back when it was this one.
func pairOff(plans []plan, note, flag int) (int, int) {
	for i := range plans {
		p := &plans[i]
		if !p.f.ArmOff || p.state != LineStateDelivered || p.level != LevelNudge {
			continue
		}
		p.suppress(SuppressedByArmOff)
		p.armOff = true
		if note == i {
			note = -1
		}
		if flag == i {
			flag = -1
		}
	}
	return note, flag
}

// charge is the budget's two passes over the plans still to decide, in rank
// order (card 2.2 R6): a note whose key the prompt already delivered is
// budget_pattern, a direct note (the briefing, outside the prompt budget)
// or else the first note the window can afford delivers, and a later one
// in the same call is superseded (budget_batch). The window is the
// prompt's notes with after_seq above the note's own less windowSeqs
// (counts.spent): a note that would make it hold maxNotes, counting its
// pattern's reserve (pattern.Reserve), is budget_window; one whose pattern
// is already in the window must leave one more note free, or it is
// budget_repeat. The window's reason wins where both bite. A flag delivers only in a call where no
// note did, one per call under the prompt's cap, and every other flag is
// a candidate for the turn-end line. It returns the indexes that print, -1
// for none.
// handoffBoundary reports a pre-push or pre-PR warning, an irreversible
// external handoff boundary that must not be starved by earlier prompt notes
// while still deduplicating once per key and one note per hook batch.
func handoffBoundary(f Finding) bool {
	return f.Pattern == pattern.SubtaskGate && (f.Kind == "pr" || f.Kind == "push")
}

func charge(plans []plan, have counts) (note, flag int) {
	note, flag = -1, -1
	for i := range plans {
		p := &plans[i]
		if !p.decide || !toAgent(p.level) {
			continue
		}
		n, repeat := have.spent(p.f.AfterSeq, string(p.f.Pattern))
		reserve := pattern.Reserve(p.f.Pattern)
		switch {
		case have.keys[p.key]:
			p.suppress(SuppressedByBudgetPattern)
		case p.direct && note < 0:
			p.state, p.decide, note = LineStateDelivered, false, i
		case note >= 0:
			p.state, p.by, p.decide = LineStateSuperseded, reason(SuppressedByBudgetBatch), false
		case handoffBoundary(p.f):
			p.state, p.decide, note = LineStateDelivered, false, i
		case n+reserve >= maxNotes:
			p.suppress(SuppressedByBudgetWindow)
		case repeat && n+reserve+1 >= maxNotes:
			p.suppress(SuppressedByBudgetRepeat)
		default:
			p.state, p.decide, note = LineStateDelivered, false, i
		}
	}
	for i := range plans {
		p := &plans[i]
		if !p.decide {
			continue
		}
		if note >= 0 || flag >= 0 || have.flags >= maxFlags {
			p.state, p.decide = LineStateCandidate, false // the turn-end line's, 2.4
			continue
		}
		p.state, p.decide, flag = LineStateDelivered, false, i
	}
	return note, flag
}

// lineOf is a decided plan's steer line (card 2.2 R8). Text is kept only on
// a line that printed (RES-32): every other line keeps its slots and
// renderer_version and is re-rendered on read. Every line carries the
// client's version and the event's row of the probed-version table (basis),
// the reason a note did or did not reach the agent.
func lineOf(ctx *Context, arm Arm, attendance Attendance, version string, basis channelBasis, p *plan, id string) *Line {
	if p.armOff {
		arm = ArmOff
	}
	l := &Line{
		Type: LineType, V: LineVersion, ID: id, SteerID: id, AtUnixMS: ctx.NowUnixMS,
		SessionID: ctx.SessionID, Project: ctx.Project,
		Pattern: string(p.f.Pattern), Kind: string(p.f.Kind), Key: p.f.Key, PatternVersion: patternVersion,
		Level: p.level.String(), Channel: channelOf(ctx.Event), Event: string(ctx.Event),
		Attendance: attendance, Arm: arm, AfterSeq: p.f.AfterSeq,
		EvidenceSeqs: append(make([]int64, 0, len(p.f.Evidence)), p.f.Evidence...),
		Slots:        p.slots, State: p.state, SuppressedBy: p.by, InvocationID: ctx.InvocationID,
		RendererVersion: render.Version, RulesVersion: shape.RulesVersion,
		Delivery:  DeriveDelivery(p.state, p.level, p.by, false),
		HarnessID: ctx.HarnessID, Surface: ctx.Surface, Mirror: MirrorNone,
		ClientVersion: version, VerifiedFloor: basis.floor, Excluded: slices.Clip(basis.excluded),
	}
	if p.f.OutcomeFrom != "" {
		from := p.f.OutcomeFrom
		l.Facts.OutcomeFrom = &from
	}
	if p.holdout && p.state == LineStateDelivered {
		d := DeliveryHoldout // recorded by the draw, never derived (tech 5.2.4 E)
		l.Delivery = &d
	}
	if ctx.PromptID != nil {
		prompt := *ctx.PromptID
		l.PromptID = &prompt
	}
	if ctx.AgentID != "" {
		agent := ctx.AgentID
		l.AgentID = &agent
	}
	if p.state == LineStateDelivered && !p.holdout {
		l.ModelText, l.UserText = p.model, p.user
		if p.f.Record.Template() != "" {
			l.ModelText, l.UserText = p.recModel, p.recUser
			l.RecordForm = true
		}
		l.Mirror, l.MirroredToUser = MirrorSystemMessage, true
	}
	return l
}

// briefing reports the two multi-line notes, which noteTexts mirrors line by
// line (MirrorBriefing) rather than as one line.
func briefing(p PatternID) bool {
	return p == pattern.ContinuityBriefing || p == pattern.TaskPreflight
}
