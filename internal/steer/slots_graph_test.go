package steer

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// TestGS3_TheLineRecordsAGraphLineAsFlatArrays (card GRAPH-SLOT1): a graph
// line's slot is one object of flat arrays and counts, keys sorted, so the
// delivered-set reader finds its knowledge ids with jsonscan; the record
// form (record scope v4) holds the path as its keyed digest, each list as
// its count and the ids and clause as they are. The two forms of INC-212's
// line, the slot's record and the rendered sentence, are logged side by
// side: the owner's "show me both before it is used".
func TestGS3_TheLineRecordsAGraphLineAsFlatArrays(t *testing.T) {
	know := slot.NewKnowledgeLine(slot.KnowledgeFact{Kind: slot.KnowledgeLesson, ID: "les:INC-212",
		Path:   "../acme-ops/jobs/purge_sessions.py",
		Clause: "the nightly purge deletes public.sessions by created_at + SESSION_TTL_SECONDS, so a session-lifetime change changes the purge predicate too",
		Source: "incidents/INC-212.md"})
	code := slot.NewCodeLine(slot.CodeFact{Path: "../acme-ops/jobs/purge_sessions.py", Names: []slot.Ident{"run"},
		Consts:  []slot.ConstFact{{Name: "BATCH", Value: 500}},
		Writes:  []slot.TableRef{{Table: "public.sessions", Cols: []slot.Ident{"created_at"}}},
		Imports: []slot.Ident{"auth.sessions"}, Lessons: []slot.KnowledgeID{"les:INC-212"}})
	m, err := render.New(pattern.TaskPreflight, render.NewGraphBinding("C1", 2, 9, []slot.GraphLine{code, know}))
	if err != nil {
		t.Fatal(err)
	}
	got, err := slotsOf(m)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(m.Text(), "\n")[1:] {
		t.Logf("rendered line: %s", line)
	}
	for _, name := range []string{"line1", "line2"} {
		t.Logf("slot record %s: %s", name, got[name])
	}
	wantCode := `{"calls":[],"clause":"","consumers":[],"counts":{"calls":0,"consts":0,"consumers":0,"imports":0,"lessons":0,"names":0,"readers":0,"reads":0,"records":0,"writers":0,"writes":0},` +
		`"digest":"","id":"","imports":["auth.sessions"],"kind":"code","lessons":["les:INC-212"],"names":["run","BATCH"],` +
		`"path":"../acme-ops/jobs/purge_sessions.py","readers":[],"reads":[],"records":[],"role":"","source":"","source_digest":"","table":"","writers":[],"writes":["public.sessions"]}`
	if string(got["line1"]) != wantCode {
		t.Errorf("line1 = %s\nwant %s", got["line1"], wantCode)
	}
	wantKnow := `{"calls":[],"clause":"the nightly purge deletes public.sessions by created_at + SESSION_TTL_SECONDS, so a session-lifetime change changes the purge predicate too",` +
		`"consumers":[],"counts":{"calls":0,"consts":0,"consumers":0,"imports":0,"lessons":0,"names":0,"readers":0,"reads":0,"records":0,"writers":0,"writes":0},` +
		`"digest":"","id":"les:INC-212","imports":[],"kind":"lesson","lessons":[],"names":[],"path":"../acme-ops/jobs/purge_sessions.py",` +
		`"readers":[],"reads":[],"records":[],"role":"","source":"incidents/INC-212.md","source_digest":"","table":"","writers":[],"writes":[]}`
	if string(got["line2"]) != wantKnow {
		t.Errorf("line2 = %s\nwant %s", got["line2"], wantKnow)
	}
	if string(got["line3"]) != string(got["line5"]) || !strings.HasPrefix(string(got["line3"]), `{"calls":[],"clause":"","consumers":[],"counts":`) {
		t.Errorf("an empty line slot = %s", got["line3"])
	}
	if string(got["rev"]) != `"C1"` || string(got["matched"]) != "2" || string(got["reached"]) != "9" {
		t.Errorf("header slots = %s %s %s", got["rev"], got["matched"], got["reached"])
	}
	// The record form: digests and counts, no path and no name.
	digest := func(string) string { return strings.Repeat("0", 64) }
	rec, err := render.New(pattern.TaskPreflight, render.NewGraphBinding("C1", 2, 9, []slot.GraphLine{
		boundGraph(t, code).Record(digest), boundGraph(t, know).Record(digest)}))
	if err != nil {
		t.Fatalf("record form: %v", err)
	}
	recSlots, err := slotsOf(rec)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("record-scope v4 line1: %s", recSlots["line1"])
	t.Logf("record-scope v4 line2: %s", recSlots["line2"])
	var l1 struct {
		Path, Digest string
		Names        []string
		Counts       map[string]int
		Lessons      []string
	}
	if err := json.Unmarshal(recSlots["line1"], &l1); err != nil {
		t.Fatal(err)
	}
	if l1.Path != "" || l1.Digest != strings.Repeat("0", 64) || len(l1.Names) != 0 || l1.Counts["names"] != 1 || l1.Counts["consts"] != 1 ||
		l1.Counts["writes"] != 1 || len(l1.Lessons) != 1 {
		t.Errorf("record form line1 = %+v", l1)
	}
	if !strings.Contains(string(recSlots["line2"]), `"path":""`) || !strings.Contains(string(recSlots["line2"]), `"source_digest":"`+strings.Repeat("0", 64)+`"`) {
		t.Errorf("record form line2 = %s", recSlots["line2"])
	}
}

// TestGS3_ANotKnownLineRecordsItsKindAlone (W-M1.38): the not-known line
// names no path, name or record, so the steer line records its kind alone
// in both forms, and it is no graph kind a compliance predicate judges:
// it is a statement of what the brief does not know, owed no label.
func TestGS3_ANotKnownLineRecordsItsKindAlone(t *testing.T) {
	nk := slot.NewNotKnownLine(slot.NotKnownFact{Unknown: []string{slot.UnknownUnit, slot.UnknownTarget}})
	code := slot.NewCodeLine(slot.CodeFact{Path: "jobs/purge_sessions.py", Names: []slot.Ident{"run"}})
	if slices.Contains(GraphKinds(), Kind(slot.KindNotKnown)) {
		t.Error("the not-known line is a graph kind")
	}
	if preds, ok := Compliance(Kind(slot.KindNotKnown)); ok {
		t.Errorf("the not-known line has compliance predicates %v", preds)
	}
	want := `{"calls":[],"clause":"","consumers":[],"counts":{"calls":0,"consts":0,"consumers":0,"imports":0,"lessons":0,"names":0,"readers":0,"reads":0,"records":0,"writers":0,"writes":0},` +
		`"digest":"","id":"","imports":[],"kind":"not-known","lessons":[],"names":[],"path":"","readers":[],"reads":[],"records":[],"role":"","source":"","source_digest":"","table":"","writers":[],"writes":[]}`
	digest := func(string) string { return strings.Repeat("0", 64) }
	for _, form := range []struct {
		name  string
		lines []slot.GraphLine
	}{
		{"text", []slot.GraphLine{nk, code}},
		{"record", []slot.GraphLine{boundGraph(t, nk).Record(digest), boundGraph(t, code).Record(digest)}},
	} {
		m, err := render.New(pattern.TaskPreflight, render.NewGraphBinding("C1", 1, 2, form.lines))
		if err != nil {
			t.Fatalf("%s form: %v", form.name, err)
		}
		got, err := slotsOf(m)
		if err != nil {
			t.Fatal(err)
		}
		if string(got["line1"]) != want {
			t.Errorf("%s form line1 = %s\nwant %s", form.name, got["line1"], want)
		}
		if lines := strings.Split(m.Text(), "\n"); len(lines) < 3 || lines[1] != "not known: the unit to change, the file to change" {
			t.Errorf("%s form text %q", form.name, lines)
		}
	}
}

// boundGraph is l as a message holds it.
func boundGraph(t *testing.T, l slot.GraphLine) slot.GraphLine {
	t.Helper()
	v, err := slot.Bind(l)
	if err != nil {
		t.Fatal(err)
	}
	return v.(slot.GraphLine)
}

// TestCONTRACT1_TheSteerLineRecordsItsEndsAndNotItsName: a contract
// line's slot is the table line's shape and no new key: its kind,
// its providers under writers and its users under readers, and its
// lessons. The contract's own name is in the rendered sentence and in no
// key of the record, and the record form (record scope v4) holds each end
// as a count and no name at all. It is no graph kind and states no
// requirement.
func TestCONTRACT1_TheSteerLineRecordsItsEndsAndNotItsName(t *testing.T) {
	c := slot.NewContractLine(slot.ContractFact{Kind: slot.ContractEvent, Name: "invoice.paid",
		Providers: []slot.Ident{"src/events.publishInvoicePaid"},
		Users:     []slot.Ident{slot.Elsewhere("org/notifications-service", "src/listen.listen")},
		Lessons:   []slot.KnowledgeID{"les:INC-9"}})
	if slices.Contains(GraphKinds(), Kind(slot.KindContract)) {
		t.Error("the contract line is a graph kind")
	}
	if preds, ok := Compliance(Kind(slot.KindContract)); ok {
		t.Errorf("the contract line has compliance predicates %v", preds)
	}
	counts := func(writers, readers int) string {
		return `"counts":{"calls":0,"consts":0,"consumers":0,"imports":0,"lessons":0,"names":0,"readers":` + string(rune('0'+readers)) +
			`,"reads":0,"records":0,"writers":` + string(rune('0'+writers)) + `,"writes":0},`
	}
	digest := func(string) string { return strings.Repeat("0", 64) }
	for _, form := range []struct {
		name, want, text string
		line             slot.GraphLine
	}{
		{"text", `{"calls":[],"clause":"","consumers":[],` + counts(0, 0) +
			`"digest":"","id":"","imports":[],"kind":"contract","lessons":["les:INC-9"],"names":[],"path":"",` +
			`"readers":["org/notifications-service#src/listen.listen"],"reads":[],"records":[],"role":"","source":"","source_digest":"","table":"",` +
			`"writers":["src/events.publishInvoicePaid"],"writes":[]}`,
			"event 'invoice.paid' is published by 'src/events.publishInvoicePaid'; is subscribed to by 'src/listen.listen' in repo 'org/notifications-service'; INC-9 applies", c},
		{"record", `{"calls":[],"clause":"","consumers":[],` + counts(1, 1) +
			`"digest":"","id":"","imports":[],"kind":"contract","lessons":["les:INC-9"],"names":[],"path":"",` +
			`"readers":[],"reads":[],"records":[],"role":"","source":"","source_digest":"","table":"","writers":[],"writes":[]}`,
			"an event on record is published by 1 publishers; is subscribed to by 1 subscribers; INC-9 applies", boundGraph(t, c).Record(digest)},
	} {
		m, err := render.New(pattern.TaskPreflight, render.NewGraphBinding("C1", 1, 2, []slot.GraphLine{form.line}))
		if err != nil {
			t.Fatalf("%s form: %v", form.name, err)
		}
		got, err := slotsOf(m)
		if err != nil {
			t.Fatal(err)
		}
		if string(got["line1"]) != form.want {
			t.Errorf("%s form line1 = %s\nwant %s", form.name, got["line1"], form.want)
		}
		if strings.Contains(string(got["line1"]), "invoice.paid") {
			t.Errorf("%s form records the contract's name: %s", form.name, got["line1"])
		}
		if lines := strings.Split(m.Text(), "\n"); len(lines) != 2 || lines[1] != form.text {
			t.Errorf("%s form text %q", form.name, lines)
		}
	}
}
