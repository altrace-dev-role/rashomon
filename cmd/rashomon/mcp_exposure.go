package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// mcpAnswer is what a tool says: its text, whether it is an error the agent
// can act on, the project it is about and the ids of the rules it named.
type mcpAnswer struct {
	text    string
	isErr   bool
	dir     string
	ruleIDs []string
	// fresh is a brief given to an agent that starts with nothing.
	fresh bool
}

// mcpArmOffText is every tool's answer under the lab's off arm: the paired
// run's control is given nothing by any route.
const mcpArmOffText = "rashomon gives no answer in this run"

// maxExposureRules caps the rule ids one line holds.
const maxExposureRules = 8

// expose is the answer the agent gets, with one exposure line left for it
// where a store exists and recording is not paused. It never makes a store,
// and a line that cannot be written costs the agent nothing: the answer is
// what was asked for, and the log is one line short.
func (m *mcpServer) expose(tool string, a mcpAnswer) mcpAnswer {
	st, err := openStoreForRead()
	if err != nil {
		return a
	}
	withheld := operatorArm(st.Root()) == steer.ArmOff
	if withheld {
		a.text, a.isErr = mcpArmOffText, true
	}
	if !pausedNow() {
		m.file(st, tool, a, withheld)
	}
	return a
}

// file leaves the line for one answer in the log of m's run. One that cannot be
// written is a line too few, and nobody's to repair.
func (m *mcpServer) file(st *store.Store, tool string, a mcpAnswer, withheld bool) {
	arm := operatorArm(st.Root())
	if arm == "" {
		arm = steer.ArmLive
	}
	line := steer.NewExposure(steer.Exposure{SessionID: m.run, Project: baseline.Key(a.dir), Tool: tool,
		HarnessID: mcpWord(m.client.Name), ClientVersion: mcpWord(m.client.Version),
		AtUnixMS: m.now().UnixMilli(), Arm: arm, Withheld: withheld, Pushed: m.pushed, Slots: exposureSlots(st.Key(), a)})
	_ = st.AppendSteer(m.run, func(io.ReaderAt) ([]store.SteerLine, error) { return []store.SteerLine{line}, nil })
}

// exposureSlots is what a line keeps of an answer: its size, its digest
// under the store's key, so two equal answers are seen to be equal and none
// is read back, whether it was an error, and the ids of the spec rules it
// named, each one the notes' own check admits.
func exposureSlots(key []byte, a mcpAnswer) map[string]json.RawMessage {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("\x00mcp-answer\x00"))
	mac.Write([]byte(a.text))
	slots := map[string]any{"answer_bytes": len(a.text), "answer_digest": hex.EncodeToString(mac.Sum(nil)), "is_error": a.isErr}
	if a.fresh {
		slots["fresh"] = true
	}
	ids := slices.DeleteFunc(slices.Clone(a.ruleIDs), func(id string) bool { return slot.RuleID(id).Validate() != nil })
	slices.Sort(ids)
	if ids = slices.Compact(ids); len(ids) > 0 {
		slots["rule_ids"] = ids[:min(len(ids), maxExposureRules)]
	}
	out := make(map[string]json.RawMessage, len(slots))
	for k, v := range slots {
		out[k], _ = json.Marshal(v) // numbers, booleans and strings alone
	}
	return out
}

// mcpWord is a client's word for itself as a line keeps it: letters, digits,
// dot, dash and underscore, any other byte an underscore, 64 at most.
func mcpWord(s string) string {
	b := []byte(s[:min(len(s), 64)])
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("._-", c) >= 0) {
			b[i] = '_'
		}
	}
	return string(b)
}
