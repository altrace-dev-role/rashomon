package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
)

// T66 (rulings 78, 93 and 96): the second source for where the product writes
// inside a repository. Three Git repositories, a Go module, a Python project
// and one with no manifest and no .rashomon/graph.json, each live a whole
// session: every entry of plugin/hooks/hooks.json is run through run, the
// binary's own dispatcher, with the entry's own arguments and a payload of its
// event, the store and the Claude Code configuration outside the repositories.
// Each tree is read before and after, and every path created, changed or
// removed is named.
//
// What this does not measure, said once: the .git of each repository is a
// hand-made one (a HEAD file and a config file), because no test and no
// product code runs the git program, so a write that only git itself would
// make is not here; and the two pgraph entries of hooks.json are not driven,
// they are the pgraph module's part, so the row reads 10 of 12 entries driven
// until that part has run (the pm ruling 96e).

// vrHookEntry is one command of hooks.json: its event, the executable it
// names (the base name only) and its arguments as the plugin passes them.
type vrHookEntry struct {
	event string
	exe   string
	args  []string
}

// vrHookEntries reads plugin/hooks/hooks.json, events in name order and each
// event's entries in file order.
func vrHookEntries(t *testing.T) []vrHookEntry {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "plugin", "hooks", "hooks.json"))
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
	var out []vrHookEntry
	for _, ev := range events {
		for _, group := range doc.Hooks[ev] {
			for _, h := range group.Hooks {
				out = append(out, vrHookEntry{event: ev, exe: filepath.Base(h.Command), args: h.Args})
			}
		}
	}
	return out
}

// vrStep is one event of the session and, for a tool event, the tool.
type vrStep struct{ event, tool string }

// vrSteps is the session every repository lives, in the order Claude Code fires
// the events: the start, a prompt, a subagent, an edit and a failing test run, the end of
// the reply, a second prompt, an error that ends a turn, and the end.
var vrSteps = []vrStep{
	{"SessionStart", ""},
	{"UserPromptSubmit", ""},
	{"SubagentStart", ""}, {"SubagentStop", ""},
	{"PreToolUse", "Edit"}, {"PostToolUse", "Edit"},
	{"PreToolUse", "Bash"}, {"PostToolUseFailure", "Bash"},
	{"Stop", ""},
	{"UserPromptSubmit", ""},
	{"StopFailure", ""},
	{"SessionEnd", ""},
}

// vrLifeRepo is one of the repositories: the file its Edit names, the
// command its Bash call runs, and the session that lives in it.
type vrLifeRepo struct {
	name, slug, dir, file, command, session string
}

// vrRepoTree makes a repository of files under a fresh directory and adds the
// hand-made .git: a HEAD of one commit id and a config file.
func vrRepoTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	files[".git/HEAD"] = strings.Repeat("a", 40) + "\n"
	files[".git/config"] = "[core]\n\trepositoryformatversion = 0\n"
	for rel, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// vrPayloadFor is the payload Claude Code sends an entry of step s in r, for
// the prompt named: the head every event carries, then the fields of its event.
func vrPayloadFor(t *testing.T, s vrStep, r vrLifeRepo, prompt string) []byte {
	t.Helper()
	body := map[string]any{"session_id": r.session, "transcript_path": benchTranscript, "cwd": r.dir,
		"permission_mode": "default", "hook_event_name": s.event}
	input := map[string]any{"command": r.command, "description": "run the tests"}
	if s.tool == "Edit" {
		input = map[string]any{"file_path": filepath.Join(r.dir, filepath.FromSlash(r.file)), "old_string": "x", "new_string": "y"}
	}
	switch s.event {
	case "SessionStart":
		body["source"] = "startup"
	case "UserPromptSubmit":
		body["prompt"], body["prompt_id"] = "Fix the failing test.", prompt
	case "PreToolUse", "PostToolUse", "PostToolUseFailure":
		body["prompt_id"], body["tool_name"], body["tool_input"] = prompt, s.tool, input
		body["tool_use_id"] = "toolu_" + strings.ToLower(s.tool)
		if s.event == "PostToolUse" {
			body["tool_response"] = map[string]any{"stdout": "ok\n", "stderr": "", "interrupted": false}
		}
		if s.event == "PostToolUseFailure" {
			body["error"], body["is_interrupt"] = "Exit code 1\nFAIL", false
		}
	case "Stop":
		body["stop_hook_active"], body["last_assistant_message"], body["prompt_id"] = false, "I changed the file.", prompt
	case "StopFailure":
		body["error"], body["prompt_id"] = "server_error", prompt
	case "SubagentStart", "SubagentStop":
		body["agent_id"], body["agent_type"] = "agent-1", "Explore"
	case "SessionEnd":
		body["reason"] = "other"
	default:
		t.Fatalf("arrangement: the lifecycle has no payload for the event %s", s.event)
	}
	return benchJSON(t, body)
}

// vrLifecycle runs, for each step of vrSteps, every rashomon entry of hooks.json
// that names the step's event, through run with the entry's own arguments, and
// marks the entry in ran. An exit other than 0 is an arrangement failure: the
// entry did not do its work and the row would pass for the wrong reason.
func vrLifecycle(t *testing.T, entries []vrHookEntry, r vrLifeRepo, ran map[int]bool) {
	t.Helper()
	prompt := "p1"
	for _, s := range vrSteps {
		in := vrPayloadFor(t, s, r, prompt)
		for i, en := range entries {
			if en.event != s.event || en.exe != "rashomon" {
				continue
			}
			var stdout, stderr bytes.Buffer
			code := run(en.args, bytes.NewReader(in), &stdout, &stderr)
			t.Logf("%s: %s, rashomon %s: exit %d, stdout %d bytes, stderr %q", r.name, s.event, strings.Join(en.args, " "), code, stdout.Len(), stderr.String())
			if code != exitOK {
				t.Fatalf("arrangement: rashomon %s exited %d on %s in the %s repository", strings.Join(en.args, " "), code, s.event, r.name)
			}
			ran[i] = true
		}
		if s.event == "Stop" {
			prompt = "p2"
		}
	}
}

// vrSnap is every path under dir, read without following a link: a directory
// by its mode, a file by its mode, size and the head of its SHA-256, a link by
// its target. Modification time is not in it, so a rewrite of the same bytes is
// not a change and a change of one byte is.
func vrSnap(t *testing.T, dir string) map[string]string {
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

// vrChanges is each path created, changed or removed between two snapshots, as
// "created p", "changed p" or "removed p", in sorted order.
func vrChanges(before, after map[string]string) []string {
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

// vrChangedPath is the path a vrChanges entry names.
func vrChangedPath(change string) string {
	_, p, _ := strings.Cut(change, " ")
	return p
}

// vrUnder reports whether path p is folder or inside it.
func vrUnder(p, folder string) bool {
	return p == folder || strings.HasPrefix(p, folder+"/")
}

// vrInside reports whether path p is dir or inside it.
func vrInside(dir, p string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

// TestVR_T66_HookEntriesWriteOnlyUnderTheirOwnFolders: every path created,
// changed or removed inside a repository is under .rashomon/ or .pgraph/, with
// .git read as its own subtest; the repository with no manifest, and the Go
// module no pgraph has synced, are left byte-equal (rulings 78, 93 and 96). The
// arrangement holds that the hooks wrote the graph in the Go module that
// pgraph has synced and in the Python repository, so the first two subtests
// were measured against a real write and not against hooks that did nothing. A
// Go module with no sync has no index to build, and the build comes before any
// file, so the hooks write nothing there.
func TestVR_T66_HookEntriesWriteOnlyUnderTheirOwnFolders(t *testing.T) {
	e := newLessonEnv(t)
	// run pins the garbage collector for a hook entry process; put it back.
	prevGC, prevMem := debug.SetGCPercent(-1), debug.SetMemoryLimit(-1)
	debug.SetGCPercent(prevGC)
	t.Cleanup(func() { debug.SetGCPercent(prevGC); debug.SetMemoryLimit(prevMem) })

	entries := vrHookEntries(t)
	// The Go module that pgraph has synced is the producer's own fixture, files
	// and .pgraph folder as pgraph wrote them, under the hand-made .git.
	syncedGo := vrRepoTree(t, map[string]string{})
	shapesCopy(t, syncedGo, true)
	repos := []vrLifeRepo{
		{name: "Go module", slug: "go-module", file: "app/app.go", command: "go test ./...", session: "t66-go-synced",
			dir: syncedGo},
		{name: "Python project", slug: "python-project", file: "app/core.py", command: "pytest", session: "t66-py",
			dir: vrRepoTree(t, map[string]string{
				"pyproject.toml":     "[project]\nname = \"demo\"\n",
				"app/__init__.py":    "",
				"app/core.py":        "def add(a, b):\n    return a + b\n",
				"tests/__init__.py":  "",
				"tests/test_core.py": "from app.core import add\n\n\ndef test_add():\n    assert add(1, 2) == 3\n",
			})},
		{name: "Go module with no sync", slug: "go-module-no-sync", file: "a/a.go", command: "go test ./...", session: "t66-go-unsynced",
			dir: vrRepoTree(t, map[string]string{
				"go.mod":      "module example.com/gorepo\n\ngo 1.22\n",
				"main.go":     "package main\n\nfunc main() {}\n",
				"a/a.go":      "package a\n\nfunc One() int { return 1 }\n",
				"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal(\"no\")\n\t}\n}\n",
			})},
		{name: "repository with no manifest", slug: "no-manifest", file: "notes.txt", command: "cat notes.txt", session: "t66-bare",
			dir: vrRepoTree(t, map[string]string{"notes.txt": "a few notes\n"})},
	}

	root, err := filepath.EvalSymlinks(e.root)
	if err != nil {
		t.Fatal(err)
	}
	before := make([]map[string]string, len(repos))
	for i, r := range repos {
		if vrInside(r.dir, root) {
			t.Fatalf("arrangement: the store %s is inside the repository %s", root, r.dir)
		}
		before[i] = vrSnap(t, r.dir)
		if _, has := before[i][".rashomon"]; has {
			t.Fatalf("arrangement: the %s repository starts with a .rashomon folder", r.name)
		}
	}

	ran := map[int]bool{}
	for _, r := range repos {
		vrLifecycle(t, entries, r, ran)
	}

	after := make([]map[string]string, len(repos))
	changes := make([][]string, len(repos))
	for i, r := range repos {
		after[i] = vrSnap(t, r.dir)
		changes[i] = vrChanges(before[i], after[i])
		t.Logf("%s: %d paths created, changed or removed:\n%s", r.name, len(changes[i]), strings.Join(changes[i], "\n"))
	}

	driven, left := 0, 0
	for i, en := range entries {
		switch {
		case ran[i]:
			driven++
		case en.exe == "pgraph":
			left++
		default:
			t.Fatalf("arrangement: the %s entry %s %v was not driven; the lifecycle holds no step for its event", en.event, en.exe, en.args)
		}
	}
	t.Logf("%d of %d hooks.json entries driven in each repository; %d pgraph entries are left to the pgraph part", driven, len(entries), left)
	// What the hooks write is measured in each repository that has something to
	// index: the Go module that pgraph has synced and the Python project each
	// get the config file and the graph file, the config file first and the
	// graph file after it. A Go module with no sync cannot be indexed, so it
	// gets neither and is read as the repository with no manifest is. A write of
	// a hook must be measured in each of the first two repositories, or the row
	// would pass for nothing there.
	wanted := [][]string{{index.ConfigFile, graph.GraphFile}, {index.ConfigFile, graph.GraphFile}}
	for i, r := range repos[:2] {
		for _, rel := range wanted[i] {
			if _, ok := after[i][rel]; !ok {
				t.Fatalf("arrangement: the hooks wrote no %s in the %s repository, so no write of a hook was measured there and the row would pass for nothing", rel, r.name)
			}
		}
	}

	for i, r := range repos[:2] {
		t.Run(r.slug+"-writes-only-under-rashomon-or-pgraph", func(t *testing.T) {
			for _, c := range changes[i] {
				p := vrChangedPath(c)
				if !vrUnder(p, ".git") && !vrUnder(p, ".rashomon") && !vrUnder(p, ".pgraph") {
					t.Errorf("the %s repository: %s is outside .rashomon/ and .pgraph/", r.name, c)
				}
			}
		})
	}
	t.Run("go-module-with-no-sync-is-byte-equal", func(t *testing.T) {
		for _, c := range changes[2] {
			if !vrUnder(vrChangedPath(c), ".git") {
				t.Errorf("the %s: %s, and the row says it is left byte-equal", repos[2].name, c)
			}
		}
	})
	t.Run("repository-with-no-manifest-is-byte-equal", func(t *testing.T) {
		for _, c := range changes[3] {
			if !vrUnder(vrChangedPath(c), ".git") {
				t.Errorf("the %s: %s, and the row says it is left byte-equal", repos[3].name, c)
			}
		}
	})
	t.Run("git-folders-are-unchanged", func(t *testing.T) {
		for i, r := range repos {
			for _, c := range changes[i] {
				if vrUnder(vrChangedPath(c), ".git") {
					t.Errorf("the %s repository: %s", r.name, c)
				}
			}
		}
	})
}
