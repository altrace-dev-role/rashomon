package jsonscan

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// TestStreamPresenceBesideCaptures: a CapturePresence path is told of its
// value with nothing copied, a path that copies is never told of presence, and
// both may stand at one key, for every kind of value but null.
func TestStreamPresenceBesideCaptures(t *testing.T) {
	paths := []Path{
		{Elems: []string{"a"}, Mode: CapturePresence},
		{Elems: []string{"a"}, Max: 8, Mode: CaptureHead},
		{Elems: []string{"b"}, Max: 8, Mode: CaptureTail},
		{Elems: []string{"c"}, Mode: CapturePresence},
	}
	for value, text := range map[string]string{`"x"`: "x", "12": "12", "true": "true", `{"k":1}`: `{"k":1}`, "[1]": "[1]", "null": ""} {
		var got []string
		in := `{"z":1,"a":` + value + `,"b":` + value + `,"c":` + value + `}`
		if _, err := Stream(strings.NewReader(in), paths, func(i int, v []byte, _ bool) bool {
			got = append(got, fmt.Sprintf("%d %s %t", i, v, v == nil))
			return true
		}); err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		want := []string{"0  true", "1 " + text + " false", "2 " + text + " false", "3  true"}
		if value == "null" {
			want = nil
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
	// fn's false at a presence stops the stream before the next path's.
	calls := 0
	two := []Path{{Elems: []string{"a"}, Mode: CapturePresence}, {Elems: []string{"a"}, Mode: CapturePresence}}
	if _, err := Stream(strings.NewReader(`{"a":1,"a":2}`), two, func(int, []byte, bool) bool { calls++; return false }); err != nil || calls != 1 {
		t.Errorf("a stopped stream told fn %d times, %v; want once", calls, err)
	}
}

// TestStreamValuesAtNoPathCostNothing: a stream's allocations are the same
// for one value at no path as for ten thousand, with every path in use.
func TestStreamValuesAtNoPathCostNothing(t *testing.T) {
	var paths []Path
	for i := range maxPaths {
		paths = append(paths, Path{Elems: []string{fmt.Sprintf("k%d", i)}, Mode: CapturePresence})
	}
	allocs := func(n int) float64 {
		in := `{"v":[0` + strings.Repeat(`,1,"s",true`, n) + `]}`
		return testing.AllocsPerRun(5, func() {
			if _, err := Stream(strings.NewReader(in), paths, func(int, []byte, bool) bool { return true }); err != nil {
				t.Fatal(err)
			}
		})
	}
	// Both inputs are past the first window, so its growth is in both.
	if few, many := allocs(2000), allocs(20_000); many > few+1 {
		t.Errorf("%v allocations for 60,000 values and %v for 6,000, want no more", many, few)
	}
}
