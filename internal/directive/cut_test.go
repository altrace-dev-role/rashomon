package directive

import (
	"errors"
	"slices"
	"testing"
)

// cutParent is a record's parentUuid value: null for a root, else the uuid.
// The record lines of the CMP1 tests are in the form the real pass reads.
func cutParent(parent string) string {
	if parent == "" {
		return "null"
	}
	return `"` + parent + `"`
}

// cutUser is a line the person typed.
func cutUser(uuid, parent, text string) string {
	return `{"type":"user","uuid":"` + uuid + `","parentUuid":` + cutParent(parent) +
		`,"origin":{"kind":"human"},"message":{"role":"user","content":"` + text + `"}}`
}

// cutAsst is an assistant record.
func cutAsst(uuid, parent string) string {
	return `{"type":"assistant","uuid":"` + uuid + `","parentUuid":` + cutParent(parent) +
		`,"message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`
}

// cutRow is a compact_boundary row.
func cutRow(uuid string) string {
	return `{"type":"system","subtype":"compact_boundary","uuid":"` + uuid + `","parentUuid":null,"content":"Conversation compacted"}`
}

// cutSummary is the summary record Claude Code writes after a row.
func cutSummary(uuid, parent string) string {
	return `{"type":"user","uuid":"` + uuid + `","parentUuid":` + cutParent(parent) +
		`,"isCompactSummary":true,"message":{"role":"user","content":"a summary"}}`
}

// cutAttach is an attachment record, one a hook leaves behind.
func cutAttach(uuid, parent string) string {
	return `{"type":"attachment","uuid":"` + uuid + `","parentUuid":` + cutParent(parent) + `,"attachment":{"type":"hook_success"}}`
}

// TestCMP1_TheCutIsTheFilesEndKeyedByItsLastRecord: Reading.Cut is where a
// compact start cuts, and the key it briefs under. Claude Code writes a
// compaction's row only after its start hooks have run, so the cut is the end
// of the file, one past its last line with blank lines and lines that are not
// JSON counted, keyed by the uuid of the last record kept: a user, assistant,
// system or attachment record that has a uuid. The one exception is a last
// compact_boundary with no assistant record and no typed line after it, which
// is this compaction's own row and stays the cut, as Reading.Boundary. A file
// with no kept record has no cut. Break: cut at the last row, key by a record
// that is not the last kept, count lines from 0, skip the blank ones, or drop
// the exception, and this fails.
func TestCMP1_TheCutIsTheFilesEndKeyedByItsLastRecord(t *testing.T) {
	for _, c := range []struct {
		name  string
		lines []string
		want  Boundary
	}{
		{"no row: the end of the file, keyed by its last record", []string{
			cutUser("u1", "", "one"), cutAsst("a1", "u1"), cutUser("u2", "a1", "two"),
		}, Boundary{UUID: "u2", Line: 4}},
		{"blank lines and lines that are not JSON count", []string{
			cutUser("u1", "", "one"), "", "not json", cutAsst("a1", "u1"),
		}, Boundary{UUID: "a1", Line: 5}},
		{"a record with no uuid is not the key", []string{
			cutUser("u1", "", "one"), cutAsst("a1", "u1"), `{"type":"assistant","message":{"role":"assistant"}}`,
		}, Boundary{UUID: "a1", Line: 4}},
		{"a row last is the cut", []string{
			cutUser("u1", "", "one"), cutAsst("a1", "u1"), cutRow("b1"),
		}, Boundary{UUID: "b1", Line: 3}},
		{"a row and only its summary and an attachment after it is the cut", []string{
			cutUser("u1", "", "one"), cutAsst("a1", "u1"), cutRow("b1"), cutSummary("s1", "b1"), cutAttach("t1", "s1"),
		}, Boundary{UUID: "b1", Line: 3}},
		{"an assistant record after the row moves the cut to the end", []string{
			cutUser("u1", "", "one"), cutAsst("a1", "u1"), cutRow("b1"), cutSummary("s1", "b1"), cutAsst("a2", "s1"),
		}, Boundary{UUID: "a2", Line: 6}},
		{"a typed line after the row moves the cut to the end", []string{
			cutUser("u1", "", "one"), cutAsst("a1", "u1"), cutRow("b1"), cutSummary("s1", "b1"), cutUser("u2", "s1", "two"),
		}, Boundary{UUID: "u2", Line: 6}},
		{"a later row with nothing after it is the cut", []string{
			cutUser("u1", "", "one"), cutAsst("a1", "u1"), cutRow("b1"), cutSummary("s1", "b1"),
			cutUser("u2", "s1", "two"), cutAsst("a2", "u2"), cutRow("b2"),
		}, Boundary{UUID: "b2", Line: 7}},
		{"a later conversation after the last row moves the cut to the end", []string{
			cutUser("u1", "", "one"), cutAsst("a1", "u1"), cutRow("b1"), cutSummary("s1", "b1"),
			cutUser("u2", "s1", "two"), cutAsst("a2", "u2"), cutRow("b2"), cutSummary("s2", "b2"), cutAsst("a3", "s2"),
		}, Boundary{UUID: "a3", Line: 10}},
		{"no kept record, no cut", []string{
			`{"type":"summary","summary":"a title","leafUuid":"z1"}`,
		}, Boundary{}},
	} {
		got, err := ReadAt(writeTranscript(t, c.lines...), ctx1Cap)
		if err != nil {
			t.Errorf("%s: ReadAt: %v", c.name, err)
			continue
		}
		if got.Cut != c.want {
			t.Errorf("%s: Cut = %+v, want %+v", c.name, got.Cut, c.want)
		}
	}
}

// TestCMP1_TheWindowIsWhatTheLastCompactionRemoved: Reading.Window is the
// uuid of every record kept between the compact_boundary before the last and
// the last one, in file order, and no record before the one it follows. A
// uuid the file holds twice is left out, so a repeat can never stand for
// another compaction's record and a briefing owed is given again. With no
// compact_boundary there is no window. Break: start the window at the file's
// start, include the earlier row, keep a repeated uuid, or end it at the last
// record of the file, and this fails.
func TestCMP1_TheWindowIsWhatTheLastCompactionRemoved(t *testing.T) {
	for _, c := range []struct {
		name  string
		lines []string
		want  []string
	}{
		{"no row, no window", []string{
			cutUser("u1", "", "one"), cutAsst("a1", "u1"),
		}, nil},
		{"one row: every record before it", []string{
			cutUser("u1", "", "one"), cutAsst("a1", "u1"), cutUser("u2", "a1", "two"), cutRow("b1"), cutSummary("s1", "b1"),
		}, []string{"u1", "a1", "u2"}},
		{"two rows: the records between them, neither row, and none after", []string{
			cutUser("u1", "", "one"), cutAsst("a1", "u1"), cutRow("b1"), cutSummary("s1", "b1"),
			cutUser("u2", "s1", "two"), cutAsst("a2", "u2"), cutRow("b2"), cutSummary("s2", "b2"), cutAsst("a3", "s2"),
		}, []string{"s1", "u2", "a2"}},
		{"a uuid held twice is left out, both records", []string{
			cutUser("u1", "", "one"), cutAsst("a1", "u1"), cutUser("u2", "a1", "two"), cutAsst("a1", "u2"), cutRow("b1"),
		}, []string{"u1", "u2"}},
		{"a row with no record before it, no window", []string{
			cutRow("b1"), cutSummary("s1", "b1"), cutUser("u1", "s1", "one"),
		}, nil},
	} {
		got, err := ReadAt(writeTranscript(t, c.lines...), ctx1Cap)
		if err != nil {
			t.Errorf("%s: ReadAt: %v", c.name, err)
			continue
		}
		if !slices.Equal(got.Window, c.want) {
			t.Errorf("%s: Window = %q, want %q", c.name, got.Window, c.want)
		}
	}
}

// TestCMP1_AFileWithNoMarkHasNoCutAndNoWindow: a transcript whose user
// records carry no origin key is refused (ErrNoMark), and the Reading it
// returns beside the refusal names no cut and no window, so a start that
// ignored the error would brief nothing. Break: return the cut of a file the
// pass refused, and this fails.
func TestCMP1_AFileWithNoMarkHasNoCutAndNoWindow(t *testing.T) {
	got, err := ReadAt(writeTranscript(t,
		`{"type":"user","uuid":"u1","parentUuid":null,"message":{"role":"user","content":"one"}}`,
		cutRow("b1"),
	), ctx1Cap)
	if !errors.Is(err, ErrNoMark) {
		t.Fatalf("ReadAt error = %v, want ErrNoMark", err)
	}
	if got.Cut != (Boundary{}) || got.Window != nil {
		t.Errorf("Cut = %+v, Window = %q; want neither beside ErrNoMark", got.Cut, got.Window)
	}
}
