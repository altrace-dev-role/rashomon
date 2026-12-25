package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/learn"
)

// mineRepo is mineHome with the project a git checkout, and its path.
func mineRepo(t *testing.T) string {
	t.Helper()
	mineHome(t)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(cwd, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return baseline.Key(cwd)
}

// TestLearnMine_ASessionBegunBelowTheProjectIsItsOwn: Claude Code names a
// session's folder for the directory it began in, so one begun in a directory
// of the project is under another name; the directory it records says whose it
// is. A sibling whose name begins as the project's does is another project, and
// so is a repository inside this one (M3).
// Break: take the folder's prefix as the answer, and project-2 is mined here;
// take every directory below the project, and the vendored repository is.
func TestLearnMine_ASessionBegunBelowTheProjectIsItsOwn(t *testing.T) {
	root := mineRepo(t)
	nested := filepath.Join(root, "vendor", "lib")
	for name, dir := range map[string]string{"below": filepath.Join(root, "sub"), "sibling": root + "-2", "nested": nested, "deeper": filepath.Join(nested, "pkg")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		putSession(t, name, dir, mineSessionIn(t, name, dir, time.Now().UTC().Add(-time.Hour)))
	}
	if err := os.Mkdir(filepath.Join(nested, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	has(t, mined(t), "4 transcripts: 4 read", "4 transcripts of other projects were not read")
}

// rowsKept is episodes.ndjson as the runs of this test have left it.
func rowsKept(t *testing.T) string {
	t.Helper()
	st, err := openStoreForRead()
	if err != nil {
		t.Fatal(err)
	}
	kept, err := filepath.Glob(filepath.Join(st.Root(), learn.DirLearn, "*", learn.FileEpisodes))
	if err != nil || len(kept) != 1 {
		t.Fatalf("premise: episode files %v, %v", kept, err)
	}
	b, err := os.ReadFile(kept[0])
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestLearnMine_EveryAgentsNestedSessionsAreAnotherProjects (W11-A1-H1): the
// rule for a repository inside this one is the same for Codex's sessions, and
// for Claude Code's where the X-Ray finds them. Break: take every directory
// below the project for it.
func TestLearnMine_EveryAgentsNestedSessionsAreAnotherProjects(t *testing.T) {
	root := mineRepo(t)
	nested := filepath.Join(root, "vendor", "lib")
	for _, dir := range []string{filepath.Join(root, "sub"), filepath.Join(nested, ".git")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Now().UTC().Add(-time.Hour)
	putSession(t, "nested", nested, mineSessionIn(t, "nested", nested, at))
	home := filepath.Join(filepath.Dir(root), "home")
	const day = ".codex/sessions/2026/12/23/rollout-"
	putFiles(t, home, map[string]string{day + "1.jsonl": widgetFailure("x1", filepath.Join(root, "sub"), at), day + "2.jsonl": widgetFailure("x2", nested, at)})
	if err := os.Symlink(os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(home, ".claude")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	has(t, mined(t, "--agent", "codex"), "1 transcripts: 1 read", "1 transcripts of other projects were not read")
	has(t, mined(t, "--agent", "all"), "4 transcripts: 3 read, 1 with nothing new", "3 transcripts of other projects were not read")
}

// TestLearnMine_ASessionThroughALinkIsMinedFromItsRoot (W11-A1-M4, H4): a
// person in a linked folder is in the project the link leads to, and a session
// that spells the directory so is its own, its files placed from the root it
// spells. Break: compare the spellings, or place the files from the directory
// the session began in.
func TestLearnMine_ASessionThroughALinkIsMinedFromItsRoot(t *testing.T) {
	root := mineRepo(t)
	link := filepath.Join(filepath.Dir(root), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "api", "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	below := filepath.Join(link, "api")
	run := strings.NewReplacer("tool run widgets", "tool run ./src/widgets.go")
	at := time.Now().UTC().Add(-time.Hour)
	// Claude Code names the folder with the links resolved.
	putSession(t, "linked", filepath.Join(root, "api"), run.Replace(mineSessionIn(t, "linked", below, at)))
	home := filepath.Join(filepath.Dir(root), "home")
	putFiles(t, home, map[string]string{
		".codex/sessions/2026/12/23/rollout-1.jsonl":                                                        run.Replace(widgetFailure("x1", below, at)),
		".cursor/projects/" + strings.TrimLeft(claudeProjectDir(link), "-") + "/agent-transcripts/c1.jsonl": "{\"role\":\"user\",\"message\":{\"content\":[{\"type\":\"text\",\"text\":\"hi\"}]}}\n",
	})
	t.Setenv("HOME", home)
	t.Chdir(link)
	t.Setenv("PWD", link)
	has(t, mined(t, "--agent", "codex"), "1 transcripts: 1 read", "1 new episodes kept")
	has(t, mined(t, "--agent", "cursor"), "1 transcripts: 1 read")
	if rows := rowsKept(t); !strings.Contains(rows, `"dir":"api/src"`) {
		t.Errorf("the Codex episode is not placed from the root:\n%s", rows)
	}
	t.Chdir(root)
	mined(t)
	if rows := rowsKept(t); strings.Count(rows, `"dir":"api/src"`) != 2 || strings.Contains(rows, `"dir":"src"`) {
		t.Errorf("the two sessions begun below the root are placed apart:\n%s", rows)
	}
}

// TestLearnMine_AFolderOfTheSameNameIsReadForItsDirectory (M4): my_app, my-app
// and my/app are kept in one folder, so the folder's own name says nothing where
// the session records a directory. One that records none is the folder's.
// Break: answer from the name where it is the project's, and all are mined here.
func TestLearnMine_AFolderOfTheSameNameIsReadForItsDirectory(t *testing.T) {
	root := mineRepo(t)
	base := filepath.Dir(root)
	app := filepath.Join(base, "my_app")
	for name, dir := range map[string]string{"a": app, "b": filepath.Join(base, "my-app"), "c": filepath.Join(base, "my", "app")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if claudeProjectDir(dir) != claudeProjectDir(app) {
			t.Fatalf("premise: %s has a folder of its own", dir)
		}
		putSession(t, name, dir, mineSessionIn(t, name, dir, time.Now().UTC().Add(-time.Hour)))
	}
	putSession(t, "none", app, mineSessionIn(t, "none", "", time.Now().UTC().Add(-time.Hour)))
	t.Chdir(app)
	has(t, mined(t), "2 transcripts: 2 read", "6 transcripts of other projects were not read")
}

// TestLearnMine_AFirstRecordTooLongIsUnread (L5): a session whose first record
// goes on past the head that is read for its directory is not known to be
// another project's, and is counted with those that could not be read, whatever
// its folder. One whose long record comes after the directory is known is read.
func TestLearnMine_AFirstRecordTooLongIsUnread(t *testing.T) {
	root := mineRepo(t)
	at := time.Now().UTC().Add(-time.Hour)
	long := func(dir string) string {
		return fmt.Sprintf(`{"type":"user","message":{"content":%q},"sessionId":"x","timestamp":%q,"cwd":%q}`+"\n",
			strings.Repeat("word ", mineHead/5+1), at.Format(time.RFC3339), dir)
	}
	sub := filepath.Join(root, "sub")
	putSession(t, "own", root, long(root)+mineSessionIn(t, "own", root, at))
	putSession(t, "below", sub, long(sub)+mineSessionIn(t, "below", sub, at))
	putSession(t, "after", root, mineSessionIn(t, "after", root, at)+long(root))
	has(t, mined(t), "4 transcripts: 4 read", "1 transcripts of other projects were not read", "2 files or folders could not be read")
}

// TestLearnMine_AFolderTooWideIsRefused (M3): a home folder, kept in git or not,
// and one above it hold every project, so a run there is refused before the
// ledger is opened.
func TestLearnMine_AFolderTooWideIsRefused(t *testing.T) {
	root := mineRepo(t)
	st, err := openStoreForRead()
	if err != nil {
		t.Fatal(err)
	}
	for _, home := range []string{root, filepath.Join(root, "home", "me")} {
		if err := os.MkdirAll(home, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("HOME", home)
		for _, agent := range []string{mineClaude, mineAll} {
			var out bytes.Buffer
			err := cmdLearnMine([]string{"--agent", agent}, &out)
			if err == nil || !strings.Contains(err.Error(), "home directory") || out.Len() != 0 {
				t.Errorf("home %s, %s: error %v, output %q; want a refusal that names the home directory", home, agent, err, out.String())
			}
		}
	}
	if _, err := os.Stat(filepath.Join(st.Root(), learn.DirLearn)); err == nil {
		t.Error("a refused run made learn state")
	}
}
