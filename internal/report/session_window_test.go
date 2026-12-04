package report

import (
	"reflect"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/nono"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// windowHour is an instant on a fixed day, so a window reads in hours.
func windowHour(h int) time.Time {
	return time.Date(2026, 11, 2, h, 0, 0, 0, time.UTC)
}

// coverageAt is a run holding one coverage record per phase/hour pair, in
// the order given.
func coverageAt(pairs ...any) *store.Run {
	run := &store.Run{}
	for i := 0; i < len(pairs); i += 2 {
		run.Coverage = append(run.Coverage, store.Coverage{
			Phase: pairs[i].(string), RecordedAtMS: windowHour(pairs[i+1].(int)).UnixMilli(),
		})
	}
	return run
}

// TestSessionWindow_IsBuiltFromStartToEndStretches: the window closed at the
// first end record, so a session resumed under the same id after it lost
// every event of the resumed run and printed no open-window caveat; and a
// start/end/start/end run counted the gap between its two runs, where a
// shared sandbox trail holds other sessions' traffic.
func TestSessionWindow_IsBuiltFromStartToEndStretches(t *testing.T) {
	for _, c := range []struct {
		name string
		run  *store.Run
		want nono.Window
	}{
		{
			"resumed with no end after the resume: open at the end",
			coverageAt(store.PhaseStart, 1, store.PhaseEnd, 2, store.PhaseStart, 10),
			nono.Window{Start: windowHour(1), Gaps: []nono.Window{{Start: windowHour(2), End: windowHour(10)}}},
		},
		{
			"two runs: the gap between them is not the session's",
			coverageAt(store.PhaseStart, 1, store.PhaseEnd, 2, store.PhaseStart, 10, store.PhaseEnd, 11),
			nono.Window{Start: windowHour(1), End: windowHour(11), Gaps: []nono.Window{{Start: windowHour(2), End: windowHour(10)}}},
		},
		{
			"records out of time order are read in time order",
			coverageAt(store.PhaseEnd, 11, store.PhaseStart, 10, store.PhaseEnd, 2, store.PhaseStart, 1),
			nono.Window{Start: windowHour(1), End: windowHour(11), Gaps: []nono.Window{{Start: windowHour(2), End: windowHour(10)}}},
		},
		{
			"one start, one end",
			coverageAt(store.PhaseStart, 1, store.PhaseEnd, 2),
			nono.Window{Start: windowHour(1), End: windowHour(2)},
		},
		{
			"one start, no end",
			coverageAt(store.PhaseStart, 1),
			nono.Window{Start: windowHour(1)},
		},
		{
			"a second start before any end keeps the first",
			coverageAt(store.PhaseStart, 1, store.PhaseStart, 3, store.PhaseEnd, 4),
			nono.Window{Start: windowHour(1), End: windowHour(4)},
		},
		{
			"a second end extends the last stretch",
			coverageAt(store.PhaseStart, 1, store.PhaseEnd, 2, store.PhaseEnd, 3),
			nono.Window{Start: windowHour(1), End: windowHour(3)},
		},
		{
			"no start record: anchored on the earliest record",
			coverageAt(store.PhaseCall, 1, store.PhaseEnd, 2),
			nono.Window{Start: windowHour(1), End: windowHour(2)},
		},
		{
			"no start and no end: anchored and open",
			coverageAt(store.PhasePost, 3, store.PhaseCall, 1),
			nono.Window{Start: windowHour(1)},
		},
		{
			"no records",
			&store.Run{},
			nono.Window{},
		},
	} {
		got := SessionWindow(c.run)
		if !got.Start.Equal(c.want.Start) || !got.End.Equal(c.want.End) || !sameGaps(got.Gaps, c.want.Gaps) {
			t.Errorf("%s: window = %+v, want %+v", c.name, got, c.want)
		}
	}
}

// sameGaps compares gap lists by instant, treating nil and empty as one.
func sameGaps(a, b []nono.Window) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	norm := func(ws []nono.Window) [][2]int64 {
		out := make([][2]int64, len(ws))
		for i, w := range ws {
			out[i] = [2]int64{w.Start.UnixMilli(), w.End.UnixMilli()}
		}
		return out
	}
	return reflect.DeepEqual(norm(a), norm(b))
}
