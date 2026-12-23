package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/learn"
)

// TestLOCK1_ALearnVerbSaysTheRowsItDropped: a label command that was
// stopped before its save leaves a row in the ledger's labels that no save
// signed. The next learn verb at the terminal says how many rows it
// dropped, and the lesson is where it was, not sent back to proposed for a
// person to approve again. The verb after that says nothing of rows: it was
// said once.
func TestLOCK1_ALearnVerbSaysTheRowsItDropped(t *testing.T) {
	e := trigEnv(t)
	e.keyedLesson(learn.ModeCorrective, trigKey)
	path := filepath.Join(e.root, learn.DirLearn, e.project, learn.FileLabels)
	row := `{"lesson_id":"` + trigID + `","session_id":"s","at_unix_ms":9,"label":"refuted"}` + "\n"
	if err := os.WriteFile(path, []byte(row), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(e.cwd)
	var out bytes.Buffer
	if err := cmdLearn(nil, &out); err != nil {
		t.Fatalf("learn: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "1 label row(s)") || !strings.Contains(out.String(), "no lesson was quarantined") {
		t.Errorf("the verb printed %q; want it to say the one row it dropped and that nothing was quarantined", out.String())
	}
	l := e.readLedger()
	if ls := l.Lessons(); len(ls) != 1 || ls[0].Tier != learn.TierProbation || l.Tally(trigID).Fires != 0 {
		t.Errorf("after the verb: %+v, tally %+v; want the lesson on probation and the row counted for nothing", ls, l.Tally(trigID))
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the labels file is still there (%v): the state a save signed held none", err)
	}
	out.Reset()
	if err := cmdLearn(nil, &out); err != nil || strings.Contains(out.String(), "label row(s)") {
		t.Errorf("the verb after: %v, %q; want no word of dropped rows", err, out.String())
	}
}
