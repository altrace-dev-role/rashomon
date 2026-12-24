package learn

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/trace/claudecode"
)

// mineSession is a transcript of one session in which a command failed and
// was run again, the first record at the given time.
func mineSession(session string, at time.Time) string {
	rec := func(typ string, off int, body string) string {
		return fmt.Sprintf(`{"type":%q,"sessionId":%q,"timestamp":%q,"cwd":"/w","message":{"content":%s}}`+"\n",
			typ, session, at.Add(time.Duration(off)*time.Second).Format(time.RFC3339), body)
	}
	call := func(id string) string {
		return `[{"type":"tool_use","id":"` + id + `","name":"Bash","input":{"command":"tool run widgets"}}]`
	}
	res := func(id, out string, bad bool) string {
		return fmt.Sprintf(`[{"type":"tool_result","tool_use_id":%q,"is_error":%t,"content":%q}]`, id, bad, out)
	}
	return rec("assistant", 1, call("c1")) + rec("user", 2, res("c1", "Error: no such widget in the registry", true)) +
		rec("assistant", 3, call("c2")) + rec("user", 4, res("c2", "all widgets ran", false))
}

// mineDir writes n sessions, one a day, and returns their sources.
func mineDir(t *testing.T, n int) []MineSource {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "m")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	var out []MineSource
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("s%d", i)
		p := filepath.Join(dir, id+".jsonl")
		if err := os.WriteFile(p, []byte(mineSession(id, replayT0.AddDate(0, 0, i))), 0o600); err != nil {
			t.Fatal(err)
		}
		out = append(out, MineSource{Path: p, Session: id})
	}
	return out
}

func mineRun(t *testing.T, root string, src []MineSource, o MineOptions) MineResult {
	t.Helper()
	o.Read = claudecode.ReadContent
	res, err := Mine(open(t, root, t0), src, o)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func lineCount(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Count(b, []byte("\n"))
}

func TestMine_ProposesACandidateOnceAndOnlyProposes(t *testing.T) {
	root, src := t.TempDir(), mineDir(t, 3)
	first := mineRun(t, root, src, MineOptions{})
	if first.Read != 3 || first.Episodes != 3 || first.Candidates != 1 || first.Proposed != 1 {
		t.Fatalf("first run: %+v", first)
	}
	l := open(t, root, t0)
	ls := l.Lessons()
	// The text is the statement replay prints (EpisodeText), so a command
	// word on none of replaymask's lists reads <*>: "tool" and "widgets" are
	// what the session typed, "run" is a runner's word.
	if len(ls) != 1 || ls[0].Tier != TierProposed || !strings.HasPrefix(ls[0].ID, "mined-") || !strings.Contains(ls[0].Text, "<*> run <*> in the whole repository failed with") {
		t.Fatalf("lessons: %+v", ls)
	}
	if a := activeOf(t, root); len(a.Lessons) != 0 {
		t.Errorf("a mined lesson reached active.json: %+v", a.Lessons)
	}
	if n := lineCount(t, filepath.Join(root, DirLearn, project, FileEpisodes)); n != 3 {
		t.Errorf("episodes.ndjson holds %d rows, want 3", n)
	}
	second := mineRun(t, root, src, MineOptions{})
	if second.Unchanged != 3 || second.Read != 0 || second.Episodes != 0 || second.Proposed != 0 || second.Present != 1 {
		t.Errorf("second run: %+v", second)
	}
}

func TestMine_AppendedRecordsAreReadFromTheMark(t *testing.T) {
	root, src := t.TempDir(), mineDir(t, 2)
	mineRun(t, root, src, MineOptions{})
	p := src[0].Path
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	more := mineSession("s0", replayT0.Add(2*time.Hour))
	if _, err := f.WriteString(more); err != nil {
		t.Fatal(err)
	}
	f.Close()
	res := mineRun(t, root, src, MineOptions{})
	if res.Read != 1 || res.Unchanged != 1 || res.Restarted != 0 || res.Episodes != 1 || res.Known != 1 { // the look-back offers the resolved episode again
		t.Fatalf("after an append: %+v", res)
	}
	marks, _ := readMarks(filepath.Join(root, DirLearn, project, FileMarks))
	if info, _ := os.Stat(p); marks[p].Offset != info.Size() || marks[p].Size != info.Size() {
		t.Errorf("mark %+v, file size %d", marks[p], info.Size())
	}
}

func TestMine_AShrunkOrOlderFileStartsOver(t *testing.T) {
	for name, rewrite := range map[string]func(t *testing.T, p string){
		"shrunk": func(t *testing.T, p string) {
			if err := os.WriteFile(p, []byte(mineSession("s0", replayT0)[:200]), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"older": func(t *testing.T, p string) {
			if err := os.Chtimes(p, replayT0.AddDate(-1, 0, 0), replayT0.AddDate(-1, 0, 0)); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			root, src := t.TempDir(), mineDir(t, 3)
			mineRun(t, root, src, MineOptions{})
			rewrite(t, src[0].Path)
			res := mineRun(t, root, src, MineOptions{})
			if res.Restarted != 1 || res.Unchanged != 2 {
				t.Fatalf("%+v", res)
			}
			if name == "older" && (res.Known != 1 || res.Episodes != 0) {
				t.Errorf("a whole file read again keeps its episodes once: %+v", res)
			}
		})
	}
}

func TestMine_ALineStillBeingWrittenIsLeftForNextTime(t *testing.T) {
	root, src := t.TempDir(), mineDir(t, 1)
	p := src[0].Path
	whole, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	cut := bytes.LastIndexByte(whole[:len(whole)-1], '\n') + 1
	if err := os.WriteFile(p, whole[:len(whole)-5], 0o600); err != nil {
		t.Fatal(err)
	}
	if first := mineRun(t, root, src, MineOptions{}); first.Episodes != 1 {
		t.Fatalf("first run: %+v", first)
	}
	marks, _ := readMarks(filepath.Join(root, DirLearn, project, FileMarks))
	if marks[p].Offset != int64(cut) {
		t.Fatalf("offset %d, want %d (the last complete line)", marks[p].Offset, cut)
	}
	if err := os.WriteFile(p, whole, 0o600); err != nil {
		t.Fatal(err)
	}
	// The line is read from its first byte now. The episode of the first run
	// is kept, and is not found twice: a run resumed mid-file sees only what
	// follows its mark.
	res := mineRun(t, root, src, MineOptions{})
	marks, _ = readMarks(filepath.Join(root, DirLearn, project, FileMarks))
	if res.Read != 1 || res.Episodes != 0 || marks[p].Offset != int64(len(whole)) {
		t.Errorf("after the line was finished: %+v, offset %d of %d", res, marks[p].Offset, len(whole))
	}
}

func TestMine_TheBudgetLeavesTheRestForTheNextRun(t *testing.T) {
	root, src := t.TempDir(), mineDir(t, 3)
	clock := replayT0
	tick := func() time.Time { clock = clock.Add(3 * time.Second); return clock }
	res := mineRun(t, root, src, MineOptions{Budget: 2 * time.Second, Now: tick})
	if res.Read != 1 || res.Deferred != 2 || res.Episodes != 1 {
		t.Fatalf("a run of 2s that took 3s: %+v", res)
	}
	if marks, _ := readMarks(filepath.Join(root, DirLearn, project, FileMarks)); len(marks) != 1 {
		t.Errorf("marks for %d files, want the one read", len(marks))
	}
	rest := mineRun(t, root, src, MineOptions{})
	if rest.Unchanged != 1 || rest.Read != 2 || rest.Proposed != 1 {
		t.Errorf("the next run: %+v", rest)
	}
}

func TestMine_ReadsTranscriptsWithoutChangingThem(t *testing.T) {
	root, src := t.TempDir(), mineDir(t, 3)
	type stat struct {
		b []byte
		m time.Time
	}
	before := map[string]stat{}
	for _, s := range src {
		b, _ := os.ReadFile(s.Path)
		info, _ := os.Stat(s.Path)
		before[s.Path] = stat{b, info.ModTime()}
	}
	mineRun(t, root, src, MineOptions{})
	for p, was := range before {
		b, _ := os.ReadFile(p)
		info, _ := os.Stat(p)
		if !bytes.Equal(b, was.b) || !info.ModTime().Equal(was.m) {
			t.Errorf("%s changed", p)
		}
	}
}

func TestMine_AFullEpisodeFileKeepsTheOldMark(t *testing.T) {
	root, src := t.TempDir(), mineDir(t, 1)
	dir := filepath.Join(root, DirLearn, project)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	pad := bytes.Repeat([]byte("x"), 999)
	pad = append(pad, '\n')
	if err := os.WriteFile(filepath.Join(dir, FileEpisodes), bytes.Repeat(pad, CapEpisodes/len(pad)), 0o600); err != nil {
		t.Fatal(err)
	}
	res := mineRun(t, root, src, MineOptions{})
	if !res.OverCap || res.Episodes != 0 {
		t.Fatalf("%+v", res)
	}
	if marks, _ := readMarks(filepath.Join(dir, FileMarks)); len(marks) != 0 {
		t.Errorf("a file whose episodes were not kept got a mark: %+v", marks)
	}
}

func TestMine_AReadOnlyLedgerWritesNothing(t *testing.T) {
	root, src := t.TempDir(), mineDir(t, 1)
	ro, err := OpenReadOnly(root, project)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Mine(ro, src, MineOptions{Read: claudecode.ReadContent}); !errors.Is(err, ErrReadOnly) {
		t.Errorf("err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, DirLearn, project, FileMarks)); err == nil {
		t.Error("marks were written")
	}
}

func TestMine_AnUnreadableTranscriptIsCounted(t *testing.T) {
	root := t.TempDir()
	src := append(mineDir(t, 1), MineSource{Path: filepath.Join(t.TempDir(), "gone.jsonl")})
	if res := mineRun(t, root, src, MineOptions{}); res.Unread != 1 || res.Read != 1 {
		t.Errorf("%+v", res)
	}
}

func TestMine_ResultLinesFitEightyColumns(t *testing.T) {
	var b bytes.Buffer
	r := MineResult{Files: 9, Read: 3, Unchanged: 5, Unread: 1, Restarted: 2, Deferred: 4, Episodes: 7, Known: 8,
		Refused: 1, Skipped: 2, Unmarked: 1, Forgotten: 12345, LabelsCut: 12345, OverCap: true, Candidates: 3, Proposed: 2, Present: 1, Barred: 1}
	if err := r.Write(&b); err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(b.String()), "\n") {
		if len(line) > 80 {
			t.Errorf("%d columns: %q", len(line), line)
		}
	}
}

func TestMine_ANameThatLooksLikeASecretIsReadFromTheStartEachRun(t *testing.T) {
	root, src := t.TempDir(), mineDir(t, 1)
	long := filepath.Join(filepath.Dir(src[0].Path), "Abcdefghij0123456789Klmnopqrst0123456789Uvwxyz.jsonl")
	if err := os.Rename(src[0].Path, long); err != nil {
		t.Fatal(err)
	}
	src[0].Path = long
	first := mineRun(t, root, src, MineOptions{})
	second := mineRun(t, root, src, MineOptions{})
	if first.Unmarked != 1 || first.Episodes != 1 || second.Read != 1 || second.Known != 1 || second.Episodes != 0 {
		t.Errorf("first %+v, second %+v", first, second)
	}
}

func TestMine_AFailureBeforeTheMarkAndItsFixAfterIsFound(t *testing.T) {
	root, src := t.TempDir(), mineDir(t, 3)
	// s0 is cut after the failed run; the fix is written after the first run.
	p := src[0].Path
	whole, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.SplitAfter(bytes.TrimRight(whole, "\n"), []byte("\n"))
	head := bytes.Join(lines[:2], nil)
	if err := os.WriteFile(p, head, 0o600); err != nil {
		t.Fatal(err)
	}
	if first := mineRun(t, root, src, MineOptions{}); first.Episodes != 2 {
		t.Fatalf("first run: %+v", first)
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(append(bytes.Join(lines[2:], nil), '\n')); err != nil {
		t.Fatal(err)
	}
	f.Close()
	res := mineRun(t, root, src, MineOptions{})
	if res.Read != 1 || res.Episodes != 1 || res.Restarted != 0 {
		t.Fatalf("after the fix was written: %+v", res)
	}
	// Read again whole, nothing is kept twice.
	if err := os.Chtimes(p, replayT0.AddDate(-1, 0, 0), replayT0.AddDate(-1, 0, 0)); err != nil {
		t.Fatal(err)
	}
	if again := mineRun(t, root, src, MineOptions{}); again.Episodes != 0 || again.Restarted != 1 {
		t.Errorf("read again: %+v", again)
	}
	if n := lineCount(t, filepath.Join(root, DirLearn, project, FileEpisodes)); n != 3 {
		t.Errorf("episodes.ndjson holds %d rows, want 3", n)
	}
}

func TestMine_NeedsATranscriptReader(t *testing.T) {
	if _, err := Mine(open(t, t.TempDir(), t0), nil, MineOptions{}); !errors.Is(err, ErrNoReader) {
		t.Errorf("err = %v", err)
	}
}
