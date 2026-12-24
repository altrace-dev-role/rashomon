package directive

import (
	"slices"
	"strings"
	"testing"
)

// TestW8A4_TheTagScanReadsALineOnce: a line of n "<name " openers with no
// ">" asked n times where the line's ">" is, and each answer read to the
// line's end. The answer is kept across one pass (gtScan), so the second
// asking and every one after it reads nothing: the scan's start does not
// move. Break: ask strings.IndexAny anew in pastTag, and from follows j.
func TestW8A4_TheTagScanReadsALineOnce(t *testing.T) {
	s := strings.Repeat("<a ", 1000)
	var g gtScan
	if at := g.next(s, 2); at != len(s) {
		t.Fatalf("next = %d, want %d: the text holds no \">\" and no line feed", at, len(s))
	}
	from := g.from
	for j := 5; j <= len(s); j += 3 {
		if at := g.next(s, j); at != len(s) || g.from != from {
			t.Fatalf("next(%d) = %d with the scan restarted at %d; want %d from the scan at %d", j, at, g.from, len(s), from)
		}
	}
}

// TestW8A4_TheTagScanAnswersAsIndexAny: whatever is kept, the answer for
// every place of a text is the one strings.IndexAny gives there, asked in
// rising order as a pass asks and in falling order as none does.
func TestW8A4_TheTagScanAnswersAsIndexAny(t *testing.T) {
	want := func(s string, j int) int {
		if k := strings.IndexAny(s[j:], ">\n"); k >= 0 {
			return j + k
		}
		return len(s)
	}
	for _, s := range []string{"", ">", "\n", "<a b>c\n<d e\n<f>", "no mark at all", "<a <b <c>\n<d <e", ">>\n\n>"} {
		var up, down gtScan
		for j := 0; j <= len(s); j++ {
			if got := up.next(s, j); got != want(s, j) {
				t.Errorf("rising, next(%q, %d) = %d, want %d", s, j, got, want(s, j))
			}
		}
		for j := len(s); j >= 0; j-- {
			if got := down.next(s, j); got != want(s, j) {
				t.Errorf("falling, next(%q, %d) = %d, want %d", s, j, got, want(s, j))
			}
		}
	}
}

// TestW8A4_OwnTextOfManyUnclosedOpeners: a long line of openers that never
// close is the person's own text, whole, and the tags after it are still
// read as they were. At this length the pass that read the line once per
// opener took minutes; it is a row that ends.
func TestW8A4_OwnTextOfManyUnclosedOpeners(t *testing.T) {
	long := strings.Repeat("<a ", 1<<18)
	if got := ownText(long); !slices.Equal(got, []string{long}) {
		t.Errorf("ownText of %d unclosed openers: %d pieces, want the text whole", 1<<18, len(got))
	}
	in := long + "\nkeep <x>drop</x> this <br/> too"
	want := []string{long + "\nkeep ", " this ", " too"}
	if got := ownText(in); !slices.Equal(got, want) {
		t.Errorf("ownText after the long line: %d pieces, want %d: the tags after it are read as before", len(got), len(want))
	}
}
