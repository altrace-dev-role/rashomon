package steer

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer/render"
)

// TestStopContinue_AStopFindingContinuesTheTurnWhereTheCallerAsks: with the
// caller's stop setting on (Context.ContinueAtStop), a stop finding whose
// form is stop_continue keeps its level at a Stop: its text for the agent is
// the Stop's continue and nothing else of the answer, the person's line is
// render.Mirror of that text byte for byte, as a note's is (ST4d), and the
// log holds a stop line with both texts, delivered. Without
// the setting the router is unchanged (TestR2_StopNeverContinues). Break:
// clamp every stop to a note.
func TestStopContinue_AStopFindingContinuesTheTurnWhereTheCallerAsks(t *testing.T) {
	openStop(t, "2.1.280")
	ctx := routerContext(t)
	ctx.Event = EventStop
	ctx.ContinueAtStop = true
	f := regressionNote(t, "go test", 5, "a", LevelStop)
	f.StopForm = StopFormStopContinue
	out := Route(ctx, []Finding{f})
	if out.StopContinue != f.Message.Text() {
		t.Errorf("StopContinue = %q, want the finding's text for the agent", out.StopContinue)
	}
	if out.AdditionalContext != "" || out.Decision != nil {
		t.Errorf("the Stop printed %+v, want a continue and the person's line only", out)
	}
	mirror, err := render.Mirror(f.Message.Text())
	if err != nil {
		t.Fatal(err)
	}
	if out.SystemMessage != mirror {
		t.Errorf("the person's line = %q, want the told-the-agent line %q", out.SystemMessage, mirror)
	}
	l := lastLines(t, ctx, 1)[0]
	if l.Level != "stop" || l.Channel != ChannelStop {
		t.Errorf("level %q, channel %q, want a stop line on the Stop channel", l.Level, l.Channel)
	}
	if l.UserText != mirror || l.ModelText != f.Message.Text() || l.Mirror != MirrorSystemMessage || !l.MirroredToUser {
		t.Errorf("line texts %q / %q, mirror %q, mirrored %v; want what the agent got and its mirror", l.ModelText, l.UserText, l.Mirror, l.MirroredToUser)
	}
	wantLine(t, l, LineStateDelivered, "", DeliveryDelivered)
}

// TestStopContinue_EveryClampOfANoteHoldsTheContinue: whatever keeps a note
// from the agent keeps the continue from it too (TestST_ClampsRecordTheirReason
// for a note). The person still reads the text, as a flag, nothing continues,
// and the line names the clamp. The second Stop of one turn, the one whose
// payload says a Stop hook already continued it (stop_hook_active), is the
// once-guard: no second continue. Break: let a stop pass a clamp a note does
// not.
func TestStopContinue_EveryClampOfANoteHoldsTheContinue(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(*Context)
		want SuppressedBy
	}{
		{"steering off", func(c *Context) { c.SteerOff = true }, SuppressedBySteerOff},
		{"no consent", func(c *Context) { c.Consent = false }, SuppressedByConsentMissing},
		{"config unreadable", func(c *Context) { c.ConfigUnreadable = true }, SuppressedByConfigUnreadable},
		{"no prompt", func(c *Context) { c.PromptID = nil }, SuppressedByBudgetPrompt},
		{"the second Stop of the turn", func(c *Context) { c.StopHookActive = true }, SuppressedByStopHookActive},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := routerContext(t)
			ctx.Event = EventStop
			ctx.ContinueAtStop = true
			c.set(ctx)
			f := regressionNote(t, "go test", 5, "a", LevelStop)
			f.StopForm = StopFormStopContinue
			out := Route(ctx, []Finding{f})
			if out.StopContinue != "" || out.AdditionalContext != "" || out.Decision != nil {
				t.Errorf("the Stop printed %+v, want nothing for the agent", out)
			}
			if want := render.AsidePrefix + clampClause(&c.want) + f.Message.Text(); out.SystemMessage != want {
				t.Errorf("the person's line = %q, want a flag that names its clamp, %q", out.SystemMessage, want)
			}
			l := lastLines(t, ctx, 1)[0]
			if l.Level != "flag" {
				t.Errorf("level %q, want flag", l.Level)
			}
			wantLine(t, l, LineStateDelivered, c.want, DeliveryFlagOnly)
		})
	}
}

// TestStopContinue_NobodyAttendingContinuesNothing: with nobody attending,
// the told-the-agent line has no reader, so the continue is shadow as a note
// is (TestED9_UnattendedNudgeIsShadow): nothing for the agent, nothing
// printed, and the line is suppressed no_mirror. Break: continue a turn with
// a line beside it that nobody reads.
func TestStopContinue_NobodyAttendingContinuesNothing(t *testing.T) {
	openStop(t, "2.1.280")
	ctx := routerContext(t)
	ctx.Event = EventStop
	ctx.ContinueAtStop = true
	ctx.Attendance = AttendanceUnattended
	f := regressionNote(t, "go test", 5, "a", LevelStop)
	f.StopForm = StopFormStopContinue
	if out := Route(ctx, []Finding{f}); out != (Output{}) {
		t.Errorf("an unattended Stop printed %+v, want nothing", out)
	}
	l := lastLines(t, ctx, 1)[0]
	wantLine(t, l, LineStateSuppressed, SuppressedByNoMirror, DeliveryShadow)
	if l.Level != "stop" || l.Attendance != AttendanceUnattended {
		t.Errorf("level %q, attendance %q, want a stop line of an unattended session", l.Level, l.Attendance)
	}
}

// TestStopContinue_AHeldOutSessionIsNotContinued: in a session drawn into the
// field holdout the continue goes to neither side, as a note does
// (TestMS5b_HeldOutNoteReachesNeitherSide): the turn is not continued, the
// told-the-agent line is not printed, the session's first held-out call
// prints the holdout notice alone, and the line records delivery holdout
// with no text. Break: hold out notes only, so a control session's turn is
// continued.
func TestStopContinue_AHeldOutSessionIsNotContinued(t *testing.T) {
	openStop(t, "2.1.280")
	ctx := routerContext(t)
	ctx.Event = EventStop
	ctx.ContinueAtStop = true
	ctx.Holdout = true
	f := regressionNote(t, "go test", 5, "a", LevelStop)
	f.StopForm = StopFormStopContinue
	if out := Route(ctx, []Finding{f}); out != (Output{SystemMessage: holdoutNotice}) {
		t.Errorf("a held-out Stop printed %+v, want only the holdout notice %q", out, holdoutNotice)
	}
	l := lastLines(t, ctx, 1)[0]
	wantLine(t, l, LineStateDelivered, "", DeliveryHoldout)
	if l.Level != "stop" || l.ModelText != "" || l.UserText != "" || l.Mirror != MirrorNone || l.MirroredToUser {
		t.Errorf("level %q, texts %q / %q, mirror %q, mirrored %v; want stop, no text, %q, false",
			l.Level, l.ModelText, l.UserText, l.Mirror, l.MirroredToUser, MirrorNone)
	}
}

// TestStopContinue_OnlyAStopFindingAtAStopContinues: the caller's setting
// changes one case and no other. A stop finding on any other event is a note,
// as without the setting; a finding with no continue form at a Stop is a
// flag, as without the setting (TestR2_StopNeverContinues). Break: read the
// setting alone.
func TestStopContinue_OnlyAStopFindingAtAStopContinues(t *testing.T) {
	ctx := routerContext(t)
	ctx.ContinueAtStop = true
	f := regressionNote(t, "go test", 5, "a", LevelStop)
	f.StopForm = StopFormStopContinue
	mirror, err := render.Mirror(f.Message.Text())
	if err != nil {
		t.Fatal(err)
	}
	out := Route(ctx, []Finding{f})
	if out.StopContinue != "" || out.Decision != nil || out.AdditionalContext != f.Message.Text() || out.SystemMessage != mirror {
		t.Errorf("a stop finding after a tool call printed %+v, want a note and its mirror", out)
	}
	l := lastLines(t, ctx, 1)[0]
	if l.Level != "nudge" {
		t.Errorf("after a tool call: level %q, want nudge", l.Level)
	}
	wantLine(t, l, LineStateDelivered, "", DeliveryDelivered)

	ctx = routerContext(t)
	ctx.Event = EventStop
	ctx.ContinueAtStop = true
	plain := regressionNote(t, "go test", 5, "b", LevelStop)
	out = Route(ctx, []Finding{plain})
	if out.StopContinue != "" || out.Decision != nil || out.AdditionalContext != "" || out.SystemMessage != render.AsidePrefix+plain.Message.Text() {
		t.Errorf("a finding with no continue form printed %+v at a Stop, want a flag", out)
	}
	l = lastLines(t, ctx, 1)[0]
	if l.Level != "flag" || l.Channel != ChannelStop {
		t.Errorf("at a Stop with no continue form: level %q, channel %q, want a flag on the Stop channel", l.Level, l.Channel)
	}
	wantLine(t, l, LineStateDelivered, "", DeliveryFlagOnly)
}

// TestStopContinue_TheLineHoldsTheRecordFormAsANotesDoes: a finding may carry
// a Record, the form its steer line holds in place of the printed text
// (PREFLIGHT1b). A continued Stop's line holds that form as a note's line
// does, the Record's text for the agent and the mirror of it, while the
// agent is sent the Message. Break: record a stop as a flag, so the line of a
// turn that was continued holds no text for the agent.
func TestStopContinue_TheLineHoldsTheRecordFormAsANotesDoes(t *testing.T) {
	openStop(t, "2.1.280")
	ctx := routerContext(t)
	ctx.Event = EventStop
	ctx.ContinueAtStop = true
	f := regressionNote(t, "go test", 5, "a", LevelStop)
	f.StopForm = StopFormStopContinue
	f.Record = regressionNote(t, "go vet", 5, "a", LevelStop).Message
	out := Route(ctx, []Finding{f})
	if out.StopContinue != f.Message.Text() {
		t.Errorf("StopContinue = %q, want the finding's text for the agent", out.StopContinue)
	}
	recMirror, err := render.Mirror(f.Record.Text())
	if err != nil {
		t.Fatal(err)
	}
	l := lastLines(t, ctx, 1)[0]
	if l.ModelText != f.Record.Text() || l.UserText != recMirror {
		t.Errorf("line texts %q / %q, want the record form %q and its mirror %q", l.ModelText, l.UserText, f.Record.Text(), recMirror)
	}
	wantLine(t, l, LineStateDelivered, "", DeliveryDelivered)
}

// TestStopContinue_AHeldPairsStopIsAFlag: a pair held at flag sends the agent
// nothing until its precision promotes it (heldAtFlag), and a continue is
// text for the agent. A held pair's stop at a Stop is a flag with no reason,
// as its note is, and the one pair a lab arm's override names keeps its level
// and continues. Break: hold a pair's notes only, so its stop continues a
// turn.
func TestStopContinue_AHeldPairsStopIsAFlag(t *testing.T) {
	openStop(t, "2.1.280")
	hold(t, regressionPair)
	f := regressionNote(t, "go test", 5, "a", LevelStop)
	f.StopForm = StopFormStopContinue

	ctx := routerContext(t)
	ctx.Event = EventStop
	ctx.ContinueAtStop = true
	out := Route(ctx, []Finding{f})
	if out.StopContinue != "" || out.Decision != nil || out.AdditionalContext != "" || out.SystemMessage != render.AsidePrefix+f.Message.Text() {
		t.Errorf("a held pair's stop printed %+v, want a flag", out)
	}
	l := lastLines(t, ctx, 1)[0]
	if l.Level != "flag" {
		t.Errorf("held: level %q, want flag", l.Level)
	}
	wantLine(t, l, LineStateDelivered, "", DeliveryFlagOnly)

	ctx = routerContext(t)
	ctx.Event = EventStop
	ctx.ContinueAtStop = true
	ctx.LevelOverride = regressionPair
	if out := Route(ctx, []Finding{f}); out.StopContinue != f.Message.Text() {
		t.Errorf("under the override StopContinue = %q, want the finding's text for the agent", out.StopContinue)
	}
}

// TestStopContinue_AStopWithNoTextForTheAgentIsAFlag: a turn is continued by
// text the agent is sent. A stop finding that proved nothing for the agent,
// an aside alone (TOKEN-BUDGET1), continues nothing: it routes as it does
// without the setting, byte for byte, its aside printed as a flag. Break:
// continue a turn on an empty text.
func TestStopContinue_AStopWithNoTextForTheAgentIsAFlag(t *testing.T) {
	f := asideOnlyNote(t)
	f.MaxLevel, f.StopForm = LevelStop, StopFormStopContinue
	atStop := func(c *Context) { c.Event = EventStop }
	wantOut, wantLog := routed(t, atStop, f)
	if want := render.AsidePrefix + f.Message.Aside(); wantOut != (Output{SystemMessage: want}) {
		t.Fatalf("premise: without the setting the Stop printed %+v, want the aside alone", wantOut)
	}
	out, log := routed(t, func(c *Context) { atStop(c); c.ContinueAtStop = true }, f)
	sameRoute(t, "with the setting", out, log, wantOut, wantLog)
}

// TestStopContinue_AFullNoteWindowHoldsTheContinue: a continue is charged as
// a note is. After three notes in one prompt's window the Stop's continue is
// held as the fourth note is (TestST7_FourthNoteIsSuppressedByTheWindow):
// nothing for the agent, nothing printed by the router, whose text would say
// the turn was continued, and the line says budget_window. The end-of-turn
// line is the caller's and is not the router's to print. Break: give a
// continue a slot outside the window.
func TestStopContinue_AFullNoteWindowHoldsTheContinue(t *testing.T) {
	openStop(t, "2.1.280")
	ctx := routerContext(t)
	for i, f := range []Finding{regressionNote(t, "go test", 5, "k0", LevelNudge), staleNote(t, "go test", 6), maskedNote(t, "k2", 7)} {
		if out := Route(ctx, []Finding{f}); out.AdditionalContext == "" {
			t.Fatalf("premise: note %d did not print", i+1)
		}
	}
	ctx.Event = EventStop
	ctx.ContinueAtStop = true
	f := regressionNote(t, "go test", 9, "k3", LevelStop)
	f.StopForm = StopFormStopContinue
	if out := Route(ctx, []Finding{f}); out != (Output{}) {
		t.Errorf("the Stop printed %+v with the window full, want nothing from the router", out)
	}
	l := lastLines(t, ctx, 1)[0]
	if l.Level != "stop" {
		t.Errorf("level %q, want stop", l.Level)
	}
	wantLine(t, l, LineStateSuppressed, SuppressedByBudgetWindow, DeliverySuppressedBudget)
}

// openStop overrides the compiled table's Stop row at floor for one test, so
// tests built around verifiedClient (2.1.280) can exercise a lower floor too.
func openStop(t *testing.T, floor string) {
	t.Helper()
	table := mirrorVerifiedOn()
	k := channelKey{event: string(EventStop)}
	was, had := table[k]
	table[k] = channelBasis{floor: floor}
	t.Cleanup(func() {
		if had {
			table[k] = was
		} else {
			delete(table, k)
		}
	})
}

// stopCompiledBelowNotice and stopBelowNotice are channelNotice's texts on Stop:
// for verifiedClient (2.1.280) below the compiled 2.1.354 Stop floor, and for
// a client below an overridden floor of 2.1.280.
const (
	stopCompiledBelowNotice = "rashomon: a note was built and not sent to the agent (Claude Code 2.1.280, Stop; " +
		"delivery verified from 2.1.354): this version is older. Shown once per session."
	stopBelowNotice = "rashomon: a note was built and not sent to the agent (Claude Code 2.1.279, Stop; " +
		"delivery verified from 2.1.280): this version is older. Shown once per session."
)

// TestStopContinue_TheStopChannelOpensAtTheProbedFloor: a continue is text for
// the agent, and its channel is gated by the compiled table's Stop floor
// (2.1.354, probed by P-TRU-1). At or above the compiled floor a continue is
// delivered out of the box; below it, a continue ships in shadow.
func TestStopContinue_TheStopChannelOpensAtTheProbedFloor(t *testing.T) {
	ctx := routerContext(t)
	ctx.Event = EventStop
	ctx.ContinueAtStop = true
	ctx.Client = Client{Version: "2.1.354", Source: VersionSourceEnv, MirrorInBand: true}
	f := regressionNote(t, "go test", 5, "a", LevelStop)
	f.StopForm = StopFormStopContinue
	out := Route(ctx, []Finding{f})
	if out.StopContinue != f.Message.Text() {
		t.Errorf("at the compiled floor 2.1.354 StopContinue = %q, want %q", out.StopContinue, f.Message.Text())
	}
	wantLine(t, lastLines(t, ctx, 1)[0], LineStateDelivered, "", DeliveryDelivered)

	older := routerContext(t)
	older.Event = EventStop
	older.ContinueAtStop = true
	if got := Route(older, []Finding{f}); got != (Output{SystemMessage: stopCompiledBelowNotice}) {
		t.Errorf("the Stop printed %+v below the compiled floor, want the channel notice alone", got)
	}
	l := lastLines(t, older, 1)[0]
	if l.Level != "stop" {
		t.Errorf("level %q, want stop", l.Level)
	}
	wantLine(t, l, LineStateSuppressed, SuppressedByUnverifiedChannel, DeliveryShadow)
}

// TestStopContinue_BelowTheStopFloorTheContinueIsShadow: once a probe has
// set the Stop row's floor, a client below it is sent nothing, as a note's
// is (TestTRU12b_UnverifiedChannelShipsTheNoteInShadow): the channel notice
// alone, and a line suppressed unverified_channel. Break: open the row for
// every version.
func TestStopContinue_BelowTheStopFloorTheContinueIsShadow(t *testing.T) {
	openStop(t, "2.1.280")
	ctx := routerContext(t)
	ctx.Event = EventStop
	ctx.ContinueAtStop = true
	ctx.Client = Client{Version: "2.1.279", Source: VersionSourceEnv, MirrorInBand: true}
	f := regressionNote(t, "go test", 5, "a", LevelStop)
	f.StopForm = StopFormStopContinue
	if out := Route(ctx, []Finding{f}); out != (Output{SystemMessage: stopBelowNotice}) {
		t.Errorf("the Stop printed %+v below the floor, want the channel notice alone", out)
	}
	l := lastLines(t, ctx, 1)[0]
	if l.Level != "stop" {
		t.Errorf("level %q, want stop", l.Level)
	}
	wantLine(t, l, LineStateSuppressed, SuppressedByUnverifiedChannel, DeliveryShadow)
}
