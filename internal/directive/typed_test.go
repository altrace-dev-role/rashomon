package directive

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// ctx1Cap is a read cap far over every transcript these tests write.
const ctx1Cap = 1 << 30

// TestCTX1_TypedLinesCarryTheHumanMark: a record is a typed line
// (CTX-COMPACT1 4.1, E4) when it is a user record with origin kind human,
// not isMeta, isSidechain or isCompactSummary, whose content is a string or
// text and image parts joined by a line end; or a queued_command attachment,
// not isMeta, with its own origin kind human. A tool_result part, another
// origin kind or none is not. A queued prompt and its delivered copy with no
// agent record between are read once (E33, A16). A command tag is passed
// over and counted; a pasted block is not (P11). Break: read by role and not
// by the mark, read a tool result, drop the guard or let it span an agent
// record, or pass over every opening "<", and this fails.
func TestCTX1_TypedLinesCarryTheHumanMark(t *testing.T) {
	for _, row := range []struct {
		name   string
		lines  []string
		want   []Typed
		counts Counts
	}{
		{"a typed string is read", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
			`{"type":"user","uuid":"u2","parentUuid":"a1","origin":{"kind":"human"},"message":{"role":"user","content":"second words"}}`,
		}, []Typed{{"first words", 1}, {"second words", 3}}, Counts{Read: 2, End: EndRoot}},
		{"isMeta is not typed", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"user","uuid":"u2","parentUuid":"u1","origin":{"kind":"human"},"message":{"role":"user","content":"meta words"},"isMeta":true}`,
		}, []Typed{{"first words", 1}}, Counts{Read: 1, End: EndRoot}},
		{"isSidechain is not typed", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"user","uuid":"u2","parentUuid":"u1","origin":{"kind":"human"},"message":{"role":"user","content":"side words"},"isSidechain":true}`,
		}, []Typed{{"first words", 1}}, Counts{Read: 1, End: EndRoot}},
		{"isCompactSummary is not typed", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"user","uuid":"u2","parentUuid":"u1","origin":{"kind":"human"},"message":{"role":"user","content":"summary words"},"isCompactSummary":true}`,
		}, []Typed{{"first words", 1}}, Counts{Read: 1, End: EndRoot}},
		{"another origin kind is not typed", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"user","uuid":"u2","parentUuid":"u1","origin":{"kind":"peer"},"message":{"role":"user","content":"peer words"}}`,
		}, []Typed{{"first words", 1}}, Counts{Read: 1, End: EndRoot}},
		{"no origin key is not typed", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"user","uuid":"u2","parentUuid":"u1","message":{"role":"user","content":"bare words"}}`,
		}, []Typed{{"first words", 1}}, Counts{Read: 1, End: EndRoot}},
		{"text and image parts are joined by a line end", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"user","uuid":"u2","parentUuid":"u1","origin":{"kind":"human"},"message":{"role":"user","content":[{"type":"text","text":"paint the fence"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"iVBORw0KGgo"}},{"type":"text","text":"before the rain"}]}}`,
		}, []Typed{{"first words", 1}, {"paint the fence\nbefore the rain", 2}}, Counts{Read: 2, End: EndRoot}},
		{"a tool_result part is not typed", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"user","uuid":"u2","parentUuid":"u1","origin":{"kind":"human"},"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}}`,
		}, []Typed{{"first words", 1}}, Counts{Read: 1, End: EndRoot}},
		{"a text part beside a tool_result is not typed", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"user","uuid":"u2","parentUuid":"u1","origin":{"kind":"human"},"message":{"role":"user","content":[{"type":"text","text":"look here"},{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}}`,
		}, []Typed{{"first words", 1}}, Counts{Read: 1, End: EndRoot}},
		{"a queued prompt with its own human origin is read", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
			`{"type":"attachment","uuid":"q1","parentUuid":"a1","attachment":{"type":"queued_command","prompt":"sweep the porch","origin":{"kind":"human"}}}`,
		}, []Typed{{"first words", 1}, {"sweep the porch", 3}}, Counts{Read: 2, End: EndRoot}},
		{"a queued prompt in parts is read", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
			`{"type":"attachment","uuid":"q1","parentUuid":"a1","attachment":{"type":"queued_command","prompt":[{"type":"text","text":"sweep the porch"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"iVBORw0KGgo"}}],"origin":{"kind":"human"}}}`,
		}, []Typed{{"first words", 1}, {"sweep the porch", 3}}, Counts{Read: 2, End: EndRoot}},
		{"a queued prompt marked isMeta is not typed", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
			`{"type":"attachment","uuid":"q1","parentUuid":"a1","attachment":{"type":"queued_command","prompt":"sweep the porch","origin":{"kind":"human"},"isMeta":true}}`,
		}, []Typed{{"first words", 1}}, Counts{Read: 1, End: EndRoot}},
		{"a queued prompt with no origin of its own is not typed", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
			`{"type":"attachment","uuid":"q1","parentUuid":"a1","origin":{"kind":"human"},"attachment":{"type":"queued_command","prompt":"sweep the porch"}}`,
		}, []Typed{{"first words", 1}}, Counts{Read: 1, End: EndRoot}},
		{"a delivered copy of a queued prompt is read once", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
			`{"type":"attachment","uuid":"q1","parentUuid":"a1","attachment":{"type":"queued_command","prompt":"sweep the porch","origin":{"kind":"human"}}}`,
			`{"type":"user","uuid":"u2","parentUuid":"q1","origin":{"kind":"human"},"message":{"role":"user","content":"sweep the porch"}}`,
		}, []Typed{{"first words", 1}, {"sweep the porch", 3}}, Counts{Read: 2, Delivered: 1, End: EndRoot}},
		{"an agent record between makes the copy a new prompt", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
			`{"type":"attachment","uuid":"q1","parentUuid":"a1","attachment":{"type":"queued_command","prompt":"sweep the porch","origin":{"kind":"human"}}}`,
			`{"type":"assistant","uuid":"a2","parentUuid":"q1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
			`{"type":"user","uuid":"u2","parentUuid":"a2","origin":{"kind":"human"},"message":{"role":"user","content":"sweep the porch"}}`,
		}, []Typed{{"first words", 1}, {"sweep the porch", 3}, {"sweep the porch", 5}}, Counts{Read: 3, End: EndRoot}},
		{"other words after a queued prompt are read", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
			`{"type":"attachment","uuid":"q1","parentUuid":"a1","attachment":{"type":"queued_command","prompt":"sweep the porch","origin":{"kind":"human"}}}`,
			`{"type":"user","uuid":"u2","parentUuid":"q1","origin":{"kind":"human"},"message":{"role":"user","content":"rake the leaves"}}`,
		}, []Typed{{"first words", 1}, {"sweep the porch", 3}, {"rake the leaves", 4}}, Counts{Read: 3, End: EndRoot}},
		{"a command tag is passed over and counted", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"user","uuid":"u2","parentUuid":"u1","origin":{"kind":"human"},"message":{"role":"user","content":"<command-name>/status</command-name>"}}`,
		}, []Typed{{"first words", 1}}, Counts{Read: 1, Command: 1, End: EndRoot}},
		{"a command tag after spaces is passed over", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"user","uuid":"u2","parentUuid":"u1","origin":{"kind":"human"},"message":{"role":"user","content":"  <command-message>status</command-message>"}}`,
		}, []Typed{{"first words", 1}}, Counts{Read: 1, Command: 1, End: EndRoot}},
		{"a pasted block then typed words is read", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"user","uuid":"u2","parentUuid":"u1","origin":{"kind":"human"},"message":{"role":"user","content":"<paste>a long log</paste> always sweep the porch first"}}`,
		}, []Typed{{"first words", 1}, {"<paste>a long log</paste> always sweep the porch first", 2}}, Counts{Read: 2, End: EndRoot}},
	} {
		got, counts, err := ReadTyped(writeTranscript(t, row.lines...), ctx1Cap)
		if err != nil || !slices.Equal(got, row.want) || counts != row.counts {
			t.Errorf("%s: ReadTyped = %+v, %+v, %v; want %+v, %+v", row.name, got, counts, err, row.want, row.counts)
		}
	}
}

// TestCTX1_TheWalkFollowsTheLiveChain: the walk (4.0) starts at the last
// kept record and follows parentUuid; at a compact_boundary it steps to the
// kept record just before it in file order and never reads
// logicalParentUuid. It ends at a root (a null parent, or a boundary with
// nothing kept before it), a dangling parent or a uuid met twice, and the
// typed lines off the walk are counted and not read: a rewound branch (E10,
// A14), the lines above a dangling parent or a cycle (E30), and the person's
// lines under a subagent's last record (E29). Two boundaries in a row are
// both crossed (E31), and a repeated uuid is counted, the newer record
// winning. Break: read in file order, follow logicalParentUuid, stop at a
// boundary, or keep the older of a repeated uuid, and this fails.
func TestCTX1_TheWalkFollowsTheLiveChain(t *testing.T) {
	for _, row := range []struct {
		name   string
		lines  []string
		want   []Typed
		counts Counts
	}{
		{"a dangling parent ends the walk", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
			`{"type":"user","uuid":"u2","parentUuid":"gone","origin":{"kind":"human"},"message":{"role":"user","content":"after the gap"}}`,
			`{"type":"assistant","uuid":"a2","parentUuid":"u2","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
		}, []Typed{{"after the gap", 3}}, Counts{Read: 1, OffChain: 1, End: EndDangling}},
		{"a cycle ends the walk", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"user","uuid":"u2","parentUuid":"u3","origin":{"kind":"human"},"message":{"role":"user","content":"second words"}}`,
			`{"type":"user","uuid":"u3","parentUuid":"u2","origin":{"kind":"human"},"message":{"role":"user","content":"third words"}}`,
		}, []Typed{{"second words", 2}, {"third words", 3}}, Counts{Read: 2, OffChain: 1, End: EndCycle}},
		{"a rewound branch is off the chain", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
			`{"type":"user","uuid":"u2","parentUuid":"a1","origin":{"kind":"human"},"message":{"role":"user","content":"abandoned words"}}`,
			`{"type":"assistant","uuid":"a2","parentUuid":"u2","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
			`{"type":"user","uuid":"u3","parentUuid":"a1","origin":{"kind":"human"},"message":{"role":"user","content":"live words"}}`,
			`{"type":"assistant","uuid":"a3","parentUuid":"u3","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
		}, []Typed{{"first words", 1}, {"live words", 5}}, Counts{Read: 2, OffChain: 1, End: EndRoot}},
		{"a subagent's last record leaves the person's lines off", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
			`{"type":"user","uuid":"s1","parentUuid":null,"message":{"role":"user","content":"sub task words"},"isSidechain":true}`,
			`{"type":"assistant","uuid":"s2","parentUuid":"s1","isSidechain":true,"message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
		}, nil, Counts{OffChain: 1, End: EndRoot}},
		{"a boundary crosses in file order, never by logicalParentUuid", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
			`{"type":"user","uuid":"u2","parentUuid":"a1","origin":{"kind":"human"},"message":{"role":"user","content":"left words"}}`,
			`{"type":"user","uuid":"u3","parentUuid":"a1","origin":{"kind":"human"},"message":{"role":"user","content":"right words"}}`,
			`{"type":"assistant","uuid":"a3","parentUuid":"u3","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
			`{"type":"system","subtype":"compact_boundary","uuid":"b1","parentUuid":null,"logicalParentUuid":"u2","content":"Conversation compacted"}`,
			`{"type":"user","uuid":"u4","parentUuid":"b1","origin":{"kind":"human"},"message":{"role":"user","content":"after words"}}`,
		}, []Typed{{"first words", 1}, {"right words", 4}, {"after words", 7}}, Counts{Read: 3, OffChain: 1, End: EndRoot}},
		{"two boundaries in a row are crossed both", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
			`{"type":"system","subtype":"compact_boundary","uuid":"b1","parentUuid":null,"content":"Conversation compacted"}`,
			`{"type":"system","subtype":"compact_boundary","uuid":"b2","parentUuid":null,"content":"Conversation compacted"}`,
			`{"type":"user","uuid":"u2","parentUuid":"b2","origin":{"kind":"human"},"message":{"role":"user","content":"after words"}}`,
		}, []Typed{{"first words", 1}, {"after words", 5}}, Counts{Read: 2, End: EndRoot}},
		{"a boundary as the first kept record is a root", []string{
			`{"type":"summary","summary":"a title","leafUuid":"z1"}`,
			`{"type":"system","subtype":"compact_boundary","uuid":"b1","parentUuid":null,"content":"Conversation compacted"}`,
			`{"type":"user","uuid":"u1","parentUuid":"b1","origin":{"kind":"human"},"message":{"role":"user","content":"after words"}}`,
		}, []Typed{{"after words", 3}}, Counts{Read: 1, End: EndRoot}},
		{"a boundary as the last record is crossed", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
			`{"type":"system","subtype":"compact_boundary","uuid":"b1","parentUuid":null,"content":"Conversation compacted"}`,
		}, []Typed{{"first words", 1}}, Counts{Read: 1, End: EndRoot}},
		{"a repeated uuid is counted and the newer wins", []string{
			`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
			`{"type":"user","uuid":"u2","parentUuid":"u1","origin":{"kind":"human"},"message":{"role":"user","content":"old words"}}`,
			`{"type":"user","uuid":"u2","parentUuid":"u1","origin":{"kind":"human"},"message":{"role":"user","content":"new words"}}`,
			`{"type":"user","uuid":"u3","parentUuid":"u2","origin":{"kind":"human"},"message":{"role":"user","content":"last words"}}`,
		}, []Typed{{"first words", 1}, {"new words", 3}, {"last words", 4}}, Counts{Read: 3, OffChain: 1, DupUUIDs: 1, End: EndRoot}},
	} {
		got, counts, err := ReadTyped(writeTranscript(t, row.lines...), ctx1Cap)
		if err != nil || !slices.Equal(got, row.want) || counts != row.counts {
			t.Errorf("%s: ReadTyped = %+v, %+v, %v; want %+v, %+v", row.name, got, counts, err, row.want, row.counts)
		}
	}
}

// TestCTX1_TheCapIsOnTheTextNotTheLine: a typed text of 64 KiB is read and
// one byte more is passed over and counted, as are two text parts of 32 KiB
// whose join runs past 64 KiB by its line end alone; a line of over a
// mebibyte, a pasted image beside a short text, is read, since the cap is on
// the text and not the line (4.1, E14, E34, A15). Break: cap the line, let
// the cap pass by a byte, or leave the line end out of the join, and this
// fails.
func TestCTX1_TheCapIsOnTheTextNotTheLine(t *testing.T) {
	exact := strings.Repeat("w", 65536)
	over := strings.Repeat("w", 65537)
	half := strings.Repeat("h", 32768)
	pix := strings.Repeat("A", 1048576)
	first := `{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"` + exact + `"}}`
	second := `{"type":"user","uuid":"u2","parentUuid":"u1","origin":{"kind":"human"},"message":{"role":"user","content":"` + over + `"}}`
	third := `{"type":"user","uuid":"u3","parentUuid":"u2","origin":{"kind":"human"},"message":{"role":"user","content":[{"type":"text","text":"` + half + `"},{"type":"text","text":"` + half + `"}]}}`
	fourth := `{"type":"user","uuid":"u4","parentUuid":"u3","origin":{"kind":"human"},"message":{"role":"user","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + pix + `"}},{"type":"text","text":"always keep the gate green"}]}}`
	got, counts, err := ReadTyped(writeTranscript(t, first, second, third, fourth), ctx1Cap)
	want := []Typed{{exact, 1}, {"always keep the gate green", 4}}
	if err != nil || !slices.Equal(got, want) || counts != (Counts{Read: 2, OverText: 2, End: EndRoot}) {
		t.Errorf("ReadTyped = %d lines, %+v, %v; want 2 lines and 2 over the text cap", len(got), counts, err)
	}
}

// TestCTX1_ALineOverTheCapIsReadPastToItsEnd: the line reader yields one
// line and no byte past its line feed; past its cap it stops with errLineCap
// before the line feed, and skipRest leaves the reader at the next line.
// Break: read past the line feed, let the cap pass, or skip one line too
// many or too few, and this fails.
func TestCTX1_ALineOverTheCapIsReadPastToItsEnd(t *testing.T) {
	long := strings.Repeat("x", 40) + "\nnext line\n"
	br := bufio.NewReaderSize(strings.NewReader(long), 16)
	capped := lineReader{br: br, max: 16}
	if _, err := io.ReadAll(&capped); !errors.Is(err, errLineCap) || !capped.over || capped.atEnd {
		t.Fatalf("a line of 41 bytes with a cap of 16: %v, over %v, at its end %v; want errLineCap, over, not at its end", err, capped.over, capped.atEnd)
	}
	if err := skipRest(br); err != nil {
		t.Fatalf("skipRest: %v", err)
	}
	if rest, err := br.ReadString('\n'); err != nil || rest != "next line\n" {
		t.Errorf("after skipRest the reader holds %q, %v; want the next line", rest, err)
	}
	short := bufio.NewReaderSize(strings.NewReader("short\nnext line\n"), 16)
	whole := lineReader{br: short, max: 16}
	got, err := io.ReadAll(&whole)
	if err != nil || string(got) != "short\n" || !whole.atEnd || whole.over {
		t.Errorf("a line under the cap reads %q, %v, at its end %v, over %v; want the line and its line feed", got, err, whole.atEnd, whole.over)
	}
	if rest, err := short.ReadString('\n'); err != nil || rest != "next line\n" {
		t.Errorf("after the short line the reader holds %q, %v; want the next line", rest, err)
	}
}

// TestCTX1_EveryLineIsCountedAndABadOneIsPassedOver: a blank line counts in
// the numbering; a line that is not JSON and a torn last line with no line
// feed are counted and passed over, and the rest is read (E21). Break: leave
// blank lines out of the count, stop at a bad line, or fail on a torn end,
// and this fails.
func TestCTX1_EveryLineIsCountedAndABadOneIsPassedOver(t *testing.T) {
	lines := []string{
		`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
		"",
		"not json at all",
		`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
		"",
		`{"type":"user","uuid":"u2","parentUuid":"a1","origin":{"kind":"human"},"message":{"role":"user","content":"second words"}}`,
		`{"type":"user","uuid":"u3","parentUuid":"u2","origin":{"kind":"human"},"message":{"role":"user","content":"torn wo`,
	}
	path := filepath.Join(t.TempDir(), "torn.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	got, counts, err := ReadTyped(path, ctx1Cap)
	want := []Typed{{"first words", 1}, {"second words", 6}}
	if err != nil || !slices.Equal(got, want) || counts != (Counts{Read: 2, BadLines: 2, End: EndRoot}) {
		t.Errorf("ReadTyped = %+v, %+v, %v; want %+v and 2 bad lines", got, counts, err, want)
	}
}

// TestCTX1_TheErrorSaysWhyNothingWasRead: nil for a file read, with the
// cap at its size too; ErrTooLarge with the cap a byte under the size;
// ErrNoMark when user records exist and no record carries an origin key,
// ReadAt still holding the boundary and the counts of the pass; nil with no
// user record, or with an origin key on a record of another type; a missing
// file is another error; a file with no kept record ends the walk empty
// (4.7, A17). Break: read past the cap, refuse at it, guess a mark, drop the
// boundary with ErrNoMark, or call a missing file too large, and this fails.
func TestCTX1_TheErrorSaysWhyNothingWasRead(t *testing.T) {
	one := writeTranscript(t, `{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`)
	info, err := os.Stat(one)
	if err != nil {
		t.Fatal(err)
	}
	if got, _, err := ReadTyped(one, info.Size()); err != nil || len(got) != 1 {
		t.Errorf("a file at its cap: %d lines, %v; want 1 line and nil", len(got), err)
	}
	under := info.Size() - 1
	if got, _, err := ReadTyped(one, under); !errors.Is(err, ErrTooLarge) || got != nil {
		t.Errorf("a file one byte over its cap: %+v, %v; want ErrTooLarge", got, err)
	}
	old := writeTranscript(t,
		`{"type":"user","uuid":"u1","parentUuid":null,"message":{"role":"user","content":"old client words"}}`,
		"not json at all",
		`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
		`{"type":"system","subtype":"compact_boundary","uuid":"b1","parentUuid":null,"content":"Conversation compacted"}`,
		`{"type":"user","uuid":"u2","parentUuid":"b1","message":{"role":"user","content":"more old words"}}`,
	)
	reading, err := ReadAt(old, ctx1Cap)
	if !errors.Is(err, ErrNoMark) || !reading.Found || reading.Boundary != (Boundary{UUID: "b1", Line: 4}) || reading.Counts != (Counts{BadLines: 1}) || reading.Directives != nil {
		t.Errorf("no origin key: %+v, %v; want ErrNoMark with b1 at line 4 and 1 bad line", reading, err)
	}
	if got, _, err := ReadTyped(old, ctx1Cap); !errors.Is(err, ErrNoMark) || got != nil {
		t.Errorf("ReadTyped with no origin key: %+v, %v; want ErrNoMark", got, err)
	}
	for _, row := range []struct {
		name  string
		lines []string
		end   string
	}{
		{"no user record", []string{`{"type":"assistant","uuid":"a1","parentUuid":null,"message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`}, EndRoot},
		{"an origin key on a record of another type", []string{`{"type":"user","uuid":"u1","parentUuid":null,"message":{"role":"user","content":"old client words"}}`, `{"type":"system","uuid":"s1","parentUuid":"u1","subtype":"note","origin":{"kind":"peer"}}`}, EndRoot},
		{"no kept record", []string{`{"type":"summary","summary":"a title","leafUuid":"z1"}`}, EndEmpty},
		{"a blank line only", nil, EndEmpty},
	} {
		got, counts, err := ReadTyped(writeTranscript(t, row.lines...), ctx1Cap)
		if err != nil || got != nil || counts != (Counts{End: row.end}) {
			t.Errorf("%s: %+v, %+v, %v; want nothing read, the walk ending %s, and nil", row.name, got, counts, err, row.end)
		}
	}
	gone := filepath.Join(t.TempDir(), "gone.jsonl")
	if _, _, err := ReadTyped(gone, ctx1Cap); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing file: %v; want a not-exist error", err)
	}
}

// TestCTX1_ReadAtNumbersLinesAsLastBoundaryDoes: on a file with blank lines
// and two boundaries, ReadAt's boundary is LastBoundary's, and the typed
// lines are numbered the same way (4.0, P8). Break: leave blank lines out of
// either count, or take the first boundary, and this fails.
func TestCTX1_ReadAtNumbersLinesAsLastBoundaryDoes(t *testing.T) {
	path := writeTranscript(t,
		`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"first words"}}`,
		"",
		`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
		`{"type":"system","subtype":"compact_boundary","uuid":"b1","parentUuid":null,"content":"Conversation compacted"}`,
		"",
		"",
		`{"type":"user","uuid":"u2","parentUuid":"b1","origin":{"kind":"human"},"message":{"role":"user","content":"second words"}}`,
		`{"type":"assistant","uuid":"a2","parentUuid":"u2","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
		`{"type":"system","subtype":"compact_boundary","uuid":"b2","parentUuid":null,"content":"Conversation compacted"}`,
		`{"type":"user","uuid":"u3","parentUuid":"b2","origin":{"kind":"human"},"message":{"role":"user","content":"third words"}}`,
	)
	reading, err := ReadAt(path, ctx1Cap)
	last, ok, lerr := LastBoundary(path, ctx1Cap)
	if err != nil || lerr != nil || !ok || !reading.Found || reading.Boundary != last || last != (Boundary{UUID: "b2", Line: 9}) {
		t.Errorf("ReadAt's boundary %+v (%v), LastBoundary's %+v (%v, %v); want b2 at line 9 from both", reading.Boundary, err, last, ok, lerr)
	}
	got, _, err := ReadTyped(path, ctx1Cap)
	want := []Typed{{"first words", 1}, {"second words", 7}, {"third words", 10}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ReadTyped = %+v, %v; want %+v", got, err, want)
	}
}

// TestCTX1_ADirectiveFromBeforeTheFirstCompactionComesBack: ReadAt over two
// compactions returns the directive typed before the first and the one typed
// between, with the last boundary; the briefing at that boundary quotes the
// first and counts the second, over 240 bytes, as withheld (E1, 4.6). Break:
// read only since the last boundary, cut a long clause, or drop it without
// counting it, and this fails.
func TestCTX1_ADirectiveFromBeforeTheFirstCompactionComesBack(t *testing.T) {
	long := "never rotate the signing keys on the archive host without a second person watching the console and a written note in the change log naming the key, the host, the hour and the reason, with a copy of the old public half kept in the vault beside the new one until the audit closes"
	second := `{"type":"user","uuid":"u2","parentUuid":"b1","origin":{"kind":"human"},"message":{"role":"user","content":"` + long + `"}}`
	path := writeTranscript(t,
		`{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"always run vet before merges"}}`,
		`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
		`{"type":"system","subtype":"compact_boundary","uuid":"b1","parentUuid":null,"content":"Conversation compacted"}`,
		second,
		`{"type":"assistant","uuid":"a2","parentUuid":"u2","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
		`{"type":"system","subtype":"compact_boundary","uuid":"b2","parentUuid":null,"content":"Conversation compacted"}`,
		`{"type":"user","uuid":"u3","parentUuid":"b2","origin":{"kind":"human"},"message":{"role":"user","content":"what is left on the list?"}}`,
	)
	reading, err := ReadAt(path, ctx1Cap)
	want := []Directive{{KindDirective, "always run vet before merges", 1, 0, 0, 0}, {KindDirective, long, 4, 0, 0, 0}}
	if err != nil || !slices.Equal(reading.Directives, want) || reading.Boundary != (Boundary{UUID: "b2", Line: 6}) {
		t.Fatalf("ReadAt = %+v, %v; want two directives and b2 at line 6", reading, err)
	}
	finding, ok := Briefing(reading.Directives, reading.Boundary, testDigest, 1)
	brief := head(0, 1) + "\n'always run vet before merges'"
	if !ok || finding.Message.Text() != brief {
		t.Errorf("the briefing reads\n%s\nwant\n%s", finding.Message.Text(), brief)
	}
}
