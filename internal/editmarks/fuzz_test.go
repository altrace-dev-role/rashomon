package editmarks

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// sameMoves reports whether a and b add and remove the same, whatever their
// basis; nil moves nothing.
func sameMoves(a, b *store.EditMarks) bool {
	var none store.EditMarks
	if a == nil {
		a = &none
	}
	if b == nil {
		b = &none
	}
	return maps.Equal(a.Added, b.Added) && maps.Equal(a.Removed, b.Removed)
}

// spelled is s as a JSON string whose every character is written \uXXXX.
func spelled(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, u := range utf16.Encode([]rune(s)) {
		fmt.Fprintf(&b, `\u%04x`, u)
	}
	b.WriteByte('"')
	return b.String()
}

// FuzzMarks: an edit's marks are the net of its two texts. The edit back
// removes what the edit added and adds what it removed; an edit to the same
// text, or there and back, moves nothing; a character's spelling in the JSON
// changes nothing; and a Write of the new text over a file of the old one, and
// an edit of a MultiEdit, move what the Edit does.
func FuzzMarks(f *testing.F) {
	paths := []string{"a_test.go", "src/a.go", "tests/test_a.py", "src/a.test.ts", "spec/a_spec.rb", "src/test/ATest.java", "tests/a.rs", "tests/ATest.php", "e2e/a.jsx", "a.txt"}
	for i, s := range [][2]string{
		{"func TestA(t *testing.T) {\n\tt.Skip(\"x\")\n}\n", "func TestA(t *testing.T) {\n\tt.Fatal(1)\n}\n"},
		{"x := f() //nolint:errcheck\n", "x := f()\n"},
		{"def test_a():\n    assert x == 1\n", "@pytest.mark.skip\ndef test_a():\n    pass  # noqa\n"},
		{"it('a', () => {\n  expect(1).toBe(1)\n})\n", "it.skip('a', () => {\n})\n// eslint-disable-next-line é\n"},
		{"it 'a' do\n  expect(1).to eq 1\nend", "xit 'a' do\nend # rubocop:disable all\r\n"},
		{"@Test\nvoid a() { assertEquals(1, 1); }\n", "@Disabled\n@Test\nvoid a() {}\n"},
		{"#[test]\nfn a() { assert!(true); }\n", "#[ignore]\n#[test]\nfn a() {}\n"},
	} {
		f.Add(uint8(i), s[0], s[1])
		f.Add(uint8(i), strings.Repeat(" ", 300)+s[0], strings.Repeat("é", 200)+s[1])
	}
	f.Fuzz(func(t *testing.T, p uint8, from, to string) {
		if len(from)+len(to) > 16<<10 {
			return
		}
		// What a JSON string can hold.
		from, to = strings.ToValidUTF8(from, "\ufffd"), strings.ToValidUTF8(to, "\ufffd")
		path := paths[int(p)%len(paths)]
		asJSON := func(s string) string {
			b, err := json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}
		of := func(spell func(string) string, from, to string) *store.EditMarks {
			return Of("Edit", []byte(`{"file_path":"`+path+`","old_string":`+spell(from)+`,"new_string":`+spell(to)+`}`))
		}
		there, back := of(asJSON, from, to), of(asJSON, to, from)
		if there != nil {
			if len(there.Added)+len(there.Removed) == 0 {
				t.Fatalf("%s: %q to %q: a mark that moves nothing", path, from, to)
			}
			for id, n := range there.Added {
				if n <= 0 || there.Removed[id] != 0 {
					t.Fatalf("%s: %q to %q: %+v", path, from, to, there)
				}
			}
			for id, n := range there.Removed {
				if n <= 0 {
					t.Fatalf("%s: %q to %q: %s removed %d", path, from, to, id, n)
				}
			}
		}
		var turned *store.EditMarks
		if back != nil {
			turned = &store.EditMarks{Added: back.Removed, Removed: back.Added}
		}
		if !sameMoves(there, turned) {
			t.Fatalf("%s: %q to %q moves %+v, and back %+v", path, from, to, there, back)
		}
		if same := of(asJSON, from, from); same != nil {
			t.Fatalf("%s: %q to itself moves %+v", path, from, same)
		}
		if esc := of(spelled, from, to); !sameMoves(there, esc) {
			t.Fatalf("%s: %q to %q moves %+v, and spelled in escapes %+v", path, from, to, there, esc)
		}
		edit := `{"old_string":` + asJSON(from) + `,"new_string":` + asJSON(to) + `}`
		undo := `{"old_string":` + asJSON(to) + `,"new_string":` + asJSON(from) + `}`
		many := func(edits string) *store.EditMarks {
			return Of("MultiEdit", []byte(`{"file_path":"`+path+`","edits":[`+edits+`]}`))
		}
		if one := many(edit); !sameMoves(there, one) {
			t.Fatalf("%s: %q to %q moves %+v, and as a MultiEdit %+v", path, from, to, there, one)
		}
		if none := many(edit + "," + undo); none != nil {
			t.Fatalf("%s: %q to %q and back moves %+v", path, from, to, none)
		}
		write := []byte(`{"file_path":"` + path + `","content":` + asJSON(to) + `}`)
		if over := OfWrite(write, Count(path, []byte(from))); !sameMoves(there, over) {
			t.Fatalf("%s: %q to %q moves %+v, and as a Write %+v", path, from, to, there, over)
		}
	})
}
