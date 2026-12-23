package steer

import (
	"encoding/json"

	"github.com/altrace-dev-role/rashomon/internal/shape"
)

// The tools `rashomon mcp` serves, by the name an agent calls and an
// exposure line's pattern key holds.
const (
	ToolBrief     = "autosteer_brief"
	ToolImpact    = "autosteer_impact"
	ToolConflicts = "autosteer_check_conflicts"
	ToolAudit     = "autosteer_audit"
)

// ExposureTools is the closed list of tool names, in the order the server
// lists them. They are not patterns (pattern.All): a pattern is a note the
// router chose to give, and a tool's answer is one the agent asked for, so
// the share counts and the scorecard leave these lines out.
func ExposureTools() []string {
	return []string{ToolBrief, ToolImpact, ToolConflicts, ToolAudit}
}

// kindMCP is an exposure line's kind and its surface.
const kindMCP = "mcp"

// Exposure is one tool answer the MCP server gave, or another agent's hook
// did, or withheld under the lab's off arm.
type Exposure struct {
	SessionID, Project, Tool string
	HarnessID, ClientVersion string
	AtUnixMS                 int64
	Arm                      Arm
	Withheld                 bool
	// Pushed is an answer nobody asked for: a hook of the agent carried it.
	Pushed bool
	Slots  map[string]json.RawMessage
}

// NewExposure is e's steer line: what the agent was given, recorded beside
// what the router decided so one log answers "what was the agent told". It
// is delivered, and shown to the agent alone; a withheld one is suppressed
// by arm_off. It has no prompt, since no client tells the server one, so no
// budget counts it; no attendance, since the server cannot see a keyboard;
// and no text: Slots hold sizes, a digest and rule ids (the caller's).
func NewExposure(e Exposure) *Line {
	id := newID()
	kind, channel, event := kindMCP, ChannelMCP, EventMCPCall
	if e.Pushed {
		kind, channel, event = string(ChannelAgentHook), ChannelAgentHook, EventAgentHook
	}
	l := &Line{
		Type: LineType, V: LineVersion, ID: id, SteerID: id, AtUnixMS: e.AtUnixMS,
		SessionID: e.SessionID, Project: e.Project,
		Pattern: e.Tool, Kind: kind, Key: e.Tool, PatternVersion: patternVersion,
		Level: LevelNudge.String(), Channel: channel, Event: string(event),
		Arm: e.Arm, EvidenceSeqs: []int64{}, Slots: e.Slots, State: LineStateDelivered,
		InvocationID: id, RulesVersion: shape.RulesVersion,
		HarnessID: e.HarnessID, ClientVersion: e.ClientVersion, Surface: kind, Mirror: MirrorNone,
	}
	if e.Withheld {
		by := SuppressedByArmOff
		l.State, l.SuppressedBy = LineStateSuppressed, &by
	}
	l.Delivery = DeriveDelivery(l.State, LevelNudge, l.SuppressedBy, false)
	return l
}
