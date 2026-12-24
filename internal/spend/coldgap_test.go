package spend

import (
	"math"
	"testing"
)

// TestW8A4_AGapPastADurationIsStillCold: the gap between two responses was
// held as a time.Duration, nanoseconds, which a gap past 292 years
// overflows into a negative: the write after such a gap read as warm. Held
// in the stamps' own milliseconds it is the long gap it is, and the write
// is cold on both lifetimes. Break: multiply the gap into a Duration again.
func TestW8A4_AGapPastADurationIsStillCold(t *testing.T) {
	const day = int64(24 * 60 * 60 * 1000)
	for _, tc := range []struct {
		name      string
		prev, cur int64
	}{
		{"300 years", 1, 1 + 300*365*day},
		{"the whole of an int64", 1, math.MaxInt64},
		{"past an int64", -2, math.MaxInt64},
	} {
		first := &Response{ID: "a", Model: "claude-opus-5-5", StartMS: tc.prev,
			Tokens: Tokens{Input: 10, CacheWrite5m: 100, CacheWrite1h: 200}, files: []sighting{{idx: 0}}}
		second := &Response{ID: "b", Model: "claude-opus-5-5", StartMS: tc.cur,
			Tokens: Tokens{Input: 10, CacheWrite5m: 100, CacheWrite1h: 200}, files: []sighting{{idx: 0}}}
		got := coldWrites(&Scan{Responses: []*Response{first, second}})
		if want := (Tokens{CacheWrite5m: 100, CacheWrite1h: 200}); len(got) != 1 || got[second] != want {
			t.Errorf("%s: cold = %+v; want the second response's writes, %+v", tc.name, got, want)
		}
	}
}

// TestW8A4_GapMS: a gap is the difference of its two stamps, and the
// longest there is where that difference is past an int64.
func TestW8A4_GapMS(t *testing.T) {
	for _, tc := range []struct{ prev, cur, want int64 }{
		{0, 0, 0},
		{1000, 301000, 300000},
		{-5, 5, 10},
		{math.MinInt64, math.MaxInt64, math.MaxInt64},
		{-2, math.MaxInt64, math.MaxInt64},
		{10, 4, -6}, // out of order: no gap, never a long one
	} {
		if got := gapMS(tc.prev, tc.cur); got != tc.want {
			t.Errorf("gapMS(%d, %d) = %d, want %d", tc.prev, tc.cur, got, tc.want)
		}
	}
}
