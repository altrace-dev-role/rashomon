package report

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// TestRedact_W7A2b_M2_ADeclaredLessonsIDIsDigested: the Lessons row names each
// lesson declared in the repository's .rashomon folder by its id, a word a
// person gave it, and --redact left the delivered notes as they were, so the
// overview printed the id whole. Under --redact no id survives, in the
// overview or the text; one id is one digest, so the row counts the distinct
// lessons as it did; a learned lesson's id, counted and never printed, stays;
// and the report it was made from keeps every id, its notes rebuilt and not
// shared.
// Break: leave Delivered as it is in redactAutosteer, or digest each id into
// the note's own Declared.
func TestRedact_W7A2b_M2_ADeclaredLessonsIDIsDigested(t *testing.T) {
	const host, inc = "deploy.corp.example", "INC-212"
	rep := ovA5()
	a := rep.Sessions[0].Autosteer
	a.Lessons = &AutosteerLessons{Approved: 1}
	first, second := ovNote("task-preflight", "preflight", 72), ovNote("task-preflight", "preflight", 90)
	first.Learned, first.Declared = []string{"L-0007"}, []string{host, host, inc}
	second.Declared = []string{inc}
	a.Delivered = append(a.Delivered, first, second)
	before := len(a.Delivered)

	flat := func(r *Report) string { return strings.Join(strings.Fields(ovRender(t, r)), " ") }
	const counted = "2 lessons declared in the repository's .rashomon folder were sent to the agent this session: "
	ovHas(t, "premise: the plain row names both", flat(rep), counted+host+" and "+inc+".")

	red := Redact(rep, []byte("install-key"))
	for name, out := range map[string]string{"overview": flat(red), "text": renderText(t, red)} {
		ovLacks(t, name+" under --redact", out, host, "corp.example", inc)
	}
	ovHas(t, "the redacted row counts the same lessons", flat(red), counted)

	notes := red.Sessions[0].Autosteer.Delivered
	if len(notes) != before {
		t.Fatalf("%d notes after --redact, want %d", len(notes), before)
	}
	got := notes[before-2]
	if len(got.Declared) != 3 || got.Declared[0] != got.Declared[1] || got.Declared[0] == got.Declared[2] {
		t.Errorf("declared = %v, want one digest for the id sent twice and another for the second id", got.Declared)
	}
	if notes[before-1].Declared[0] != got.Declared[2] {
		t.Errorf("one id digests to %q in one note and %q in another", got.Declared[2], notes[before-1].Declared[0])
	}
	if !slices.Equal(got.Learned, []string{"L-0007"}) || got.ID != first.ID || got.Title != first.Title || got.Seq != first.Seq {
		t.Errorf("the note's closed words changed: %+v", got)
	}
	// The report it was made from still names them: the notes and each one's
	// ids are rebuilt, never written through.
	if d := rep.Sessions[0].Autosteer.Delivered[before-2].Declared; !slices.Equal(d, []string{host, host, inc}) {
		t.Errorf("--redact wrote into the report it was made from: %v", d)
	}
	ovHas(t, "the plain row after --redact", flat(rep), counted+host+" and "+inc+".")
}

// TestRedact_W7A2b_M2_NoNotesStayAsTheyWere: the JSON form tells a session
// read with no note ("delivered": []) from one not read (null), so the rebuilt
// list keeps which it was, and a note that carried no declared lesson is
// unchanged.
// Break: return an empty list for a nil one in redactNotes.
func TestRedact_W7A2b_M2_NoNotesStayAsTheyWere(t *testing.T) {
	key := []byte("install-key")
	if got := redactNotes(nil, key); got != nil {
		t.Errorf("no list reads as %v, want nil", got)
	}
	if got := redactNotes([]AutosteerNote{}, key); got == nil || len(got) != 0 {
		t.Errorf("an empty list reads as %v, want an empty list", got)
	}
	plain := ovNote("claim-vs-record", "record check", 60)
	plain.Learned = []string{"L-0001"}
	got := redactNotes([]AutosteerNote{plain}, key)
	if len(got) != 1 || got[0].Declared != nil || !slices.Equal(got[0].Learned, plain.Learned) || got[0].ID != plain.ID {
		t.Errorf("a note with no declared lesson changed: %+v", got)
	}
	for _, a := range []*Autosteer{{}, {Delivered: []AutosteerNote{}}} {
		want, _ := json.Marshal(a)
		if b, _ := json.Marshal(redactAutosteer(a, key)); !strings.Contains(string(b), `"delivered":`+string(mustField(t, want, "delivered"))) {
			t.Errorf("delivered changed under --redact: %s, was %s", b, want)
		}
	}
}

// mustField is the raw JSON of key in the object b.
func mustField(t *testing.T, b []byte, key string) json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m[key]
}
