package verify

import (
	"bytes"
	"fmt"
	"math"
	"math/rand"
	"testing"
)

// cutOneAtATime is Cut taking its plan's entries one by one, the record
// marshalled after each, until it fits: what the search by halves answers.
func cutOneAtATime(snap Snapshot) Checkpoint {
	rec := header(snap, cpAt)
	c := cutter{p: project(snap), rec: &rec}
	plan := c.plan()
	c.fill()
	n := size(&rec)
	rec.Truncated = !fits(n)
	if rec.Truncated {
		n = size(&rec)
	}
	for _, it := range plan {
		if fits(n) {
			break
		}
		c.gone[it.list][it.at] = true
		c.fill()
		n = size(&rec)
	}
	return rec
}

// TestVER51h_CutByHalvesTakesWhatOneAtATimeTakes: the record is byte for byte
// the one entries taken one at a time leave, whether nothing, some or all of
// them go: a record a byte either side of the budget, practice json cannot
// encode, a header over the budget on its own, and random mixes of every list.
func TestVER51h_CutByHalvesTakesWhatOneAtATimeTakes(t *testing.T) {
	check := func(name string, snap Snapshot) Checkpoint {
		t.Helper()
		got := cpCut(t, snap)
		if g, w := cpJSON(t, got), cpJSON(t, cutOneAtATime(snap)); !bytes.Equal(g, w) {
			t.Errorf("%s: cut to %d bytes\n%s\nwant %d\n%s", name, len(g), g, len(w), w)
		}
		return got
	}
	check("the empty snapshot", cpSnap())
	check("200 green gates", cpGates200())
	for over := -2; over <= 2; over++ {
		check(fmt.Sprintf("every list, %d bytes over", over), cpOver(t, cpFull(), over))
	}
	nan := cpGates200()
	nan.Practice = cpPractice()
	nan.Practice.Components.Claims = math.NaN()
	if cp := check("practice json cannot encode", nan); cp.Practice != nil || cp.PracticeOmitted != practiceComponents {
		t.Error("a practice json cannot encode is kept")
	}
	small := cpSnap()
	small.Practice = cpPractice()
	small.Practice.Components.Gates = math.Inf(1)
	small.Gates = append(small.Gates, cpGate(1, Red, 9))
	if cp := check("only the practice to go", small); len(cp.Gates) != 1 {
		t.Error("a gate was cut where taking the practice was enough")
	}
	huge := cpGates200()
	huge.ProjectRoot = "/" + string(bytes.Repeat([]byte("a"), 2*CheckpointMaxBytes))
	if cp := check("a header over the budget", huge); len(cp.Gates)+len(cp.Claims) != 0 {
		t.Error("entries are left in a record still over the budget")
	}

	r := rand.New(rand.NewSource(2))
	states := []State{Green, Red, Unknown, Absent, Backgrounded}
	for i := range 60 {
		snap := cpSnap()
		for g := range r.Intn(40) {
			snap.Gates = append(snap.Gates, cpGate(g, states[r.Intn(len(states))], int64(r.Intn(500))))
		}
		for c := range r.Intn(20) {
			snap.Claims = append(snap.Claims, cpClaim(c, r.Intn(2) == 0, Verdict(states[r.Intn(len(states))])))
		}
		for range r.Intn(60) {
			snap.Integrity.Unresolved = append(snap.Integrity.Unresolved, IntegrityEntry{Check: StoreTouched, Seq: int64(r.Intn(900))})
		}
		if r.Intn(2) == 0 {
			snap.Practice = cpPractice()
		}
		check(fmt.Sprintf("random snapshot %d", i), snap)
	}
}

// TestVER51i_CutMarshalsALongListAFewTimes: 5,000 integrity entries are cut to
// the budget, the newest kept, on a few marshals of the record. Each allocates
// at least the record's own bytes, so what Cut allocates bounds how many it
// made: one for each entry cut would be thousands of times the list.
func TestVER51i_CutMarshalsALongListAFewTimes(t *testing.T) {
	snap := cpSnap()
	for i := range 5000 {
		snap.Integrity.Unresolved = append(snap.Integrity.Unresolved, IntegrityEntry{Check: StoreTouched, Seq: int64(i + 1)})
	}
	cp := cpCut(t, snap)
	kept := cp.Integrity.Unresolved
	if cp.IntegrityOmitted+len(kept) != 5000 || len(kept) == 0 || kept[len(kept)-1].Seq != 5000 || kept[0].Seq != int64(cp.IntegrityOmitted+1) {
		t.Fatalf("kept %d and omitted %d of 5000, want the newest kept", len(kept), cp.IntegrityOmitted)
	}
	one := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			Cut(snap, cpAt)
		}
	})
	if got := one.AllocedBytesPerOp(); got > 64<<20 {
		t.Errorf("Cut allocated %d MiB, want at most 64", got>>20)
	}
}
