package recap

import (
	"os"
	"reflect"
	"testing"
	"time"
)

// TestW94_AStopKeepsWhatAnotherSessionWroteSinceItsRead: session A's write
// begins from a read made before session B's Stop and prompt wrote theirs.
// B's claim, its flagged Stop and the take of it stand after A's write, so
// B's agent is not given the same done note twice, and A's own claim stands
// with them. Break: rename the state as it was read (no merged in
// writeState).
func TestW94_AStopKeepsWhatAnotherSessionWroteSinceItsRead(t *testing.T) {
	root := t.TempDir()
	markInstalled(t, root)
	path := statePath(root)
	now := time.UnixMilli(1_800_000_000_000)
	if _, err := ClaimTurn(root, "a", "a0", now, true, "", Owed{}, false); err != nil {
		t.Fatal(err)
	}
	stale, err := readState(path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := ClaimTurn(root, "b", "b1", now.Add(time.Second), true, "", Owed{Seq: 7, Gate: "go test"}, true); err != nil {
		t.Fatal(err)
	}
	if !TakeUnverified(root, "b") {
		t.Fatal("premise: b's flagged Stop was not taken")
	}

	stale.Spoken["a"], stale.Checked["a"] = "a1", "a1"
	stale.Unverified = map[string]string{"a": "a1"}
	if err := writeState(path, stale, "a"); err != nil {
		t.Fatal(err)
	}
	got, err := readState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Spoken["a"] != "a1" || got.Checked["a"] != "a1" || got.Unverified["a"] != "a1" {
		t.Errorf("a's own claim is lost: spoken %q, checked %q, unverified %q", got.Spoken["a"], got.Checked["a"], got.Unverified["a"])
	}
	if got.Spoken["b"] != "b1" || got.Unverified["b"] != "b1" || got.Owed["b"].Seq != 7 {
		t.Errorf("b's claim is lost: spoken %q, unverified %q, owed %+v", got.Spoken["b"], got.Unverified["b"], got.Owed["b"])
	}
	if TakeUnverified(root, "b") {
		t.Error("b's flagged Stop was taken twice: a's write put back the file from before the take")
	}
	if want := now.Add(time.Second).UnixMilli(); got.LastEvaluatedAtUnixMS != want {
		t.Errorf("last evaluated = %d, want b's %d: this write evaluated nothing", got.LastEvaluatedAtUnixMS, want)
	}
}

// TestW94_AMergeCarriesEveryMap: over a replaced file a write keeps the other
// session's entry in every map the state holds and puts its own beside it,
// and an entry it has not is gone, so a map added to state and left out of
// merged fails here. Break: leave one carry out of merged.
func TestW94_AMergeCarriesEveryMap(t *testing.T) {
	root := t.TempDir()
	markInstalled(t, root)
	path := statePath(root)
	first := newState()
	if err := writeState(path, first, ""); err != nil {
		t.Fatal(err)
	}
	mine, err := readState(path)
	if err != nil {
		t.Fatal(err)
	}
	maps := 0
	fill := func(s *state, ids ...string) {
		v := reflect.ValueOf(s).Elem()
		maps = 0
		for i := range v.NumField() {
			f := v.Field(i)
			if f.Kind() != reflect.Map {
				continue
			}
			maps++
			m := reflect.MakeMap(f.Type())
			for _, id := range ids {
				m.SetMapIndex(reflect.ValueOf(id), reflect.Zero(f.Type().Elem()))
			}
			f.Set(m)
		}
	}
	theirs := newState()
	fill(&theirs, "theirs", "dropped")
	if err := writeState(path, theirs, "theirs"); err != nil {
		t.Fatal(err)
	}

	fill(&mine, "mine")
	for _, id := range []string{"mine", "dropped"} {
		if err := writeState(path, mine, id); err != nil {
			t.Fatal(err)
		}
	}
	got, err := readState(path)
	if err != nil {
		t.Fatal(err)
	}
	if maps < 10 {
		t.Fatalf("premise: %d maps found in state, want 10 or more", maps)
	}
	v := reflect.ValueOf(got)
	for i := range v.NumField() {
		if v.Field(i).Kind() != reflect.Map {
			continue
		}
		var ids []string
		for _, k := range v.Field(i).MapKeys() {
			ids = append(ids, k.String())
		}
		if len(ids) != 2 || !v.Field(i).MapIndex(reflect.ValueOf("mine")).IsValid() || !v.Field(i).MapIndex(reflect.ValueOf("theirs")).IsValid() {
			t.Errorf("%s holds %q after the merge, want mine and theirs", v.Type().Field(i).Name, ids)
		}
	}
}

// TestW94_AFailureOverAReplacedFileKeepsTheClaims: RecordFailure claims for no
// session, so over a file replaced since its read it moves the two evaluation
// facts alone. Break: carry the stale maps where current is "".
func TestW94_AFailureOverAReplacedFileKeepsTheClaims(t *testing.T) {
	root := t.TempDir()
	markInstalled(t, root)
	path := statePath(root)
	now := time.UnixMilli(1_800_000_000_000)
	if err := RecordFailure(root, now); err != nil {
		t.Fatal(err)
	}
	stale, err := readState(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Claim(root, "b", "b1", now, true); err != nil {
		t.Fatal(err)
	}
	stale.LastEvaluatedAtUnixMS, stale.Healthy, stale.evaluated = now.Add(time.Minute).UnixMilli(), false, true
	if err := writeState(path, stale, ""); err != nil {
		t.Fatal(err)
	}
	got, err := readState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Spoken["b"] != "b1" || got.Healthy || got.LastEvaluatedAtUnixMS != now.Add(time.Minute).UnixMilli() {
		t.Errorf("after the failure: spoken %q, healthy %v, last %d; want b1, false and the failure's time",
			got.Spoken["b"], got.Healthy, got.LastEvaluatedAtUnixMS)
	}
}

// TestW9_AMergeKeepsTheLaterEvaluation: a failure whose write lands after that
// of a Stop evaluated later leaves the Stop's time and health, so status does
// not go back to an older evaluation; one of the same millisecond is the
// write's. A claim made by an older write still stands. Break: carry the two
// facts whatever their time.
func TestW9_AMergeKeepsTheLaterEvaluation(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	for _, tc := range []struct {
		name    string
		at      time.Time
		last    time.Time
		healthy bool
	}{
		{"an older one", now.Add(-time.Second), now, true},
		{"one of the same time", now, now, false},
		{"a later one", now.Add(time.Second), now.Add(time.Second), false},
	} {
		root := t.TempDir()
		markInstalled(t, root)
		path := statePath(root)
		if _, err := Claim(root, "a", "a0", now.Add(-time.Minute), true); err != nil {
			t.Fatal(err)
		}
		stale, err := readState(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Claim(root, "b", "b1", now, true); err != nil {
			t.Fatal(err)
		}
		stale.LastEvaluatedAtUnixMS, stale.Healthy, stale.evaluated = tc.at.UnixMilli(), false, true
		stale.Spoken["a"] = "a1"
		if err := writeState(path, stale, "a"); err != nil {
			t.Fatal(err)
		}
		got, err := readState(path)
		if err != nil {
			t.Fatal(err)
		}
		if got.LastEvaluatedAtUnixMS != tc.last.UnixMilli() || got.Healthy != tc.healthy {
			t.Errorf("%s: last %d, healthy %v; want %d, %v", tc.name, got.LastEvaluatedAtUnixMS, got.Healthy, tc.last.UnixMilli(), tc.healthy)
		}
		if got.Spoken["a"] != "a1" || got.Spoken["b"] != "b1" {
			t.Errorf("%s: spoken %v, want a1 and b1", tc.name, got.Spoken)
		}
	}
}

// TestW94_AStaleWriteOverADamagedFileStillLands: the file was replaced since
// the read by one that does not read: there is nothing to merge, and the
// write goes on with what it holds, leaving no temporary file. Break: return
// the re-read's error from writeState.
func TestW94_AStaleWriteOverADamagedFileStillLands(t *testing.T) {
	root := t.TempDir()
	markInstalled(t, root)
	path := statePath(root)
	if _, err := Claim(root, "a", "a1", time.Now(), true); err != nil {
		t.Fatal(err)
	}
	stale, err := readState(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{half"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeState(path, stale, "a"); err != nil {
		t.Fatal(err)
	}
	if got, err := readState(path); err != nil || got.Spoken["a"] != "a1" {
		t.Errorf("after the write: spoken %q, %v; want a1", got.Spoken["a"], err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Errorf("the root holds %v, want install.json and %s", entries, StateFileName)
	}
}
