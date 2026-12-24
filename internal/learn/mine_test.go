package learn

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/trace/claudecode"
	"github.com/altrace-dev-role/rashomon/internal/trace/codex"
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

// rolloutSession is mineSession as another agent keeps it: the session is
// named on the first line alone.
func rolloutSession(session string, at time.Time) string {
	rec := func(typ string, off int, payload string) string {
		return fmt.Sprintf(`{"timestamp":%q,"type":%q,"payload":%s}`+"\n", at.Add(time.Duration(off)*time.Second).Format(time.RFC3339), typ, payload)
	}
	call := func(id string) string {
		return `{"type":"function_call","name":"exec_command","call_id":"` + id + `","arguments":"{\"cmd\":\"tool run widgets\"}"}`
	}
	res := func(id string, exit int, out string) string {
		return fmt.Sprintf(`{"type":"function_call_output","call_id":%q,"output":%q}`, id, fmt.Sprintf("Exit code: %d\nOutput:\n%s", exit, out))
	}
	return rec("session_meta", 0, fmt.Sprintf(`{"id":%q,"cwd":"/w"}`, session)) +
		rec("response_item", 1, call("c1")) + rec("response_item", 2, res("c1", 1, "Error: no such widget in the registry")) +
		rec("response_item", 3, call("c2")) + rec("response_item", 4, res("c2", 0, "all widgets ran"))
}

// TestMine_EachSourceIsReadByItsOwnReader: one run over two agents' files
// reads each by its own reader, with none in the options, and the mistake the
// two share is one candidate. Break: read every source by one reader, and the
// other agent's episodes are gone.
func TestMine_EachSourceIsReadByItsOwnReader(t *testing.T) {
	root, src := t.TempDir(), mineDir(t, 3)
	p := src[2].Path
	if err := os.WriteFile(p, []byte(rolloutSession("s2", replayT0.AddDate(0, 0, 2))), 0o600); err != nil {
		t.Fatal(err)
	}
	src[0].Read, src[1].Read, src[2].Read = claudecode.ReadContent, claudecode.ReadContent, codex.ReadContent
	res, err := Mine(open(t, root, t0), src, MineOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Read != 3 || res.Episodes != 3 || res.Candidates != 1 || res.Proposed != 1 {
		t.Fatalf("two agents' sessions: %+v", res)
	}
	// The options' reader is for a source that brings none.
	src[0].Read, src[1].Read = nil, nil
	if res = mineRun(t, t.TempDir(), src, MineOptions{}); res.Episodes != 3 || res.Proposed != 1 {
		t.Errorf("with the options' reader for two of them: %+v", res)
	}
	// Control: the options' reader finds nothing in the other agent's file.
	src[2].Read = nil
	if res = mineRun(t, t.TempDir(), src, MineOptions{}); res.Episodes != 2 {
		t.Errorf("control: %+v", res)
	}
}

// The look-back before a mark is read by the source's own reader too.
func TestMine_TheLookBackIsReadByTheSourcesOwnReader(t *testing.T) {
	root, src := t.TempDir(), mineDir(t, 1)
	src[0].Read = codex.ReadContent
	whole := rolloutSession("s0", replayT0)
	lines := strings.SplitAfter(whole, "\n")
	cut := len(strings.Join(lines[:3], "")) // after the failure, before its fix
	for _, c := range []struct {
		text     string
		episodes int
	}{{whole[:cut], 0}, {whole, 1}} {
		if err := os.WriteFile(src[0].Path, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		res, err := Mine(open(t, root, t0), src, MineOptions{})
		if err != nil || res.Read != 1 || res.Restarted != 0 || res.Episodes != c.episodes {
			t.Fatalf("%d bytes: %+v, %v; want %d episodes", len(c.text), res, err, c.episodes)
		}
	}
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

// TestMine_APushbackIsKept: with no lexicon given the miner reads the default
// one, so a line that turns the agent back is an episode; one given is used in
// its place.
func TestMine_APushbackIsKept(t *testing.T) {
	const pushed = `{"type":"assistant","sessionId":"s0","cwd":"/w","message":{"content":[{"type":"tool_use","id":"c1","name":"Bash","input":{"command":"tool run widgets"}}]}}` + "\n" +
		`{"type":"user","sessionId":"s0","cwd":"/w","message":{"content":[{"type":"tool_result","tool_use_id":"c1","content":"all widgets ran"}]}}` + "\n" +
		`{"type":"user","sessionId":"s0","cwd":"/w","origin":{"kind":"human"},"message":{"content":"no, only the first widget"}}` + "\n"
	src := mineDir(t, 1)
	if err := os.WriteFile(src[0].Path, []byte(pushed), 0o600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if res := mineRun(t, root, src, MineOptions{}); res.Episodes != 1 {
		t.Fatalf("with the default lexicon: %+v", res)
	}
	rows, err := readEpisodeRows(filepath.Join(root, DirLearn, project, FileEpisodes))
	if err != nil || len(rows) != 1 || rows[0].Key.Detail != "pushback" {
		t.Errorf("rows %+v, %v", rows, err)
	}
	never := func(string) bool { return false }
	if res := mineRun(t, t.TempDir(), src, MineOptions{Pushback: never}); res.Episodes != 0 {
		t.Errorf("with a lexicon that holds nothing: %+v", res)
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

// TestMine_WriteMarksPreservesOtherSourcesMarks: a run given some of the
// transcripts leaves the marks of the others, so a run given those again
// reads nothing. Break: write the marks of this run's sources alone.
func TestMine_WriteMarksPreservesOtherSourcesMarks(t *testing.T) {
	root, src := t.TempDir(), mineDir(t, 4)
	a, b := src[:2], src[2:]
	for _, part := range [][]MineSource{a, b} {
		if res := mineRun(t, root, part, MineOptions{}); res.Read != len(part) || res.Unmarked != 0 {
			t.Fatalf("premise: a first run over %d transcripts: %+v", len(part), res)
		}
	}
	if res := mineRun(t, root, a, MineOptions{}); res.Unchanged != len(a) || res.Read != 0 || res.Episodes != 0 {
		t.Errorf("the first transcripts again: %+v, want %d with nothing new", res, len(a))
	}
	if marks, _ := readMarks(keptPath(root, FileMarks)); len(marks) != len(src) {
		t.Errorf("%d marks kept, want %d", len(marks), len(src))
	}
	// A transcript the run was given and could not open loses its mark still.
	if err := os.Remove(a[0].Path); err != nil {
		t.Fatal(err)
	}
	if res := mineRun(t, root, a, MineOptions{}); res.Unread != 1 {
		t.Fatalf("premise: %+v", res)
	}
	if marks, _ := readMarks(keptPath(root, FileMarks)); len(marks) != len(src)-1 {
		t.Errorf("%d marks kept once a transcript is gone, want %d", len(marks), len(src)-1)
	}
}

// TestMine_AnotherAgentsOldMarkMovesNoTranscript: which transcripts were
// forgotten is told from the marks of the run's own sources. Break: take the
// oldest of every mark kept, and the forgotten one is read first.
func TestMine_AnotherAgentsOldMarkMovesNoTranscript(t *testing.T) {
	src := mineDir(t, 3) // forgotten, marked, new
	for i, s := range src {
		at := replayT0.AddDate(0, 0, i)
		if err := os.Chtimes(s.Path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	passes := func(marks map[string]mark) (out [2][]string) {
		for i, pass := range forgottenLast(src, marks) {
			for _, s := range pass {
				out[i] = append(out[i], s.Path)
			}
		}
		return out
	}
	marks := map[string]mark{src[1].Path: {Path: src[1].Path, MTimeUnix: replayT0.AddDate(0, 0, 1).Unix()}}
	want := [2][]string{{src[1].Path, src[2].Path}, {src[0].Path}}
	if got := passes(marks); !reflect.DeepEqual(got, want) {
		t.Fatalf("premise: passes %v, want %v", got, want)
	}
	other := mark{Path: "/other/agent.jsonl", MTimeUnix: replayT0.AddDate(-1, 0, 0).Unix()}
	marks[other.Path] = other
	if got := passes(marks); !reflect.DeepEqual(got, want) {
		t.Errorf("beside another agent's old mark: passes %v, want %v", got, want)
	}
	// With no mark of its own, a run reads its transcripts in the order given.
	want = [2][]string{{src[0].Path, src[1].Path, src[2].Path}, nil}
	if got := passes(map[string]mark{other.Path: other}); !reflect.DeepEqual(got, want) {
		t.Errorf("another agent's mark alone: passes %v, want %v", got, want)
	}
}

// mineFill is n bytes, 32 KiB or more, of whole transcript lines in which the
// agent only speaks.
func mineFill(session string, at time.Time, n int) string {
	const size, tail = 32 << 10, `"}]}}` + "\n"
	head := fmt.Sprintf(`{"type":"assistant","sessionId":%q,"timestamp":%q,"cwd":"/w","message":{"content":[{"type":"text","text":"`,
		session, at.Format(time.RFC3339))
	var b strings.Builder
	for n > 0 {
		k := size
		if n < 2*size {
			k = n
		}
		b.WriteString(head + strings.Repeat("x", k-len(head)-len(tail)) + tail)
		n -= k
	}
	return b.String()
}

// minedState is what mining into root came to: the episodes kept and the
// lessons proposed, each by id, a lesson without its times.
func minedState(t *testing.T, root string) ([]episodeRow, []Lesson) {
	t.Helper()
	rows, err := readEpisodeRows(keptPath(root, FileEpisodes))
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(rows, func(a, b episodeRow) int { return strings.Compare(a.ID, b.ID) })
	var lessons []Lesson
	for _, l := range open(t, root, t0).Lessons() {
		lessons = append(lessons, Lesson{ID: l.ID, Text: l.Text, Key: l.Key})
	}
	slices.SortFunc(lessons, func(a, b Lesson) int { return strings.Compare(a.ID, b.ID) })
	return rows, lessons
}

// TestMine_IncrementalEqualsFromScratch: transcripts of two agents mined as
// they grow keep the episodes, and propose the lesson, that one run over the
// finished files does. A failure is parted from its fix at the end of a file,
// before a line still being written, and where the budget stopped a run after
// one chunk; the last transcript is one that run never came to.
//
// Each failure here is one failed run. An act that failed twice before the
// mark is kept then with no resolution, and its id, which holds none, keeps
// the row a later run finds the fix for from replacing it.
func TestMine_IncrementalEqualsFromScratch(t *testing.T) {
	const errLine, failCmd, passCmd = "Error: no such widget in the registry", "tool run widgets", "tool run widgets --all"
	src := mineDir(t, 4)
	src[0].Read, src[1].Read, src[2].Read, src[3].Read = claudecode.ReadContent, codex.ReadContent, claudecode.ReadContent, codex.ReadContent
	day := func(i int) time.Time { return replayT0.AddDate(0, 0, i) }
	claude := func(i int) string { return mineFixed(src[i].Session, day(i), failCmd, passCmd, errLine) }
	rollout := func(i int) string {
		s := rolloutSession(src[i].Session, day(i))
		at := strings.LastIndex(s, failCmd)
		return s[:at] + passCmd + s[at+len(failCmd):]
	}
	head := func(s string, lines int) string { return strings.Join(strings.SplitAfter(s, "\n")[:lines], "") }
	write := func(i int, text string) {
		t.Helper()
		if err := os.WriteFile(src[i].Path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The first chunk of the third transcript ends with its failure.
	big := claude(2)
	big = mineFill(src[2].Session, day(2), mineChunk-len(head(big, 2))) + big
	whole := []string{claude(0), rollout(1), big, rollout(3)}

	rootA := t.TempDir()
	step := func(name string, sources []MineSource, o MineOptions, read, unchanged, deferred, episodes int) {
		t.Helper()
		res := mineRun(t, rootA, sources, o)
		if res.Read != read || res.Unchanged != unchanged || res.Deferred != deferred || res.Episodes != episodes || res.Restarted != 0 {
			t.Fatalf("premise: %s: %+v", name, res)
		}
	}
	markAt := func(i, want int) {
		t.Helper()
		if marks, _ := readMarks(keptPath(rootA, FileMarks)); marks[src[i].Path].Offset != int64(want) {
			t.Fatalf("premise: transcript %d is marked at %d, want %d", i, marks[src[i].Path].Offset, want)
		}
	}
	write(0, head(whole[0], 2))
	cut := len(head(whole[1], 3))
	write(1, whole[1][:cut+40])
	step("two failures, half a line after one", src[:2], MineOptions{}, 2, 0, 0, 0)
	markAt(1, cut)
	write(0, whole[0])
	write(1, whole[1])
	step("their fixes", src[:2], MineOptions{}, 2, 0, 0, 2)
	write(2, whole[2])
	write(3, whole[3])
	clock := replayT0
	tick := func() time.Time { clock = clock.Add(3 * time.Second); return clock }
	step("a budget of one chunk", src, MineOptions{Budget: 2 * time.Second, Now: tick}, 1, 2, 2, 0)
	markAt(2, mineChunk)
	step("the rest", src, MineOptions{}, 2, 2, 0, 2)

	rootB := t.TempDir()
	if res := mineRun(t, rootB, src, MineOptions{}); res.Read != 4 || res.Episodes != 4 || res.Proposed != 1 {
		t.Fatalf("premise: one run over the finished files: %+v", res)
	}
	rowsA, lessonsA := minedState(t, rootA)
	rowsB, lessonsB := minedState(t, rootB)
	if len(rowsB) != 4 || !slices.Equal(rowsB[0].Added, []string{"--all"}) || len(lessonsB) != 1 || lessonsB[0].Key == nil {
		t.Fatalf("premise: from scratch, rows %+v, lessons %+v", rowsB, lessonsB)
	}
	if !reflect.DeepEqual(rowsA, rowsB) {
		t.Errorf("episodes differ:\nas they grew  %+v\nfrom scratch  %+v", rowsA, rowsB)
	}
	if !reflect.DeepEqual(lessonsA, lessonsB) {
		t.Errorf("lessons differ:\nas they grew  %+v\nfrom scratch  %+v", lessonsA, lessonsB)
	}
}

func TestMine_NeedsATranscriptReader(t *testing.T) {
	src := mineDir(t, 2)
	src[0].Read = claudecode.ReadContent
	for name, sources := range map[string][]MineSource{"no source": nil, "one source without": src} {
		if _, err := Mine(open(t, t.TempDir(), t0), sources, MineOptions{}); !errors.Is(err, ErrNoReader) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestHD6_MineCorrectiveModeProposesCorrectiveLesson(t *testing.T) {
	root, src := t.TempDir(), mineDir(t, 3)
	res := mineRun(t, root, src, MineOptions{Mode: ModeCorrective})
	if res.Proposed != 1 {
		t.Fatalf("Proposed = %d, want 1 (%+v)", res.Proposed, res)
	}
	ls := open(t, root, t0).Lessons()
	if len(ls) != 1 || ls[0].Mode != ModeCorrective {
		t.Fatalf("lessons = %+v, want one lesson with Mode=%q", ls, ModeCorrective)
	}
}
