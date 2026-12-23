package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/learn"
)

// TestRank12_BriefFitThenEvalKeepsWeightsAndPrintsRecall: brief-fit keeps a
// weights file under learn/<project>; brief-eval ranks the rows by it and
// prints recall at 3 and 6 and the precision of the lines kept.
func TestRank12_BriefFitThenEvalKeepsWeightsAndPrintsRecall(t *testing.T) {
	st, _, dir := bodiesHere(t)
	var rows strings.Builder
	for i := 0; i < 12; i++ {
		label := "0"
		ev := "0.1"
		if i%4 == 0 {
			label, ev = "1", "0.9"
		}
		rows.WriteString(`{"id":"f` + string(rune('a'+i)) + `","text":"fact","hops":1,"age_days":5,"evidence":` + ev +
			`,"authority":"earned","useful":0.5,"label":` + label + "}\n")
	}
	file := filepath.Join(t.TempDir(), "rows.ndjson")
	if err := os.WriteFile(file, []byte(rows.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := learnRun(t, "brief-fit", file)
	if code != 0 || !strings.Contains(out, "fitted 12 rows") {
		t.Fatalf("fit: exit %d, out %q, stderr %q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(st.Root(), learn.DirLearn, dir, learn.FileRank)); err != nil {
		t.Fatalf("no weights file: %v", err)
	}
	code, out, errOut = learnRun(t, "brief-eval", file)
	if code != 0 {
		t.Fatalf("eval: exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"recall@3 1.000", "recall@6 1.000", "precision of the 6 lines kept 0.500"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	for _, args := range [][]string{{"brief-fit"}, {"brief-eval", "a", "b"}, {"brief-eval", filepath.Join(t.TempDir(), "none")}} {
		if code, _, _ := learnRun(t, args...); code == 0 {
			t.Errorf("%v succeeded", args)
		}
	}
}
