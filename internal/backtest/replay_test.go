package backtest

import (
	"errors"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestReplay_AFailedFlushEndsTheReplay (W8-A4): a flush that fails, before a
// call's post or after it, ends the replay with that error and the call's
// id, and no fire: the call's records may not be in the scratch store, and
// fires counted without them would read as this build's answer. Of the
// transcript's calls g is done, so it is flushed twice, d was denied, so once,
// u ran no hook and x has no result. Premise: with every flush made, the
// replay ends with no error after four of them. Break: go on past a failed
// flush, and the replay answers as if its records were whole.
func TestReplay_AFailedFlushEndsTheReplay(t *testing.T) {
	session, calls, err := Calls(strings.NewReader(transcript))
	if err != nil {
		t.Fatal(err)
	}
	made := flush
	t.Cleanup(func() { flush = made })
	flushes := 0
	flush = func(h interface{ Flush() error }) error { flushes++; return made(h) }
	if _, err := Replay(session, store.RecordScopeV5, calls); err != nil || flushes != 4 {
		t.Fatalf("premise: the replay with every flush made = %v after %d flushes, want no error after 4", err, flushes)
	}
	refused := errors.New("the disk refused the sync")
	for at, want := range map[int]string{
		1: "backtest: flush before g: ",
		2: "backtest: flush after g: ",
		3: "backtest: flush before d: ",
		4: "backtest: flush before x: ",
	} {
		flushes = 0
		flush = func(h interface{ Flush() error }) error {
			if flushes++; flushes == at {
				return refused
			}
			return made(h)
		}
		fires, err := Replay(session, store.RecordScopeV5, calls)
		if fires != nil || !errors.Is(err, refused) || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("flush %d failed: Replay = %v, %v; want no fire and an error that starts %q", at, fires, err, want)
		}
		if flushes != at {
			t.Errorf("flush %d failed and the replay made %d: it went on past the failure", at, flushes)
		}
	}
}
