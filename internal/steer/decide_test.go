package steer

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// zeroFinding is an admitted finding with the zero Message, which Check
// admits: the ordering is the pattern's priority, and only
// regression-location has a template row (QA lens 3).
func zeroFinding(p PatternID, kind Kind, afterSeq int64, key string) Finding {
	prio, _ := pattern.Priority(p)
	return Finding{Pattern: p, Kind: kind, Priority: prio, MaxLevel: LevelNudge, StopForm: StopFormNone, AfterSeq: afterSeq, Key: key}
}

// TestST1_HighestPriorityWins: step 8's order (tech 4.2.4) on the pure rank
// function: priority descending, then the lower after_seq, then input order,
// a stable sort; step 8's "then steer id" is superseded, because ids are
// minted after the sort (card 2.2 R5).
func TestST1_HighestPriorityWins(t *testing.T) {
	in := []Finding{
		zeroFinding(pattern.RegressionLocation, "", 9, "r"),
		zeroFinding(pattern.SubtaskGate, "", 9, "s"),
		zeroFinding(pattern.ClaimVsRecord, "red", 9, "c"),
	}
	for _, f := range in {
		if err := f.Check(); err != nil {
			t.Fatalf("%s does not pass Check: %v", f.Pattern, err)
		}
	}
	got := rank(in)
	if got[0].Pattern != pattern.SubtaskGate || got[1].Pattern != pattern.ClaimVsRecord || got[2].Pattern != pattern.RegressionLocation {
		t.Errorf("rank = %s, %s, %s, want subtask-gate 90, claim-vs-record 85, regression-location 80", got[0].Pattern, got[1].Pattern, got[2].Pattern)
	}
	ties := rank([]Finding{
		zeroFinding(pattern.RegressionLocation, "", 7, "late"),
		zeroFinding(pattern.RegressionLocation, "", 3, "first-of-3"),
		zeroFinding(pattern.RegressionLocation, "", 3, "second-of-3"),
	})
	if ties[0].Key != "first-of-3" || ties[1].Key != "second-of-3" || ties[2].Key != "late" {
		t.Errorf("ties = %s, %s, %s, want the lower after_seq first, then input order", ties[0].Key, ties[1].Key, ties[2].Key)
	}
}

// TestST_NoteTextsRefuses tests the two text refusals directly (card 2.2
// R7, A8): neither is reachable through Route, because a Message comes only
// from render.New, which has validated it under 1,200 bytes, and its mirror
// is at most 1,229 bytes, under the 2,048-byte cap. A text over the cap is
// withheld (output_gate, G2); a text Validate refuses is render_refused.
func TestST_NoteTextsRefuses(t *testing.T) {
	ok := "rashomon record: gate 'go test' exited 1 on this run."
	model, user, refused := noteTexts(ok, "", false)
	if refused != nil || model != ok || user != render.MirrorPrefix+ok+render.MirrorSuffix {
		t.Errorf("noteTexts(valid) = %q, %q, %v", model, user, refused)
	}
	over := render.MessagePrefix + strings.Repeat("a", store.MaxSteerTextBytes)
	if _, _, refused := noteTexts(over, "", false); refused == nil || *refused != SuppressedByOutputGate {
		t.Errorf("an over-cap note is %v, want output_gate", refused)
	}
	if _, _, refused := noteTexts("rashomon record: you must run it.", "", false); refused == nil || *refused != SuppressedByRenderRefused {
		t.Errorf("a note Validate refuses is %v, want render_refused", refused)
	}
	briefing := render.MessagePrefix + "state of this session:\n- gate 'go test': last run exited 1."
	if _, user, refused := noteTexts(briefing, "", true); refused != nil || !strings.Contains(user, "\n") {
		t.Errorf("a briefing mirrors as %q, %v, want its lines kept", user, refused)
	}
	if _, _, refused := noteTexts(briefing, "", false); refused == nil || *refused != SuppressedByRenderRefused {
		t.Errorf("a multi-line text outside a briefing is %v, want render_refused", refused)
	}
	if user, refused := flagText(ok, "", nil); refused != nil || user != render.AsidePrefix+ok {
		t.Errorf("flagText(valid) = %q, %v, want the text under the not-sent header: a flag never says the agent was told", user, refused)
	}
	if _, refused := flagText(over, "", nil); refused == nil || *refused != SuppressedByOutputGate {
		t.Errorf("an over-cap flag is %v, want output_gate", refused)
	}
}

// clampClauses is each clamp's clause, the words that follow a flag's header
// when a clamp made the flag, as the consent screen's reader sees them. Each
// ends with a period and one space, so the note's own words follow it.
var clampClauses = []struct {
	by     SuppressedBy
	clause string
}{
	{SuppressedByConfigUnreadable, "config.json did not read, so notes are off. "},
	{SuppressedBySteerOff, "notes to the agent are off. "},
	{SuppressedByConsentMissing, "notes were not agreed to on this build's consent screen. "},
	{SuppressedByBudgetPrompt, "this event came with no prompt id. "},
	{SuppressedByStopHookActive, "a stop hook is already continuing this turn. "},
}

// TestST_AFlagLineSaysItWasNotSent (A5): every line of a flag that the person
// sees opens with the not-sent header, the note's text line as well as its
// aside, so no line the agent did not get can pass for one it did. A flag a
// clamp made says why right after the header. Break: print the text line
// bare, as flagText did, and a person reads a flag as a note the agent got.
func TestST_AFlagLineSaysItWasNotSent(t *testing.T) {
	const text, aside = "rashomon record: gate 'go test' exited 1 on this run.", "unknown: no spec found"
	h := render.AsidePrefix
	steerOff := SuppressedBySteerOff
	notAClamp := SuppressedByBudgetWindow
	const off = "notes to the agent are off. "
	for _, c := range []struct {
		name, text, aside string
		by                *SuppressedBy
		want              string
	}{
		{"text only", text, "", nil, h + text},
		{"text and aside", text, aside, nil, h + text + "\n" + h + aside},
		{"aside only", "", aside, nil, h + aside},
		{"clamped, text only", text, "", &steerOff, h + off + text},
		{"clamped, text and aside", text, aside, &steerOff, h + off + text + "\n" + h + aside},
		{"clamped, aside only", "", aside, &steerOff, h + off + aside},
		{"nothing to print", "", "", &steerOff, ""},
		{"a reason that is no clamp prints the header alone", text, "", &notAClamp, h + text},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, refused := flagText(c.text, c.aside, c.by)
			if refused != nil || got != c.want {
				t.Errorf("flagText = %q, %v\nwant %q", got, refused, c.want)
			}
		})
	}
}

// TestST_EachClampNamesItsReasonAfterTheHeader (A5): the five clamps that make
// a note a flag each get their own clause, and the clause comes between the
// header and the note's first word.
func TestST_EachClampNamesItsReasonAfterTheHeader(t *testing.T) {
	const text = "rashomon record: gate 'go test' exited 1 on this run."
	for _, c := range clampClauses {
		by := c.by
		got, refused := flagText(text, "", &by)
		if want := render.AsidePrefix + c.clause + text; refused != nil || got != want {
			t.Errorf("%s: flagText = %q, %v, want %q", c.by, got, refused, want)
		}
	}
}

// TestST_AClampedFlagAtItsLargestStaysUnderTheLogCap (A5): the header and a
// clause add to a flag that was already at the cap's edge, and the line is
// withheld (output_gate) over 2,048 bytes, so each clause at each largest
// shape a flag takes must print. The shapes: a note's text at the rendered
// cap of 1,200 with an aside of 400, the briefing's text at 1,600, and an
// aside alone at 1,600.
func TestST_AClampedFlagAtItsLargestStaysUnderTheLogCap(t *testing.T) {
	for _, s := range []struct{ name, text, aside string }{
		{"text 1200 and aside 400", strings.Repeat("t", 1200), strings.Repeat("a", 400)},
		{"briefing text 1600", strings.Repeat("t", 1600), ""},
		{"aside only 1600", "", strings.Repeat("a", 1600)},
	} {
		for _, c := range clampClauses {
			by := c.by
			user, refused := flagText(s.text, s.aside, &by)
			if refused != nil || len(user) > store.MaxSteerTextBytes || user == "" {
				t.Errorf("%s under %s: %d bytes, refused %v, want a line of at most %d", s.name, c.by, len(user), refused, store.MaxSteerTextBytes)
			}
		}
	}
}

// TestST_AClauseIsShortAscii (A5): the cap's room for a clause is what is left
// after the largest flag, 373 bytes; a clause is held to 100 and to ASCII so a
// later edit cannot take the room, and any reason that is no clamp has none.
func TestST_AClauseIsShortAscii(t *testing.T) {
	for _, c := range clampClauses {
		by := c.by
		got := clampClause(&by)
		if got != c.clause || len(got) > 100 || !strings.HasSuffix(got, ". ") {
			t.Errorf("clampClause(%s) = %q, want %q, at most 100 bytes, ending a period and a space", c.by, got, c.clause)
		}
		for i := 0; i < len(got); i++ {
			if got[i] >= 0x80 {
				t.Errorf("clampClause(%s) holds a non-ASCII byte at %d", c.by, i)
				break
			}
		}
	}
	other := SuppressedByBudgetWindow
	if got := clampClause(&other); got != "" {
		t.Errorf("clampClause(%s) = %q, want none: it is no clamp", other, got)
	}
	if got := clampClause(nil); got != "" {
		t.Errorf("clampClause(nil) = %q, want none", got)
	}
}

// TestST_ChannelOfEveryEvent: the line's channel per event; PostToolUseFailure
// has no channel of its own, post serving it beside PostToolUse (tech 4.2.1).
func TestST_ChannelOfEveryEvent(t *testing.T) {
	want := map[Event]Channel{
		EventPreToolUse: ChannelPreToolUse, EventPostToolUse: ChannelPostToolUse,
		EventPostToolUseFailure: ChannelPostToolUse, EventPostToolBatch: ChannelPostToolBatch,
		EventUserPromptSubmit: ChannelUserPromptSubmit, EventSessionStart: ChannelSessionStart,
		EventSubagentStart: ChannelSubagentStart, EventStop: ChannelStop, EventPostModelSwitch: ChannelPostModelSwitch,
	}
	for _, e := range AllEvents() {
		if got := channelOf(e); got != want[e] {
			t.Errorf("channelOf(%s) = %q, want %q", e, got, want[e])
		}
	}
	if got := channelOf("NotAnEvent"); got != "" {
		t.Errorf("channelOf(unknown) = %q, want none", got)
	}
}

// TestST_NewIDIs32Hex: the default id is 32 hex characters, the
// invocation id's form, and two ids differ.
func TestST_NewIDIs32Hex(t *testing.T) {
	a, b := newID(), newID()
	if len(a) != 32 || strings.Trim(a, "0123456789abcdef") != "" || a == b {
		t.Errorf("newID() = %q, %q", a, b)
	}
}
