package learn

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer"
)

// The learner's own caps (HD10): 16 MiB for a project, 64 MiB for them all.

// fillKept makes a kept file of n bytes in proj's folder, sparse, so a test
// reaches a cap without writing it.
func fillKept(t *testing.T, root, proj, rel string, n int64) {
	t.Helper()
	p := filepath.Join(root, DirLearn, proj, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(n); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// heldBytes is projectLearnBytes and totalLearnBytes.
func heldBytes(t *testing.T, root string) (inProject, inAll int64) {
	t.Helper()
	inProject, err := projectLearnBytes(root, project)
	if err != nil {
		t.Fatal(err)
	}
	if inAll, err = totalLearnBytes(root); err != nil {
		t.Fatal(err)
	}
	return inProject, inAll
}

// leaveRoom fills other files until room bytes are left under one of the two
// caps: the project's by its own episodes, or the total by other projects'.
func leaveRoom(t *testing.T, root, which string, room int64) {
	t.Helper()
	inProject, inAll := heldBytes(t, root)
	if which == "project" {
		fillKept(t, root, project, FileEpisodes, CapProjectLearn-inProject-room)
		return
	}
	left := CapTotalLearn - inAll - room
	for i := 0; left > 0; i++ {
		n := min(left, CapProjectLearn)
		fillKept(t, root, fmt.Sprintf("other-%d", i), FileEpisodes, n)
		left -= n
	}
}

// TestHD10_TheLearnerCapsHoldForRowsAndWholeFiles: under each cap a write
// that just fits lands, one byte more is refused whole, and a file replaced
// by one as large is charged once. The project's cap is that project's alone.
func TestHD10_TheLearnerCapsHoldForRowsAndWholeFiles(t *testing.T) {
	for _, which := range []string{"project", "total"} {
		t.Run(which, func(t *testing.T) {
			root := t.TempDir()
			if p, a := heldBytes(t, root); p != 0 || a != 0 {
				t.Fatalf("no learn folder holds %d and %d bytes, want none", p, a)
			}
			leaveRoom(t, root, which, 100)
			hundred := []byte(strings.Repeat("a", 100))
			if err := ReplaceKept(root, project, FileEffects, append([]byte("a"), hundred...)); !errors.Is(err, ErrOverCap) {
				t.Errorf("101 bytes into 100: err %v, want ErrOverCap", err)
			}
			if _, err := os.Lstat(keptPath(root, FileEffects)); err == nil {
				t.Error("a refused write left effects.json")
			}
			for i := range 2 {
				if err := ReplaceKept(root, project, FileEffects, hundred); err != nil {
					t.Errorf("write %d of the same 100 bytes: %v", i, err)
				}
			}
			if err := AppendRow(root, project, FileEpisodes, []byte("b")); !errors.Is(err, ErrOverCap) {
				t.Errorf("a row past the cap: err %v, want ErrOverCap", err)
			}
			if err := ReplaceKept(root, project, DirRequests+"/a.json", []byte("b")); !errors.Is(err, ErrOverCap) {
				t.Errorf("a request past the cap: err %v, want ErrOverCap", err)
			}
			// 50 bytes given back are 50 a row may take, its line break counted.
			if err := ReplaceKept(root, project, FileEffects, hundred[:50]); err != nil {
				t.Fatal(err)
			}
			if which == "total" {
				if err := AppendRow(root, project, FileEpisodes, hundred[:50]); !errors.Is(err, ErrOverCap) {
					t.Errorf("51 bytes into 50: err %v, want ErrOverCap", err)
				}
				if err := AppendRow(root, project, FileEpisodes, hundred[:49]); err != nil {
					t.Errorf("50 bytes into 50: %v", err)
				}
				if _, a := heldBytes(t, root); a != CapTotalLearn {
					t.Errorf("learn/ holds %d bytes, want exactly %d", a, CapTotalLearn)
				}
				return
			}
			if err := ReplaceKept(root, project, DirRequests+"/a.json", hundred[:50]); err != nil {
				t.Errorf("50 bytes into 50: %v", err)
			}
			if p, _ := heldBytes(t, root); p != CapProjectLearn {
				t.Errorf("the project holds %d bytes, want exactly %d", p, CapProjectLearn)
			}
			if err := AppendRow(root, "another-project", FileEpisodes, []byte("b")); err != nil {
				t.Errorf("a full project refused another's row: %v", err)
			}
		})
	}
}

// TestHD10_ALabelTrimsToTheTighterCap: a label file well under CapLabels, in a
// learner with ten bytes left, takes a new row by dropping its oldest ones, no
// more than the row needs, and the state stays signed.
func TestHD10_ALabelTrimsToTheTighterCap(t *testing.T) {
	for _, which := range []string{"project", "total"} {
		t.Run(which, func(t *testing.T) {
			root := t.TempDir()
			l := lessonsAt(t, root, probationNpm)
			signLabels(t, l, fireRows(t, "npm-ci", 1000, steer.LabelConfirmed))
			l = open(t, root, t1)
			before := labelSize(t, root)
			leaveRoom(t, root, which, 10)
			lb := Label{LessonID: "npm-ci", SessionID: "new", Label: steer.LabelConfirmed, Basis: strings.Repeat("no ", 330)}
			if err := l.AppendLabel(lb); err != nil {
				t.Fatalf("a label with room for none but by a trim: %v", err)
			}
			if n := labelSize(t, root); n > before+10 || n < before-4096 {
				t.Errorf("labels.ndjson went from %d to %d bytes; want at most 10 more, and only the oldest rows gone", before, n)
			}
			l = open(t, root, t1)
			if l.Quarantined || !l.Labeled("npm-ci", "new") || l.Labeled("npm-ci", "s0") || !l.Labeled("npm-ci", "s999") {
				t.Errorf("quarantined %t; want the new row and the newest kept, and the oldest gone", l.Quarantined)
			}
		})
	}
}

// TestHD10_ALabelNoTrimCanFitIsRefused: with no label to drop and no room for
// the row, the append is ErrOverCap, no empty label file is left for the next
// Open to find unsigned, and the lessons stand.
func TestHD10_ALabelNoTrimCanFitIsRefused(t *testing.T) {
	root := t.TempDir()
	l := lessonsAt(t, root, probationNpm)
	leaveRoom(t, root, "project", 10)
	if err := l.AppendLabel(Label{LessonID: "npm-ci", SessionID: "new", Label: steer.LabelConfirmed}); !errors.Is(err, ErrOverCap) {
		t.Fatalf("err %v, want ErrOverCap", err)
	}
	if _, err := os.Lstat(keptPath(root, FileLabels)); err == nil {
		t.Error("the refused row left a labels.ndjson")
	}
	if open(t, root, t1).Quarantined {
		t.Error("the refusal quarantined the ledger")
	}
}

// TestHD10_MarksWithNoRoomDoNotEndTheRun: a run whose episodes take the last
// of the project's room cannot write marks.json; it says a cap was reached and
// still proposes the lesson the episodes make.
func TestHD10_MarksWithNoRoomDoNotEndTheRun(t *testing.T) {
	src := mineDir(t, 3)
	free := t.TempDir()
	mineRun(t, free, src, MineOptions{})
	info, err := os.Stat(keptPath(free, FileEpisodes))
	if err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	open(t, root, t0)
	held, _ := heldBytes(t, root)
	fillKept(t, root, project, DirRequests+"/pad.json", CapProjectLearn-held-info.Size()-10)
	res := mineRun(t, root, src, MineOptions{})
	if !res.OverCap || res.Episodes != 3 || res.Proposed != 1 {
		t.Errorf("%+v; want the cap said, three episodes kept and one lesson proposed", res)
	}
	if _, err := os.Lstat(keptPath(root, FileMarks)); err == nil {
		t.Error("marks.json was written past the cap")
	}
}
