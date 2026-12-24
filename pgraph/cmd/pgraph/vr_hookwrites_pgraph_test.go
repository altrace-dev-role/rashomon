package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// T66, the pgraph half (rulings 78, 93, 96 and 97): the second source for where
// the product writes inside a repository, for the entries of
// plugin/hooks/hooks.json that run pgraph. The other half is
// TestVR_T66_HookEntriesWriteOnlyUnderTheirOwnFolders in cmd/rashomon, which
// drives the rashomon entries and reads "10 of 12 entries driven" until this
// half has run. The two halves are two files because pgraph is its own module
// and the root module cannot import its main package; the helpers below are
// that file's helpers under a vrPg prefix, copied, since the two cannot share a
// file.
//
// The same three repositories as the other half: a Go module, a Python project
// and one with no manifest. Each lives a session as pgraph sees it: the
// SessionStart entry, an edit of one file (made here, as the Edit tool makes it,
// and kept out of the hook's writes), then the Stop entry. Each entry is run
// through run, the command's own dispatcher, with the entry's own arguments and
// a payload of its event on the hook's input. Each tree is read before and
// after each step, every path an entry created, changed or removed is named,
// and the row holds when every one is under .pgraph/ or .rashomon/, with the
// .git of each repository read as its own subtest and the repository with no
// manifest left byte-equal.
//
// Where this half differs from the other, on purpose: the repositories are real
// Git repositories (git init and one commit, run by the arrangement and by no
// product code). Ruling 88 left open what the go tool does under pgraph, and the
// go tool can ask git; a hand-made .git (a HEAD file and a config file) is one
// git refuses, so a write only git would make, a refreshed .git/index for
// instance, could not show there. The go tool's own variables are pgraph's, not
// this test's (pgraph/ingest.go forces them), so the test sets none of them.
//
// What this does not measure, said once: a Python project and a repository with
// no manifest are left alone by pgraph by design (hookSync returns before any
// write where the root holds no go.mod), so for those two the row is the null
// reading that nothing was written, and the loads count below is what shows the
// entries ran and decided to do nothing.

// vrPgEntry is one command of hooks.json: its event, the executable it names
// (the base name only) and its arguments as the plugin passes them.
type vrPgEntry struct {
	event string
	exe   string
	args  []string
}

// vrPgEntries reads plugin/hooks/hooks.json, events in name order and each
// event's entries in file order.
func vrPgEntries(t *testing.T) []vrPgEntry {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "plugin", "hooks", "hooks.json"))
	if err != nil {
		t.Fatalf("arrangement: plugin/hooks/hooks.json does not read: %v", err)
	}
	var doc struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string   `json:"command"`
				Args    []string `json:"args"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("arrangement: hooks.json does not parse: %v", err)
	}
	events := make([]string, 0, len(doc.Hooks))
	for ev := range doc.Hooks {
		events = append(events, ev)
	}
	slices.Sort(events)
	var out []vrPgEntry
	for _, ev := range events {
		for _, group := range doc.Hooks[ev] {
			for _, h := range group.Hooks {
				out = append(out, vrPgEntry{event: ev, exe: filepath.Base(h.Command), args: h.Args})
			}
		}
	}
	return out
}

// vrPgGit runs the git program in dir for the arrangement, with no user or
// system configuration, and stops the test when it fails. A commit makes git
// start "git maintenance run --auto" in the background, and that holds
// .git/objects/maintenance.lock for a while, so one read of the tree can find
// the lock and the next not. The first two settings stop that run.
func vrPgGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-c", "gc.auto=0", "-c", "maintenance.auto=false",
		"-c", "user.name=t66", "-c", "user.email=t66@example.invalid", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("arrangement: git %s in %s: %v\n%s", strings.Join(args, " "), dir, err, out)
	}
}

// vrPgRepoTree makes a Git repository of files under a fresh directory: the
// files, git init, and one commit that holds them all.
func vrPgRepoTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for rel, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	vrPgGit(t, dir, "init", "-q")
	vrPgGit(t, dir, "add", "-A")
	vrPgGit(t, dir, "commit", "-q", "-m", "t66 start")
	return dir
}

// vrPgRepo is one of the three repositories: the file its edit appends to, the
// text it appends, and the number of loads the two entries make there. pgraph
// loads a Go module at SessionStart and again at Stop, since the edit changed
// the tree; where the root holds no go.mod it loads nothing.
type vrPgRepo struct {
	name, slug, dir, file, edit string
	wantLoads                   int
}

// vrPgPayload is the payload Claude Code sends an entry of event in r: the head
// every event carries, then the fields of its event.
func vrPgPayload(t *testing.T, event string, r vrPgRepo, transcript string) []byte {
	t.Helper()
	body := map[string]any{"session_id": "t66-" + r.slug, "transcript_path": transcript, "cwd": r.dir,
		"permission_mode": "default", "hook_event_name": event}
	switch event {
	case "SessionStart":
		body["source"] = "startup"
	case "Stop":
		body["stop_hook_active"], body["last_assistant_message"], body["prompt_id"] = false, "I changed the file.", "p1"
	default:
		t.Fatalf("arrangement: the session has no payload for the event %s", event)
	}
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// vrPgDrive runs one pgraph entry through run with the entry's own arguments and
// in on the hook's input. A hook exits 0 and prints nothing when it works, and
// one line on stderr when its sync failed; anything but silence is an
// arrangement failure, since a sync that failed wrote nothing and the row would
// pass for the wrong reason.
func vrPgDrive(t *testing.T, en vrPgEntry, in []byte, r vrPgRepo) {
	t.Helper()
	old := hookInput
	hookInput = bytes.NewReader(in)
	defer func() { hookInput = old }()
	var stdout, stderr bytes.Buffer
	code := run(en.args, &stdout, &stderr)
	t.Logf("%s: %s, pgraph %s: exit %d, stdout %d bytes, stderr %q", r.name, en.event, strings.Join(en.args, " "), code, stdout.Len(), stderr.String())
	if code != 0 || stdout.Len() != 0 || stderr.Len() != 0 {
		t.Fatalf("arrangement: pgraph %s on %s in the %s repository ended with exit %d, stdout %d bytes and stderr %q; the entry did not do its work and the row would pass for the wrong reason",
			strings.Join(en.args, " "), en.event, r.name, code, stdout.Len(), stderr.String())
	}
}

// vrPgLived is what one repository's session left: the tree after SessionStart,
// after the edit and after Stop, how many entries ran, and how many loads the
// command made.
type vrPgLived struct {
	started, edited, ended map[string]string
	driven, loads          int
}

// vrPgLive runs the session in r: the SessionStart entries, the edit, the Stop
// entries, each tree read at the step's end.
func vrPgLive(t *testing.T, entries []vrPgEntry, r vrPgRepo, transcript string) vrPgLived {
	t.Helper()
	var out vrPgLived
	loadsAt := loads
	drive := func(event string) {
		in := vrPgPayload(t, event, r, transcript)
		for _, en := range entries {
			if en.exe == "pgraph" && en.event == event {
				vrPgDrive(t, en, in, r)
				out.driven++
			}
		}
	}
	drive("SessionStart")
	out.started = vrPgSnap(t, r.dir)
	f, err := os.OpenFile(filepath.Join(r.dir, filepath.FromSlash(r.file)), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("arrangement: the edit of %s in the %s repository: %v", r.file, r.name, err)
	}
	if _, err := f.WriteString(r.edit); err != nil {
		t.Fatalf("arrangement: the edit of %s in the %s repository: %v", r.file, r.name, err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	out.edited = vrPgSnap(t, r.dir)
	drive("Stop")
	out.ended = vrPgSnap(t, r.dir)
	out.loads = loads - loadsAt
	return out
}

// vrPgSnap is every path under dir, read without following a link: a directory
// by its mode, a file by its mode, size and the head of its SHA-256, a link by
// its target. Modification time is not in it, so a rewrite of the same bytes is
// not a change and a change of one byte is.
func vrPgSnap(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil || rel == "." {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			out[filepath.ToSlash(rel)] = "dir " + info.Mode().String()
		case info.Mode()&fs.ModeSymlink != 0:
			to, err := os.Readlink(p)
			if err != nil {
				return err
			}
			out[filepath.ToSlash(rel)] = "link to " + to
		case info.Mode().IsRegular():
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(b)
			out[filepath.ToSlash(rel)] = fmt.Sprintf("file %s %d bytes %s", info.Mode(), len(b), hex.EncodeToString(sum[:8]))
		default:
			out[filepath.ToSlash(rel)] = "other " + info.Mode().String()
		}
		return nil
	})
	if err != nil {
		t.Fatalf("arrangement: reading the tree %s: %v", dir, err)
	}
	return out
}

// vrPgChanges is each path created, changed or removed between two snapshots, as
// "created p", "changed p" or "removed p", in sorted order.
func vrPgChanges(before, after map[string]string) []string {
	var out []string
	for p, was := range before {
		if now, ok := after[p]; !ok {
			out = append(out, "removed "+p)
		} else if now != was {
			out = append(out, "changed "+p)
		}
	}
	for p := range after {
		if _, ok := before[p]; !ok {
			out = append(out, "created "+p)
		}
	}
	slices.Sort(out)
	return out
}

// vrPgChangedPath is the path a vrPgChanges entry names.
func vrPgChangedPath(change string) string {
	_, p, _ := strings.Cut(change, " ")
	return p
}

// vrPgUnder reports whether path p is folder or inside it. A name that only
// starts with the folder's name (.pgraphx, .gitignore) is not inside it.
func vrPgUnder(p, folder string) bool {
	return p == folder || strings.HasPrefix(p, folder+"/")
}

// vrPgOutside is the entries of changes whose path is under none of folders.
func vrPgOutside(changes []string, folders ...string) []string {
	var out []string
	for _, c := range changes {
		p := vrPgChangedPath(c)
		if !slices.ContainsFunc(folders, func(f string) bool { return vrPgUnder(p, f) }) {
			out = append(out, c)
		}
	}
	return out
}

// vrPgInside is the entries of changes whose path is under folder.
func vrPgInside(changes []string, folder string) []string {
	var out []string
	for _, c := range changes {
		if vrPgUnder(vrPgChangedPath(c), folder) {
			out = append(out, c)
		}
	}
	return out
}

// TestVR_T66_PgraphEntriesWriteOnlyUnderPgraph: every path the pgraph entries of
// hooks.json created, changed or removed inside a repository is under .pgraph/
// or .rashomon/, with .git read as its own subtest; the repository with no
// manifest is left byte-equal (rulings 78, 93 and 96). The arrangement holds that
// the entries wrote the graph in the Go module, and wrote it again after the
// edit, so the first two subtests were measured against a real write and not
// against hooks that did nothing.
func TestVR_T66_PgraphEntriesWriteOnlyUnderPgraph(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	consented(t)
	entries := vrPgEntries(t)
	mine := 0
	for _, en := range entries {
		if en.exe != "pgraph" {
			continue
		}
		if en.event != "SessionStart" && en.event != "Stop" {
			t.Fatalf("arrangement: the pgraph entry %v is on %s and the session holds no step for that event", en.args, en.event)
		}
		mine++
	}
	if mine == 0 {
		t.Fatal("arrangement: hooks.json holds no pgraph entry, so this half would measure nothing")
	}

	repos := []vrPgRepo{
		{name: "Go module", slug: "go-module", file: "a/a.go", edit: "\nfunc Two() int { return 2 }\n", wantLoads: 2,
			dir: vrPgRepoTree(t, map[string]string{
				"go.mod":      "module example.com/gorepo\n\ngo 1.22\n",
				"main.go":     "package main\n\nfunc main() {}\n",
				"a/a.go":      "package a\n\nfunc One() int { return 1 }\n",
				"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal(\"no\")\n\t}\n}\n",
			})},
		{name: "Python project", slug: "python-project", file: "app/core.py", edit: "\n\ndef sub(a, b):\n    return a - b\n", wantLoads: 0,
			dir: vrPgRepoTree(t, map[string]string{
				"pyproject.toml":     "[project]\nname = \"demo\"\n",
				"app/__init__.py":    "",
				"app/core.py":        "def add(a, b):\n    return a + b\n",
				"tests/__init__.py":  "",
				"tests/test_core.py": "from app.core import add\n\n\ndef test_add():\n    assert add(1, 2) == 3\n",
			})},
		{name: "repository with no manifest", slug: "no-manifest", file: "notes.txt", edit: "a second note\n", wantLoads: 0,
			dir: vrPgRepoTree(t, map[string]string{"notes.txt": "a few notes\n"})},
	}

	before := make([]map[string]string, len(repos))
	for i, r := range repos {
		before[i] = vrPgSnap(t, r.dir)
		for _, folder := range []string{".pgraph", ".rashomon"} {
			if _, has := before[i][folder]; has {
				t.Fatalf("arrangement: the %s repository starts with a %s folder", r.name, folder)
			}
		}
		if _, has := before[i][".git/HEAD"]; !has {
			t.Fatalf("arrangement: the %s repository has no .git/HEAD, so git init did not make a repository", r.name)
		}
	}

	transcript := filepath.Join(t.TempDir(), "transcript.jsonl")
	changes := make([][]string, len(repos))
	for i, r := range repos {
		lived := vrPgLive(t, entries, r, transcript)
		if lived.driven != mine {
			t.Fatalf("arrangement: %d of the %d pgraph entries were driven in the %s repository", lived.driven, mine, r.name)
		}
		if lived.loads != r.wantLoads {
			t.Fatalf("arrangement: the pgraph entries made %d loads in the %s repository, and the row needs %d (a Go module loads at SessionStart and again at Stop after the edit; a root with no go.mod loads nothing)", lived.loads, r.name, r.wantLoads)
		}
		if got, want := vrPgChanges(lived.started, lived.edited), []string{"changed " + r.file}; !slices.Equal(got, want) {
			t.Fatalf("arrangement: between SessionStart and Stop the %s repository changed %v, and the edit alone is %v", r.name, got, want)
		}
		first, second := vrPgChanges(before[i], lived.started), vrPgChanges(lived.edited, lived.ended)
		changes[i] = slices.Compact(slices.Sorted(slices.Values(slices.Concat(first, second))))
		t.Logf("%s: SessionStart created, changed or removed %d paths:\n%s", r.name, len(first), strings.Join(first, "\n"))
		t.Logf("%s: Stop created, changed or removed %d paths:\n%s", r.name, len(second), strings.Join(second, "\n"))
		if i == 0 {
			// What the entries write must be measured in the Go module, or the
			// row would pass for nothing there: the graph at SessionStart and
			// the walk file rewritten at Stop.
			if !slices.Contains(first, "created .pgraph/pgraph.log") {
				t.Fatalf("arrangement: SessionStart wrote no .pgraph/pgraph.log in the %s repository, so no write of a hook was measured there; it changed %v", r.name, first)
			}
			if !slices.Contains(second, "changed .pgraph/pgraph.walk") {
				t.Fatalf("arrangement: Stop did not rewrite .pgraph/pgraph.walk in the %s repository, so no second write was measured there; it changed %v", r.name, second)
			}
		}
	}
	t.Logf("%d pgraph entries of %d hooks.json entries driven in each repository; the other %d are the rashomon half's", mine, len(entries), len(entries)-mine)

	for i, r := range repos[:2] {
		t.Run(r.slug+"-writes-only-under-pgraph-or-rashomon", func(t *testing.T) {
			for _, c := range vrPgOutside(changes[i], ".git", ".pgraph", ".rashomon") {
				t.Errorf("the %s repository: %s is outside .pgraph/ and .rashomon/", r.name, c)
			}
		})
	}
	t.Run("repository-with-no-manifest-is-byte-equal", func(t *testing.T) {
		for _, c := range vrPgOutside(changes[2], ".git") {
			t.Errorf("the %s: %s, and the row says it is left byte-equal", repos[2].name, c)
		}
	})
	t.Run("git-folders-are-unchanged", func(t *testing.T) {
		for i, r := range repos {
			for _, c := range vrPgInside(changes[i], ".git") {
				t.Errorf("the %s repository: %s", r.name, c)
			}
		}
	})
}

// TestVR_T66_PgraphControls: the readings of the row above, each fed a case
// whose answer is typed here by hand, so a reading that could not fail does not
// stand behind a pass. Each row states the reader's verdict.
func TestVR_T66_PgraphControls(t *testing.T) {
	t.Run("control-snapshot-names-created-changed-removed-mode-and-link", func(t *testing.T) {
		dir := t.TempDir()
		put := func(rel, body string) {
			p := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		put("keep.txt", "aaaa\n")
		put("same.txt", "abcd\n")
		put("gone.txt", "x\n")
		put("mode.txt", "m\n")
		put("d/n.txt", "n\n")
		if err := os.Symlink("keep.txt", filepath.Join(dir, "ln.txt")); err != nil {
			t.Fatal(err)
		}
		was := vrPgSnap(t, dir)
		put("keep.txt", "aaaa\n") // the same bytes again: not a change
		put("same.txt", "abce\n") // one byte changed, the size the same: a change
		put("new.txt", "new\n")
		if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(dir, "mode.txt"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(dir, "ln.txt")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("same.txt", filepath.Join(dir, "ln.txt")); err != nil {
			t.Fatal(err)
		}
		got := vrPgChanges(was, vrPgSnap(t, dir))
		want := []string{"changed ln.txt", "changed mode.txt", "changed same.txt", "created new.txt", "removed gone.txt"}
		if !slices.Equal(got, want) {
			t.Errorf("the reading named %v; the answer typed by hand is %v", got, want)
		}
	})

	t.Run("control-classifier-names-lookalikes-and-stray-writes", func(t *testing.T) {
		in := []string{"created .pgraph", "created .pgraph/pgraph.log", "created .pgraph-evil/x", "created .pgraphx",
			"changed .rashomon/graph.json", "changed .git/index", "changed .gitignore", "created stray.txt", "removed go.mod",
			"changed a/.pgraph/x"}
		got := vrPgOutside(in, ".git", ".pgraph", ".rashomon")
		want := []string{"created .pgraph-evil/x", "created .pgraphx", "changed .gitignore", "created stray.txt", "removed go.mod", "changed a/.pgraph/x"}
		if !slices.Equal(got, want) {
			t.Errorf("the outside reading named %v; the answer typed by hand is %v", got, want)
		}
		if got, want := vrPgInside(in, ".git"), []string{"changed .git/index"}; !slices.Equal(got, want) {
			t.Errorf("the .git reading named %v; the answer typed by hand is %v (.gitignore is not inside .git)", got, want)
		}
	})

	t.Run("control-byte-equal-reading-flags-a-pgraph-folder", func(t *testing.T) {
		got := vrPgOutside([]string{"created .pgraph", "created .pgraph/pgraph.log"}, ".git")
		if len(got) != 2 {
			t.Errorf("a .pgraph folder in a repository the row leaves byte-equal was named %v; the answer typed by hand is both paths", got)
		}
		if got := vrPgOutside([]string{"changed .git/index"}, ".git"); len(got) != 0 {
			t.Errorf("a change under .git was named by the byte-equal reading as %v; that reading leaves .git to its own subtest", got)
		}
	})

	t.Run("control-a-write-by-git-shows-under-dot-git", func(t *testing.T) {
		dir := vrPgRepoTree(t, map[string]string{"notes.txt": "a few notes\n"})
		was := vrPgSnap(t, dir)
		if err := os.WriteFile(filepath.Join(dir, "stray.txt"), []byte("stray\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		vrPgGit(t, dir, "add", "stray.txt")
		got := vrPgChanges(was, vrPgSnap(t, dir))
		if !slices.Contains(got, "changed .git/index") || !slices.Contains(got, "created stray.txt") {
			t.Errorf("a git add of a new file was read as %v; the answer typed by hand holds changed .git/index and created stray.txt", got)
		}
		if len(vrPgInside(got, ".git")) == 0 {
			t.Errorf("the .git reading named nothing for a git add, so it could not see a write by git")
		}
	})
}
