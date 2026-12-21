package verify

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestOWED_ARedThatRanAfterTheEditIsNotOwed pins owedGates' exception
// (failedAfterEdit; send-43 item 7, taken into commit 2 by ruling 189 item 5;
// row T33's shape) through EvaluateStop with no pins, the Stop at home: home
// is edited and passes, lib is edited and its run fails.
//
//   - red after the edit: lib's run is the last call there, so lib reads red
//     with no write after it and nothing is owed of it.
//   - red then an edit: the same record with an edit in lib after the red.
//     lib still reads red (a write does not move a red), now with a write
//     after it, and is owed: the control that lib's gate can be owed at all.
//   - green, an edit, then red: lib passes, is edited, then fails. A gate
//     counts its writes after its last green where it has one (gates.go's
//     ref), so LastWrite holds the edit at call 4, before the failure at call
//     5: nothing was written after the failure, and nothing is owed (send-47
//     item 5 (a)).
//   - red then a call that may write: the first row with a call in lib after
//     the red that may have written files it does not name. It counts in
//     UnknownTarget, never in LastWrite, so LastWrite stays nil; lib is owed,
//     with that call in its block, fail closed (send-47 item 5 (b)).
//
// Break: except every red (the second and fourth rows are not owed); drop the
// exception (the first and third rows are owed); read LastWrite nil alone
// (the third row is owed, the fourth not); read LastWrite and not unknownLast
// (the fourth row is not owed).
func TestOWED_ARedThatRanAfterTheEditIsNotOwed(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	runAt := func(seq int64, outcome, root string) call {
		return inLoc(gateCall(seq, "go-test", outcome), "d:"+strings.TrimPrefix(root, "/"))
	}
	homePart := []call{edit(1, "a.go"), runAt(2, store.ExecOK, "/home"), edit(3, "b.go"), runAt(4, store.ExecFailed, "/lib")}
	homeRoots := []string{"/home", "/home", "/lib", "/lib"}
	rows := []struct {
		name      string
		calls     []call
		roots     []string
		lastWrite int64   // lib's LastWrite seq, 0 for nil; call n declares at seq 2n-1 (runOf)
		owed      bool    // lib is in v.Owed
		owedCalls []int64 // lib's owed calls by declaration seq, where owed
	}{
		{name: "red after the edit", calls: homePart, roots: homeRoots},
		{name: "red then an edit", calls: append(append([]call{}, homePart...), edit(5, "b.go")),
			roots: append(append([]string{}, homeRoots...), "/lib"), lastWrite: 9, owed: true},
		{name: "green, an edit, then red",
			calls: []call{edit(1, "a.go"), runAt(2, store.ExecOK, "/home"), runAt(3, store.ExecOK, "/lib"), edit(4, "b.go"), runAt(5, store.ExecFailed, "/lib")},
			roots: []string{"/home", "/home", "/lib", "/lib", "/lib"}, lastWrite: 7},
		{name: "red then a call that may write", calls: append(append([]call{}, homePart...), unnamedWrite(5)),
			roots: append(append([]string{}, homeRoots...), "/lib"), owed: true, owedCalls: []int64{9}},
	}
	for _, c := range rows {
		t.Run(c.name, func(t *testing.T) {
			ids := make([]string, len(c.calls))
			for i := range ids {
				ids[i] = "p2"
			}
			r := inTurns(s1Placed(t, c.roots, c.calls...), ids...)
			v := EvaluateStop(r, nil, nil, dgPoint(lastSeqOf(r)), now, StopInput{Key: dgKey, Root: "/home", PromptID: "p2"})
			var lib *GateState
			for i := range v.Snap.Gates {
				if g := &v.Snap.Gates[i]; g.root == "/lib" {
					if lib != nil {
						t.Fatalf("two gates at /lib: %+v", v.Snap.Gates)
					}
					lib = g
				}
			}
			if lib == nil {
				t.Fatalf("no gate at /lib: %+v", v.Snap.Gates)
			}
			owed := false
			var calls []int64
			for _, o := range v.Owed {
				if o.Gate == lib.Gate {
					owed, calls = true, o.Calls
				}
			}
			var lastWrite int64
			if lib.LastWrite != nil {
				lastWrite = lib.LastWrite.Seq
			}
			t.Logf("lib %s required %v on turn %v state %s last run %d last write %d unknown last %d; owed %v; owed gates %+v",
				lib.Gate, lib.Required, !lib.offTurn, lib.State, seqOr0(lib.LastRun), lastWrite, lib.unknownLast, owed, v.Owed)
			if !lib.Required || lib.offTurn {
				t.Fatalf("lib's gate reads required %v, on the turn %v; want both", lib.Required, !lib.offTurn)
			}
			if lib.State != Red || lastWrite != c.lastWrite || owed != c.owed || !slices.Equal(calls, c.owedCalls) {
				t.Errorf("lib reads %s, last write %d, owed %v with calls %v; want red, %d, %v with calls %v",
					lib.State, lastWrite, owed, calls, c.lastWrite, c.owed, c.owedCalls)
			}
		})
	}
}
