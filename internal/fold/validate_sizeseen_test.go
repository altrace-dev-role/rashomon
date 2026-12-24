package fold

import "testing"

// TestW8A4_ACursorPastItsOwnSizeSeenIsInvalid: SizeSeen is the file's size
// when Offset was reached, so no fold writes an Offset past it or a
// negative one. A cursor that says so is not a fold's, and its SizeSeen
// cannot stand for the shrink check: under zero it passed that check for
// any file. Each of these offsets is on a line boundary of a file that
// still holds it, so only the cursor's own two numbers refuse it. Break:
// compare the offset with the file's size alone.
func TestW8A4_ACursorPastItsOwnSizeSeenIsInvalid(t *testing.T) {
	for _, tc := range []struct {
		name     string
		sizeSeen int64
	}{
		{"SizeSeen under Offset", int64(len("one\n"))},
		{"SizeSeen of zero", 0},
		{"SizeSeen under zero", -1},
	} {
		rf := newRunFiles(t)
		f := validFile(t, rf)
		f.Records.SizeSeen = tc.sizeSeen
		ok, err := Validate(f, rf.records, rf.spill, rf.coverage, rf.gaps)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if ok {
			t.Errorf("%s: a records cursor at offset %d with a SizeSeen of %d was accepted", tc.name, f.Records.Offset, tc.sizeSeen)
		}
		if ok, err := CursorValid(rf.records, Cursor{SizeSeen: tc.sizeSeen}); err != nil || !ok {
			t.Errorf("%s: a cursor at offset 0 = %v, %v; want valid, the start of the file whatever else it says", tc.name, ok, err)
		}
	}
}
