package directive

import (
	"reflect"
	"testing"
)

// typedPaths is a constant array indexed by the p constants (RES-2: the
// function that built it at package init allocated at every start of the
// binary). A key left out of its literal leaves a zero path, and a doubled or
// an out-of-range key is a compile error; these tests ask for the rest: that
// every index is named and that each path is the one 47c38977 built, copied
// from git in init_static_oracle_test.go.

// Every index from 0 to pCount-1 names a path. A zero Path has no Elems, and
// StreamOne would refuse it for its mode.
func TestInitStatic_TypedPathsNameEveryIndex(t *testing.T) {
	for i := 0; i < pCount; i++ {
		if len(typedPaths[i].Elems) == 0 {
			t.Errorf("typedPaths[%d] names no path: a key is missing from the table", i)
		}
	}
}

// typedPaths[:], what StreamOne is given, is the slice 47c38977 built, element
// by element: Elems, Max, Mode, String and Fold.
func TestInitStatic_TypedPathsAreTheSliceOfTheOldFunction(t *testing.T) {
	got, want := typedPaths[:], typedPathsOracle
	if len(got) != len(want) {
		t.Fatalf("typedPaths holds %d paths; the 47c38977 slice holds %d", len(got), len(want))
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("typedPaths[%d] = %+v; at 47c38977 it was %+v", i, got[i], want[i])
		}
	}
}
