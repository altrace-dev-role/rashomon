package gad

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func sample() Report {
	k := know(FollowLeave)
	k.Claim = "The ledger is append-only."
	hold := with(told(3), func(e *Exposure) { e.State = HeldOut })
	return Judge([]Session{
		{ID: "s1", Agent: "codex", Known: []Knowledge{k}, Told: []Exposure{with(told(3), func(e *Exposure) { e.Seen = SeenThere })},
			Asks: []int64{6}, Saw: []Observation{saw(5, Broken), saw(9, Held)}},
		{ID: "s2", Agent: "cursor", Known: []Knowledge{k}, Told: []Exposure{told(3)}, Losses: []Loss{{Seq: 4, Form: "compact"}}, Saw: []Observation{saw(5, Broken)}},
		{ID: "s3", Agent: "cursor", Known: []Knowledge{k}, Told: []Exposure{told(3)}, Acts: []Act{{Seq: 4}}, Saw: []Observation{saw(9, Held)}},
		{ID: "s4", Agent: "aider", Known: []Knowledge{k}, Told: []Exposure{hold}, Saw: []Observation{saw(9, Held)}},
		{ID: "s5", Agent: "aider", Saw: []Observation{{Signature: "go build|undefined: Foo", Kind: ObsGate, Verdict: Broken, Seq: 5, Subject: "go build", Predicate: "exit_status", By: ByGate}}},
	}, Options{})
}

func render(t *testing.T, r Report) string {
	t.Helper()
	var b bytes.Buffer
	if err := r.Text(&b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestText_ContradictionsLeadAndGADAreApart(t *testing.T) {
	out := render(t, sample())
	order := []string{"DEFIANCE", "DELIVERY GAP", "BLINDSPOT", "COMPLIANCE", "HELD, NOT TOLD"}
	last := -1
	for _, w := range order {
		i := strings.Index(out, w)
		if i <= last {
			t.Fatalf("%q at %d, want it after %d\n%s", w, i, last, out)
		}
		last = i
	}
	for _, want := range []string{
		"G+A -> !D", "G -> !A -> !D", "!G -> !D", "G+A -> D",
		"G  DECLARED rule, spec .rashomon/spec.json at c1", "The ledger is append-only.",
		"A  st3 on additional_context after seq 3, seen in the transcript",
		"D  broken at seq 5: protect_path on ledger.go, read from disk",
		"repaired at seq 9, after a stop was sent back at seq 6",
		"lost to a compaction", "left unchanged", "no row covers it",
		"Next: ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}

// A line with no place is not printed at seq 0, which reads as before everything.
func TestText_ALineWithNoPlace(t *testing.T) {
	got := render(t, Judge(one(Session{Known: []Knowledge{know(FollowLeave)}, Saw: []Observation{saw(5, Broken)},
		Told: []Exposure{with(told(0), func(e *Exposure) { e.Unordered = true })}}), Options{}))
	if !strings.Contains(got, "at a place not known") || strings.Contains(got, "after seq 0") {
		t.Errorf("a line with no place reads:\n%s", got)
	}
}

// A count beside another count is not a cause, and the text may not say it is.
func TestText_ClaimsNoEffect(t *testing.T) {
	low := strings.ToLower(render(t, sample()))
	for _, w := range []string{"because of", "thanks to", "caused", "prevented", "saved", "improved"} {
		if strings.Contains(low, w) {
			t.Errorf("the report says %q\n%s", w, low)
		}
	}
	if !strings.Contains(low, "counts, not an effect") {
		t.Errorf("the arms are not marked as counts\n%s", low)
	}
}

func TestText_Empty(t *testing.T) {
	if out := render(t, Judge(nil, Options{})); !strings.Contains(out, "No observation") {
		t.Errorf("an empty report = %q, want it to say there was nothing to judge", out)
	}
	quiet := Judge(one(Session{Known: []Knowledge{know(FollowLeave)}, Told: []Exposure{told(3)}, Saw: []Observation{saw(9, Held)}}), Options{})
	if out := render(t, quiet); !strings.Contains(out, "No contradiction") {
		t.Errorf("a report with none = %q, want it to say so", out)
	}
}

// Paths, claims and signatures come from a repository and an agent, so a
// terminal must never be handed their control characters.
func TestText_PrintsNoControlCharacter(t *testing.T) {
	bad := "x\x1b[2J\r\n\u202egnp.\x07"
	k := Knowledge{ID: bad, Kind: bad, Tier: Tier(bad), Source: bad, Rev: bad, Claim: bad}
	r := Judge([]Session{{ID: bad, Agent: bad, Known: []Knowledge{k}, Told: []Exposure{{Row: bad, SteerID: bad, Channel: bad, Seq: 1, State: Suppressed, SuppressedBy: bad}},
		Saw: []Observation{{Row: bad, Kind: ObsKind(bad), Verdict: Broken, Seq: 5, Subject: bad, Predicate: bad, By: ByDisk, Reason: bad}}}}, Options{})
	out := render(t, r)
	if out == "" {
		t.Fatal("nothing was printed")
	}
	for _, c := range out {
		if c != '\n' && (c < ' ' || c == 0x7f || c == 0x202e) {
			t.Fatalf("control character %U in %q", c, out)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "gnp") {
			t.Errorf("a value started a line of its own: %q", line)
		}
	}
}

// A group with many findings prints a few and says how many it left out.
func TestText_CutsALongGroup(t *testing.T) {
	var ss []Session
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		ss = append(ss, Session{ID: "sess-" + id, Known: []Knowledge{know(FollowLeave)}, Told: []Exposure{told(3)}, Saw: []Observation{saw(5, Broken)}})
	}
	out := render(t, Judge(ss, Options{}))
	if strings.Contains(out, "sess-f") || !strings.Contains(out, "and 3 more") || !strings.Contains(out, "6 sessions") {
		t.Errorf("want three sessions printed of six and the rest counted\n%s", out)
	}
}

func TestJSON_RoundTripsWithNoNullList(t *testing.T) {
	r := sample()
	var b bytes.Buffer
	if err := r.JSON(&b); err != nil {
		t.Fatal(err)
	}
	var back Report
	if err := json.Unmarshal(b.Bytes(), &back); err != nil {
		t.Fatalf("%v in %q", err, b.String())
	}
	if back.V != ReportVersion || !reflect.DeepEqual(back, r) {
		t.Errorf("the report did not survive its own encoding\n%s", b.String())
	}
	var empty bytes.Buffer
	if err := Judge(nil, Options{}).JSON(&empty); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{`"groups": []`, `"rows": []`, `"totals": [`} {
		if !strings.Contains(empty.String(), k) {
			t.Errorf("no %s in %s", k, empty.String())
		}
	}
	// G is null when the graph held none; A and D are lists.
	if !strings.Contains(b.String(), `"g": null`) || strings.Contains(b.String(), `"a": null`) || strings.Contains(b.String(), `"d": null`) {
		t.Errorf("want g null for the blindspot and no null list\n%s", b.String())
	}
}

// TestText_EachLineSaysWhichRecordItIsOf: a page and this text call the three
// records by the same letters, so a row reads the same wherever it is shown.
func TestText_EachLineSaysWhichRecordItIsOf(t *testing.T) {
	if got := []Kind{KindG, KindA, KindD}; !reflect.DeepEqual(got, []Kind{"G", "A", "D"}) {
		t.Fatalf("the kinds are %q, want G, A and D", got)
	}
	got := render(t, Judge(one(Session{Known: []Knowledge{know(FollowLeave)}, Told: []Exposure{told(3)}, Saw: []Observation{saw(5, Broken)}}), Options{}))
	for _, want := range []string{"\n   G  DECLARED rule", "\n     A  st3 on", "\n     D  broken at"} {
		if !strings.Contains(got, want) {
			t.Errorf("no line %q in\n%s", want, got)
		}
	}
}
