package learn

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// A mined lesson is a second place a failing command's words can print: its
// id is listed by `rashomon learn` and travels in a shared lessons file, and
// its text reaches the terminal at approval and the agent after it. The
// replay masks what the command typed (replaymask.go); these tests hold the
// miner to the same lists.

// mineTyped is a transcript of one session in which cmd failed with errLine
// and was run again, the first record at the given time.
func mineTyped(session string, at time.Time, cmd, errLine string) string {
	return mineFixed(session, at, cmd, cmd, errLine)
}

// mineFixed is a transcript of one session in which failCmd failed with
// errLine and passCmd, the same kind of act, then passed.
func mineFixed(session string, at time.Time, failCmd, passCmd, errLine string) string {
	rec := func(typ string, off int, body string) string {
		return fmt.Sprintf(`{"type":%q,"sessionId":%q,"timestamp":%q,"cwd":"/w","message":{"content":%s}}`+"\n",
			typ, session, at.Add(time.Duration(off)*time.Second).Format(time.RFC3339), body)
	}
	call := func(id, cmd string) string {
		in, _ := json.Marshal(map[string]string{"command": cmd})
		return `[{"type":"tool_use","id":"` + id + `","name":"Bash","input":` + string(in) + `}]`
	}
	res := func(id, out string, bad bool) string {
		return fmt.Sprintf(`[{"type":"tool_result","tool_use_id":%q,"is_error":%t,"content":%q}]`, id, bad, out)
	}
	return rec("assistant", 1, call("c1", failCmd)) + rec("user", 2, res("c1", errLine, true)) +
		rec("assistant", 3, call("c2", passCmd)) + rec("user", 4, res("c2", "all done", false))
}

// mineTypedDir writes one session a day, session i running cmds[i], every
// one failing with errLine, and returns their sources.
func mineTypedDir(t *testing.T, cmds []string, errLine string) []MineSource {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "m")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	var out []MineSource
	for i, cmd := range cmds {
		id := fmt.Sprintf("s%d", i)
		p := filepath.Join(dir, id+".jsonl")
		if err := os.WriteFile(p, []byte(mineTyped(id, replayT0.AddDate(0, 0, i), cmd, errLine)), 0o600); err != nil {
			t.Fatal(err)
		}
		out = append(out, MineSource{Path: p, Session: id})
	}
	return out
}

// TestMine_ALessonIDHoldsNoWordTheTextMasks: commandSig reads a word after
// the program as a verb word, so a word a person typed is in the key
// (`tool run tigerlily` has the verb "run tigerlily"). The id is made of
// the words the text prints, and of no other.
func TestMine_ALessonIDHoldsNoWordTheTextMasks(t *testing.T) {
	const typed = "tigerlily"
	cmd := "tool run " + typed
	root := t.TempDir()
	res := mineRun(t, root, mineTypedDir(t, []string{cmd, cmd, cmd}, "Error: no such widget in the registry"), MineOptions{})
	if res.Proposed != 1 {
		t.Fatalf("run: %+v, want one lesson proposed", res)
	}
	ls := open(t, root, t0).Lessons()
	if len(ls) != 1 {
		t.Fatalf("lessons: %+v", ls)
	}
	if strings.Contains(ls[0].Text, typed) || strings.Contains(ls[0].Text, "tool") {
		t.Fatalf("the text prints a typed word; this test reads the id against a masked text:\n%s", ls[0].Text)
	}
	for _, w := range []string{typed, "tool"} {
		if strings.Contains(ls[0].ID, w) {
			t.Errorf("the id %q holds %q, a word the text masks", ls[0].ID, w)
		}
	}
	if !strings.HasPrefix(ls[0].ID, "mined-run.") {
		t.Errorf("the id %q does not open with mined-run.: run is the one word of the key that prints", ls[0].ID)
	}
}

// TestMine_AKeyWithNoWordThatPrintsIsNamedByItsKind: a key whose program
// and verb all mask leaves the id its kind.
func TestMine_AKeyWithNoWordThatPrintsIsNamedByItsKind(t *testing.T) {
	cmd := "tool lily"
	root := t.TempDir()
	res := mineRun(t, root, mineTypedDir(t, []string{cmd, cmd, cmd}, "Error: no such widget in the registry"), MineOptions{})
	ls := open(t, root, t0).Lessons()
	if res.Proposed != 1 || len(ls) != 1 {
		t.Fatalf("run: %+v, lessons: %+v", res, ls)
	}
	if !strings.HasPrefix(ls[0].ID, "mined-act-failure.") {
		t.Errorf("the id %q, want one that opens with mined-act-failure.", ls[0].ID)
	}
}

// TestMine_EveryLessonIDPassesTheChecksAnIDRuns: an id that reads as a secret
// is refused by Import, and its candidate is never a lesson. With a dash
// before the digest's letters, 1837 of 2000 ids named act_failure read as
// one, 578 of 2000 named kubectl-prod-get and 123 of 2000 named git-commit
// (measured 2026-12-22). The digest stands after a dot, and every id of
// every kind and of these commands passes.
func TestMine_EveryLessonIDPassesTheChecksAnIDRuns(t *testing.T) {
	acts := []episode.ActSig{{}, {Program: "git", Verb: "commit"}, {Program: "kubectl", Verb: "prod get"},
		{Program: "docker", Verb: "compose up"}, {Program: "tool", Verb: "run widgets"}, {Program: "./scripts/deploy.sh"},
		{Program: "terraform", Verb: "workspace select"}, {Program: "ssh"}, {Program: "git", Verb: "ignore"}}
	kinds := []episode.Kind{episode.ActFailure, episode.CheckRegression, episode.Correction, episode.SelfRevert, episode.RetryLoop}
	seen := map[string]bool{}
	for _, kind := range kinds {
		for _, act := range acts {
			for i := 0; i < 400; i++ {
				sum := sha256.Sum256([]byte(fmt.Sprint(kind, act, i)))
				id := lessonID(episode.Key{Kind: kind, Act: act}, sum[:])
				if err := slot.LessonID(id).Validate(); err != nil {
					t.Fatalf("kind %s, act %+v: the id %q is refused: %v", kind, act, id, err)
				}
				if !idForm(id) || !strings.HasPrefix(id, "mined-") {
					t.Fatalf("kind %s, act %+v: the id %q is not a mined lesson's id", kind, act, id)
				}
				seen[id[:strings.LastIndexAny(id, ".-")]] = true
			}
		}
	}
	// The names the ids carry: the kind where no word of the key prints,
	// else the words that print.
	for _, want := range []string{"mined-act-failure", "mined-check-regression", "mined-self-revert", "mined-git-commit", "mined-docker-compose-up", "mined-run", "mined-ssh"} {
		if !seen[want] {
			t.Errorf("no id is named %s; the names are %v", want, slices.Sorted(maps.Keys(seen)))
		}
	}
}

// TestMine_ALessonTextMasksWhatAnyEpisodeTyped: an error line repeats a word
// one session's command typed. The words are in memory only while the
// transcript is read (Episode.Words is never written), so the miner masks
// each row's template then, and a key's text prints a template word only
// when every one of its rows does, as the replay masks a key's template
// with every episode's words.
func TestMine_ALessonTextMasksWhatAnyEpisodeTyped(t *testing.T) {
	const typed = "tigerlily"
	errLine := "Error: bad name " + typed + " given"
	cmds := []string{"tool run widgets --name first", "tool run widgets --name " + typed, "tool run widgets --name third"}
	root := t.TempDir()
	res := mineRun(t, root, mineTypedDir(t, cmds, errLine), MineOptions{})
	if res.Episodes != 3 || res.Proposed != 1 {
		t.Fatalf("run: %+v, want three episodes of one key and one lesson", res)
	}
	ls := open(t, root, t0).Lessons()
	if len(ls) != 1 {
		t.Fatalf("lessons: %+v", ls)
	}
	if strings.Contains(ls[0].Text, typed) {
		t.Errorf("the text prints what the second session typed:\n%s", ls[0].Text)
	}
	if !strings.Contains(ls[0].Text, `failed with "Error bad name <*> given"`) {
		t.Errorf("the text does not hold the template with the typed word masked:\n%s", ls[0].Text)
	}
	rows, err := readEpisodeRows(filepath.Join(root, DirLearn, project, FileEpisodes))
	if err != nil || len(rows) != 3 {
		t.Fatalf("rows: %+v, %v", rows, err)
	}
	for _, r := range rows {
		if got := strings.Contains(r.Template, typed); got != (r.Session != "s1") {
			t.Errorf("session %s keeps the template %q: a row masks what its own command typed, and nothing else", r.Session, r.Template)
		}
	}
	// The same sessions read a second time are the rows already kept: the
	// id is of the line as it was read, not as it is kept.
	again := mineRun(t, root, mineTypedDir(t, cmds, errLine), MineOptions{})
	if again.Episodes != 0 || again.Known != 3 {
		t.Errorf("second run over the same sessions: %+v, want 0 new and 3 known", again)
	}
}
