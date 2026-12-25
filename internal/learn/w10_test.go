package learn

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestW10_ACorruptLessonsFileIsKept (M3): a lessons.json cut short, or that is
// no JSON, fails Open and OpenReadOnly, and every file is byte for byte what it
// was. Its signature fails too, so it read as a quarantine of no lessons, which
// was then written over it. Break: excuse a state that does not check.
func TestW10_ACorruptLessonsFileIsKept(t *testing.T) {
	for name, damage := range map[string]func([]byte) []byte{
		"cut short": func(b []byte) []byte { return b[:len(b)/2] },
		"empty":     func([]byte) []byte { return nil },
		"no JSON":   func([]byte) []byte { return []byte("lost\n") },
	} {
		root := t.TempDir()
		l := approvedLedger(t, root, twoLessons)
		path := filepath.Join(l.dir, FileLessons)
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, damage(b), 0o600); err != nil {
			t.Fatal(err)
		}
		state := func() string {
			files, sum, err := l.readState()
			if err != nil {
				t.Fatal(err)
			}
			return fmt.Sprintf("%q %q", files, sum)
		}
		before := state()
		if got, err := Open(root, project, t1); err == nil {
			t.Errorf("%s: opened with %d lessons, quarantined %v; want an error", name, len(got.Lessons()), got.Quarantined)
		}
		if _, err := OpenReadOnly(root, project); err == nil {
			t.Errorf("%s: opened read-only with no error", name)
		}
		if after := state(); after != before {
			t.Errorf("%s: the state was rewritten:\n%s\nwant\n%s", name, after, before)
		}
	}
}

// apart is n developers with ten pairs in each arm, per of them to a repository.
func apart(n, per int) []Obs {
	var out []Obs
	for i := range n {
		dev, repo := fmt.Sprintf("d%d", i), fmt.Sprintf("r%d", i/per)
		out = append(out, plant("L1", ModePreventive, ArmHoldout, dev, repo, 10, 4+i%3)...)
		out = append(out, plant("L1", ModePreventive, ArmTreated, dev, repo, 10, 1+i%3)...)
	}
	return out
}

// TestW10_ALoneDeveloperIsNoSpread (M4): a repository's only developer is drawn
// as themselves in every resample, so eight in eight repositories give no
// interval, and eight in four do. Break: count every developer, and the first
// is an interval of no width that reads as certain.
func TestW10_ALoneDeveloperIsNoSpread(t *testing.T) {
	for _, pooled := range []bool{false, true} {
		if iv := Bootstrap(apart(8, 1), pooled, LookAlpha); iv.OK {
			t.Errorf("pooled %v: eight developers in eight repositories gave %+v", pooled, iv)
		}
		if iv := Bootstrap(apart(8, 2), pooled, LookAlpha); !iv.OK || iv.Lo >= iv.Hi {
			t.Errorf("pooled %v: eight developers in four repositories gave %+v, want an interval with a width", pooled, iv)
		}
		// Seven who share and one alone are seven.
		if iv := Bootstrap(append(apart(7, 7), plant("L1", ModePreventive, ArmHoldout, "x", "alone", 10, 4)...), pooled, LookAlpha); iv.OK {
			t.Errorf("pooled %v: seven developers and one alone gave %+v", pooled, iv)
		}
	}
	sessions := func(per int) []Session {
		rows := slices.Concat(armRows("g", ArmHoldout, 12, same), armRows("g", ArmTreated, 12, same))
		for i := range rows {
			var dev int
			fmt.Sscanf(rows[i].Developer, "dev%d", &dev)
			rows[i].Repo = fmt.Sprintf("r%d", dev/per)
		}
		return rows
	}
	if g := Guards(sessions(1))[0]; g.Interval.OK || g.Status != GuardUnclear {
		t.Errorf("twelve developers in twelve repositories: %+v, want unclear with no interval", g)
	}
	if g := Guards(sessions(2))[0]; !g.Interval.OK || g.Status != GuardMet {
		t.Errorf("twelve developers in six repositories: %+v, want met", g)
	}
}

// TestW10_AnEffectNeedsBothArmsOfDevelopers (M4): an effect's interval has the
// floor a met guardrail has, MinDevelopers in each arm, whichever is short.
func TestW10_AnEffectNeedsBothArmsOfDevelopers(t *testing.T) {
	for _, small := range []string{ArmHoldout, ArmTreated} {
		large := ArmTreated
		if small == ArmTreated {
			large = ArmHoldout
		}
		for n, want := range map[int]bool{1: false, MinDevelopers - 1: false, MinDevelopers: true} {
			var obs []Obs
			for i := range 12 {
				dev := fmt.Sprintf("d%d", i)
				obs = append(obs, plant("L1", ModePreventive, large, dev, "r", 10, i%4)...)
				if i < n {
					obs = append(obs, plant("L1", ModePreventive, small, dev, "r", 10, i%3)...)
				}
			}
			if iv := Bootstrap(obs, false, LookAlpha); iv.OK != want {
				t.Errorf("%d %s developers against 12: interval %+v, want one %v", n, small, iv, want)
			}
			rows := slices.Concat(armRows("g", large, 12, same), armRows("g", small, n, same))
			if p := PatternOf("g", rows); !p.Defined || p.Interval.OK != want {
				t.Errorf("%d %s developers against 12: the pattern's interval is %+v, want one %v", n, small, p.Interval, want)
			}
		}
	}
}

// TestW10_ADemotedLessonGoesNoWider (M6): a lesson demoted after its approval
// keeps the stamp, and is refused a wider tier and a bundle by name, the ledger
// as it was. Break: ask only whether it awaits approval.
func TestW10_ADemotedLessonGoesNoWider(t *testing.T) {
	l := approvedLedger(t, t.TempDir(), twoLessons)
	const id = "npm-ci"
	if _, _, _, err := BuildShareBundle(l, id, t1); err != nil {
		t.Fatalf("premise: the approved lesson is not shared: %v", err)
	}
	l.file.Lessons[l.index(id)].Tier = TierDemoted
	was := rowOf(t, l, id)
	if was.AwaitsApproval() {
		t.Fatal("premise: the demoted lesson awaits approval, so another refusal would answer")
	}
	if _, err := l.PreviewPromote(id, ScopeRepository, true); !errors.Is(err, ErrDemotedLesson) {
		t.Errorf("PreviewPromote: %v, want ErrDemotedLesson", err)
	}
	if _, err := l.Promote(id, ScopeRepository, true, t1); !errors.Is(err, ErrDemotedLesson) {
		t.Errorf("Promote: %v, want ErrDemotedLesson", err)
	}
	if _, b, sum, err := BuildShareBundle(l, id, t1); !errors.Is(err, ErrDemotedLesson) || b != nil || sum != "" {
		t.Errorf("BuildShareBundle: %d bytes, %v; want none and ErrDemotedLesson", len(b), err)
	}
	if got := rowOf(t, l, id); got != was {
		t.Errorf("the refusals changed the lesson: %+v, want %+v", got, was)
	}
}

// shortFile is a file whose write stops after n bytes, with err or none.
type shortFile struct {
	*os.File
	n   int
	err error
}

func (f shortFile) Write(b []byte) (int, error) {
	n, err := f.File.Write(b[:f.n])
	return n, errors.Join(err, f.err)
}

// TestW10_AShortWriteLeavesNoPartOfARow (L9): a row written in part is cut off
// again, so the next one starts a line of its own.
func TestW10_AShortWriteLeavesNoPartOfARow(t *testing.T) {
	full := errors.New("no space left")
	for name, c := range map[string]struct {
		n    int
		err  error
		want error
	}{"in part": {3, full, full}, "none of it": {0, full, full}, "in part with no error": {3, nil, io.ErrShortWrite}} {
		path := filepath.Join(t.TempDir(), "rows")
		if err := os.WriteFile(path, []byte("one\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := writeRow(shortFile{f, c.n, c.err}, 4, []byte("second")); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
		if err := writeRow(f, 4, []byte("third")); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != "one\nthird\n" {
			t.Errorf("%s: the file holds %q, %v; want the two whole rows", name, b, err)
		}
	}
}

// TestW10_IngestNamesOnlyWhatWasSaved (L12): where the save is refused, or a
// later response does not read, Applied is empty: nothing it named was saved.
func TestW10_IngestNamesOnlyWhatWasSaved(t *testing.T) {
	setup := func() (*Ledger, string, string) {
		root := t.TempDir()
		l := open(t, root, t0)
		importText(t, l, twoLessons)
		dir := filepath.Join(l.dir, DirResponses)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"go-test-cwd", "npm-ci"} {
			body := fmt.Sprintf(`{"lesson":%q,"text":"Widgets fail until the cache is cleared."}`, id)
			if err := os.WriteFile(filepath.Join(dir, id+".json"), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return l, root, dir
	}
	l, _, _ := setup()
	if res, err := Ingest(l); err != nil || len(res.Applied) != 2 {
		t.Fatalf("premise: %+v, %v; want both applied", res, err)
	}
	l, root, _ := setup()
	other := open(t, root, t1)
	if err := other.Approve("npm-ci", t1); err != nil {
		t.Fatal(err)
	}
	if err := other.Save(); err != nil {
		t.Fatal(err)
	}
	if res, err := Ingest(l); !errors.Is(err, ErrStale) || len(res.Applied) != 0 {
		t.Errorf("a save that was refused: %+v, %v; want ErrStale and none applied", res, err)
	}
	if os.Getuid() <= 0 {
		return // root reads what the mode forbids, and Windows has no such mode
	}
	l, _, dir := setup()
	if err := os.Chmod(filepath.Join(dir, "npm-ci.json"), 0); err != nil {
		t.Fatal(err)
	}
	if res, err := Ingest(l); err == nil || len(res.Applied) != 0 {
		t.Errorf("a second response that does not read: %+v, %v; want an error and none applied", res, err)
	}
}
