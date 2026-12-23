package steer

import (
	"encoding/json"
	"testing"
)

// TestNewExposure_IsDeliveredOrWithheldAndHoldsNoText: a line says the agent
// got the answer, or that the off arm withheld it, and never holds a prompt,
// an attendance or a text, none of which the server knows or may keep.
// Break: leave delivery to the reader, and a withheld answer counts as given.
func TestNewExposure_IsDeliveredOrWithheldAndHoldsNoText(t *testing.T) {
	e := Exposure{SessionID: "mcp-1", Project: "/p", Tool: ToolImpact, HarnessID: "codex", ClientVersion: "1", AtUnixMS: 5,
		Arm: ArmLive, Slots: map[string]json.RawMessage{"answer_bytes": json.RawMessage("3")}}
	l := NewExposure(e)
	if l.State != LineStateDelivered || l.SuppressedBy != nil || l.Delivery == nil || *l.Delivery != DeliveryDelivered {
		t.Errorf("given: state %q, suppressed %v, delivery %v", l.State, l.SuppressedBy, l.Delivery)
	}
	if l.PromptID != nil || l.Attendance != "" || l.ModelText != "" || l.UserText != "" || l.MirroredToUser {
		t.Errorf("the line claims what the server cannot know: %+v", l)
	}
	if l.Pattern != ToolImpact || l.Channel != ChannelMCP || l.Event != string(EventMCPCall) || l.ID == "" || l.ID == NewExposure(e).ID {
		t.Errorf("the line is not one call's own: %+v", l)
	}
	e.Pushed = true
	if l = NewExposure(e); l.Channel != ChannelAgentHook || l.Event != string(EventAgentHook) || l.Kind != "agent_hook" || l.Surface != "agent_hook" || l.Pattern != ToolImpact {
		t.Errorf("an answer nobody asked for reads as one a tool call got: %+v", l)
	}
	e.Withheld, e.Arm = true, ArmOff
	l = NewExposure(e)
	if l.State != LineStateSuppressed || l.SuppressedBy == nil || *l.SuppressedBy != SuppressedByArmOff || l.Delivery == nil || *l.Delivery != DeliveryShadow {
		t.Errorf("withheld: state %q, suppressed %v, delivery %v", l.State, l.SuppressedBy, l.Delivery)
	}
}
