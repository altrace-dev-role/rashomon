package disclose

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// updateBlockPins is the SHA-256 of the block a store on screen 9, the 1.0
// tag's, is shown at each ScopeVersion: UpdateLines(9) joined by newlines,
// the bytes the notice record hashes (ruling 52). A change to a line, to the
// table's order or to which entries are LINE moves this digest; a new
// ScopeVersion adds its row here in the same commit, and a row is never
// edited, as scopeTextPins.
var updateBlockPins = map[int]string{
	// 20 is the first block: line 1 (screen 14), the removal line, ruling
	// 57's lines 2 to 8, the lines of rulings 134 and 159, and ruling 217
	// items 1 and 6 and ruling 240 item 4.
	20: "a2c66423062e2152cb550741ab86f0a8c19a738a53b90fd23b45317c0344c8d1",
	// 21 adds the learning release's lines: what a learn command reads and
	// keeps, the model step's folders, sources, and the count of other hooks.
	21: "207bcd7a6487fa74842c297daf486466b5806d36d565000838865121ca6f4b0a",
	// 22 adds one line for the two 1.2 wording gaps, the test setup read when
	// a request is sent and the read of every project by learn replay, and
	// one for the 1.0 one: audit's read of every project and what its --keep
	// stores. So that the block, a blank row and the question fit 24 rows
	// with one to spare, the two 1.0 gaps of screen 20 share one line, and
	// what a learn command reads and what it keeps share one.
	22: "b9a66970555052071a02d9b2befe89ef07d9ad3328ad77602eba8061d621f66d",
}

func TestUPD1_TheBlockShownAtScreen9IsPinned(t *testing.T) {
	want, ok := updateBlockPins[ScopeVersion]
	if !ok {
		t.Fatalf("updateBlockPins has no row for ScopeVersion %d: a new screen adds its row in the same commit", ScopeVersion)
	}
	sum := sha256.Sum256([]byte(strings.Join(UpdateLines(9), "\n")))
	if got := hex.EncodeToString(sum[:]); got != want {
		t.Errorf("the block a store on screen 9 is shown hashes to %s, pinned %s at ScopeVersion %d", got, want, ScopeVersion)
	}
}

func TestUPD2_EachLineFits80ColumnsAndPrintsOnce(t *testing.T) {
	block := UpdateLines(0)
	if len(block) == 0 || block[0] != UpdateHeader {
		t.Fatalf("UpdateLines(0) does not open with the header:\n%s", strings.Join(block, "\n"))
	}
	seen := map[string]bool{}
	for _, l := range block {
		if n := utf8.RuneCountInString(l); n > 80 {
			t.Errorf("%d columns, over 80: %q", n, l)
		}
		if seen[l] {
			t.Errorf("printed twice: %q", l)
		}
		seen[l] = true
	}
}

func TestUPD3_TheTableIsWellFormed(t *testing.T) {
	classes := []UpdateClass{UpdateLine, UpdateCovered, UpdateOwnState}
	kinds := []UpdateKind{KindFile, KindHook, KindSettings, KindOutput, KindSwitch, KindEnv, KindField, KindAct}
	keys := map[string]bool{}
	for _, e := range UpdateEntries() {
		id := string(e.Kind) + ":" + e.Key
		switch {
		case !slices.Contains(kinds, e.Kind):
			t.Errorf("%s: kind %q is not one of %v", id, e.Kind, kinds)
		case !slices.Contains(classes, e.Class):
			t.Errorf("%s: class %q is not one of %v", id, e.Class, classes)
		case e.Key == "":
			t.Errorf("an entry of kind %s has no key", e.Kind)
		case keys[id]:
			t.Errorf("%s: entered twice", id)
		case e.First <= 9 || e.First > ScopeVersion:
			t.Errorf("%s: first screen %d is not in 10..%d", id, e.First, ScopeVersion)
		case e.Class == UpdateLine && !strings.HasPrefix(e.Line, "- "):
			t.Errorf("%s: a LINE entry's line %q does not start with \"- \"", id, e.Line)
		case e.Class != UpdateLine && e.Line != "":
			t.Errorf("%s: a %s entry carries a line, which never prints", id, e.Class)
		case e.Cite == "":
			t.Errorf("%s: no ruling or screen words cited", id)
		}
		keys[id] = true
	}
}

func TestUPD4_AStoreGetsTheLinesAboveItsScreen(t *testing.T) {
	has := func(onFile int, line string) bool { return slices.Contains(UpdateLines(onFile), line) }
	for _, c := range []struct {
		onFile int
		line   string
		want   bool
	}{
		{19, lineTestDigest, true},
		{19, lineIgnoreFile, true},
		{19, lineRemovesIndex, true},
		{19, lineTrusted, true},
		{19, lineRashomonFolder, false},
		{19, lineSummaryCounts, false},
		{13, lineRashomonFolder, true},
		{13, lineParentFolder, false},
		// Line 6 holds two entries, first screens 10 and 15: a store
		// between them still gets it, through the later one.
		{12, linePythonNames, true},
		{15, linePythonNames, false},
		{9, linePythonNames, true},
	} {
		if got := has(c.onFile, c.line); got != c.want {
			t.Errorf("a store on screen %d gets %q: %v, want %v", c.onFile, c.line, got, c.want)
		}
	}
	if got := UpdateLines(ScopeVersion); got != nil {
		t.Errorf("a store on this build's screen is shown a block:\n%s", strings.Join(got, "\n"))
	}
	if got := UpdateLines(ScopeVersion + 1); got != nil {
		t.Errorf("a store above this build's screen is shown a block:\n%s", strings.Join(got, "\n"))
	}
}
