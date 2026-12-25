package learn

import (
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/trace/claudecode"
	"github.com/altrace-dev-role/rashomon/internal/trace/codex"
	"github.com/altrace-dev-role/rashomon/internal/trace/gemini"
)

// grown writes the first cut bytes of text as src's transcript, mines it, then
// writes the whole and mines that, and returns what the second run came to and
// the state of the two runs and of one over the finished file.
func grown(t *testing.T, src MineSource, text string, cut int) (second MineResult, inParts, whole []episodeRow) {
	t.Helper()
	root, fresh := t.TempDir(), t.TempDir()
	for _, b := range []string{text[:cut], text} {
		if err := os.WriteFile(src.Path, []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
		second = mineRun(t, root, []MineSource{src}, MineOptions{})
	}
	mineRun(t, fresh, []MineSource{src}, MineOptions{})
	inParts, _ = minedState(t, root)
	whole, _ = minedState(t, fresh)
	return second, inParts, whole
}

// cutAt is where the first n lines of text end.
func cutAt(text string, n int) int {
	return len(strings.Join(strings.SplitAfter(text, "\n")[:n], ""))
}

// TestMine_AnAnswerPastTheMarkIsOfTheCallBeforeIt (W11-A1-M1): Codex's answer
// is read for a failure only beside the call it names, and Antigravity's names
// none and is of the last call made. Wherever a run stopped, the two runs keep
// the episodes one keeps. Break: read what is past the mark by itself, and an
// answer whose call is before it is no failure, or another call's.
func TestMine_AnAnswerPastTheMarkIsOfTheCallBeforeIt(t *testing.T) {
	brain := func(at time.Time) string {
		rec := func(n int, body string) string {
			return fmt.Sprintf(`{"step_index":%d,"created_at":%q,"source":"MODEL",%s}`+"\n", n, at.Add(time.Duration(n)*time.Second).Format(time.RFC3339), body)
		}
		run := func(cmd string) string {
			return `"type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"run_command","args":{"CommandLine":"` + cmd + `"}}]`
		}
		return rec(0, run("tool list")) + rec(1, `"type":"GENERIC","status":"DONE","exit_code":0,"content":"a list"`) +
			rec(2, run("tool run widgets")) + rec(3, `"type":"GENERIC","status":"DONE","exit_code":1,"content":"Error: no such widget in the registry"`) +
			rec(4, run("tool run widgets")) + rec(5, `"type":"GENERIC","status":"DONE","exit_code":0,"content":"all widgets ran"`)
	}
	for name, c := range map[string]struct {
		read func(io.Reader, func(trace.Step)) (int, error)
		text string
	}{"codex": {codex.ReadContent, rolloutSession("s0", replayT0)}, "gemini": {gemini.ReadContent, brain(replayT0)}} {
		for n := 1; n < strings.Count(c.text, "\n"); n++ {
			src := mineDir(t, 1)[0]
			src.Read, src.Root = c.read, "/w"
			second, inParts, whole := grown(t, src, c.text, cutAt(c.text, n))
			if len(whole) != 1 {
				t.Fatalf("premise: %s keeps %+v, want one episode", name, whole)
			}
			if !reflect.DeepEqual(inParts, whole) || second.Restarted != 0 {
				t.Errorf("%s stopped after line %d keeps\n%+v\nwant\n%+v", name, n, inParts, whole)
			}
		}
	}
}

// TestMine_APromptPartedFromWhoTypedItIsKept (W11-A1-M1): Codex writes a typed
// prompt and, on the next line, the record that says a person typed it. A run
// that stopped between them has read the first as nobody's; the next takes it
// for the person's. Break: take every step before the mark for one read before.
func TestMine_APromptPartedFromWhoTypedItIsKept(t *testing.T) {
	src := mineDir(t, 1)[0]
	src.Read = codex.ReadContent
	const no = "no, only the first widget"
	text := rolloutSession("s0", replayT0) +
		`{"timestamp":"2026-11-20T09:01:00Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"` + no + `"}]}}` + "\n" +
		`{"timestamp":"2026-11-20T09:01:00Z","type":"event_msg","payload":{"type":"user_message","message":"` + no + `"}}` + "\n"
	_, inParts, whole := grown(t, src, text, cutAt(text, 6))
	if len(whole) != 2 {
		t.Fatalf("premise: %+v, want the failure and the pushback", whole)
	}
	if !reflect.DeepEqual(inParts, whole) {
		t.Errorf("stopped between the prompt and who typed it, keeps\n%+v\nwant\n%+v", inParts, whole)
	}
}

// TestMine_ALineLongerThanAChunkIsRead (W11-A1-M2): a record of more than a
// chunk is read whole, and the budget is not looked at inside it; one still
// being written is left. Break: hand the reader a chunk at a time, and the
// failure is in two pieces that are no records, and is lost.
func TestMine_ALineLongerThanAChunkIsRead(t *testing.T) {
	src := mineDir(t, 1)[0]
	src.Read = claudecode.ReadContent
	const errLine = "Error: no such widget in the registry"
	text := mineSession("s0", replayT0)
	text = strings.Replace(text, errLine, strings.Repeat("x", 2*mineChunk)+`\n`+errLine, 1)
	long := cutAt(text, 2)
	if long-cutAt(text, 1) < 2*mineChunk {
		t.Fatal("premise: the second line is no longer than a chunk")
	}
	clock := replayT0
	tick := func() time.Time { clock = clock.Add(3 * time.Second); return clock }
	for _, c := range []struct {
		name               string
		written            int
		o                  MineOptions
		offset             int
		episodes, deferred int
	}{
		{"the long line is still being written", long - 1, MineOptions{}, cutAt(text, 1), 0, 0},
		{"a budget of one chunk ends after the line", len(text), MineOptions{Budget: 2 * time.Second, Now: tick}, long, 0, 1},
		{"the whole", len(text), MineOptions{}, len(text), 1, 0},
	} {
		root := t.TempDir()
		if err := os.WriteFile(src.Path, []byte(text[:c.written]), 0o600); err != nil {
			t.Fatal(err)
		}
		if c.deferred > 0 { // from the start of the long line
			if err := os.WriteFile(src.Path, []byte(text[:cutAt(text, 1)]), 0o600); err != nil {
				t.Fatal(err)
			}
			mineRun(t, root, []MineSource{src}, MineOptions{})
			if err := os.WriteFile(src.Path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		res := mineRun(t, root, []MineSource{src}, c.o)
		marks, _ := readMarks(keptPath(root, FileMarks))
		if marks[src.Path].Offset != int64(c.offset) || res.Episodes != c.episodes || res.Skipped != 0 || res.Deferred != c.deferred {
			t.Errorf("%s: marked at %d of %d, %+v; want %d, %d episodes, %d deferred", c.name, marks[src.Path].Offset, len(text), res, c.offset, c.episodes, c.deferred)
		}
	}
}

// TestMine_ALineBeforeTheMarkIsCountedOnce: a record that does not read is
// counted by the run that came to it, and not by the next one, whose look-back
// holds it. Break: count what the one read over both could not read.
func TestMine_ALineBeforeTheMarkIsCountedOnce(t *testing.T) {
	root, src := t.TempDir(), mineDir(t, 1)
	whole := "not json\n" + mineSession("s0", replayT0)
	for _, c := range []struct {
		text    string
		skipped int
	}{{whole[:cutAt(whole, 3)], 1}, {whole, 0}, {whole + "nor this\n", 1}} {
		if err := os.WriteFile(src[0].Path, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		if res := mineRun(t, root, src, MineOptions{}); res.Skipped != c.skipped || res.Read != 1 {
			t.Errorf("%d bytes: %+v, want %d skipped", len(c.text), res, c.skipped)
		}
	}
}

// TestMine_ASessionBegunBelowRootIsScopedFromRoot (W11-A1-H4): the paths of an
// episode, and so its key, are from the checkout and not from the directory
// the session was in when the run came to it. Break: read the root off the
// steps, and one mistake has a key for each directory a session begins in and
// for each run that goes on after a change of directory.
func TestMine_ASessionBegunBelowRootIsScopedFromRoot(t *testing.T) {
	failure := func(cwd, path string) string {
		s := strings.ReplaceAll(mineSession("s0", replayT0), "tool run widgets", "tool run "+path)
		return strings.ReplaceAll(s, `"cwd":"/w"`, `"cwd":"`+cwd+`"`)
	}
	for name, text := range map[string]string{"at the root": failure("/w", "./api/src/a.go"), "below it": failure("/w/api", "./src/a.go")} {
		root, src := t.TempDir(), mineDir(t, 1)
		src[0].Root = "/w"
		if err := os.WriteFile(src[0].Path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		mineRun(t, root, src, MineOptions{})
		if rows, _ := minedState(t, root); len(rows) != 1 || rows[0].Key.Scope.Dir != "api/src" {
			t.Errorf("%s: rows %+v, want the scope api/src", name, rows)
		}
	}
}
