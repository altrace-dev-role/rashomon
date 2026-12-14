package verify

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestP2_ARepositoryReadsItsOwnVerdict pins P2 and Advisory over the turn's
// rows (ruling 190 items 2 and 3) through EvaluateStop with no pins, so
// Required comes from the index and the Stop's root as the live Stop reads
// them: a gate whose root is set and is not the Stop's root reads required
// whatever the home index holds, and Advisory reads the rows on the turn only.
//
//   - T13 and T14: lib edited and passed, the Stop at home, with no history
//     and with home established; one answer. T13 is S1 case G's record.
//   - Ruling 190's case: the same record with the Stop at lib and no history
//     anywhere gets T13's verdict, so the start folder does not move a
//     repository's verdict (the director's first property). The inferred gate
//     is read from the Stop's project, so with lib holding none there is none.
//   - T84: home's go-test passed in turn 1 and home is established; turn 2
//     calls only lib. Case 1 runs lib's test with no edit, case 2 after an edit
//     there, case 3 is case 1 with a read in place of turn 1's run. Cases 1
//     and 3 read the same line, ran only, without "advisory only"; case 2
//     reads verified, never the no-gate row.
//   - The mirror: a home family the index has learned and does not require
//     passes on the turn, beside lib's row of an earlier turn, which P2 makes
//     required: the line stays ran only, with "advisory only".
//
// Break: drop otherRoot from Required (T14 and T84 read the home index), or
// read Advisory over every row (the mirror loses its line).
func TestP2_ARepositoryReadsItsOwnVerdict(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	nowMS := now.UnixMilli()
	runAt := func(seq int64, runner, root string) call {
		return inLoc(gateCall(seq, runner, store.ExecOK), "d:"+strings.TrimPrefix(root, "/"))
	}
	entry := func(family string, sessions int) IndexEntry {
		return IndexEntry{Family: family, Kind: "test", Sessions: sessions, LastSession: "s0", FirstSeen: nowMS, LastSeen: nowMS}
	}
	// homeEstablished requires home's go-test; homeVetLearned also holds home's
	// go-vet, seen in one session, so the index has learned and does not
	// require it. Entries are in Family order (entryOrder).
	homeEstablished := &ProjectIndex{ProjectKey: "k", Entries: []IndexEntry{entry("r:go-test@d:home", RequiredSessions)}}
	homeVetLearned := &ProjectIndex{ProjectKey: "k", Entries: []IndexEntry{
		entry("r:go-test@d:home", RequiredSessions), entry("r:go-vet@d:home", 1)}}
	homePytest := &InferredGate{Argv: []string{"pytest"}}
	libPass := func() *store.Run {
		return inTurns(s1Placed(t, []string{"/lib", "/lib"}, edit(1, "b.go"), runAt(2, "go-test", "/lib")), "p2", "p2")
	}
	type row struct {
		name        string
		r           *store.Run
		root        string
		idx         *ProjectIndex
		inferred    *InferredGate
		libRequired bool
		flag        bool
		line        Row
		advisory    bool
		same        string // a row whose row, sentence and line gates this one's equal
	}
	rows := []row{
		{name: "T13 lib edited and passed, Stop at home, no history",
			r: libPass(), root: "/home", inferred: homePytest,
			libRequired: true, flag: true, line: RowVerified},
		{name: "T14 the same, home established",
			r: libPass(), root: "/home", idx: homeEstablished, inferred: homePytest,
			libRequired: true, flag: true, line: RowVerified, same: "T13 lib edited and passed, Stop at home, no history"},
		{name: "ruling 190 the same record, Stop at lib, no history anywhere",
			r: libPass(), root: "/lib",
			libRequired: true, flag: true, line: RowVerified},
		{name: "T84 case 1 lib passed with no edit, home established and passed in turn 1",
			r: inTurns(s1Placed(t, []string{"/home", "/lib"},
				runAt(1, "go-test", "/home"), runAt(2, "go-test", "/lib")), "p1", "p2"),
			root: "/home", idx: homeEstablished,
			libRequired: true, flag: true, line: RowRanOnly},
		{name: "T84 case 2 lib passed after an edit there",
			r: inTurns(s1Placed(t, []string{"/home", "/lib", "/lib"},
				runAt(1, "go-test", "/home"), edit(2, "b.go"), runAt(3, "go-test", "/lib")), "p1", "p2", "p2"),
			root: "/home", idx: homeEstablished,
			libRequired: true, flag: true, line: RowVerified},
		{name: "T84 case 3 case 1 with a read in place of home's run",
			r: inTurns(s1Placed(t, []string{"/home", "/lib"},
				scRead(1), runAt(2, "go-test", "/lib")), "p1", "p2"),
			root: "/home", idx: homeEstablished,
			libRequired: true, flag: true, line: RowRanOnly,
			same: "T84 case 1 lib passed with no edit, home established and passed in turn 1"},
		{name: "mirror home's learned, not required family passed beside lib's earlier row",
			r: inTurns(s1Placed(t, []string{"/lib", "/home"},
				runAt(1, "go-test", "/lib"), runAt(2, "go-vet", "/home")), "p1", "p2"),
			root: "/home", idx: homeVetLearned,
			libRequired: true, flag: true, line: RowRanOnly, advisory: true},
	}
	type got struct {
		summary Summary
		lines   []string
	}
	seen := map[string]got{}
	for _, c := range rows {
		t.Run(c.name, func(t *testing.T) {
			pt := dgPoint(lastSeqOf(c.r))
			v := EvaluateStop(c.r, c.idx, nil, pt, now, StopInput{Key: dgKey, Root: c.root, PromptID: "p2", Inferred: c.inferred})
			s := v.Summary
			var lines []string
			for _, g := range LineGates(v.Snap.Gates) {
				lines = append(lines, g.Gate)
			}
			libRequired, libRows := false, 0
			for i := range v.Snap.Gates {
				if g := &v.Snap.Gates[i]; g.root == "/lib" {
					libRequired, libRows = g.Required, libRows+1
				}
			}
			t.Logf("lib required %v (%d rows) flag %v row %s sentence %q line gates %v",
				libRequired, libRows, v.Snap.RecordGreen, s.Row, s.Sentence, lines)
			if libRows != 1 {
				t.Fatalf("%d gates at /lib, want 1: %+v", libRows, v.Snap.Gates)
			}
			if libRequired != c.libRequired || v.Snap.RecordGreen != c.flag || s.Row != c.line || s.Advisory() != c.advisory {
				t.Errorf("lib required %v flag %v row %s advisory %v, want %v %v %s %v",
					libRequired, v.Snap.RecordGreen, s.Row, s.Advisory(), c.libRequired, c.flag, c.line, c.advisory)
			}
			if s.Row == RowRed && s.Advisory() {
				t.Errorf("a red row carries %q (ruling 189 item 3)", sentenceAdvisoryOnly)
			}
			seen[c.name] = got{summary: s, lines: lines}
			if c.same == "" {
				return
			}
			other, ok := seen[c.same]
			if !ok {
				t.Fatalf("row %q is not read before this one", c.same)
			}
			if other.summary.Row != s.Row || other.summary.Sentence != s.Sentence || !slices.Equal(other.lines, lines) {
				t.Errorf("two lines: %s %q %v here, %s %q %v in %q",
					s.Row, s.Sentence, lines, other.summary.Row, other.summary.Sentence, other.lines, c.same)
			}
		})
	}
}
