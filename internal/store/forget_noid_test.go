package store

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
)

// planCheckAt appends a plan_check, a record that carries no tool_use_id,
// recorded at ms.
func planCheckAt(t *testing.T, st *Store, session string, ms int64) {
	t.Helper()
	if err := st.AppendRecord(session, NewPlanCheck(session, 1, nil, 0, 0, 0, nil, ms)); err != nil {
		t.Fatal(err)
	}
}

// checkpointAt appends a checkpoint (type verify), the record a commit
// receipt digests, recorded at ms.
func checkpointAt(t *testing.T, st *Store, session string, ms int64) {
	t.Helper()
	rec := verifyRecord(session)
	rec.RecordedAtMS = ms
	if err := st.AppendRecord(session, rec); err != nil {
		t.Fatal(err)
	}
}

// recordInstants is the recorded_at_unix_ms of each line of a session's
// records file whose type is kind, in file order.
func recordInstants(t *testing.T, st *Store, session, kind string) []int64 {
	t.Helper()
	var got []int64
	for _, line := range recordLines(t, st, session) {
		if line == "" {
			continue
		}
		var h struct {
			Type         string `json:"type"`
			RecordedAtMS int64  `json:"recorded_at_unix_ms"`
		}
		if json.Unmarshal([]byte(line), &h) != nil {
			t.Fatalf("records line does not parse: %q", line)
		}
		if h.Type == kind {
			got = append(got, h.RecordedAtMS)
		}
	}
	return got
}

func sameInstants(got []int64, want ...int64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// TestForgetWindowRemovesRecordsWithoutAnIDByTheirOwnInstant: a record with
// no tool_use_id -- a checkpoint, a plan_check -- belongs to no call, so it
// leaves by its own recorded instant. Grouped by its empty id, one such
// record inside the window took every other one in the run with it, after
// the window too, while the gap named only the window.
func TestForgetWindowRemovesRecordsWithoutAnIDByTheirOwnInstant(t *testing.T) {
	for _, tc := range []struct {
		name               string
		from, to           *time.Time
		wantGone, wantKept int64
		wantFrom, wantTo   int64
	}{
		{"before", nil, ptrTime(time.UnixMilli(2_000)), 1_000, 900_000, 1_000, 2_000},
		{"since", ptrTime(time.UnixMilli(500_000)), nil, 900_000, 1_000, 500_000, 1_000_000},
	} {
		st, err := Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		const session = "sess-noid"
		planCheckAt(t, st, session, 1_000)
		planCheckAt(t, st, session, 900_000)

		gaps, err := st.ForgetWindow(tc.from, tc.to, time.UnixMilli(1_000_000))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(gaps) != 1 || gaps[0].RemovedRecords != 1 || gaps[0].FromUnixMS != tc.wantFrom || gaps[0].ToUnixMS != tc.wantTo {
			t.Errorf("%s: gaps %+v, want one gap over [%d, %d) counting 1 record", tc.name, gaps, tc.wantFrom, tc.wantTo)
		}
		if got := recordInstants(t, st, session, TypePlanCheck); !sameInstants(got, tc.wantKept) {
			t.Errorf("%s: plan_checks left at %v, want only the one at %d (the one at %d removed)", tc.name, got, tc.wantKept, tc.wantGone)
		}
	}
}

// TestForgetWindowGroupsCallsAndNotRecordsWithoutAnID: a call whose
// declaration is inside the window leaves whole, its terminal outside the
// window with it, while the records with no id on either side are decided
// one by one. The gap counts exactly the lines removed, and a checkpoint
// kept is kept byte for byte, so the receipt digest of it still matches.
func TestForgetWindowGroupsCallsAndNotRecordsWithoutAnID(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const session = "sess-mixed"
	declareAt(t, st, session, "toolu_in", 1_000)
	checkpointAt(t, st, session, 1_200)
	planCheckAt(t, st, session, 1_500)
	spillAt(t, st, session, "toolu_in", 5_000)
	planCheckAt(t, st, session, 6_000)
	checkpointAt(t, st, session, 7_000)
	declareAt(t, st, session, "toolu_out", 8_000)

	before, ok, _, err := st.LatestRecordBytes(session, TypeVerify)
	if err != nil || !ok {
		t.Fatalf("premise: latest checkpoint ok=%v err=%v", ok, err)
	}

	cut := time.UnixMilli(2_000)
	gaps, err := st.ForgetWindow(nil, &cut, time.UnixMilli(9_000))
	if err != nil {
		t.Fatal(err)
	}
	// toolu_in's declaration and spilled terminal, the checkpoint at 1200 and
	// the plan_check at 1500.
	if len(gaps) != 1 || gaps[0].RemovedRecords != 4 || gaps[0].FromUnixMS != 1_000 || gaps[0].ToUnixMS != 2_000 {
		t.Fatalf("gaps %+v, want one gap over [1000, 2000) counting 4 records", gaps)
	}
	if got := spilledIDs(t, st, session); len(got) != 0 {
		t.Errorf("spill holds %v, want toolu_in's terminal gone with its declaration", got)
	}
	if got := recordInstants(t, st, session, TypeDeclaration); !sameInstants(got, 8_000) {
		t.Errorf("declarations left at %v, want only toolu_out's at 8000", got)
	}
	if got := recordInstants(t, st, session, TypePlanCheck); !sameInstants(got, 6_000) {
		t.Errorf("plan_checks left at %v, want only the one at 6000", got)
	}
	if got := recordInstants(t, st, session, TypeVerify); !sameInstants(got, 7_000) {
		t.Errorf("checkpoints left at %v, want only the one at 7000", got)
	}
	after, ok, _, err := st.LatestRecordBytes(session, TypeVerify)
	if err != nil || !ok || !bytes.Equal(after, before) {
		t.Errorf("latest checkpoint after forget is %q (ok=%v err=%v), want the bytes before it, %q", after, ok, err, before)
	}
}

// TestForgetHostRemovesADeclarationWithoutAnIDAlone: a declaration with no
// tool_use_id that named the host is that host's record and leaves, but its
// empty id names no call, so nothing else leaves with it -- not the records
// with no id, and not another call.
func TestForgetHostRemovesADeclarationWithoutAnIDAlone(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const session = "sess-host-noid"
	declareAt(t, st, session, "", 1_000, "a.example")
	planCheckAt(t, st, session, 1_000)
	declareAt(t, st, session, "toolu_b", 2_000, "b.example")
	checkpointAt(t, st, session, 3_000)

	gaps, err := st.ForgetHost("a.example", time.UnixMilli(9_000))
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 1 || gaps[0].RemovedRecords != 1 || gaps[0].FromUnixMS != 1_000 || gaps[0].ToUnixMS != 1_000 {
		t.Fatalf("gaps %+v, want one gap at 1000 counting the declaration that named a.example", gaps)
	}
	if got := recordInstants(t, st, session, TypeDeclaration); !sameInstants(got, 2_000) {
		t.Errorf("declarations left at %v, want only toolu_b's at 2000", got)
	}
	if got := recordInstants(t, st, session, TypePlanCheck); !sameInstants(got, 1_000) {
		t.Errorf("plan_checks left at %v, want the one at 1000 kept", got)
	}
	if got := recordInstants(t, st, session, TypeVerify); !sameInstants(got, 3_000) {
		t.Errorf("checkpoints left at %v, want the one at 3000 kept", got)
	}
}

func ptrTime(t time.Time) *time.Time { return &t }
