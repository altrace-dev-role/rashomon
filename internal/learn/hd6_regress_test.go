package learn

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/steer"
)

// TestHD6_ArmedWithNoEpochReadsALineUnderAnyKeyOfTheLesson (HD6-1): a lesson
// given after a compaction has its line under that epoch's key and none under
// its bare id. A caller that read no compaction mark asks with no epoch, and
// the line still says the lesson was given. Premise: the given set holds the
// epoch's key alone. Break: ask for the bare id only, and a mark that is not
// read re-arms every lesson given since the last compaction.
func TestHD6_ArmedWithNoEpochReadsALineUnderAnyKeyOfTheLesson(t *testing.T) {
	given := map[string]bool{DeliveryKey("l1", "ab12"): true}
	if given["l1"] {
		t.Fatal("premise: the bare id is in the given set")
	}
	if Armed(given, "l1", "") {
		t.Error("with no epoch read, a lesson given after a compaction is armed again")
	}
	if Armed(given, "l1", "ab12") {
		t.Error("the lesson is armed in the epoch it was given in")
	}
	if !Armed(given, "l1", "cd34") {
		t.Error("a later compaction, read, does not re-arm it")
	}
	// Another lesson is not disarmed by it: not one whose id the key's id
	// starts, nor one whose id starts the key's.
	for _, id := range []string{"l2", "l", "l10", "ab12"} {
		if !Armed(given, id, "") {
			t.Errorf("a line under %s disarmed lesson %q", DeliveryKey("l1", "ab12"), id)
		}
	}
	// A key the set holds as not given says nothing, and the unchecked flag's
	// key is its own: it disarms the flag and no lesson.
	if !Armed(map[string]bool{DeliveryKey("l1", "ab12"): false}, "l1", "") {
		t.Error("a key held as not given disarmed its lesson")
	}
	flag := map[string]bool{UncheckedKey: true}
	if !Armed(flag, "l1", "") || !Armed(flag, "", "") || Armed(flag, UncheckedKey, "") {
		t.Error("the unchecked flag's key is not the flag's alone")
	}
}

// TestHD6_KeyedLessonsDoNotCountAgainstThePromptsFew (HD6-3): every lesson
// with no key is relevant to any prompt while the project holds pickAll of
// them or fewer, and a lesson with a key is the trigger path's and is not
// counted. Premise: pickAll plain lessons beside as many mined ones. Break:
// count every lesson, and a project's mined lessons turn its few plain ones
// off for each prompt that names no path of theirs.
func TestHD6_KeyedLessonsDoNotCountAgainstThePromptsFew(t *testing.T) {
	k := keyOfRun(t, rerunCmd)
	none := func(string) bool { return false }
	var a Active
	for i := range pickAll {
		a.Lessons = append(a.Lessons,
			Lesson{ID: fmt.Sprint("mined-", i), Tier: TierProven, Text: "a fact", ApprovedUnixMS: 1, Key: &k},
			Lesson{ID: fmt.Sprint("plain-", i), Tier: TierProbation, Text: fmt.Sprintf("docs/p%d.md holds a fact", i), ApprovedUnixMS: 1})
	}
	if len(a.Lessons) <= pickAll {
		t.Fatalf("premise: %d lessons, no more than the %d that are all relevant", len(a.Lessons), pickAll)
	}
	given := map[string]bool{}
	for range pickAll {
		ls, _, ok := Pick(a, func(id string) bool { return given[id] }, nil)
		if !ok || ls.Key != nil || given[ls.ID] {
			t.Fatalf("Pick = %q, %v after %v; want each plain lesson once, whatever the prompt names", ls.ID, ok, given)
		}
		given[ls.ID] = true
	}
	if ls, _, ok := Pick(a, func(id string) bool { return given[id] }, nil); ok {
		t.Errorf("with every plain lesson given, the prompt gave %s, which its trigger gives", ls.ID)
	}
	// One plain lesson more and relevance is asked: a prompt that names no
	// path of theirs gets none, and one that names a path gets that lesson.
	a.Lessons = append(a.Lessons, Lesson{ID: "plain-more", Tier: TierProbation, Text: "docs/more.md holds a fact", ApprovedUnixMS: 1})
	if ls, _, ok := Pick(a, none, nil); ok {
		t.Errorf("past %d plain lessons a prompt naming nothing got %s", pickAll, ls.ID)
	}
	if ls, _, ok := Pick(a, none, []string{"docs/p1.md"}); !ok || ls.ID != "plain-1" {
		t.Errorf("Pick for docs/p1.md = %q, %v; want plain-1", ls.ID, ok)
	}
}

// TestHD6_ATrimmedLabelFileIsCountedAgainBeforeItIsSigned (HD6-6): an append
// that finds no room drops the oldest label rows, fires among them, so what
// the ledger holds of the file is read from the file again: its tally, its
// label index and its pair rows are the ones the next Open reads. Premise: a
// thousand fires and ten bytes of room, so each append is a trim that drops
// s0. Break: keep the tally read before the trim (with the new row added,
// for a label), and the save signs tiers read from fires the file no longer
// holds.
func TestHD6_ATrimmedLabelFileIsCountedAgainBeforeItIsSigned(t *testing.T) {
	for name, add := range map[string]func(*Ledger) error{
		"a label": func(l *Ledger) error {
			return l.AppendLabel(Label{LessonID: "npm-ci", SessionID: "new", Label: steer.LabelConfirmed, Basis: strings.Repeat("no ", 330)})
		},
		"a pair's row": func(l *Ledger) error {
			return l.AppendLabelV3(pairRow("new", 1, steer.LabelUnresolved, false))
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			l := lessonsAt(t, root, probationNpm)
			signLabels(t, l, fireRows(t, "npm-ci", 1000, steer.LabelConfirmed))
			l = open(t, root, t1)
			if got := l.Tally("npm-ci"); got.Fires != 1000 || !l.Labeled("npm-ci", "s0") {
				t.Fatalf("premise: the ledger read %+v, want a thousand fires, s0 among them", got)
			}
			leaveRoom(t, root, "project", 10)
			if err := add(l); err != nil {
				t.Fatalf("an append with room for none but by a trim: %v", err)
			}
			again := open(t, root, t1)
			if again.Quarantined || again.Labeled("npm-ci", "s0") || !again.Labeled("npm-ci", "s999") {
				t.Fatalf("premise: quarantined %t; want a signed file with its oldest fire trimmed and its newest kept", again.Quarantined)
			}
			if got, want := l.Tally("npm-ci"), again.Tally("npm-ci"); got != want {
				t.Errorf("the ledger holds %+v after the trim and the file %+v", got, want)
			}
			if l.Labeled("npm-ci", "s0") {
				t.Error("the ledger still holds the label of a row the trim dropped")
			}
			if l.Labeled("npm-ci", "new") != again.Labeled("npm-ci", "new") || len(l.LabelRows()) != len(again.LabelRows()) {
				t.Errorf("the new row: held %t with %d pair rows, in the file %t with %d",
					l.Labeled("npm-ci", "new"), len(l.LabelRows()), again.Labeled("npm-ci", "new"), len(again.LabelRows()))
			}
			if got, want := lessonOf(t, l, "npm-ci").Tier, lessonOf(t, again, "npm-ci").Tier; got != want {
				t.Errorf("the tier signed is %s and the one the file gives %s", got, want)
			}
		})
	}
}

// TestHD6_MineCountsALessonThatKeepsAnotherModeThanAsked (HD6-7): a lesson
// there already keeps the mode it was proposed with, and a run that asks for
// another counts it (ModeKept) and says so. Premise: one lesson, proposed
// preventive. Break: count it as present and no more, and a run with --mode
// reads as if it had set the mode of every lesson it named; or count without
// asking whether a mode was given, and a plain run reports a mode it never
// asked for.
func TestHD6_MineCountsALessonThatKeepsAnotherModeThanAsked(t *testing.T) {
	root, src := t.TempDir(), mineDir(t, 3)
	if res := mineRun(t, root, src, MineOptions{}); res.Proposed != 1 || res.ModeKept != 0 {
		t.Fatalf("premise: the first run: %+v, want one lesson proposed", res)
	}
	const said = "keep another mode than --mode asked"
	for _, c := range []struct {
		mode string
		kept int
	}{{ModeCorrective, 1}, {ModePreventive, 0}, {"", 0}} {
		res := mineRun(t, root, src, MineOptions{Mode: c.mode})
		if res.Proposed != 0 || res.Present != 1 || res.ModeKept != c.kept {
			t.Errorf("--mode %q: %+v; want the one lesson there already, %d keeping another mode", c.mode, res, c.kept)
		}
		var out bytes.Buffer
		if err := res.Write(&out); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), said) != (c.kept > 0) {
			t.Errorf("--mode %q: the run's words do not say what it counted (%d):\n%s", c.mode, c.kept, out.String())
		}
	}
	if ls := open(t, root, t0).Lessons(); len(ls) != 1 || ls[0].Mode != ModePreventive {
		t.Errorf("lessons %+v; want the one lesson still preventive", ls)
	}
	// A lesson proposed corrective is not counted by a run that asks no mode,
	// though the mode such a run proposes with is preventive.
	other := t.TempDir()
	if res := mineRun(t, other, src, MineOptions{Mode: ModeCorrective}); res.Proposed != 1 {
		t.Fatalf("premise: a corrective run: %+v", res)
	}
	if res := mineRun(t, other, src, MineOptions{}); res.Present != 1 || res.ModeKept != 0 {
		t.Errorf("a run with no --mode over a corrective lesson: %+v; want it present and no mode reported", res)
	}
}

// TestHD6_AStateFileOverTheCapIsRefusedBySize (HD6-8): a learn verb reads
// each state file and the manifest whole, under verbStateMax, and the key
// under keyMaxBytes. One over its cap is refused by its size, and the error
// says so (regfile.ErrOverCap). Premise: sparse files a byte past the cap.
// Break: a plain read, which takes the file into memory whole and then reads
// the state as one that does not check, or a longer key as the key.
func TestHD6_AStateFileOverTheCapIsRefusedBySize(t *testing.T) {
	for _, name := range append([]string{FileSum}, stateFiles...) {
		root := t.TempDir()
		fillKept(t, root, project, name, verbStateMax+1)
		for how, try := range map[string]func() (*Ledger, error){
			"Open":         func() (*Ledger, error) { return Open(root, project, t0) },
			"OpenReadOnly": func() (*Ledger, error) { return OpenReadOnly(root, project) },
		} {
			if _, err := try(); !errors.Is(err, regfile.ErrOverCap) {
				t.Errorf("%s with %s a byte over the cap: err %v, want regfile.ErrOverCap", how, name, err)
			}
		}
		if info, err := os.Stat(keptPath(root, name)); err != nil || info.Size() != verbStateMax+1 {
			t.Errorf("%s was written by an Open that refused it: %v", name, err)
		}
	}

	root := t.TempDir()
	lessonsAt(t, root, probationNpm)
	key := filepath.Join(root, DirLearn, FileKey)
	if b, err := os.ReadFile(key); err != nil || len(b) == 0 || len(b) > keyMaxBytes {
		t.Fatalf("premise: the saved ledger's key holds %d bytes (%v)", len(b), err)
	}
	if err := os.WriteFile(key, bytes.Repeat([]byte("k"), keyMaxBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root, project, t1); !errors.Is(err, regfile.ErrOverCap) {
		t.Errorf("Open with a key a byte over the cap: err %v, want regfile.ErrOverCap", err)
	}
	if a, err := ReadActive(root, project); !errors.Is(err, regfile.ErrOverCap) || a.Any() {
		t.Errorf("ReadActive with a key a byte over the cap: %+v, err %v; want regfile.ErrOverCap and nothing given", a, err)
	}
}

// TestHD6_UnchangedReadsNoMoreThanItCompares (HD6-8): write leaves a file
// that already holds its bytes, and asks by a read capped at those bytes'
// length, so a longer file is refused by its size and is never the same.
// Break: compare a prefix, and a save leaves a file that holds more than it
// signs.
func TestHD6_UnchangedReadsNoMoreThanItCompares(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileLessons)
	if err := os.WriteFile(path, []byte("lessons\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for b, want := range map[string]bool{"lessons\n": true, "lessons": false, "lessons\n\n": false, "lesson!\n": false, "": false} {
		if got := unchanged(path, []byte(b)); got != want {
			t.Errorf("unchanged(%q) over %q = %t, want %t", b, "lessons\n", got, want)
		}
	}
	if unchanged(filepath.Join(dir, "none"), nil) || unchanged(dir, nil) {
		t.Error("a file that is not there, or a folder, holds the bytes asked")
	}
}
