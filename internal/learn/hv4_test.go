package learn

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/steer"
)

// fireRows is n rows of learned-fact/1 for a lesson, sessions s0 on, each
// padded by its basis to about 1 KiB.
func fireRows(t *testing.T, id string, n int, label steer.Label) []byte {
	t.Helper()
	var b []byte
	for i := range n {
		row, err := json.Marshal(Label{LessonID: id, SessionID: fmt.Sprint("s", i), AtUnixMS: int64(i), Label: label, Basis: strings.Repeat("no ", 330)})
		if err != nil {
			t.Fatal(err)
		}
		b = append(append(b, row...), '\n')
	}
	return b
}

// signLabels writes b as the label file and signs the state over it, as the
// build that let the file grow so did.
func signLabels(t *testing.T, l *Ledger, b []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(l.dir, FileLabels), b, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := l.write(); err != nil {
		t.Fatal(err)
	}
}

func labelSize(t *testing.T, root string) int64 {
	t.Helper()
	info, err := os.Stat(keptPath(root, FileLabels))
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}

// TestHV4_ALabelAtTheCapTrimsAndTheLessonsStay: a label file never passes what
// ReadActive hashes. The append that would pass it drops the oldest rows,
// writes its own and signs the state, so the next prompt still gets the
// lesson and the next Open quarantines nothing.
func TestHV4_ALabelAtTheCapTrimsAndTheLessonsStay(t *testing.T) {
	if CapLabels > StateMaxBytes {
		t.Fatalf("labels.ndjson may hold %d bytes and the prompt path reads %d", CapLabels, StateMaxBytes)
	}
	root := t.TempDir()
	l := lessonsAt(t, root, probationNpm)
	rows := fireRows(t, "npm-ci", CapLabels/1024+200, steer.LabelConfirmed)
	rows = rows[:bytes.LastIndexByte(rows[:CapLabels-1], '\n')+1] // under the cap by less than a row
	signLabels(t, l, rows)
	l = open(t, root, t1)
	for i := range 2 {
		lb := Label{LessonID: "npm-ci", SessionID: fmt.Sprint("new", i), Label: steer.LabelConfirmed, Basis: strings.Repeat("no ", 400)}
		if err := l.AppendLabel(lb); err != nil {
			t.Fatalf("append %d at the cap: %v", i, err)
		}
	}
	if n := labelSize(t, root); n > StateMaxBytes || n < StateMaxBytes/2 {
		t.Errorf("labels.ndjson holds %d bytes after the trim", n)
	}
	if a := readActive(t, root); a.Unchecked != "" || lessonIDs(a.Lessons) == "" {
		t.Errorf("after the trim: unchecked %q, lessons %q", a.Unchecked, lessonIDs(a.Lessons))
	}
	l = open(t, root, t1)
	if l.Quarantined || !l.Labeled("npm-ci", "new0") || !l.Labeled("npm-ci", "new1") || l.Labeled("npm-ci", "s0") {
		t.Errorf("quarantined %t; want the newest rows kept and the oldest gone", l.Quarantined)
	}
}

// TestHV4_MineBringsBackALedgerPastTheCap: a label file an older build let
// past the cap gives no lesson, so no lesson fires and no append trims it. The
// miner does, and the lesson is given again at the tier it had.
func TestHV4_MineBringsBackALedgerPastTheCap(t *testing.T) {
	root := t.TempDir()
	l := lessonsAt(t, root, provenCwd)
	signLabels(t, l, fireRows(t, "go-test-cwd", CapLabels/1024+400, steer.LabelConfirmed))
	if a := readActive(t, root); a.Unchecked != UncheckedSize {
		t.Fatalf("premise: unchecked %q, want the size", a.Unchecked)
	}
	res := mineRun(t, root, nil, MineOptions{})
	if res.LabelsCut == 0 {
		t.Error("the run reports no row dropped")
	}
	if a := readActive(t, root); a.Unchecked != "" || lessonIDs(a.Lessons) != "go-test-cwd=proven" {
		t.Errorf("after mine: unchecked %q, lessons %q", a.Unchecked, lessonIDs(a.Lessons))
	}
	if open(t, root, t1).Quarantined {
		t.Error("the trim left the state unsigned")
	}
	if res = mineRun(t, root, nil, MineOptions{}); res.LabelsCut != 0 {
		t.Errorf("a second run dropped %d rows more", res.LabelsCut)
	}
}

// TestHV4_TrimDropsWhatNoReaderReadsFirst: a superseded pair row and a line
// that is no row go before any fire, a lesson's newest MinProven fires stay
// while a busier lesson has older rows to give, and the file order is kept.
func TestHV4_TrimDropsWhatNoReaderReadsFirst(t *testing.T) {
	line := func(r LabelV3) []byte {
		b, err := r.Line()
		if err != nil {
			t.Fatal(err)
		}
		return append(b, '\n')
	}
	low, high := line(pairRow("p", 1, steer.LabelUnresolved, false)), line(pairRow("p", 2, steer.LabelRefuted, true))
	quiet := fireRows(t, "quiet", MinProven, steer.LabelRefuted)
	busy := fireRows(t, "busy", 200, steer.LabelConfirmed)
	all := bytes.Join([][]byte{quiet, low, []byte("not a row\n"), high, busy}, nil)

	want := bytes.Join([][]byte{quiet, high, busy}, nil)
	if got, n := trimLabels(all, len(want)); n != 2 || !bytes.Equal(got, want) {
		t.Errorf("dropped %d rows, %d bytes left of %d; want only the superseded pair and the junk gone", n, len(got), len(want))
	}
	late := bytes.Join([][]byte{high, low}, nil) // a lower label that lands later moves nothing (latestRow)
	if got, _ := trimLabels(late, len(late)); !bytes.Equal(got, high) {
		t.Errorf("kept %q, want the refuted row", got)
	}
	got, _ := trimLabels(all, len(quiet)+len(high)+len(busy)/2)
	if tl := tallies(got); tl["quiet"].Refuted != MinProven || tl["busy"].Confirmed < 90 || tl["busy"].Confirmed > 100 {
		t.Errorf("tallies after the trim: %+v", tl)
	}
	if !bytes.HasPrefix(got, quiet) || !bytes.HasSuffix(got, busy[len(busy)-1024:]) {
		t.Error("the rows left are not the oldest lesson's and the newest, in order")
	}
	if got, _ = trimLabels(all, 5000); len(got) > 5000 || len(got) == 0 {
		t.Errorf("%d bytes left; the limit is 5000 whatever the lessons hold", len(got))
	}
}

// longSources is n transcripts in a folder whose name makes the marks of a few
// hundred pass CapMarks, written an hour apart, oldest first.
func longSources(t *testing.T, n int) []MineSource {
	t.Helper()
	dir := filepath.Join(filepath.Dir(mineDir(t, 1)[0].Path), strings.Repeat("deep-folder/", 60))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	out := make([]MineSource, n)
	for i := range out {
		id, at := fmt.Sprintf("s%04d", i), replayT0.Add(time.Duration(i)*time.Hour)
		out[i] = MineSource{Path: filepath.Join(dir, id+".jsonl"), Session: id}
		if err := os.WriteFile(out[i].Path, []byte(mineSession(id, at)), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(out[i].Path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// TestHV4_MarksPastTheCapKeepTheNewestAndStillPropose: marks that do not fit
// marks.json drop the oldest transcripts', the run goes on to propose, and
// the next run reads a new transcript before it reads the forgotten again.
func TestHV4_MarksPastTheCapKeepTheNewestAndStillPropose(t *testing.T) {
	root, src := t.TempDir(), longSources(t, 400)
	first := mineRun(t, root, src[:399], MineOptions{})
	if first.Forgotten == 0 || first.Unmarked != 0 || first.Proposed != 1 {
		t.Fatalf("first run: %+v", first)
	}
	marks, b := readMarks(keptPath(root, FileMarks))
	if len(marks) != 399-first.Forgotten || len(b) > CapMarks || len(b) < CapMarks-2048 {
		t.Errorf("%d marks in %d bytes, %d forgotten", len(marks), len(b), first.Forgotten)
	}
	for i, s := range src[:399] {
		if _, had := marks[s.Path]; had != (i >= first.Forgotten) {
			t.Fatalf("transcript %d of 399, oldest first, marked %t with %d forgotten", i, had, first.Forgotten)
		}
	}

	// A budget one chunk spends: the clock moves on at each look.
	now := t1
	tick := func() time.Time { now = now.Add(time.Second); return now }
	second := mineRun(t, root, src, MineOptions{Budget: time.Millisecond, Now: tick})
	if second.Read != 1 || second.Episodes != 1 {
		t.Errorf("the run after read %d transcripts and kept %d new episodes; want the new one first", second.Read, second.Episodes)
	}
}
