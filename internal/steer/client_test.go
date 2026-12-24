package steer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// verifiedClient is the client P-TRU-1 passed on (PRD PF-ST4): Claude Code
// 2.1.280, read from its own environment, its in-band mirror verified on
// this surface, on the main agent.
var verifiedClient = Client{Version: "2.1.280", Source: VersionSourceEnv, MirrorInBand: true}

// startSources is every source a SessionStart call carries.
var startSources = []string{"startup", "resume", "clear", "compact"}

// tableVerifying gives every event the floor v, SessionStart under each source
// and under none, so marshalFor reaches each row's printing path while the
// compiled table keeps most rows closed.
func tableVerifying(v string) map[channelKey]channelBasis {
	table := make(map[channelKey]channelBasis, len(AllEvents())+len(startSources))
	for _, ev := range AllEvents() {
		table[channelKey{event: string(ev)}] = channelBasis{floor: v}
	}
	for _, src := range startSources {
		table[channelKey{event: string(EventSessionStart), source: src}] = channelBasis{floor: v}
	}
	return table
}

// probedFloors is the compiled table written out here, not read from
// mirrorVerifiedOn, so the two are checked against each other: the floors
// live P-TRU-1 runs set (PostToolUse 2026-10-23 on 2.1.280, PostToolUseFailure
// 2026-10-30 on 2.1.304, SessionStart at compact 2026-11-02 on 2.1.280 and
// 2.1.316), PreToolUse's, which no run set and the owner opened at
// PostToolUse's, and no exclusion. A canary run that sets a floor or excludes
// a version changes both.
var probedFloors = map[channelKey]channelBasis{
	{event: string(EventPostToolUse)}:                     {floor: "2.1.280"},
	{event: string(EventPostToolUseFailure)}:              {floor: "2.1.304"},
	{event: string(EventSessionStart), source: "compact"}: {floor: "2.1.280"},
	{event: string(EventStop)}:                            {floor: "2.1.354"},
	{event: string(EventPreToolUse)}:                      {floor: "2.1.280"},
}

// openFor is whether probedFloors verifies c on ev, written without
// compareVersions or keyOf so the test does not share the code it checks:
// SessionStart's row is the source c carries, every other event's has none;
// the floor and exclusions here are all 2.1.x, so a 2.1.x client compares on
// its last component, and the other clients the tests use are listed by hand.
func openFor(ev Event, c Client) bool {
	k := channelKey{event: string(ev)}
	if ev == EventSessionStart {
		k.source = c.StartSource
	}
	b, probed := probedFloors[k]
	if !probed || !c.MirrorInBand || c.Subagent {
		return false
	}
	switch c.Version {
	case "2.2.0", "3.0", "2.1.2800", "2.1.0280":
		return true
	case "", "2.0.999", "2.1.x", "3":
		return false
	}
	last, ok := strings.CutPrefix(c.Version, "2.1.")
	n, err := strconv.Atoi(last)
	floor, _ := strconv.Atoi(strings.TrimPrefix(b.floor, "2.1."))
	return ok && err == nil && n >= floor && !slices.Contains(b.excluded, c.Version)
}

// assertPrinted checks that b is o rendered for event: each model-visible
// field under its own key, a Stop's continue under additionalContext, and no
// hookSpecificOutput when o carries none.
func assertPrinted(t *testing.T, event string, o Output, b []byte) {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("%s: %s is not a JSON object: %v", event, b, err)
	}
	if o.SystemMessage != "" && got["systemMessage"] != o.SystemMessage {
		t.Errorf("%s: systemMessage = %v, want %q", event, got["systemMessage"], o.SystemMessage)
	}
	hso, has := got["hookSpecificOutput"].(map[string]any)
	if o.AdditionalContext == "" && o.Decision == nil && o.StopContinue == "" {
		if _, present := got["hookSpecificOutput"]; present {
			t.Errorf("%s: hookSpecificOutput present with nothing hook-specific to say: %s", event, b)
		}
		return
	}
	if !has {
		t.Fatalf("%s: no hookSpecificOutput in %s", event, b)
	}
	if o.AdditionalContext != "" && hso["additionalContext"] != o.AdditionalContext {
		t.Errorf("%s: additionalContext = %v, want %q", event, hso["additionalContext"], o.AdditionalContext)
	}
	if o.StopContinue != "" && hso["additionalContext"] != o.StopContinue {
		t.Errorf("%s: additionalContext = %v, want the continue %q", event, hso["additionalContext"], o.StopContinue)
	}
	if o.Decision != nil && (hso["permissionDecision"] != "deny" || hso["permissionDecisionReason"] != o.Decision.Reason) {
		t.Errorf("%s: permissionDecision %v, reason %v; want deny, %q", event, hso["permissionDecision"],
			hso["permissionDecisionReason"], o.Decision.Reason)
	}
}

// TestST4_PostToolUseContextAllowedOnlyWhenTheChannelIsVerified: a
// model-visible field prints only where the client's version is at or above
// the floor a live probe set for the event, compared by component, and is
// not excluded, with the mirror verified and on the main agent (tech spec
// :2019, G3); everywhere else, a malformed version included, it is refused
// whole with ErrUnverifiedChannel, and the exempt row and a systemMessage
// alone are never gated.
func TestST4_PostToolUseContextAllowedOnlyWhenTheChannelIsVerified(t *testing.T) {
	with := func(f func(*Client)) Client {
		c := verifiedClient
		f(&c)
		return c
	}
	version := func(v string) Client { return with(func(c *Client) { c.Version = v }) }
	ctx := Output{SystemMessage: `※ rashomon told the agent: "run the gate"`, AdditionalContext: "run the gate"}
	decision := Output{Decision: &PreDecision{Reason: "denied: frozen path"}}
	cont := Output{SystemMessage: `※ rashomon told the agent: "run the gate"`, StopContinue: "run the gate"}
	for _, tc := range []struct {
		name  string
		event Event
		c     Client
		table map[channelKey]channelBasis // nil: the compiled table, through MarshalFor
		o     Output
		want  error // nil: printed
	}{
		{"PostToolUse on the floor", EventPostToolUse, verifiedClient, nil, ctx, nil},
		{"a newer patch", EventPostToolUse, version("2.1.281"), nil, ctx, nil},
		{"the version ran, 2.1.314", EventPostToolUse, version("2.1.314"), nil, ctx, nil},
		{"a newer minor", EventPostToolUse, version("2.2.0"), nil, ctx, nil},
		{"a newer major, two components", EventPostToolUse, version("3.0"), nil, ctx, nil},
		{"the floor with a leading zero", EventPostToolUse, version("2.1.0280"), nil, ctx, nil},
		{"the floor with a fourth component", EventPostToolUse, version("2.1.280.0"), nil, ctx, nil},
		{"the floor as a prefix, numerically above it", EventPostToolUse, version("2.1.2800"), nil, ctx, nil},
		{"one below the floor", EventPostToolUse, version("2.1.279"), nil, ctx, ErrUnverifiedChannel},
		{"a prefix of the floor, numerically below it", EventPostToolUse, version("2.1.28"), nil, ctx, ErrUnverifiedChannel},
		{"an older minor with a larger patch", EventPostToolUse, version("2.0.999"), nil, ctx, ErrUnverifiedChannel},
		{"a malformed version", EventPostToolUse, version("2.1.x"), nil, ctx, ErrUnverifiedChannel},
		{"one component, above the floor if it were compared", EventPostToolUse, version("3"), nil, ctx, ErrUnverifiedChannel},
		{"a version with a suffix", EventPostToolUse, version("2.1.300-beta"), nil, ctx, ErrUnverifiedChannel},
		{"an empty version with the mirror verified", EventPostToolUse, version(""), nil, ctx, ErrUnverifiedChannel},
		{"an excluded version", EventPostToolUse, verifiedClient, map[channelKey]channelBasis{{event: string(EventPostToolUse)}: {floor: "2.1.280", excluded: []string{"2.1.280"}}}, ctx, ErrUnverifiedChannel},
		{"a subagent's call", EventPostToolUse, with(func(c *Client) { c.Subagent = true }), nil, ctx, ErrUnverifiedChannel},
		{"the mirror unverified on this surface", EventPostToolUse, with(func(c *Client) { c.MirrorInBand = false }), nil, ctx, ErrUnverifiedChannel},
		{"the zero Client", EventPostToolUse, Client{}, nil, ctx, ErrUnverifiedChannel},
		{"PostToolUseFailure below its floor", EventPostToolUseFailure, verifiedClient, nil, ctx, ErrUnverifiedChannel},
		{"PostToolUseFailure on its floor", EventPostToolUseFailure, version("2.1.304"), nil, ctx, nil},
		{"PostToolUseFailure above its floor", EventPostToolUseFailure, version("2.1.314"), nil, ctx, nil},
		{"SessionStart, never probed", EventSessionStart, verifiedClient, nil, ctx, ErrUnverifiedChannel},
		{"SessionStart on a far newer version", EventSessionStart, version("99.0.0"), nil, ctx, ErrUnverifiedChannel},
		{"UserPromptSubmit is exempt", EventUserPromptSubmit, Client{}, nil, ctx, nil},
		{"Stop takes no AdditionalContext", EventStop, verifiedClient, nil, ctx, ErrAdditionalContextWrongEvent},
		{"a Stop's continue, never probed", EventStop, verifiedClient, nil, cont, ErrUnverifiedChannel},
		{"a Stop's continue where the table lists the version", EventStop, verifiedClient, tableVerifying("2.1.280"), cont, nil},
		{"a Stop's continue below the table's floor", EventStop, version("2.1.279"), tableVerifying("2.1.280"), cont, ErrUnverifiedChannel},
		{"a systemMessage alone is never gated", EventPostToolUse, Client{}, nil, Output{SystemMessage: "just a note"}, nil},
		{"a PreToolUse decision under the zero Client", EventPreToolUse, Client{}, nil, decision, ErrUnverifiedChannel},
		{"a PreToolUse decision on the floor", EventPreToolUse, verifiedClient, nil, decision, nil},
		{"a PreToolUse note on the floor", EventPreToolUse, verifiedClient, nil, ctx, nil},
		{"a PreToolUse note below the floor", EventPreToolUse, version("2.1.279"), nil, ctx, ErrUnverifiedChannel},
		{"a PreToolUse note under the zero Client", EventPreToolUse, Client{}, nil, ctx, ErrUnverifiedChannel},
		{"a PreToolUse systemMessage alone", EventPreToolUse, verifiedClient, nil, Output{SystemMessage: "just a note"}, ErrDecisionRequired},
		{"a PreToolUse decision where the table lists the version", EventPreToolUse, verifiedClient, tableVerifying("2.1.280"), decision, nil},
		{"a table without the row reads gated", EventPostToolUse, verifiedClient, map[channelKey]channelBasis{}, ctx, ErrUnverifiedChannel},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := string(tc.event)
			var b []byte
			var err error
			if tc.table == nil {
				b, err = tc.o.MarshalFor(e, tc.c)
			} else {
				b, err = tc.o.marshalFor(e, tc.c, tc.table)
			}
			if tc.want != nil {
				if !errors.Is(err, tc.want) || b != nil {
					t.Fatalf("%s %+v = (%s, %v), want (nil, %v)", e, tc.c, b, err, tc.want)
				}
				return
			}
			if err != nil {
				t.Fatalf("%s %+v: %v, want it printed", e, tc.c, err)
			}
			assertPrinted(t, e, tc.o, b)
		})
	}
}

// TestTRU12_UnknownClientVersionShipsInShadow: the zero Client, which is
// what an unreadable version gives, opens no gated row; across clients,
// ContextAllowed is true, and MarshalFor prints a model-visible field, only
// on the rows probedFloors gives a floor (SessionStart's by the source the
// call carries), for a version at or above it,
// with the mirror verified and no subagent, and the predicate and the
// marshal never disagree.
func TestTRU12_UnknownClientVersionShipsInShadow(t *testing.T) {
	for _, ev := range AllEvents() {
		if got, want := ContextAllowed(string(ev), Client{}), ev == EventUserPromptSubmit; got != want {
			t.Errorf("ContextAllowed(%s, zero Client) = %v, want %v", ev, got, want)
		}
	}
	if ContextAllowed("NotARealEvent", verifiedClient) {
		t.Errorf("ContextAllowed on an unknown event = true")
	}
	clients := []Client{
		{},
		verifiedClient,
		{Version: "2.1.280", Source: VersionSourceEnv},
		{Version: "2.1.280", Source: VersionSourceEnv, MirrorInBand: true, Subagent: true},
		{Version: "2.1.281", Source: VersionSourceEnv, MirrorInBand: true},
		{Version: "2.1.314", Source: VersionSourceEnv, MirrorInBand: true},
		{Version: "2.1.257", Source: VersionSourceEnv, MirrorInBand: true},
		{Version: "2.1.279", Source: VersionSourceEnv, MirrorInBand: true},
		{Version: "2.2.0", Source: VersionSourceEnv, MirrorInBand: true},
		{Version: "2.0.999", Source: VersionSourceEnv, MirrorInBand: true},
		{Version: "2.1.x", Source: VersionSourceEnv, MirrorInBand: true},
		{Version: "3", Source: VersionSourceEnv, MirrorInBand: true},
		{Version: "2.1.280", Source: VersionSourceEnv, MirrorInBand: true, StartSource: "compact"},
		{Version: "2.1.316", Source: VersionSourceEnv, MirrorInBand: true, StartSource: "compact"},
		{Version: "2.1.279", Source: VersionSourceEnv, MirrorInBand: true, StartSource: "compact"},
		{Version: "2.1.316", Source: VersionSourceEnv, MirrorInBand: true, StartSource: "resume"},
		{Version: "2.1.316", Source: VersionSourceEnv, MirrorInBand: true, StartSource: "startup"},
		{Version: "2.1.316", Source: VersionSourceEnv, MirrorInBand: true, StartSource: "clear"},
		{Version: "2.1.316", Source: VersionSourceEnv, MirrorInBand: true, Subagent: true, StartSource: "compact"},
	}
	ctx := Output{AdditionalContext: "ctx"}
	decision := Output{Decision: &PreDecision{Reason: "r"}}
	for _, ev := range AllEvents() {
		row := wantStdout[ev]
		e := string(ev)
		for _, c := range clients {
			open := ev == EventUserPromptSubmit || openFor(ev, c)
			if got := ContextAllowed(e, c); got != (row.context && open) {
				t.Errorf("ContextAllowed(%s, %+v) = %v, want %v", e, c, got, row.context && open)
			}
			for _, o := range []Output{ctx, decision} {
				if o.Decision != nil && !row.decision || o.AdditionalContext != "" && !row.context {
					continue
				}
				b, err := o.MarshalFor(e, c)
				switch {
				case open && err != nil:
					t.Errorf("%s %+v %+v: %v, want it printed", e, c, o, err)
				case !open && (!errors.Is(err, ErrUnverifiedChannel) || b != nil):
					t.Errorf("%s %+v %+v = (%s, %v), want ErrUnverifiedChannel", e, c, o, b, err)
				}
			}
		}
	}
}

// TestST4b_MarshalIsMarshalForWithTheZeroClient: Marshal is the gate under
// the zero Client, byte for byte and error for error, so no caller of
// Marshal reaches a gated row.
func TestST4b_MarshalIsMarshalForWithTheZeroClient(t *testing.T) {
	outputs := []Output{
		{},
		{SystemMessage: "sys"},
		{AdditionalContext: "ctx"},
		{SystemMessage: "sys", AdditionalContext: "ctx"},
		{Decision: &PreDecision{Reason: "r"}},
		{SystemMessage: "mirror", Decision: &PreDecision{Ask: true, Reason: "r"}},
		{StopContinue: "c"},
		{AdditionalContext: "rashomon record: \xff"},
	}
	for _, ev := range AllEvents() {
		e := string(ev)
		for _, o := range outputs {
			b1, err1 := o.Marshal(e)
			b2, err2 := o.MarshalFor(e, Client{})
			if !bytes.Equal(b1, b2) || fmt.Sprint(err1) != fmt.Sprint(err2) {
				t.Errorf("%s %+v: Marshal = (%s, %v), MarshalFor(zero) = (%s, %v)", e, o, b1, err1, b2, err2)
			}
		}
	}
}

// TestST4c_ClientVersionReadsOnlyTheHarnessForm: the version is read from
// the form Claude Code gives its hooks (AI_AGENT=claude-code_<version with
// dashes>_harness, read from the 2.1.280 binary and measured on a
// SessionStart hook); every other value is unknown, which is shadow.
func TestST4c_ClientVersionReadsOnlyTheHarnessForm(t *testing.T) {
	for _, tc := range []struct{ in, version, source string }{
		{"claude-code_2-1-280_harness", "2.1.280", VersionSourceEnv},
		{"claude-code_2-1_harness", "2.1", VersionSourceEnv},
		{"claude-code_1-2-3-4_harness", "1.2.3.4", VersionSourceEnv},
		{"claude-code_2-1-28000000_harness", "2.1.28000000", VersionSourceEnv}, // 32 bytes exactly
		{"", "", VersionSourceUnknown},
		{"claude-code_2-1-280_agent", "", VersionSourceUnknown},
		{"claude-code/2.1.280", "", VersionSourceUnknown},
		{"cursor_1-2-3_harness", "", VersionSourceUnknown},
		{"claude-code_2_harness", "", VersionSourceUnknown},
		{"claude-code_1-2-3-4-5_harness", "", VersionSourceUnknown},
		{"claude-code_2-1-28a_harness", "", VersionSourceUnknown},
		{"claude-code_2-1-280000000_harness", "", VersionSourceUnknown}, // 33 bytes
		{"claude-code_2--1_harness", "", VersionSourceUnknown},
		{"claude-code_2-1-_harness", "", VersionSourceUnknown},
		{"claude-code_-2-1_harness", "", VersionSourceUnknown},
		{"claude-code_2-1-280_harness ", "", VersionSourceUnknown},
	} {
		v, s := ClientVersion(tc.in)
		if v != tc.version || s != tc.source {
			t.Errorf("ClientVersion(%q) = (%q, %q), want (%q, %q)", tc.in, v, s, tc.version, tc.source)
		}
	}
	if n := len("claude-code_2-1-28000000_harness"); n != 32 {
		t.Fatalf("the boundary fixture is %d bytes, not 32", n)
	}
}

// TestVG1a_VersionsCompareByComponent: compareVersions orders dotted versions
// component by component, as numbers: 2.1.314 is above 2.1.280, 2.1.2800
// above 2.1.280 although it starts with it, 2.1.28 below it, a leading zero
// changes nothing, and a missing component reads as 0. Components longer
// than any integer type compare without overflow. The order is
// antisymmetric on every pair.
func TestVG1a_VersionsCompareByComponent(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"2.1.280", "2.1.280", 0},
		{"2.1.314", "2.1.280", 1},
		{"2.1.281", "2.1.280", 1},
		{"2.1.279", "2.1.280", -1},
		{"2.1.2800", "2.1.280", 1},
		{"2.1.28", "2.1.280", -1},
		{"2.2.0", "2.1.999", 1},
		{"2.0.999", "2.1.0", -1},
		{"3.0", "2.1.280", 1},
		{"10.0.0", "9.99.99", 1},
		{"2.1.0280", "2.1.280", 0},
		{"02.01.280", "2.1.280", 0},
		{"2.1", "2.1.0", 0},
		{"2.1.280.0", "2.1.280", 0},
		{"2.1.280.1", "2.1.280", 1},
		{"2.1", "2.1.1", -1},
		{"0.0", "0.0.0.0", 0},
		{"2.1.99999999999999999999", "2.1.99999999999999999998", 1},
		{"2.1.000000000000000000001", "2.1.1", 0},
	} {
		if got := compareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
		if got := compareVersions(tc.b, tc.a); got != -tc.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", tc.b, tc.a, got, -tc.want)
		}
	}
	if n := testing.AllocsPerRun(100, func() { compareVersions("2.1.0314", "2.1.280") }); n != 0 {
		t.Errorf("compareVersions allocates %v times per call, want 0", n)
	}
}

// TestVG1b_FloorAndExclusionPerEvent: each event reads its own row. Under a
// table that gives PostToolUse the floor 2.1.280 with 2.1.300 excluded and
// SessionStart the floor 2.1.300, a version is verified on an event only at
// or above that event's floor and only when it equals none of that event's
// exclusions, by component; an event the table does not name is closed. Each
// refusal names its reason (shutBy), the reason the notice prints.
func TestVG1b_FloorAndExclusionPerEvent(t *testing.T) {
	table := map[channelKey]channelBasis{
		{event: string(EventPostToolUse)}:                     {floor: "2.1.280", excluded: []string{"2.1.300"}},
		{event: string(EventSessionStart), source: "compact"}: {floor: "2.1.300"},
	}
	at := func(v string) Client { return Client{Version: v, Source: VersionSourceEnv, MirrorInBand: true} }
	from := func(src string, c Client) Client { c.StartSource = src; return c }
	for _, tc := range []struct {
		event Event
		c     Client
		want  shutReason
	}{
		{EventPostToolUse, at("2.1.280"), channelOpen},
		{EventPostToolUse, at("2.1.299"), channelOpen},
		{EventPostToolUse, at("2.1.300"), shutExcluded},
		{EventPostToolUse, at("2.1.0300"), shutExcluded},
		{EventPostToolUse, at("2.1.300.0"), shutExcluded},
		{EventPostToolUse, at("2.1.301"), channelOpen},
		{EventPostToolUse, at("2.1.279"), shutBelowFloor},
		{EventSessionStart, from("compact", at("2.1.299")), shutBelowFloor},
		{EventSessionStart, from("compact", at("2.1.300")), channelOpen},
		{EventSessionStart, at("2.1.300"), shutEventClosed},
		{EventSessionStart, from("resume", at("2.1.300")), shutEventClosed},
		{EventPostToolUse, from("resume", at("2.1.301")), channelOpen},
		{EventPostToolUseFailure, at("2.1.300"), shutEventClosed},
		{EventPostToolUse, at(""), shutUnknownVersion},
		{EventPostToolUse, at("2.1.x"), shutUnknownVersion},
		{EventPostToolUse, at("9"), shutUnknownVersion},
		{EventPostToolUse, Client{Version: "2.1.301"}, shutNoMirror},
		{EventPostToolUse, Client{Version: "2.1.301", MirrorInBand: true, Subagent: true}, shutSubagent},
		{EventUserPromptSubmit, Client{}, channelOpen},
	} {
		e := string(tc.event)
		keys := outputKeys()[e]
		if got := shutBy(keys, e, tc.c, table); got != tc.want {
			t.Errorf("shutBy(%s, %+v) = %d, want %d", e, tc.c, got, tc.want)
		}
		if got, want := allowed(e, tc.c, table), tc.want == channelOpen; got != want {
			t.Errorf("allowed(%s, %+v) = %v, want %v", e, tc.c, got, want)
		}
	}
}

// TestVG1c_TheCompiledTableIsTheProbedOne: mirrorVerifiedOn is probedFloors
// exactly on every gated row, so a floor or an exclusion moves only with this
// file; SessionStart with no source or at startup, resume, clear or a source
// never probed, SubagentStart and PostToolBatch stay closed with
// no exclusion, on any version; every floor and exclusion is a version
// ClientVersion could return, and every exclusion is at or above its floor,
// since one below it excludes nothing.
func TestVG1c_TheCompiledTableIsTheProbedOne(t *testing.T) {
	table := mirrorVerifiedOn()
	rows := map[channelKey]bool{}
	for k := range table {
		rows[k] = true
	}
	for k := range probedFloors {
		rows[k] = true
	}
	for _, ev := range AllEvents() {
		rows[channelKey{event: string(ev)}] = true
	}
	for _, src := range startSources {
		rows[channelKey{event: string(EventSessionStart), source: src}] = true
	}
	for k := range rows {
		keys := outputKeys()[k.event]
		if keys.exempt || !keys.context && !keys.decision && !keys.stopContinue {
			continue
		}
		got, want := table[k], probedFloors[k]
		if got.floor != want.floor || !reflect.DeepEqual(slices.Clip(got.excluded), slices.Clip(want.excluded)) && len(got.excluded)+len(want.excluded) > 0 {
			t.Errorf("%+v: compiled %+v, probed %+v", k, got, want)
		}
	}
	for _, k := range []channelKey{
		{event: string(EventSessionStart)},
		{event: string(EventSessionStart), source: "startup"},
		{event: string(EventSessionStart), source: "resume"},
		{event: string(EventSessionStart), source: "clear"},
		{event: string(EventSessionStart), source: "fork"},
		{event: string(EventSubagentStart)},
		{event: string(EventPostToolBatch)},
	} {
		if b := table[k]; b.floor != "" || len(b.excluded) != 0 {
			t.Errorf("%+v: %+v, want closed with no exclusion", k, b)
		}
		c := Client{Version: "99.99.99", Source: VersionSourceEnv, MirrorInBand: true, StartSource: k.source}
		if shutBy(outputKeys()[k.event], k.event, c, table) != shutEventClosed {
			t.Errorf("%+v opens on 99.99.99", k)
		}
	}
	for k, b := range table {
		if b.floor == "" && len(b.excluded) > 0 {
			t.Errorf("%+v: exclusions %v on a closed row", k, b.excluded)
		}
		if b.floor != "" && !digitRuns(b.floor, '.') {
			t.Errorf("%+v: floor %q is not a dotted version", k, b.floor)
		}
		for _, x := range b.excluded {
			if !digitRuns(x, '.') {
				t.Errorf("%+v: exclusion %q is malformed", k, x)
			}
		}
		if r := b.refusal(); r != "" {
			t.Errorf("%+v: %s", k, r)
		}
	}
}

// TestVG1o_AnExclusionBelowItsFloorIsRefused: a row whose exclusion sits
// below its floor, or that excludes on no floor, is refused by name; an
// exclusion at or above the floor stands; and the compiled table has no
// refused row.
func TestVG1o_AnExclusionBelowItsFloorIsRefused(t *testing.T) {
	for _, tc := range []struct {
		name    string
		b       channelBasis
		refused bool
	}{
		{"no exclusion", channelBasis{floor: "2.1.280"}, false},
		{"closed row", channelBasis{}, false},
		{"at the floor", channelBasis{floor: "2.1.280", excluded: []string{"2.1.280"}}, false},
		{"above the floor", channelBasis{floor: "2.1.280", excluded: []string{"2.1.300"}}, false},
		{"one below the floor", channelBasis{floor: "2.1.280", excluded: []string{"2.1.279"}}, true},
		{"below by component", channelBasis{floor: "2.1.280", excluded: []string{"2.0.999"}}, true},
		{"second entry below", channelBasis{floor: "2.1.280", excluded: []string{"2.1.300", "2.1.100"}}, true},
		{"on a closed row", channelBasis{excluded: []string{"2.1.300"}}, true},
	} {
		if got := tc.b.refusal() != ""; got != tc.refused {
			t.Errorf("%s: refusal %q, refused = %v, want %v", tc.name, tc.b.refusal(), got, tc.refused)
		}
	}
	for ev, b := range mirrorVerifiedOn() {
		if r := b.refusal(); r != "" {
			t.Errorf("%s: %s", ev, r)
		}
	}
}

// TestVG1q_ARefusedRowReadsAsClosed: a row refusal names comes out of the
// compile step closed, so it verifies on no version; a sound row is kept.
func TestVG1q_ARefusedRowReadsAsClosed(t *testing.T) {
	e := string(EventPostToolUse)
	start := channelKey{event: string(EventSessionStart), source: "compact"}
	table := map[channelKey]channelBasis{
		{event: e}: {floor: "2.1.280", excluded: []string{"2.1.100"}},
		start:      {floor: "2.1.280", excluded: []string{"2.1.290"}},
	}
	closeRefused(table)
	c := Client{Version: "99.0.0", Source: VersionSourceEnv, MirrorInBand: true}
	if got := shutBy(outputKeys()[e], e, c, table); got != shutEventClosed {
		t.Errorf("refused row: shutBy = %d, want shutEventClosed", got)
	}
	if b := table[start]; b.floor != "2.1.280" || len(b.excluded) != 1 {
		t.Errorf("sound row changed: %+v", b)
	}
}

// TestVG1p_AnExcludedVersionAtTheFloorSaysExcluded pins shutBy's order: a
// version that is both at the floor and excluded fails the delivery check
// (shutExcluded); it is not "older" (shutBelowFloor).
func TestVG1p_AnExcludedVersionAtTheFloorSaysExcluded(t *testing.T) {
	table := map[channelKey]channelBasis{
		{event: string(EventPostToolUse)}: {floor: "2.1.280", excluded: []string{"2.1.280"}},
	}
	e := string(EventPostToolUse)
	at := func(v string) Client { return Client{Version: v, Source: VersionSourceEnv, MirrorInBand: true} }
	for _, tc := range []struct {
		v    string
		want shutReason
	}{
		{"2.1.280", shutExcluded},
		{"2.1.0280", shutExcluded},
		{"2.1.279", shutBelowFloor},
		{"2.1.281", channelOpen},
	} {
		if got := shutBy(outputKeys()[e], e, at(tc.v), table); got != tc.want {
			t.Errorf("shutBy(%s) = %d, want %d", tc.v, got, tc.want)
		}
	}
}

// TestCSL1_SessionStartOpensPerSource: SessionStart's row is keyed by the
// source its call carries (COMPACT-SLOT1; P-TRU-1 2026-11-02 on 2.1.280 and
// 2.1.316, at a manual /compact). compact opens at and above 2.1.280, where
// the probe saw both halves; startup, resume and clear stay closed, since
// their systemMessage was not on the stream; a call with no source, or a
// source the probe never ran, reads closed, so an event-only lookup cannot
// open a source by accident. Another event's row ignores a source on its
// call. Break: key the row by the event alone, open another source, or move
// the floor, and this fails.
func TestCSL1_SessionStartOpensPerSource(t *testing.T) {
	at := func(v, src string) Client {
		return Client{Version: v, Source: VersionSourceEnv, MirrorInBand: true, StartSource: src}
	}
	for _, tc := range []struct {
		event Event
		c     Client
		want  bool
	}{
		{EventSessionStart, at("2.1.280", "compact"), true},
		{EventSessionStart, at("2.1.316", "compact"), true},
		{EventSessionStart, at("2.1.279", "compact"), false},
		{EventSessionStart, at("2.1.316", "resume"), false},
		{EventSessionStart, at("2.1.316", "startup"), false},
		{EventSessionStart, at("2.1.316", "clear"), false},
		{EventSessionStart, at("2.1.316", ""), false},
		{EventSessionStart, at("2.1.316", "fork"), false},
		{EventSessionStart, Client{Version: "2.1.316", Source: VersionSourceEnv, MirrorInBand: true, Subagent: true, StartSource: "compact"}, false},
		{EventPostToolUse, at("2.1.280", "compact"), true},
		{EventPostToolUse, at("2.1.280", "resume"), true},
		{EventPostToolUseFailure, at("2.1.304", "compact"), true},
		{EventPostToolUseFailure, at("2.1.303", ""), false},
	} {
		if got := ContextAllowed(string(tc.event), tc.c); got != tc.want {
			t.Errorf("ContextAllowed(%s, version %s, source %q, subagent %v) = %v, want %v",
				tc.event, tc.c.Version, tc.c.StartSource, tc.c.Subagent, got, tc.want)
		}
	}
}
