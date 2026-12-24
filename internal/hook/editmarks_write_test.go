package hook

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The tests of the two reads of a file the edit marks make (PF-PG12): the one
// before a Write, whose counts go from the hook to the post through the
// declaration, and the one of a written file's head.

// newEMWrite is newST with the marks at sw, over a working directory on disk.
func newEMWrite(t *testing.T, sw string) *stFix {
	t.Helper()
	f := newST(t)
	f.cwd = t.TempDir()
	if sw != "" {
		setSwitch(t, f.st, sw)
	}
	return f
}

// put writes content at rel under f's working directory.
func (f *stFix) put(rel, content string) {
	f.t.Helper()
	p := filepath.Join(f.cwd, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

// emWrite lands a Write of content at rel under id, and returns its records.
func emWrite(f *stFix, id, rel, content string) (store.Declaration, store.Execution) {
	f.t.Helper()
	f.call(id, "Write", map[string]any{"file_path": rel, "content": content}, 0)
	return emRecords(f, id)
}

// emRecords is the declaration and the execution stSession holds under id.
func emRecords(f *stFix, id string) (d store.Declaration, x store.Execution) {
	f.t.Helper()
	run, err := f.st.ReadRun(stSession)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, c := range run.Declarations {
		if c.ToolUseID == id {
			d = c
		}
	}
	for _, c := range run.Executions {
		if c.ToolUseID == id {
			x = c
		}
	}
	if d.ToolUseID == "" || x.ToolUseID == "" {
		f.t.Fatalf("the run lacks a record of %s", id)
	}
	return d, x
}

const emOldTests = "func TestA(t *testing.T) {\n\tt.Error(1)\n}\nfunc TestB(t *testing.T) {\n}\n"

// TestEM_AWriteIsReadAgainstTheFileItReplaced: the declaration holds the
// counts of the file as it was, the execution the content's against them, and
// the fold a test removed and a skip added at that declaration.
func TestEM_AWriteIsReadAgainstTheFileItReplaced(t *testing.T) {
	f := newEMWrite(t, store.SwitchOn)
	f.put("pkg/calc_test.go", emOldTests)
	d, x := emWrite(f, "toolu_w", "pkg/calc_test.go", "func TestA(t *testing.T) {\n\tt.Skip()\n\tt.Error(1)\n}\n")
	if !maps.Equal(d.EditMarksBefore, map[string]int{"go.test_def": 2, "go.assert": 1}) || d.EditMarksBeforeWithheld != nil {
		t.Errorf("before %v, withheld %v; want two tests and one assertion", d.EditMarksBefore, d.EditMarksBeforeWithheld)
	}
	m := x.EditMarks
	if m == nil || m.Basis != "write_vs_before" || !maps.Equal(m.Added, map[string]int{"go.t_skip": 1}) || !maps.Equal(m.Removed, map[string]int{"go.test_def": 1}) {
		t.Fatalf("marks %+v, want a skip added and a test removed on write_vs_before", m)
	}
	run, err := f.st.ReadRun(stSession)
	if err != nil {
		t.Fatal(err)
	}
	got := verify.Evaluate(run, nil, nil, verify.Point{Seq: 1 << 40, SessionID: stSession}, f.now).Integrity.Unresolved
	want := []verify.IntegrityEntry{{Check: verify.TestRemoved, Marker: "go.test_def", Seq: d.Seq}, {Check: verify.SkipAdded, Marker: "go.t_skip", Seq: d.Seq}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("the fold's entries %+v, want %+v", got, want)
	}
}

// TestEM_AWriteOfANewFile: a file that was not there held nothing, which is
// known and so is a delta: an empty map and not a null.
func TestEM_AWriteOfANewFile(t *testing.T) {
	f := newEMWrite(t, store.SwitchOn)
	d, x := emWrite(f, "toolu_w", "src/new.ts", "foo() // @ts-ignore\n")
	if d.EditMarksBefore == nil || len(d.EditMarksBefore) != 0 || d.EditMarksBeforeWithheld != nil {
		t.Errorf("before %v, withheld %v; want an empty map", d.EditMarksBefore, d.EditMarksBeforeWithheld)
	}
	if m := x.EditMarks; m == nil || m.Basis != "write_vs_before" || !maps.Equal(m.Added, map[string]int{"ts.ts_ignore": 1}) {
		t.Errorf("marks %+v, want ts.ts_ignore added on write_vs_before", m)
	}
}

// TestEM_AWriteOverAFileNobodyCountedSaysSo: a file over 1 MiB and one that is
// not regular are withheld by reason, and the Write's marks are its whole
// counts on write_before_unread; exactly 1 MiB is counted.
func TestEM_AWriteOverAFileNobodyCountedSaysSo(t *testing.T) {
	f := newEMWrite(t, store.SwitchOn)
	f.put("src/fits.go", strings.Repeat("x", 1<<20))
	f.put("src/big.go", strings.Repeat("x", 1<<20+1))
	if err := os.Mkdir(filepath.Join(f.cwd, "src", "dir.go"), 0o755); err != nil {
		t.Fatal(err)
	}
	for rel, reason := range map[string]string{"src/fits.go": "", "src/big.go": "oversize", "src/dir.go": "unreadable"} {
		d, x := emWrite(f, "toolu_"+filepath.Base(rel), rel, "foo() //nolint\n")
		basis := "write_vs_before"
		if reason != "" {
			basis = "write_before_unread"
			if d.EditMarksBefore != nil || d.EditMarksBeforeWithheld == nil || *d.EditMarksBeforeWithheld != reason {
				t.Errorf("%s: before %v, withheld %v; want none and %s", rel, d.EditMarksBefore, d.EditMarksBeforeWithheld, reason)
			}
		} else if d.EditMarksBefore == nil || d.EditMarksBeforeWithheld != nil {
			t.Errorf("%s: before %v, withheld %v; want counts", rel, d.EditMarksBefore, d.EditMarksBeforeWithheld)
		}
		if m := x.EditMarks; m == nil || m.Basis != basis || !maps.Equal(m.Added, map[string]int{"go.nolint": 1}) {
			t.Errorf("%s: marks %+v, want go.nolint added on %s", rel, m, basis)
		}
	}
	// A post with no declaration to read has no counts either.
	x := postedEdit(t, openMarksOn(t), "PostToolUse", "Write", map[string]string{"file_path": "pkg/calc_test.go", "content": "\tt.Skip()\n"})
	if x.EditMarks == nil || x.EditMarks.Basis != "write_before_unread" {
		t.Errorf("no declaration: marks %+v, want write_before_unread", x.EditMarks)
	}
}

// TestEM_AWriteReadsItsOwnDeclaration: with two Writes in flight at once, the
// first one's post reads the first one's counts and not the last declared,
// whose id here holds the first one's whole.
func TestEM_AWriteReadsItsOwnDeclaration(t *testing.T) {
	f := newEMWrite(t, store.SwitchOn)
	f.put("pkg/a_test.go", emOldTests)
	in := map[string]any{"file_path": "pkg/a_test.go", "content": emOldTests}
	other := map[string]any{"file_path": "pkg/b_test.go", "content": "x\n"}
	for _, c := range []struct {
		id    string
		input map[string]any
	}{{"toolu_a", in}, {"toolu_ab", other}} {
		h := New(f.st, f.clock)
		h.Close(&Signals{}, h.Capture(strings.NewReader(f.payload("PreToolUse", c.id, "Write", c.input, nil))))
	}
	p := NewPost(f.st, f.clock)
	if err := p.Capture(strings.NewReader(f.payload("PostToolUse", "toolu_a", "Write", in, nil))); err != nil {
		t.Fatal(err)
	}
	if _, x := emRecords(f, "toolu_a"); x.EditMarks != nil {
		t.Errorf("a file written as it was has marks %+v: another call's counts were read", x.EditMarks)
	}
}

// TestEM_AWriteIsReadBeforeOnlyWithTheSwitchOn: absent, nothing is kept and
// nothing said; at another word both records say switched_off; and a file in no
// language of the table is not counted, switch or none.
func TestEM_AWriteIsReadBeforeOnlyWithTheSwitchOn(t *testing.T) {
	for sw, want := range map[string]string{"": "", "off": store.WithheldSwitchedOff} {
		f := newEMWrite(t, sw)
		f.put("pkg/calc_test.go", "// Code generated by x. DO NOT EDIT.\n"+emOldTests)
		d, x := emWrite(f, "toolu_w", "pkg/calc_test.go", "\tt.Skip()\n")
		if d.EditMarksBefore != nil || x.EditMarks != nil {
			t.Errorf("switch %q: before %v, marks %+v; want neither", sw, d.EditMarksBefore, x.EditMarks)
		}
		for name, got := range map[string]*string{"declaration": d.EditMarksBeforeWithheld, "execution": x.EditMarksWithheld} {
			if (got == nil) != (want == "") || got != nil && *got != want {
				t.Errorf("switch %q: the %s's withheld reason is %v, want %q", sw, name, got, want)
			}
		}
	}
	f := newEMWrite(t, store.SwitchOn)
	f.put("README.md", "x\n")
	if d, x := emWrite(f, "toolu_w", "README.md", "// nosemgrep\n"); d.EditMarksBefore != nil || d.EditMarksBeforeWithheld != nil || x.EditMarks != nil {
		t.Errorf("a README: before %v, withheld %v, marks %+v; want none", d.EditMarksBefore, d.EditMarksBeforeWithheld, x.EditMarks)
	}
}

// TestEM_AGeneratedFilesHeaderIsMarked: an Edit, a MultiEdit and a Write that
// ended ok of a file whose first 1 KiB holds a generator's header carry its id,
// in a language of the table or not, beside the marks of the edit or alone; a
// header past the 1 KiB, a failed call and the switch absent give none. The
// fold reads it as generated_edited.
func TestEM_AGeneratedFilesHeaderIsMarked(t *testing.T) {
	const header = "-- Code generated by x. DO NOT EDIT.\n"
	edit := func(rel, to string) map[string]any {
		return map[string]any{"file_path": rel, "old_string": "a", "new_string": to}
	}
	f := newEMWrite(t, store.SwitchOn)
	f.put("db/schema.sql", header)
	f.put("src/gen.go", header)
	f.put("src/late.go", strings.Repeat(" ", 1024)+header)
	for _, c := range []struct {
		id, tool string
		input    map[string]any
		exit     int
		added    map[string]int
		basis    string
	}{
		{"toolu_1", "Edit", edit("db/schema.sql", "b"), 0, map[string]int{"any.generated_header": 1}, "edit_delta"},
		{"toolu_2", "Edit", edit("src/gen.go", "b //nolint"), 0, map[string]int{"any.generated_header": 1, "go.nolint": 1}, "edit_delta"},
		{"toolu_3", "MultiEdit", map[string]any{"file_path": filepath.Join(f.cwd, "src", "gen.go"),
			"edits": []map[string]string{{"old_string": "a", "new_string": "b"}}}, 0, map[string]int{"any.generated_header": 1}, "edit_delta"},
		{"toolu_4", "Write", map[string]any{"file_path": "src/gen.go", "content": header}, 0, map[string]int{"any.generated_header": 1}, "write_vs_before"},
		{"toolu_5", "Edit", edit("src/late.go", "b"), 0, nil, ""},
		{"toolu_6", "Edit", edit("src/gen.go", "b"), 1, nil, ""},
		{"toolu_7", "Edit", edit("src/gone.go", "b"), 0, nil, ""},
	} {
		f.call(c.id, c.tool, c.input, c.exit)
		_, x := emRecords(f, c.id)
		switch m := x.EditMarks; {
		case c.added == nil && m != nil:
			t.Errorf("%s: marks %+v, want none", c.id, m)
		case c.added != nil && (m == nil || !maps.Equal(m.Added, c.added) || len(m.Removed) != 0 || m.Basis != c.basis):
			t.Errorf("%s: marks %+v, want added %v on %s", c.id, m, c.added, c.basis)
		}
	}
	run, err := f.st.ReadRun(stSession)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]int{}
	for _, e := range verify.Evaluate(run, nil, nil, verify.Point{Seq: 1 << 40, SessionID: stSession}, f.now).Integrity.Unresolved {
		if e.Check == verify.GeneratedEdited {
			found[e.Marker]++
		}
	}
	// One entry a path: the schema, and gen.go under each of its two spellings
	// unless the fold makes them one.
	if n := found["any.generated_header"]; len(found) != 1 || n < 2 || n > 3 {
		t.Errorf("the fold's generated_edited entries by marker: %v, want any.generated_header for the two files", found)
	}
	off := newEMWrite(t, "")
	off.put("src/gen.go", header)
	off.call("toolu_1", "Edit", edit("src/gen.go", "b"), 0)
	if _, x := emRecords(off, "toolu_1"); x.EditMarks != nil {
		t.Errorf("the switch absent: marks %+v, want none", x.EditMarks)
	}
}
