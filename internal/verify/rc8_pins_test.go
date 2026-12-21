package verify

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/treestate"
)

// TestRC8_StatePinBounds: a pin's counts are bounded before verdict
// allocates by them, so a damaged record reads as no pin, never a panic or
// an allocation the size of a number it holds.
func TestRC8_StatePinBounds(t *testing.T) {
	for _, c := range []struct {
		name string
		pin  StatePin
		ok   bool
	}{
		{"zero", StatePin{}, true},
		{"files at the cap", StatePin{Changed: treestate.MaxFiles, Gone: treestate.MaxFiles, IgnoredChanged: treestate.MaxFiles, IgnoredGone: treestate.MaxFiles}, true},
		{"changed negative", StatePin{Changed: -1}, false},
		{"changed over the cap", StatePin{Changed: treestate.MaxFiles + 1}, false},
		{"gone over the cap", StatePin{Gone: treestate.MaxFiles + 1}, false},
		{"ignored negative", StatePin{IgnoredChanged: -1}, false},
		{"ignored gone over the cap", StatePin{IgnoredGone: treestate.MaxFiles + 1}, false},
		{"skipped run at 64", StatePin{SkippedRun: 64, SkippedNow: 64, Skipped: 128}, true},
		{"skipped run over 64", StatePin{SkippedRun: 65}, false},
		{"skipped now negative", StatePin{SkippedNow: -1}, false},
		{"skipped over 128", StatePin{Skipped: 129}, false},
	} {
		if got := c.pin.valid(); got != c.ok {
			t.Errorf("%s: valid() = %v, want %v", c.name, got, c.ok)
		}
	}
	v := (&StatePin{Changed: 3, IgnoredChanged: 1, Gone: 2, CallSame: true}).verdict()
	if len(v.Changed) != 3 || len(v.IgnoredChanged) != 1 || v.Gone != 2 || !v.CallSame {
		t.Errorf("verdict() = %+v, want 3 changed, 1 ignored changed, 2 gone, call same", v)
	}
}

// TestRC8_BoundWordsAreClosed: each bind's word reads back to that bind, and
// a word the list does not hold reads as no bind.
func TestRC8_BoundWordsAreClosed(t *testing.T) {
	for b := range treeBind(len(boundWords)) {
		got, ok := bindOfWord(b.word())
		if !ok || got != b {
			t.Errorf("bindOfWord(%q) = %v, %v; want %v, true", b.word(), got, ok, b)
		}
	}
	for _, w := range []string{"", "MET", "stale", "met "} {
		if _, ok := bindOfWord(w); ok {
			t.Errorf("bindOfWord(%q) read a bind", w)
		}
	}
}

// rc8Gate is a checkpoint gate whose green last run is at seq, kept with pin.
func rc8Gate(id string, seq int64, root string, pin *TreePin) CheckpointGate {
	g := CheckpointGate{Gate: id, LastGreenSeq: &seq, Tree: pin}
	if root != "" {
		g.ProjectRoot = &root
	}
	return g
}

// TestRC8_PinsOf: no pins for no checkpoint or one written before them;
// one per green run's seq and root; two gates at one key that agree keep it,
// two that differ drop it, so the replay reads that gate unpinned.
func TestRC8_PinsOf(t *testing.T) {
	if PinsOf(nil) != nil {
		t.Error("PinsOf(nil) is not nil")
	}
	older := &Checkpoint{ProjectRoot: "/w/home", Gates: []CheckpointGate{rc8Gate("a", 4, "", &TreePin{Bound: "met"})}}
	if PinsOf(older) != nil {
		t.Error("PinsOf of a checkpoint with no stop object is not nil")
	}
	met := &TreePin{Bound: "met", State: &StatePin{CallSame: true}}
	cp := &Checkpoint{ProjectRoot: "/w/home", Stop: &StopPins{Row: "verified"}, Gates: []CheckpointGate{
		rc8Gate("a", 4, "", met),
		rc8Gate("b", 4, "", &TreePin{Bound: "met", State: &StatePin{CallSame: true}}),
		rc8Gate("c", 6, "", &TreePin{Bound: "met"}),
		rc8Gate("d", 6, "", &TreePin{Bound: "own"}),
		rc8Gate("e", 6, "/w/sibling", &TreePin{Bound: "foreign"}),
		rc8Gate("f", 9, "", nil),
	}}
	pins := PinsOf(cp)
	if p, ok := pins[PinKey{Seq: 4, Root: "/w/home"}]; !ok || !samePin(&p, met) {
		t.Errorf("seq 4: %+v, %v; want the agreeing pin", p, ok)
	}
	if _, ok := pins[PinKey{Seq: 6, Root: "/w/home"}]; ok {
		t.Error("seq 6 at home: two pins that differ kept a pin")
	}
	if p, ok := pins[PinKey{Seq: 6, Root: "/w/sibling"}]; !ok || p.Bound != "foreign" {
		t.Errorf("seq 6 in the sibling: %+v, %v; want its own pin", p, ok)
	}
	if _, ok := pins[PinKey{Seq: 9, Root: "/w/home"}]; ok {
		t.Error("seq 9: a gate with no pin kept one")
	}
	met.State.CallSame = false
	if !pins[PinKey{Seq: 4, Root: "/w/home"}].State.CallSame {
		t.Error("PinsOf shares a pin's state with the checkpoint")
	}
}

// TestRC8_PinToReadsThePin: a pin with a closed word and counts in bounds
// sets the family's reading and bind; none, an unknown word or a count out
// of bounds leaves the family as it was and reports false.
func TestRC8_PinToReadsThePin(t *testing.T) {
	green := &gateRun{Seq: 4}
	for _, c := range []struct {
		name  string
		pin   *TreePin
		ok    bool
		bound treeBind
	}{
		{"met", &TreePin{Bound: "met", State: &StatePin{CallSame: true}}, true, boundMet},
		{"own, no state", &TreePin{Bound: "own"}, true, boundOwn},
		{"word no build writes", &TreePin{Bound: "moved"}, false, boundForeign},
		{"count out of bounds", &TreePin{Bound: "met", State: &StatePin{Changed: -1}}, false, boundForeign},
		{"no pin", nil, false, boundForeign},
	} {
		pt := &Point{Pins: map[PinKey]TreePin{}}
		if c.pin != nil {
			pt.Pins[PinKey{Seq: 4, Root: "/w/home"}] = *c.pin
		}
		f := fam{last: green, green: green, ref: green, bound: boundForeign}
		var vc vouch
		if got := pt.pinTo(&f, "/w/home", nil, 10, &vc); got != c.ok || f.bound != c.bound {
			t.Errorf("%s: pinTo = %v with bound %v; want %v with %v", c.name, got, f.bound, c.ok, c.bound)
		}
		if c.ok && (c.pin.State == nil) != (f.state == nil) {
			t.Errorf("%s: the family's state %+v does not follow the pin's %+v", c.name, f.state, c.pin.State)
		}
	}
	if (&Point{}).pinned() || (*Point)(nil).pinned() || !(&Point{Pins: map[PinKey]TreePin{}}).pinned() {
		t.Error("pinned() does not read a non-nil Pins")
	}
}

// TestRC8_InferredDigest: keyed, over the directory and each word with a
// NUL after each, in a domain of its own; nothing pins without a key or
// words, and a gate with no key keeps a pin with no digest, never none.
func TestRC8_InferredDigest(t *testing.T) {
	key := []byte("k1")
	pytest := &InferredGate{Argv: []string{"pytest"}}
	d := InferredDigest(key, pytest)
	if len(d) != 64 || strings.Contains(d, "pytest") {
		t.Fatalf("digest %q, want 64 hex digits", d)
	}
	for _, c := range []struct {
		name string
		key  []byte
		g    *InferredGate
	}{
		{"another key", []byte("k2"), pytest},
		{"another directory", key, &InferredGate{Argv: []string{"pytest"}, Dir: "sub"}},
		{"words split another way", key, &InferredGate{Argv: []string{"py", "test"}}},
		{"one more word", key, &InferredGate{Argv: []string{"pytest", "-q"}}},
	} {
		if InferredDigest(c.key, c.g) == d {
			t.Errorf("%s: the digest equals pytest's", c.name)
		}
	}
	if InferredDigest(key, &InferredGate{Argv: []string{"pytest"}, Learned: true, Pending: true}) != d {
		t.Error("the bits moved the digest of the words")
	}
	if InferredDigest(nil, pytest) != "" || InferredDigest(key, nil) != "" || InferredDigest(key, &InferredGate{}) != "" {
		t.Error("a digest pinned with no key, no gate or no words")
	}
	if inferredPin(key, nil) != nil {
		t.Error("no gate kept a pin")
	}
	if p := inferredPin(nil, &InferredGate{Argv: []string{"pytest"}, Learned: true}); p == nil || p.Argv != "" || !p.Learned {
		t.Errorf("a gate under no key kept %+v, want a pin with no digest", p)
	}
}

// TestRC8_StopPinsKeysAndOrder: the keys a checkpoint writes for the pins,
// which of them are left out when empty, and stop before truncated.
func TestRC8_StopPinsKeysAndOrder(t *testing.T) {
	seq := int64(4)
	cp := Checkpoint{Stop: &StopPins{Row: "verified", Inferred: &InferredPin{Argv: "ab"}},
		Gates: []CheckpointGate{{Gate: "a", LastGreenSeq: &seq, Tree: &TreePin{Bound: "met", State: &StatePin{}}}}}
	b, err := json.Marshal(cp)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{
		`"tree":{"state":{},"bound":"met"}`,
		`"stop":{"row":"verified","inferred":{"argv_digest":"ab","learned":false,"pending":false},"indexed":false},"truncated":false`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the checkpoint does not write %s:\n%s", want, s)
		}
	}
	cp.Stop, cp.Gates[0].Tree = nil, nil
	if b, _ := json.Marshal(cp); strings.Contains(string(b), `"stop"`) || strings.Contains(string(b), `"tree"`) {
		t.Errorf("an empty pin is written:\n%s", b)
	}
	var back Checkpoint
	if err := json.Unmarshal([]byte(s), &back); err != nil || back.Stop == nil || back.Stop.Inferred == nil || back.Gates[0].Tree == nil || back.Gates[0].Tree.State == nil {
		t.Errorf("the pins do not decode back: %+v, %v", back, err)
	}
}

// TestRC8_UnitViewReadsTheKeptBind: on a replay from the Stop's pins, a unit
// row of a gate whose tree was kept reads the gate's own bind, met as met
// and a move as moved for every unit, never more favourable than the Stop.
func TestRC8_UnitViewReadsTheKeptBind(t *testing.T) {
	run := &RunRef{Seq: 4}
	for _, c := range []struct {
		bound treeBind
		green bool
	}{{boundMet, true}, {boundHeld, true}, {boundOwn, false}, {boundForeign, false}} {
		g := &GateState{State: Green, LastRun: run, LastGreen: run, TreeKept: true, bound: c.bound}
		v, _ := unitView(g, nil, nil, 10, nil)
		if got := v.State == Green; got != c.green {
			t.Errorf("kept bind %s: unit state %v, want green %v", c.bound.word(), v.State, c.green)
		}
	}
}
