package join

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
)

func ptr[T any](v T) *T { return &v }

// line is a steer log line as the router writes one.
func line(t *testing.T, f func(*steer.Line)) []byte {
	t.Helper()
	l := steer.Line{Type: steer.LineType, V: steer.LineVersion, ID: "st1", SteerID: "st1", Pattern: string(pattern.TaskPreflight),
		Channel: steer.ChannelUserPromptSubmit, AfterSeq: 3, State: steer.LineStateDelivered, Delivery: ptr(steer.DeliveryDelivered),
		Slots: map[string]json.RawMessage{"rules": json.RawMessage(`{"ids":["spec:ledger"],"more":0}`)}}
	if f != nil {
		f(&l)
	}
	b, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func ruled() *Graph {
	g := NewGraph("github.com/x/y", "c1")
	sp := compiled(rule("ledger", spec.ProtectPath, 0, func(r *spec.Rule) { r.Paths = []string{"ledger/"} }),
		rule("theirs", spec.ProtectPath, 1, nil))
	sp.Gates = []spec.Declared{{ID: "spec:unit", Gate: spec.Gate{ID: "unit", Argv: []string{"make", "check", "-j2"}}},
		{ID: "spec:lint", Gate: spec.Gate{ID: "lint", Argv: []string{"make", "lint"}}}}
	g.AddSpec(sp)
	g.Add(gad.Knowledge{ID: "dec:D161"})
	g.Add(gad.Knowledge{ID: "les:B227"})
	g.Add(gad.Knowledge{ID: "l1"})
	return g
}

// Every place a line names a row.
func TestTold_WhereALineNamesARow(t *testing.T) {
	slots := func(kv ...string) func(*steer.Line) {
		return func(l *steer.Line) {
			l.Slots = map[string]json.RawMessage{}
			for i := 0; i < len(kv); i += 2 {
				l.Slots[kv[i]] = json.RawMessage(kv[i+1])
			}
		}
	}
	cases := []struct {
		name string
		set  func(*steer.Line)
		want []string
	}{
		{"a preflight's rules", nil, []string{"rule:ledger"}},
		{"a rule slot", slots("rule_id", `"spec:ledger"`), []string{"rule:ledger"}},
		{"a conflict's rule, without the prefix", slots("rule", `"ledger"`), []string{"rule:ledger"}},
		{"a graph line's knowledge id and lessons", slots("line1", `{"kind":"decision","id":"dec:D161"}`,
			"line3", `{"kind":"code","id":"","lessons":["les:B227","les:B227"]}`), []string{"dec:D161", "les:B227"}},
		{"a preflight's gates, by command and by id", slots("gates", `{"gates":["make check","lint"]}`), []string{"gate:lint", "gate:unit"}},
		{"a gate slot", slots("gate", `"make check"`), []string{"gate:unit"}},
		{"a lesson that rode the preflight", slots("lesson", `"l1"`), []string{"l1"}},
		{"a learned fact's key", func(l *steer.Line) { l.Pattern, l.Key, l.Slots = string(pattern.LearnedFact), "l1", nil }, []string{"l1"}},
		{"a lesson given again after a compaction", func(l *steer.Line) {
			l.Pattern, l.Key, l.Slots = string(pattern.LearnedFact), "l1#0f3c2a9e1b77", nil
		}, []string{"l1"}},
		{"the rules a tool's answer named", slots("rule_ids", `["spec:ledger","ledger"]`, "answer_bytes", `40`), []string{"rule:ledger"}},
		{"the unchecked flag names none", func(l *steer.Line) {
			l.Pattern, l.Key, l.Slots = string(pattern.LearnedFact), learn.UncheckedKey, nil
		}, nil},
		{"another pattern's key is not a row", func(l *steer.Line) { l.Pattern, l.Key, l.Slots = string(pattern.PlatformRule), "l1", nil }, nil},
	}
	for _, c := range cases {
		got := ruled().Told([][]byte{line(t, c.set)}, nil, nil)
		var ids []string
		for _, e := range got.Told {
			ids = append(ids, e.Row)
		}
		slices.Sort(ids)
		if !reflect.DeepEqual(ids, c.want) || len(got.Unplaced) != 0 || got.Unread != 0 {
			t.Errorf("%s: rows %v, unplaced %v, unread %d; want %v", c.name, ids, got.Unplaced, got.Unread, c.want)
		}
	}
}

// A name with no row is counted, never dropped: a dropped one would turn an
// agent that was told into one that was not.
func TestTold_ANameWithNoRowIsReported(t *testing.T) {
	log := [][]byte{line(t, func(l *steer.Line) {
		l.Slots["rules"] = json.RawMessage(`{"ids":["spec:gone","spec:ledger","spec:gone"]}`)
	}), []byte(`{"type":"steer",`), []byte(`{"type":"steer_evidence","steer_id":"st9","evidence":"seen"}`)}
	got := ruled().Told(log, nil, nil)
	if len(got.Told) != 1 || !reflect.DeepEqual(got.Unplaced, []string{"spec:gone"}) || got.Unread != 1 {
		t.Errorf("told %+v, unplaced %v, unread %d", got.Told, got.Unplaced, got.Unread)
	}
}

func TestTold_StateOfALine(t *testing.T) {
	sup := func(by steer.SuppressedBy, d steer.Delivery) func(*steer.Line) {
		return func(l *steer.Line) { l.State, l.SuppressedBy, l.Delivery = steer.LineStateSuppressed, &by, &d }
	}
	null := func(s steer.LineState) func(*steer.Line) {
		return func(l *steer.Line) { l.State, l.Delivery = s, nil }
	}
	cases := []struct {
		name string
		set  func(*steer.Line)
		want gad.State
		by   string
	}{
		{"delivered", nil, gad.Delivered, ""},
		{"a flag reached the person only", func(l *steer.Line) { l.Delivery = ptr(steer.DeliveryFlagOnly) }, gad.UserOnly, ""},
		{"held out", func(l *steer.Line) { l.Delivery = ptr(steer.DeliveryHoldout) }, gad.HeldOut, ""},
		{"the off arm withheld it by assignment", sup(steer.SuppressedByArmOff, steer.DeliveryShadow), gad.HeldOut, "arm_off"},
		{"a channel not verified", sup(steer.SuppressedByUnverifiedChannel, steer.DeliveryShadow), gad.Shadowed, "unverified_channel"},
		{"a deadline is a rule of ours, not the channel's", sup(steer.SuppressedByDeadline, steer.DeliveryShadow), gad.Suppressed, "deadline"},
		{"over budget", sup(steer.SuppressedByBudgetWindow, steer.DeliverySuppressedBudget), gad.Suppressed, "budget_window"},
		{"superseded", func(l *steer.Line) {
			l.State, l.Delivery = steer.LineStateSuperseded, ptr(steer.DeliverySuppressedBudget)
		}, gad.Suppressed, "superseded"},
		{"stale", func(l *steer.Line) { l.State, l.Delivery = steer.LineStateStale, ptr(steer.DeliveryShadow) }, gad.Suppressed, "stale"},
		{"expired unprinted", func(l *steer.Line) { l.State, l.Delivery = steer.LineStateExpired, ptr(steer.DeliveryShadow) }, gad.Suppressed, "expired"},
		{"candidate", null(steer.LineStateCandidate), gad.Unconfirmed, ""},
		{"deferred", null(steer.LineStateDeferred), gad.Unconfirmed, ""},
		{"unconfirmed", null(steer.LineStateUnconfirmed), gad.Unconfirmed, ""},
		{"a delivery word this build does not know", func(l *steer.Line) { l.Delivery = ptr(steer.Delivery("new")) }, gad.Unconfirmed, ""},
	}
	for _, c := range cases {
		got := ruled().Told([][]byte{line(t, c.set)}, nil, nil).Told
		if len(got) != 1 {
			t.Errorf("%s: %d exposures", c.name, len(got))
			continue
		}
		if got[0].State != c.want || got[0].SuppressedBy != c.by {
			t.Errorf("%s: %s by %q, want %s by %q", c.name, got[0].State, got[0].SuppressedBy, c.want, c.by)
		}
	}
}

func TestTold_EvidenceActorAndDigest(t *testing.T) {
	a := line(t, func(l *steer.Line) { l.AgentID = ptr("sub1") })
	ev := func(word string) []byte {
		return []byte(`{"type":"steer_evidence","v":1,"steer_id":"st1","evidence":"` + word + `"}`)
	}
	for word, want := range map[string]gad.Seen{"seen": gad.SeenThere, "absent": gad.SeenAbsent, "unreadable": gad.SeenUnknown, "new": gad.NotChecked} {
		// The evidence is read wherever it is in the log.
		for _, log := range [][][]byte{{a, ev(word)}, {ev(word), a}} {
			got := ruled().Told(log, []byte("key"), nil).Told
			if len(got) != 1 || got[0].Seen != want || got[0].Actor != "sub1" || got[0].Seq != 3 || got[0].SteerID != "st1" ||
				got[0].Channel != "user_prompt_submit" {
				t.Errorf("%s: %+v", word, got)
			}
		}
	}
	d1 := ruled().Told([][]byte{a}, []byte("key"), nil).Told
	d2 := ruled().Told([][]byte{a}, []byte("other"), nil).Told
	d3 := ruled().Told([][]byte{a}, nil, nil).Told
	if len(d1) != 1 || len(d2) != 1 || len(d3) != 1 {
		t.Fatal("no exposure")
	}
	if len(d1[0].Digest) != 64 || d1[0].Digest == d2[0].Digest || d3[0].Digest != "" {
		t.Errorf("digests %q %q %q: want keyed, and none without a key", d1[0].Digest, d2[0].Digest, d3[0].Digest)
	}
}

// Another recorder's events are another count, so its caller places a line by
// the clock.
func TestTold_PlacedByTime(t *testing.T) {
	l := line(t, func(l *steer.Line) { l.AfterSeq, l.AtUnixMS = 40, 1700 })
	at := func(ms int64) int64 { return ms / 100 }
	if got := ruled().Told([][]byte{l}, nil, nil).Told; len(got) != 1 || got[0].Seq != 40 {
		t.Errorf("by the record's seq: %+v", got)
	}
	if got := ruled().Told([][]byte{l}, nil, at).Told; len(got) != 1 || got[0].Seq != 17 {
		t.Errorf("by its time: %+v", got)
	}
}

// A tool's answer is written by the server, which sees no hook: its after_seq is
// 0 and says nothing. It is placed by the clock, and with none it has no place,
// since a line that reads as before everything puts every break on the agent.
func TestTold_AToolsAnswerHasNoSeqOfItsOwn(t *testing.T) {
	l := line(t, func(l *steer.Line) {
		l.Pattern, l.Key, l.Channel, l.Event = "autosteer_brief", "autosteer_brief", "mcp", "mcp_call"
		l.AfterSeq, l.AtUnixMS = 0, 1700
		l.Slots = map[string]json.RawMessage{"rule_ids": json.RawMessage(`["ledger"]`)}
	})
	got := ruled().Told([][]byte{l}, nil, nil).Told
	if len(got) != 1 || !got[0].Unordered || got[0].State != gad.Delivered || got[0].Channel != "mcp" {
		t.Errorf("with no clock: %+v, want one delivered line with no place", got)
	}
	pushed := bytes.ReplaceAll(l, []byte(`"channel":"mcp"`), []byte(`"channel":"agent_hook"`))
	if got := ruled().Told([][]byte{pushed}, nil, nil).Told; len(got) != 1 || !got[0].Unordered || got[0].Channel != "agent_hook" {
		t.Errorf("another agent's hook, with no clock: %+v, want one line with no place", got)
	}
	got = ruled().Told([][]byte{l}, nil, func(ms int64) int64 { return ms / 100 }).Told
	if len(got) != 1 || got[0].Unordered || got[0].Seq != 17 {
		t.Errorf("by its time: %+v, want seq 17", got)
	}
	if got := ruled().Told([][]byte{line(t, nil)}, nil, nil).Told; len(got) != 1 || got[0].Unordered || got[0].Seq != 3 {
		t.Errorf("a hook's line: %+v, want its own seq", got)
	}
}
