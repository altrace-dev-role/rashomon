package learn

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A request is read by a model: the person's own agent answers it. So it
// holds an episode as the replay would print it (replaymask.go), and no word
// a command typed that the lesson's own text masks.

// proposeOne mines src, asks for the one lesson's wording and returns the
// request written and the lesson.
func proposeOne(t *testing.T, src []MineSource) (requestFile, Lesson) {
	t.Helper()
	root := t.TempDir()
	if res := mineRun(t, root, src, MineOptions{}); res.Proposed != 1 {
		t.Fatalf("mine: %+v, want one lesson proposed", res)
	}
	l := open(t, root, t0)
	res, err := Propose(l, "")
	if err != nil || len(res.Written) != 1 {
		t.Fatalf("propose: %+v, %v, want one request written", res, err)
	}
	b, err := os.ReadFile(filepath.Join(res.Requests, res.Written[0]+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var req requestFile
	if err := decode(b, &req); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "tigerlily") {
		t.Errorf("the request file holds the typed word:\n%s", b)
	}
	return req, l.Lessons()[0]
}

// TestPropose_ARequestMasksTheWordsAPassingRunAdded: the run that passed
// added -a and a word. The lesson's text prints the flag and <*>, and so does
// the request.
func TestPropose_ARequestMasksTheWordsAPassingRunAdded(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "m")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	var src []MineSource
	for i := 0; i < 3; i++ {
		id := fmt.Sprintf("s%d", i)
		p := filepath.Join(dir, id+".jsonl")
		body := mineFixed(id, replayT0.AddDate(0, 0, i), "tool run widgets", "tool run widgets -a tigerlily", "Error: no such widget in the registry")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		src = append(src, MineSource{Path: p, Session: id})
	}
	req, ls := proposeOne(t, src)
	if !strings.Contains(ls.Text, `the run that passed added "-a <*>"`) {
		t.Fatalf("the lesson's text does not print the added words masked; this test reads the request against it:\n%s", ls.Text)
	}
	if len(req.Episodes) != 3 {
		t.Fatalf("request: %+v, want three episodes", req)
	}
	for i, e := range req.Episodes {
		if want := []string{"-a", hiddenWord}; !slices.Equal(e.Added, want) {
			t.Errorf("episode %d added %q, want %q", i, e.Added, want)
		}
	}
}

// TestPropose_ARequestMasksWhatAnyEpisodeTyped: an error line repeats a word
// one session's command typed. Every episode of the request carries the
// template the lesson's text prints, not its own row's.
func TestPropose_ARequestMasksWhatAnyEpisodeTyped(t *testing.T) {
	cmds := []string{"tool run widgets --name first", "tool run widgets --name tigerlily", "tool run widgets --name third"}
	req, ls := proposeOne(t, mineTypedDir(t, cmds, "Error: bad name tigerlily given"))
	const want = "Error bad name <*> given"
	if !strings.Contains(ls.Text, `failed with "`+want+`"`) {
		t.Fatalf("the lesson's text does not print the template masked:\n%s", ls.Text)
	}
	if len(req.Episodes) != 3 {
		t.Fatalf("request: %+v, want three episodes", req)
	}
	for i, e := range req.Episodes {
		if e.Template != want {
			t.Errorf("episode %d has the template %q, want %q", i, e.Template, want)
		}
	}
}
