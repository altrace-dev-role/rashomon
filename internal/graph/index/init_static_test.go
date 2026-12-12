package index

import (
	"fmt"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
)

// noRoomWhy is a function that giveWay calls where it leaves a unit out
// (RES-2: the Sprintf that built it as a package variable allocated at every
// start of the binary). These tests ask for the text 47c38977 built, copied
// from git in init_static_oracle_test.go.

// The function returns the text the package variable held.
func TestInitStatic_NoRoomWhyIsTheOldText(t *testing.T) {
	if got := noRoomWhy(); got != noRoomWhyOracle {
		t.Errorf("noRoomWhy() = %q; at 47c38977 the variable held %q", got, noRoomWhyOracle)
	}
}

// giveWay, given more units than the file has room for, leaves out each unit
// from the end with the old text as its reason, and the units left out share
// it: the text is built where it is used, on the first unit left out.
func TestInitStatic_GiveWayNamesEachUnitLeftOutWithTheOldText(t *testing.T) {
	var inf Inferred
	for i := 0; i < 5; i++ {
		path := fmt.Sprintf("p%d/%s", i, strings.Repeat("a", 20<<10))
		inf.Units = append(inf.Units, InferredUnit{Lang: "x", Unit: lang.Unit{Path: path, Yields: true}})
		inf.Config.Units = append(inf.Config.Units, Unit{Path: path, Lang: "x"})
	}
	giveWay(&inf)
	if len(inf.Left) < 2 {
		t.Fatalf("giveWay left out %d units of 5 that are about 20 KiB each; want at least 2", len(inf.Left))
	}
	for _, l := range inf.Left {
		if l.Why != noRoomWhyOracle {
			t.Errorf("giveWay left %q out for %q; at 47c38977 the reason was %q", l.Path[:2], l.Why, noRoomWhyOracle)
		}
	}
}
