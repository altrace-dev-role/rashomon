package disclose

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// startShownWords is each runner kind's word in the records inventory's
// start_shown clause (ruling 133 item 4). A kind with no row here fails the
// test below, so a sixth kind lands with its word.
var startShownWords = map[string]string{
	shape.RunnerTest:      "test",
	shape.RunnerBuild:     "build",
	shape.RunnerLint:      "lint",
	shape.RunnerTypecheck: "type check",
	shape.RunnerScan:      "scan",
}

// TestSS1_TheInventoryNamesEveryRunnerKind (ruling 133 item 4): the records
// file's inventory clause for start_shown names every kind on
// shape.RunnerKinds(), the list whose membership is the key's write
// condition (shape.StartShownApplies). Break: add a kind to the list without
// its word in the clause, or drop a word from the clause.
func TestSS1_TheInventoryNamesEveryRunnerKind(t *testing.T) {
	var holds string
	for _, f := range runSegmentFiles() {
		if f.Pattern == store.FileRecords {
			holds = f.Holds
		}
	}
	end := strings.Index(holds, "(start_shown, one bit, present only when true)")
	if end < 0 {
		t.Fatal("the records inventory names no start_shown clause")
	}
	start := strings.LastIndex(holds[:end], "whether the start of ")
	if start < 0 {
		t.Fatal("the start_shown clause has no opening")
	}
	clause := holds[start:end]
	for _, kind := range shape.RunnerKinds() {
		word, ok := startShownWords[kind]
		if !ok {
			t.Errorf("runner kind %q has no word for the inventory's start_shown clause", kind)
			continue
		}
		if !strings.Contains(clause, word) {
			t.Errorf("the start_shown clause %q does not name runner kind %q (%q)", clause, kind, word)
		}
	}
}
