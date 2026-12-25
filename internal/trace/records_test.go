package trace

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
)

// TestRecords_CountsWhatIsNoJSON: each line that is no JSON is counted, and so
// is one passed over that was cut short; a last line with no line feed is one
// its writer has not finished, and is none of them. A line over the bound is
// counted once, and a blank one is no record. Break: count the last line
// whatever ends it, or no line at all.
func TestRecords_CountsWhatIsNoJSON(t *testing.T) {
	long := `{"n":` + strings.Repeat("1", 80) + "}\n"
	for name, c := range map[string]struct {
		file    string
		want    []int
		skipped int
	}{
		"whole":                          {"{\"n\":1}\n{\"n\":2}\n", []int{1, 2}, 0},
		"no line feed at the end":        {"{\"n\":1}\n{\"n\":2}", []int{1, 2}, 0},
		"torn in the middle":             {"{\"n\":1}\n{\"n\":\n{\"n\":3}\n", []int{1, 3}, 1},
		"torn at the end":                {"{\"n\":1}\n{\"n\":", []int{1}, 0},
		"torn at the end, and ended":     {"{\"n\":1}\n{\"n\":\n", []int{1}, 1},
		"torn, and then blank lines":     {"{\"n\":\n\n \r\n", nil, 1},
		"torn twice":                     {"{\"n\":\nx\n{\"n\":3}\n", []int{3}, 2},
		"a line over the bound":          {long + "{\"n\":2}\n", []int{2}, 1},
		"one over the bound, never done": {"{\"n\":2}\n" + strings.TrimSpace(long), []int{2}, 1},
		"passed over":                    {"pass}\r\n{\"n\":2}\n", []int{2}, 0},
		"passed over and cut short":      {"pass\n{\"n\":2}\n", []int{2}, 1},
		"passed over, not yet finished":  {"{\"n\":2}\npass", []int{2}, 0},
		"nothing":                        {"", nil, 0},
	} {
		recs := NewRecords(iotest.OneByteReader(strings.NewReader(c.file)), 16, 64)
		var got []int
		for recs.Next() {
			if strings.HasPrefix(string(recs.Bytes()), "pass") {
				recs.Pass()
				continue
			}
			var v struct{ N int }
			if recs.Decode(&v) {
				got = append(got, v.N)
			}
		}
		if !reflect.DeepEqual(got, c.want) || recs.Skipped() != c.skipped || recs.Err() != nil {
			t.Errorf("%s: read %v, skipped %d, %v; want %v and %d", name, got, recs.Skipped(), recs.Err(), c.want, c.skipped)
		}
	}
	broken := errors.New("broken")
	recs := NewRecords(iotest.ErrReader(broken), 16, 64)
	if recs.Next() || !errors.Is(recs.Err(), broken) {
		t.Errorf("a read that fails: %v", recs.Err())
	}
}

// TestRecords_AFieldOfAnotherTypeCostsOnlyItself: the fields after it are read
// too. Break: drop the record.
func TestRecords_AFieldOfAnotherTypeCostsOnlyItself(t *testing.T) {
	recs := NewRecords(strings.NewReader(`{"a":{"b":"x"},"n":"seven","s":"said"}`+"\n"), 64, 128)
	var v struct {
		A string
		N int
		S string
	}
	if !recs.Next() || !recs.Decode(&v) || v.S != "said" || v.A != "" || v.N != 0 || recs.Next() || recs.Skipped() != 0 {
		t.Errorf("read %+v, skipped %d", v, recs.Skipped())
	}
}
