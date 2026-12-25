package knowledge

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// oneRow is a row that reads, for the files below that hide it among others.
const oneRow = `{"schema":1,"id":"B1","kind":"lesson","title":"t"}`

// manyOf is a row file of n elements after one real row.
func manyOf(elem string, n int) string {
	return `{"schema":1,"rows":[` + oneRow + strings.Repeat(","+elem, n) + `]}`
}

// TestW10C_ReadDirCapsWhatTheBytesDecodeTo (H2): a Row takes over 400 bytes and
// "{}," is three, so files under the caps on bytes decode to gigabytes at a
// prompt. They are refused before any is decoded, however an element is
// spelled, and whether one file holds them or two. Break: drop the count, and
// the read allocates some hundred times what the files hold.
func TestW10C_ReadDirCapsWhatTheBytesDecodeTo(t *testing.T) {
	const over = MaxKnowledgeDirValues + 1
	for name, files := range map[string][]string{
		"empty rows":         {manyOf("{}", over)},
		"empty rows in two":  {manyOf("{}", over/2), manyOf("{}", over/2+1)},
		"null rows":          {manyOf("null", over)},
		"numbers for rows":   {manyOf("0", over)},
		"lists for rows":     {manyOf("[]", over)},
		"after a quote":      {manyOf(`{"id":"\\"},{"id":"\""},0`, over/3+1)},
		"predicates":         {`{"schema":1,"rows":[{"schema":1,"id":"B1","kind":"lesson","predicates":[{}` + strings.Repeat(",{}", over) + `]}]}`},
		"null steps":         {`{"schema":1,"rows":[{"schema":1,"id":"B1","kind":"lesson","steps":[null` + strings.Repeat(",null", over) + `]}]}`},
		"in a member no row": {`{"schema":1,"x":[0` + strings.Repeat(",0", over) + `],"rows":[` + oneRow + `]}`},
	} {
		root, size := t.TempDir(), 0
		for i, text := range files {
			put(t, filepath.Join(root, filepath.FromSlash(Dir), fmt.Sprintf("f%d.json", i)), text)
			size += len(text)
		}
		var rows []Row
		var err error
		spent := allocated(func() { rows, err = ReadDir(root) })
		if !errors.Is(err, regfile.ErrOverCap) || rows != nil {
			t.Errorf("%s: %d rows, error %v; want regfile.ErrOverCap and none", name, len(rows), err)
			continue
		}
		if strings.Contains(err.Error(), root) {
			t.Errorf("%s: the refusal %q names a directory of the machine", name, err)
		}
		if limit := uint64(4*size + 1<<20); spent > limit {
			t.Errorf("%s: refusing %d bytes allocated %d, over %d: something was decoded", name, size, spent, limit)
		}
	}
}

// TestW10C_ReadDirTakesValuesUpToTheCap (H2): the cap is on what is a value. A
// text full of commas and brackets is one, and a list of the cap's length reads.
func TestW10C_ReadDirTakesValuesUpToTheCap(t *testing.T) {
	root := t.TempDir()
	text := strings.Repeat("a,[b],", MaxKnowledgeDirValues) + `\"]`
	ids := `["x"` + strings.Repeat(`,"x"`, MaxKnowledgeDirValues) + `]`
	put(t, filepath.Join(root, filepath.FromSlash(Dir), "a.json"),
		`{"schema":1,"rows":[{"schema":1,"id":"B1","kind":"lesson","text":"`+text+`","applies_to":`+ids+`}]}`)
	rows, err := ReadDir(root)
	if err != nil || len(rows) != 1 || len(rows[0].AppliesTo) != MaxKnowledgeDirValues+1 {
		t.Fatalf("%d rows, error %v; want the one row whole", len(rows), err)
	}
}

func TestW10C_ListValues(t *testing.T) {
	for text, want := range map[string]int{
		"": 0, "[]": 0, "[1]": 0, "[1,2,3]": 2, `{"a":1,"b":2}`: 0, `{"a":[1,2],"b":[{"c":1,"d":2},{}]}`: 2,
		`["a,b","c\",\"d"]`: 1, `["\\",1]`: 1, "],[1,2": 1, `["`: 0, `["\`: 0, "}}],": 0,
	} {
		if got := listValues([]byte(text)); got != want {
			t.Errorf("listValues(%q) = %d, want %d", text, got, want)
		}
	}
}

// TestW10C_ReadDirListsInBatches (L3): the entries are listed a batch at a time,
// the rows come in name order all the same, and a directory of far more files
// than the cap is refused once the cap is passed, not once all are listed.
func TestW10C_ReadDirListsInBatches(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, filepath.FromSlash(Dir))
	for i := range dirBatch + 40 {
		put(t, filepath.Join(dir, fmt.Sprintf("n%03d.txt", i)), "no row file")
	}
	for _, name := range []string{"c", "a", "b"} {
		put(t, filepath.Join(dir, name+".json"), strings.ReplaceAll(manyOf("", 0), "B1", name))
	}
	rows, err := ReadDir(root)
	if err != nil || len(rows) != 3 || rows[0].ID+rows[1].ID+rows[2].ID != "abc" {
		t.Fatalf("rows %+v, error %v; want a, b and c in that order", rows, err)
	}
	for i := range MaxKnowledgeDirFiles + 40 {
		put(t, filepath.Join(dir, fmt.Sprintf("m%03d.json", i)), "{}")
	}
	_, err = ReadDir(root)
	if !errors.Is(err, regfile.ErrOverCap) || !strings.Contains(err.Error(), fmt.Sprintf("hold %d files", MaxKnowledgeDirFiles+1)) {
		t.Errorf("error %v, want the refusal at the first file past the cap", err)
	}
	stop := errors.New("stop")
	if err := eachRowFile(root, func(string) error { return stop }); err != stop {
		t.Errorf("the callback's error came back as %v", err)
	}
}

// TestW10C_ImportRefusedForRoomWritesNothing (L2): two sources that fit the
// directory apart and not together are refused before either is written.
// Break: ask for room as each is written, and the first is there, unindexed.
func TestW10C_ImportRefusedForRoomWritesNothing(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, filepath.FromSlash(Dir))
	for i := range MaxKnowledgeDirFiles - 1 {
		put(t, filepath.Join(dir, fmt.Sprintf("f%03d.json", i)), `{"schema":1,"rows":[]}`)
	}
	one := put(t, filepath.Join(root, "in", "one.md"), "- D1 (now, me): first\n")
	two := put(t, filepath.Join(root, "in", "two.md"), "- D2 (now, me): second\n")
	if _, err := Import(root, []string{one, two}, indexed(), rid, rev); !errors.Is(err, regfile.ErrOverCap) {
		t.Errorf("error %v, want regfile.ErrOverCap", err)
	}
	for _, name := range []string{"one.json", "two.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s is there after a refused import: %v", name, err)
		}
	}
	if _, err := Import(root, []string{one}, indexed(), rid, rev); err != nil {
		t.Errorf("the one that fits: %v", err)
	}
}

// TestW10C_ADirectoryOverACapShrinks (L2): a directory a clone brought over a
// cap takes a write that leaves it no further over and none that takes it
// further, so it can be brought back to where ReadDir reads it.
func TestW10C_ADirectoryOverACapShrinks(t *testing.T) {
	root := t.TempDir()
	big := put(t, filepath.Join(root, filepath.FromSlash(Dir), "big.json"), manyOf("{}", MaxKnowledgeDirValues+9))
	if _, err := WriteFile(root, "more", []Row{{ID: "B2", Kind: KindLesson}}); !errors.Is(err, regfile.ErrOverCap) {
		t.Errorf("a write that takes it further over: %v, want regfile.ErrOverCap", err)
	}
	if _, err := WriteFile(root, "big", []Row{{ID: "B1", Kind: KindLesson}}); err != nil {
		t.Fatalf("a write that brings it back under: %v", err)
	}
	if rows, err := ReadDir(root); err != nil || len(rows) != 1 {
		t.Errorf("after it: %d rows, %v", len(rows), err)
	}
	if err := os.Remove(big); err != nil {
		t.Fatal(err)
	}
	was := dirUse{files: MaxKnowledgeDirFiles + 9, bytes: MaxKnowledgeDirBytes + 9, objects: 1, values: 1}
	for name, c := range map[string]struct {
		will dirUse
		ok   bool
	}{
		"the same":     {was, true},
		"fewer":        {dirUse{files: was.files - 1, bytes: was.bytes - 1}, true},
		"one file":     {dirUse{files: was.files + 1, bytes: was.bytes}, false},
		"one byte":     {dirUse{files: was.files, bytes: was.bytes + 1}, false},
		"more objects": {dirUse{files: was.files, bytes: was.bytes, objects: MaxKnowledgeDirValues + 1}, false},
		"more values":  {dirUse{files: was.files, bytes: was.bytes, values: MaxKnowledgeDirValues + 1}, false},
	} {
		if err := c.will.past(was); (err == nil) != c.ok || err != nil && !errors.Is(err, regfile.ErrOverCap) {
			t.Errorf("%s: %v, want it taken %v", name, err, c.ok)
		}
	}
}
