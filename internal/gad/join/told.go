package join

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// unplaced reports a channel whose lines no hook record numbered: an answer the
// MCP server gave to a call, or one another agent's hook carried. Such a line's
// after_seq is 0 and says nothing.
func unplaced(channel string) bool { return channel == "mcp" || channel == "agent_hook" }

// againMark parts a lesson's id from the mark of the compaction it was given
// again after, in a learned fact's key. No id holds one.
const againMark = "#"

// Lines is what a session's steer log says was given: A.
type Lines struct {
	Told []gad.Exposure
	// Unplaced is each name a line gave that no row of the graph has, sorted
	// and once each, so a join that lost a row says so.
	Unplaced []string
	// Unread counts the lines that did not decode.
	Unread int
}

// head is what is read of a steer log line, a steer line's keys and an
// evidence line's.
type head struct {
	Type         string                     `json:"type"`
	SteerID      string                     `json:"steer_id"`
	AtUnixMS     int64                      `json:"at_unix_ms"`
	AgentID      *string                    `json:"agent_id"`
	Pattern      string                     `json:"pattern"`
	Key          string                     `json:"key"`
	Channel      string                     `json:"channel"`
	AfterSeq     int64                      `json:"after_seq"`
	Slots        map[string]json.RawMessage `json:"slots"`
	State        steer.LineState            `json:"state"`
	SuppressedBy *steer.SuppressedBy        `json:"suppressed_by"`
	Delivery     *steer.Delivery            `json:"delivery"`
	Evidence     steer.Evidence             `json:"evidence"`
}

// Told reads a session's steer log: an exposure for each row each line named,
// what became of the line, and what the transcript showed of it. key is the
// install's, for each line's digest; with none the digests are empty. A line is
// placed by the hook record's seq it was decided after. Events another recorder
// numbered (internal/wrap) are another count, so their caller gives seqAt
// (Stream.SeqAt) and each line is placed by its time instead. The MCP server
// files its answers under a run of its own: read that log with a seqAt too, or
// its lines have no place (Exposure.Unordered).
func (g *Graph) Told(log [][]byte, key []byte, seqAt func(ms int64) int64) Lines {
	var out Lines
	seen := map[string]gad.Seen{}
	for _, b := range log {
		var h head
		if json.Unmarshal(b, &h) != nil {
			out.Unread++
			continue
		}
		switch h.Type {
		case steer.EvidenceLineType:
			seen[h.SteerID] = seenOf(h.Evidence)
		case steer.LineType:
			e := gad.Exposure{SteerID: h.SteerID, Digest: digest(key, b), Channel: h.Channel, Seq: h.AfterSeq}
			switch {
			case seqAt != nil:
				e.Seq = seqAt(h.AtUnixMS)
			case unplaced(h.Channel):
				e.Seq, e.Unordered = 0, true
			}
			e.State, e.SuppressedBy = stateOf(h)
			if h.AgentID != nil {
				e.Actor = *h.AgentID
			}
			rows, lost := g.named(h)
			for _, r := range rows {
				e.Row = r
				out.Told = append(out.Told, e)
			}
			out.Unplaced = append(out.Unplaced, lost...)
		}
	}
	for i := range out.Told {
		out.Told[i].Seen = seen[out.Told[i].SteerID]
	}
	slices.Sort(out.Unplaced)
	out.Unplaced = slices.Compact(out.Unplaced)
	return out
}

// digest is b's keyed digest. The domain opens with a NUL, which no other
// digest of the install key's input does.
func digest(key, b []byte) string {
	if len(key) == 0 {
		return ""
	}
	m := hmac.New(sha256.New, key)
	m.Write([]byte("\x00gad steer line\x00"))
	m.Write(b)
	return hex.EncodeToString(m.Sum(nil))
}

func seenOf(e steer.Evidence) gad.Seen {
	switch e {
	case steer.EvidenceSeen:
		return gad.SeenThere
	case steer.EvidenceAbsent:
		return gad.SeenAbsent
	case steer.EvidenceUnreadable:
		return gad.SeenUnknown
	}
	return gad.NotChecked
}

// stateOf is what became of a line: its delivery (steer.DeriveDelivery), and
// for one withheld, by what. The off arm is an assignment, as the holdout is,
// so both read as held out. The log calls every other line withheld outside a
// budget a shadow; here only an unverified channel is one, and the rest name
// the rule or the state that withheld them.
func stateOf(h head) (gad.State, string) {
	by := ""
	if h.SuppressedBy != nil {
		by = string(*h.SuppressedBy)
	}
	switch h.State {
	case steer.LineStateSuppressed:
		switch steer.SuppressedBy(by) {
		case steer.SuppressedByArmOff:
			return gad.HeldOut, by
		case steer.SuppressedByUnverifiedChannel:
			return gad.Shadowed, by
		}
		return gad.Suppressed, by
	case steer.LineStateSuperseded, steer.LineStateStale:
		return gad.Suppressed, string(h.State)
	case steer.LineStateDelivered, steer.LineStateExpired:
		if h.Delivery == nil {
			break
		}
		switch *h.Delivery {
		case steer.DeliveryDelivered:
			return gad.Delivered, by
		case steer.DeliveryFlagOnly:
			return gad.UserOnly, by
		case steer.DeliveryHoldout:
			return gad.HeldOut, by
		case steer.DeliveryShadow:
			return gad.Suppressed, string(h.State)
		}
	}
	return gad.Unconfirmed, by
}

// graphLine is the part of a graph line that names a row.
type graphLine struct {
	ID      string   `json:"id"`
	Lessons []string `json:"lessons"`
}

// The keys a line may have that are no gate's id: a completion with no task,
// a completion of one, and a warning at a commit, a push or a pull request.
const (
	todoKey     = "todo"
	taskKey     = "task:"
	boundaryKey = "boundary:"
)

// inferredKey opens the key of a record check on a gate the product inferred:
// the gate's id, seqMark, and the seq the check was made at.
const (
	inferredKey = "inferred:"
	seqMark     = "@"
)

// gateKeyPattern reports a line whose key is a gate's id (verify's keyFor).
func gateKeyPattern(pat, key string) bool {
	switch pattern.ID(pat) {
	case pattern.RegressionLocation, pattern.StaleEvidence, pattern.MaskedStatus:
		return key != ""
	case pattern.SubtaskGate:
		return key != "" && key != todoKey && !strings.HasPrefix(key, taskKey) && !strings.HasPrefix(key, boundaryKey)
	}
	return false
}

// keyed is the row h's key names, "" for none, and whether the key is a gate's
// id. A gate's id with no row is a name the join lost. A record check's class
// with no row is not: the claim it answered was an earlier Stop's.
func (g *Graph) keyed(h head) (row string, gated bool) {
	id := h.Key
	switch {
	case gateKeyPattern(h.Pattern, id):
	case h.Pattern != string(pattern.ClaimVsRecord):
		return "", false
	case strings.HasPrefix(id, inferredKey):
		id, _, _ = strings.Cut(id, seqMark)
	case g.hasRow(ClaimRow(verify.ClaimClass(id))):
		return ClaimRow(verify.ClaimClass(id)), false
	default:
		return "", false
	}
	if row = gad.GateRow(id); g.hasRow(row) {
		return row, true
	}
	return g.gates[learn.FoldID(id)], true
}

func (g *Graph) hasRow(id string) bool { _, ok := g.at[id]; return ok }

// named is the rows a line gave, once each, and the names that are no row's.
// The slots are where the router writes them: facts.rule_id is in the line's
// schema and is never set.
func (g *Graph) named(h head) (rows, lost []string) {
	place := func(n string, find func(string) (string, bool)) {
		if n == "" {
			return
		}
		if row, ok := find(n); !ok {
			lost = append(lost, n)
		} else if !slices.Contains(rows, row) {
			rows = append(rows, row)
		}
	}
	gate := func(n string) (string, bool) { row := g.gates[learn.FoldID(n)]; return row, row != "" }
	row, gated := g.keyed(h)
	switch {
	case row != "":
		rows = append(rows, row)
	case gated:
		lost = append(lost, h.Key)
	}
	if h.Pattern == string(pattern.LearnedFact) && h.Key != learn.UncheckedKey {
		id, _, _ := strings.Cut(h.Key, againMark)
		place(id, g.Resolve)
	}
	place(slot[string](h, "rule_id"), g.rule)
	place(slot[string](h, "rule"), g.rule)
	place(slot[string](h, "lesson"), g.Resolve)
	// The slot is the gate's word for a reader ("go"), which two gates may
	// share: a line whose key is a gate's id is that gate's alone, and one
	// that is a claim's names a gate beside it only where the word is one's.
	if word := slot[string](h, "gate"); !gated {
		if _, held := gate(word); held || row == "" {
			place(word, gate)
		}
	}
	for _, id := range slot[struct{ IDs []string }](h, "rules").IDs {
		place(id, g.rule)
	}
	for _, id := range slot[[]string](h, "rule_ids") {
		place(id, g.rule)
	}
	for _, w := range slot[struct{ Gates []string }](h, "gates").Gates {
		place(w, gate)
	}
	for _, n := range [...]string{"line1", "line2", "line3", "line4", "line5"} {
		l := slot[graphLine](h, n)
		place(l.ID, g.Resolve)
		for _, id := range l.Lessons {
			place(id, g.Resolve)
		}
	}
	return rows, lost
}

// slot is h's slot n as a T, the zero T when it is absent or of another shape:
// two patterns may use one slot name for two things.
func slot[T any](h head, n string) T {
	var v, zero T
	if raw, ok := h.Slots[n]; !ok || json.Unmarshal(raw, &v) != nil {
		return zero
	}
	return v
}
