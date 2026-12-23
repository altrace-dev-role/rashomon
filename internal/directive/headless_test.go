package directive

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/jsonscan"
)

// sdkUser is the user record claude -p writes for a prompt its caller gave
// it: promptSource "sdk" and no origin key (results/t4, 31 transcripts).
func sdkUser(uuid, parent, text string) string {
	return `{"type":"user","uuid":"` + uuid + `","parentUuid":` + cutParent(parent) +
		`,"isSidechain":false,"promptSource":"sdk","message":{"role":"user","content":"` + text + `"},"entrypoint":"sdk-cli"}`
}

// bareUser is a user record with neither mark, as claude -p writes a
// command's output and a tool's result.
func bareUser(uuid, parent, text string) string {
	return `{"type":"user","uuid":"` + uuid + `","parentUuid":` + cutParent(parent) + `,"message":{"role":"user","content":"` + text + `"}}`
}

// headlessTyped is the typed lines and counts of a headless pass.
func headlessTyped(t *testing.T, lines ...string) ([]Typed, Counts, error) {
	t.Helper()
	ts, _, c, err := readPass(writeTranscript(t, lines...), ctx1Cap, sdkPaths())
	return ts, c, err
}

// TestHEADLESS2_ACallersPromptIsATypedLineWhereNoRecordHasAMark: a headless
// pass over a transcript with no origin key reads the user records whose
// promptSource is "sdk", a string or text parts, and no other: not one with
// no promptSource (a command's output), another promptSource, isMeta, a
// sidechain's, a compaction's summary, a tool result, or a record of another
// type. A prompt over 64 KiB is counted and not read, as a typed line's is
// (4.1). Break: read every user record, read by a promptSource of any value
// or on any record, drop one of the three flags, or read a text past the
// cap, and this fails.
func TestHEADLESS2_ACallersPromptIsATypedLineWhereNoRecordHasAMark(t *testing.T) {
	first := sdkUser("u1", "", "first words")
	with := func(key string) string {
		return `{"type":"user","uuid":"u2","parentUuid":"u1","promptSource":"sdk","message":{"role":"user","content":"other words"},` + key + `}`
	}
	for _, row := range []struct {
		name   string
		second string
		want   []Typed
	}{
		{"a second prompt is read", sdkUser("u2", "u1", "second words"), []Typed{{"first words", 1}, {"second words", 2}}},
		{"text parts are joined", `{"type":"user","uuid":"u2","parentUuid":"u1","promptSource":"sdk","message":{"role":"user","content":[{"type":"text","text":"paint the fence"},{"type":"text","text":"before the rain"}]}}`,
			[]Typed{{"first words", 1}, {"paint the fence\nbefore the rain", 2}}},
		{"no promptSource is not typed", bareUser("u2", "u1", "command output"), []Typed{{"first words", 1}}},
		{"another promptSource is not typed", strings.Replace(sdkUser("u2", "u1", "other words"), `"promptSource":"sdk"`, `"promptSource":"hook"`, 1), []Typed{{"first words", 1}}},
		{"isMeta is not typed", with(`"isMeta":true`), []Typed{{"first words", 1}}},
		{"a sidechain's is not typed", with(`"isSidechain":true`), []Typed{{"first words", 1}}},
		{"a summary is not typed", with(`"isCompactSummary":true`), []Typed{{"first words", 1}}},
		{"a tool result is not typed", `{"type":"user","uuid":"u2","parentUuid":"u1","promptSource":"sdk","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}}`, []Typed{{"first words", 1}}},
		{"a record of another type is not typed", `{"type":"system","uuid":"u2","parentUuid":"u1","promptSource":"sdk","message":{"role":"user","content":"other words"}}`, []Typed{{"first words", 1}}},
	} {
		got, counts, err := headlessTyped(t, first, row.second)
		if err != nil || !slices.Equal(got, row.want) || counts != (Counts{Read: len(row.want), End: EndRoot}) {
			t.Errorf("%s: %+v, %+v, %v; want %+v", row.name, got, counts, err, row.want)
		}
	}
	got, counts, err := headlessTyped(t, first, sdkUser("u2", "u1", strings.Repeat("x", maxTypedText+1)))
	if err != nil || !slices.Equal(got, []Typed{{"first words", 1}}) || counts != (Counts{Read: 1, OverText: 1, End: EndRoot}) {
		t.Errorf("a prompt over the cap: %+v, %+v, %v; want the first alone and one text over", got, counts, err)
	}
}

// TestHEADLESS2_WithoutTheOptInTheAnswerIsNoMark: ReadAt and ReadTyped, the
// pass of every session without the opt-in, answer a claude -p transcript as
// they always did: ErrNoMark, the boundary and the counts, no directive, no
// cut and no window. A headless pass answers the same where the transcript
// holds no caller's prompt either. Break: let the default pass read a
// caller's prompt, or let a headless pass read a transcript with neither
// mark, and this fails.
func TestHEADLESS2_WithoutTheOptInTheAnswerIsNoMark(t *testing.T) {
	sdk := writeTranscript(t, sdkUser("u1", "", "always run vet before merges"), cutAsst("a1", "u1"), cutRow("b1"), sdkUser("u2", "b1", "what is left?"))
	refused := Reading{Boundary: Boundary{UUID: "b1", Line: 3}, Found: true}
	got, err := ReadAt(sdk, ctx1Cap)
	if !errors.Is(err, ErrNoMark) || !reflect.DeepEqual(got, refused) {
		t.Errorf("ReadAt of a claude -p transcript: %+v, %v; want ErrNoMark beside b1 at line 3 and nothing else", got, err)
	}
	if ts, _, err := ReadTyped(sdk, ctx1Cap); !errors.Is(err, ErrNoMark) || ts != nil {
		t.Errorf("ReadTyped of a claude -p transcript: %+v, %v; want ErrNoMark", ts, err)
	}
	if n := len((&pass{}).paths()); n != pCount {
		t.Errorf("the default pass reads %d paths; want typedPaths' %d, with no promptSource", n, pCount)
	}
	bare := writeTranscript(t, bareUser("u1", "", "always run vet before merges"), cutAsst("a1", "u1"), cutRow("b1"))
	got, err = ReadAtHeadless(bare, ctx1Cap)
	if !errors.Is(err, ErrNoMark) || !reflect.DeepEqual(got, refused) {
		t.Errorf("ReadAtHeadless with no caller's prompt: %+v, %v; want ErrNoMark beside b1 at line 3 and nothing else", got, err)
	}
}

// TestHEADLESS2_AHeadlessReadingIsTheMarkedTranscripts: ReadAtHeadless over a
// claude -p transcript returns what ReadAt returns over the same records
// with origin kind human on each caller's prompt, whole: the directives, the
// intent, the boundary, the cut, the window and the counts. So a prompt
// after the last compact_boundary moves the cut to the file's end, as a
// typed line does, and with none after it the row stays the cut (CMP1); a
// prompt given twice is read twice, never passed over as a queued prompt's
// delivered copy. Break: read the prompts without making typed lines of
// them, make queued lines of them, promote them after the cut is taken, or
// return another Reading, and this fails.
func TestHEADLESS2_AHeadlessReadingIsTheMarkedTranscripts(t *testing.T) {
	const rule = "always run vet before merges"
	for _, row := range []struct {
		name  string
		lines []string
		cut   Boundary
	}{
		{"a prompt after the row", []string{sdkUser("u1", "", rule), cutAsst("a1", "u1"), cutRow("b1"), cutSummary("s1", "b1"), sdkUser("u2", "s1", "what is left?")}, Boundary{UUID: "u2", Line: 6}},
		{"nothing after the row", []string{sdkUser("u1", "", rule), cutAsst("a1", "u1"), cutRow("b1"), cutSummary("s1", "b1")}, Boundary{UUID: "b1", Line: 3}},
		{"no row yet", []string{sdkUser("u1", "", rule), cutAsst("a1", "u1")}, Boundary{UUID: "a1", Line: 3}},
		{"the same prompt twice", []string{sdkUser("u1", "", rule), sdkUser("u2", "u1", rule), cutAsst("a1", "u2")}, Boundary{UUID: "a1", Line: 4}},
	} {
		marked := make([]string, len(row.lines))
		for i, l := range row.lines {
			marked[i] = strings.Replace(l, `"promptSource":"sdk"`, `"promptSource":"sdk","origin":{"kind":"human"}`, 1)
		}
		want, werr := ReadAt(writeTranscript(t, marked...), ctx1Cap)
		got, err := ReadAtHeadless(writeTranscript(t, row.lines...), ctx1Cap)
		if err != nil || werr != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: headless %+v (%v); the marked transcript reads %+v (%v)", row.name, got, err, want, werr)
		}
		if len(got.Directives) == 0 || got.Directives[0].Said != rule || got.Intent.Said == "" || got.Cut != row.cut || got.Counts.Delivered != 0 {
			t.Errorf("%s: directives %+v, intent %+v, cut %+v; want %q, an intent and the cut %+v", row.name, got.Directives, got.Intent, got.Cut, rule, row.cut)
		}
	}
}

// TestHEADLESS2_AMarkOnAnyRecordIsReadAlone: where a record of any type
// carries an origin key, the client wrote the mark, and a headless pass
// reads by it alone, as ReadAt does: a caller's prompt beside a typed line
// is no typed line, and beside a mark on another record's it is none either,
// with no error. Break: read a caller's prompt in a transcript that has the
// mark, and this fails.
func TestHEADLESS2_AMarkOnAnyRecordIsReadAlone(t *testing.T) {
	for _, row := range []struct {
		name  string
		lines []string
		said  []string
	}{
		{"beside a typed line", []string{cutUser("u1", "", "never push to main"), cutAsst("a1", "u1"), sdkUser("u2", "a1", "always run vet before merges")}, []string{"never push to main"}},
		{"beside a mark on a record of another type", []string{sdkUser("u1", "", "always run vet before merges"), `{"type":"system","uuid":"s1","parentUuid":"u1","subtype":"note","origin":{"kind":"peer"}}`}, nil},
	} {
		path := writeTranscript(t, row.lines...)
		want, werr := ReadAt(path, ctx1Cap)
		got, err := ReadAtHeadless(path, ctx1Cap)
		var said []string
		for _, d := range got.Directives {
			said = append(said, d.Said)
		}
		if err != nil || werr != nil || !reflect.DeepEqual(got, want) || !slices.Equal(said, row.said) {
			t.Errorf("%s: headless %+v (%v), said %q; want ReadAt's %+v (%v), said %q", row.name, got, err, said, want, werr, row.said)
		}
	}
}

// TestHEADLESS2_TheHeadlessPathsAreTheTablesAndOneMore: a headless pass
// reads every path the table holds, in the table's order, and the top-level
// promptSource key after them, capped as a short field is. Break: build the
// headless paths without the table's, or read another key, and this fails.
func TestHEADLESS2_TheHeadlessPathsAreTheTablesAndOneMore(t *testing.T) {
	got := sdkPaths()
	if len(got) != pCount+1 || !reflect.DeepEqual(got[:pCount], typedPaths[:]) {
		t.Fatalf("the headless paths are %d, the first %d the table's: %v; want %d", len(got), pCount, reflect.DeepEqual(got[:min(len(got), pCount)], typedPaths[:]), pCount+1)
	}
	want := jsonscan.Path{Elems: []string{"promptSource"}, Max: maxTypedShort, Mode: jsonscan.CaptureHead}
	if !reflect.DeepEqual(got[pPromptSource], want) {
		t.Errorf("the path after the table's = %+v; want %+v", got[pPromptSource], want)
	}
}
