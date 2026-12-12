package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
)

// T77 (rulings 93, 101 and 103): the person removes .rashomon/graph.json from
// a repository the plugin's graph sync hook built an index in, and the hook
// then switches the graph off there, so the next prompt carries no graph
// brief. Four cases: the file removed with HEAD unmoved (the end of a reply),
// the same after a new commit, a typed rashomon graph index whose file is
// removed, then two syncs and a commit, and an index built from a committed
// graph.json with no first-run record, a checkout of a branch without the
// file, then a checkout back.
//
// Each case drives the real entries of plugin/hooks/hooks.json through run,
// the binary's own dispatcher, with a payload of the entry's own event, the
// way T66 does, and the typed verb through run as a person types it. The
// oracle is the repository and the store read from outside: the files under
// .rashomon, the first-run record, and what a prompt through the real recap
// entry prints. No case calls syncRoot, graphOff or graphBriefWith, and none
// uses the helpers of the sync's own tests. The record's place is the one
// product name for it (graph.FirstRunRecord), used only to find the file, and
// each case reads the record at a point where its content is known, so a wrong
// place fails there and passes nothing.
//
// What this does not measure, said once: the .git of each repository is a
// hand-made one (a HEAD file and a config file), a commit or a checkout is the
// HEAD file written again with another id, and no git program runs, as in T66.
//
// A prompt with no brief proves nothing if no prompt of this repository could
// ever carry one. So each case that reads "no brief" first builds a twin of
// its repository the same way, leaves the graph on, and takes prompts there:
// that subtest is the control, and a case whose control did not hold fails its
// no-brief reading with the reason. The twin is a second repository, so the
// session starts that the control makes do not touch the first-run record of
// the repository the case measures.

// vrT77Marker is the words every graph brief opens with, read from the
// prompt's additionalContext.
const vrT77Marker = "read from the repository graph"

// vrT77Absent is what vrT77Record names a record that is not there.
const vrT77Absent = "<absent>"

// vrT77Prompts are the requests the control tries, in order, each in a session
// of its own: the first names a file, the second the same file by its path,
// the third names no file and claims the unit by its path word and a name in
// it. The first of them that carries a brief with the graph on is the request
// the case sends after the removal.
var vrT77Prompts = []string{
	"make session expiry in sessions.py respect the org-level timeout override.",
	"make session expiry in app/sessions.py respect the org-level timeout override.",
	"make app expiry respect the org-level timeout override.",
}

// vrT77HasBrief reports whether a prompt's additionalContext holds a graph
// brief.
func vrT77HasBrief(context string) bool { return strings.Contains(context, vrT77Marker) }

// vrT77PythonFiles is a Python project the hook infers a graph.json for: a
// package, a directory of jobs outside it that imports the package, and tests.
func vrT77PythonFiles() map[string]string {
	return map[string]string{
		"pyproject.toml":  "[project]\nname = \"demo\"\n",
		"app/__init__.py": "",
		"app/sessions.py": "def session_expiry(session, now):\n    return session[\"created\"] + 3600 < now\n",
		"jobs/purge.py": "from app.sessions import session_expiry\n\n\n" +
			"def purge(rows, now):\n    return [r for r in rows if not session_expiry(r, now)]\n",
		"tests/__init__.py": "",
		"tests/test_sessions.py": "from app.sessions import session_expiry\n\n\n" +
			"def test_fresh():\n    assert not session_expiry({\"created\": 10}, 20)\n",
	}
}

// vrT77Env is the lesson environment of one case, with the garbage collector
// put back after run, which pins it for a hook entry process (as T66 does).
func vrT77Env(t *testing.T) *lessonEnv {
	t.Helper()
	e := newLessonEnv(t)
	prevGC, prevMem := debug.SetGCPercent(-1), debug.SetMemoryLimit(-1)
	debug.SetGCPercent(prevGC)
	t.Cleanup(func() { debug.SetGCPercent(prevGC); debug.SetMemoryLimit(prevMem) })
	return e
}

// vrT77Has reports whether rel, a slash path, is in repo, a link counted as a
// file.
func vrT77Has(t *testing.T, repo, rel string) bool {
	t.Helper()
	_, err := os.Lstat(filepath.Join(repo, filepath.FromSlash(rel)))
	if err == nil {
		return true
	}
	if os.IsNotExist(err) {
		return false
	}
	t.Fatalf("arrangement: reading %s in %s: %v", rel, repo, err)
	return false
}

// vrT77Head writes repo's HEAD as one commit id, forty copies of one hex
// character: a new commit, or a checkout of another branch, as far as the
// hook reads it.
func vrT77Head(t *testing.T, repo, id string) {
	t.Helper()
	dir := filepath.Join(repo, ".git")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "HEAD"), []byte(strings.Repeat(id, 40)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// vrT77Record is the word in repo's first-run record, vrT77Absent where there
// is none.
func vrT77Record(t *testing.T, e *lessonEnv, repo string) string {
	t.Helper()
	b, err := os.ReadFile(graph.FirstRunRecord(e.root, repo))
	if os.IsNotExist(err) {
		return vrT77Absent
	}
	if err != nil {
		t.Fatalf("arrangement: reading the first-run record of %s: %v", repo, err)
	}
	return strings.TrimSpace(string(b))
}

// vrT77Sync runs the one rashomon graph sync entry of hooks.json that names
// event, through run, with the payload of that event in repo and session. An
// exit other than 0 is an arrangement failure.
func vrT77Sync(t *testing.T, entries []vrHookEntry, event, repo, session string) {
	t.Helper()
	var found []vrHookEntry
	for _, en := range entries {
		if en.event == event && en.exe == "rashomon" && len(en.args) >= 2 && en.args[0] == "graph" && en.args[1] == "sync" {
			found = append(found, en)
		}
	}
	if len(found) != 1 {
		t.Fatalf("arrangement: hooks.json holds %d rashomon graph sync entries for %s, want 1", len(found), event)
	}
	in := vrPayloadFor(t, vrStep{event: event}, vrLifeRepo{dir: repo, session: session}, "p1")
	var stdout, stderr bytes.Buffer
	code := run(found[0].args, bytes.NewReader(in), &stdout, &stderr)
	t.Logf("%s: rashomon %s: exit %d, stdout %q, stderr %q", event, strings.Join(found[0].args, " "), code, stdout.String(), stderr.String())
	if code != exitOK {
		t.Fatalf("arrangement: rashomon %s exited %d on %s", strings.Join(found[0].args, " "), code, event)
	}
}

// vrT77Type runs rashomon graph index on repo through run, as a person types
// it. An exit other than 0 is an arrangement failure.
func vrT77Type(t *testing.T, repo string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run([]string{"graph", "index", repo}, strings.NewReader(""), &stdout, &stderr)
	t.Logf("typed: rashomon graph index: exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	if code != exitOK {
		t.Fatalf("arrangement: rashomon graph index exited %d in %s", code, repo)
	}
}

// vrT77Stray is every change of a sync that the row does not allow under
// .rashomon: the removal of the index is the one allowed, whatever else is
// created, changed or removed there is named. A change outside .rashomon is
// not judged here.
func vrT77Stray(changes []string) []string {
	var out []string
	for _, c := range changes {
		if !vrUnder(vrChangedPath(c), ".rashomon") || c == "removed "+graph.GraphFile {
			continue
		}
		out = append(out, c)
	}
	return out
}

// vrT77Listing is each path of a snapshot at or under folder, sorted, for the
// log.
func vrT77Listing(snap map[string]string, folder string) []string {
	var out []string
	for p, what := range snap {
		if vrUnder(p, folder) {
			out = append(out, p+": "+what)
		}
	}
	slices.Sort(out)
	return out
}

// vrT77Control builds a twin of the Python repository the way the cases build
// theirs (a session start, then the hook's sync, which writes graph.json and
// builds the index), leaves the graph on, and takes each of vrT77Prompts in a
// session of its own. It returns the first request that carried a brief, and
// "" when none did.
func vrT77Control(t *testing.T, e *lessonEnv, entries []vrHookEntry, label string) string {
	t.Helper()
	// The environment fails the test it was made with; the control runs in a
	// subtest, whose goroutine must be the one that stops it.
	parent := e.t
	e.t = t
	defer func() { e.t = parent }()
	twin := vrRepoTree(t, vrT77PythonFiles())
	e.cwd = twin
	first := "t77-" + label + "-ctl0"
	e.start(first)
	vrT77Sync(t, entries, "SessionStart", twin, first)
	for _, rel := range []string{index.ConfigFile, graph.GraphFile} {
		if !vrT77Has(t, twin, rel) {
			t.Fatalf("arrangement: the hook wrote no %s in the twin repository, so no prompt could carry a brief there", rel)
		}
	}
	for i, p := range vrT77Prompts {
		session := first
		if i > 0 {
			session = fmt.Sprintf("t77-%s-ctl%d", label, i)
			e.start(session)
		}
		out := e.prompt(session, "p1", p)
		t.Logf("control request %d %q: brief %v, additionalContext %d bytes", i, p, vrT77HasBrief(out.context), len(out.context))
		if vrT77HasBrief(out.context) {
			t.Logf("additionalContext of the control request:\n%s", out.context)
			return p
		}
	}
	return ""
}

// vrT77Removed is cases 1 and 2: a Python repository the hook wrote
// graph.json and the index in, the person removes graph.json, optionally a
// commit lands, and the sync entry of event runs, then a prompt arrives.
func vrT77Removed(t *testing.T, label, event string, commit bool) {
	t.Helper()
	e := vrT77Env(t)
	entries := vrHookEntries(t)
	session := "t77-" + label

	prompt := ""
	t.Run("control-the-graph-on-a-prompt-carries-a-brief", func(t *testing.T) {
		prompt = vrT77Control(t, e, entries, label)
		if prompt == "" {
			t.Errorf("no request carried a brief in a twin repository with the graph on, so a prompt with no brief proves nothing below")
		}
	})
	controlHeld := prompt != ""
	if !controlHeld {
		prompt = vrT77Prompts[0]
	}

	repo := vrRepoTree(t, vrT77PythonFiles())
	e.cwd = repo
	e.start(session)
	vrT77Sync(t, entries, "SessionStart", repo, session)
	for _, rel := range []string{index.ConfigFile, graph.GraphFile} {
		if !vrT77Has(t, repo, rel) {
			t.Fatalf("arrangement: the session start hook wrote no %s in the repository, so there is nothing for the person to remove", rel)
		}
	}
	if rec := vrT77Record(t, e, repo); rec != "new" {
		t.Fatalf("arrangement: the first-run record reads %q after the hook wrote graph.json, want \"new\"", rec)
	}

	if err := os.Remove(filepath.Join(repo, filepath.FromSlash(index.ConfigFile))); err != nil {
		t.Fatalf("arrangement: the person removes graph.json: %v", err)
	}
	if commit {
		vrT77Head(t, repo, "b")
	}
	recBefore := vrT77Record(t, e, repo)
	before := vrSnap(t, repo)
	vrT77Sync(t, entries, event, repo, session)
	after := vrSnap(t, repo)
	recAfter := vrT77Record(t, e, repo)
	changes := vrChanges(before, after)
	stray := vrT77Stray(changes)
	hasIndex, hasConfig := vrT77Has(t, repo, graph.GraphFile), vrT77Has(t, repo, index.ConfigFile)
	t.Logf("%s sync, new commit %v: %d paths created, changed or removed:\n%s", event, commit, len(changes), strings.Join(changes, "\n"))
	t.Logf("under .rashomon after the sync:\n%s", strings.Join(vrT77Listing(after, ".rashomon"), "\n"))
	t.Logf("first-run record: %q before the sync, %q after", recBefore, recAfter)

	out := e.prompt(session, "p1", prompt)
	t.Logf("request %q: brief %v, additionalContext %d bytes:\n%s", prompt, vrT77HasBrief(out.context), len(out.context), out.context)

	t.Run("no-index-at-the-root", func(t *testing.T) {
		if hasIndex {
			t.Errorf("%s is still in the repository after the sync", graph.GraphFile)
		}
	})
	t.Run("graph-json-is-still-absent", func(t *testing.T) {
		if hasConfig {
			t.Errorf("%s is in the repository again after the sync", index.ConfigFile)
		}
	})
	t.Run("first-run-record-is-unchanged", func(t *testing.T) {
		if recAfter != recBefore {
			t.Errorf("the first-run record read %q before the sync and %q after", recBefore, recAfter)
		}
	})
	t.Run("nothing-else-under-rashomon-changed", func(t *testing.T) {
		for _, c := range stray {
			t.Errorf("the sync changed more under .rashomon than the index: %s", c)
		}
	})
	t.Run("the-prompt-carries-no-brief", func(t *testing.T) {
		if !controlHeld {
			t.Errorf("the control did not hold, so a prompt with no brief proves nothing here")
		}
		if vrT77HasBrief(out.context) {
			t.Errorf("the prompt carries a graph brief although graph.json is gone:\n%s", out.context)
		}
	})
}

// TestVR_T77_BriefCheckControl: the check the no-brief and brief readings use,
// fed constant text with and without the words of a brief.
func TestVR_T77_BriefCheckControl(t *testing.T) {
	cases := []struct {
		name, text string
		want       bool
	}{
		{"text-with-the-words-of-a-brief-is-a-brief",
			"rashomon record: the code this request touches, read from the repository graph at rev aaaa\nunit 'app' ...", true},
		{"a-request-alone-is-not-a-brief", "make session expiry in sessions.py respect the org-level timeout override.", false},
		{"a-near-miss-sentence-is-not-a-brief", "the repository graph is off, and nothing was read from it.", false},
		{"empty-text-is-not-a-brief", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := vrT77HasBrief(c.text); got != c.want {
				t.Errorf("vrT77HasBrief(%q) = %v, want %v", c.text, got, c.want)
			}
		})
	}
}

// TestVR_T77_StrayCheckControl: the check the nothing-else reading uses, fed
// constant lists of changes.
func TestVR_T77_StrayCheckControl(t *testing.T) {
	cases := []struct {
		name    string
		changes []string
		want    int
	}{
		{"the-removal-of-the-index-alone-is-no-stray", []string{"removed " + graph.GraphFile}, 0},
		{"a-created-graph-json-is-a-stray", []string{"removed " + graph.GraphFile, "created " + index.ConfigFile}, 1},
		{"a-rewritten-index-is-a-stray", []string{"changed " + graph.GraphFile}, 1},
		{"another-file-under-rashomon-is-a-stray", []string{"removed " + graph.GraphFile, "created .rashomon/notes.txt"}, 1},
		{"a-change-outside-rashomon-is-not-judged", []string{"removed " + graph.GraphFile, "changed .git/HEAD"}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := vrT77Stray(c.changes); len(got) != c.want {
				t.Errorf("vrT77Stray(%v) = %v, want %d", c.changes, got, c.want)
			}
		})
	}
}

// TestVR_T77_Case1_RemovedFileAtTheEndOfAReplyHeadUnmoved: the hook wrote
// graph.json and built the index; the person removes graph.json; the sync
// runs at the end of a reply (the Stop entry) with HEAD unmoved; then a
// prompt arrives. Wants (ruling 93): no index at that root, graph.json still
// absent, the first-run record unchanged, nothing else under .rashomon
// changed, and no graph brief in the prompt.
func TestVR_T77_Case1_RemovedFileAtTheEndOfAReplyHeadUnmoved(t *testing.T) {
	vrT77Removed(t, "c1", "Stop", false)
}

// TestVR_T77_Case2_RemovedFileAtASessionStartAfterANewCommit: the same, after
// a new commit, with the sync at the next session start (the SessionStart
// entry). The wants are case 1's.
func TestVR_T77_Case2_RemovedFileAtASessionStartAfterANewCommit(t *testing.T) {
	vrT77Removed(t, "c2", "SessionStart", true)
}

// TestVR_T77_Case3_TypedIndexThenRemovedFileTwoSyncsAndACommit: rashomon graph
// index typed by the person writes graph.json and the index and no first-run
// record; the person removes graph.json; a sync runs, a commit lands, and a
// sync runs again; then graph index is typed again. Wants (ruling 101): after
// the syncs no index, no graph.json and the record reads shown, and after
// graph index is typed again the graph is on, which is its two files and a
// prompt that carries a brief. The row names two syncs and a commit and not
// their order: here the first sync is before the commit and the second after
// it, and the wants are read after each sync.
func TestVR_T77_Case3_TypedIndexThenRemovedFileTwoSyncsAndACommit(t *testing.T) {
	e := vrT77Env(t)
	entries := vrHookEntries(t)
	session := "t77-c3"

	prompt := ""
	t.Run("control-the-graph-on-a-prompt-carries-a-brief", func(t *testing.T) {
		prompt = vrT77Control(t, e, entries, "c3")
		if prompt == "" {
			t.Errorf("no request carried a brief in a twin repository with the graph on, so the brief reading below proves nothing")
		}
	})
	controlHeld := prompt != ""
	if !controlHeld {
		prompt = vrT77Prompts[0]
	}

	repo := vrRepoTree(t, vrT77PythonFiles())
	e.cwd = repo
	e.start(session)
	vrT77Type(t, repo)
	for _, rel := range []string{index.ConfigFile, graph.GraphFile} {
		if !vrT77Has(t, repo, rel) {
			t.Fatalf("arrangement: the typed graph index wrote no %s", rel)
		}
	}
	if rec := vrT77Record(t, e, repo); rec != vrT77Absent {
		t.Fatalf("arrangement: the typed graph index left a first-run record reading %q, want none", rec)
	}
	if err := os.Remove(filepath.Join(repo, filepath.FromSlash(index.ConfigFile))); err != nil {
		t.Fatalf("arrangement: the person removes graph.json: %v", err)
	}

	type state struct {
		index, config bool
		record        string
	}
	read := func() state {
		return state{vrT77Has(t, repo, graph.GraphFile), vrT77Has(t, repo, index.ConfigFile), vrT77Record(t, e, repo)}
	}
	judge := func(t *testing.T, s state) {
		t.Run("no-index-at-the-root", func(t *testing.T) {
			if s.index {
				t.Errorf("%s is in the repository", graph.GraphFile)
			}
		})
		t.Run("no-graph-json", func(t *testing.T) {
			if s.config {
				t.Errorf("%s is in the repository", index.ConfigFile)
			}
		})
		t.Run("the-record-reads-shown", func(t *testing.T) {
			if s.record != "shown" {
				t.Errorf("the first-run record reads %q, want \"shown\"", s.record)
			}
		})
	}

	vrT77Sync(t, entries, "SessionStart", repo, session)
	first := read()
	t.Logf("after the first sync: %+v", first)
	vrT77Head(t, repo, "b")
	vrT77Sync(t, entries, "Stop", repo, session)
	second := read()
	t.Logf("after the commit and the second sync: %+v", second)
	t.Logf("under .rashomon after the second sync:\n%s", strings.Join(vrT77Listing(vrSnap(t, repo), ".rashomon"), "\n"))
	t.Run("after-the-first-sync", func(t *testing.T) { judge(t, first) })
	t.Run("after-the-commit-and-the-second-sync", func(t *testing.T) { judge(t, second) })

	vrT77Type(t, repo)
	again := read()
	out := e.prompt(session, "p1", prompt)
	t.Logf("after graph index is typed again: %+v; request %q: brief %v, additionalContext %d bytes:\n%s", again, prompt, vrT77HasBrief(out.context), len(out.context), out.context)
	t.Run("after-graph-index-is-typed-again", func(t *testing.T) {
		t.Run("graph-json-and-the-index-are-written", func(t *testing.T) {
			if !again.config || !again.index {
				t.Errorf("graph.json is there %v and the index is there %v, want both", again.config, again.index)
			}
		})
		t.Run("the-prompt-carries-a-brief", func(t *testing.T) {
			if !vrT77HasBrief(out.context) {
				t.Errorf("the prompt carries no graph brief, although graph index was typed again (the control held: %v):\n%s", controlHeld, out.context)
			}
		})
	})
}

// TestVR_T77_Case4_CheckoutOfABranchWithoutTheFileAndBack: an index the hook
// built from a committed graph.json, with no first-run record; a checkout of
// a branch with no graph.json (the file gone from the working tree and HEAD
// moved); a sync; then a checkout back (the file restored and HEAD as it was)
// and a sync. Wants (rulings 101 and 103): the first sync writes no graph.json
// and removes the index, the first-run record reads shown (ruling 101: a
// removal with no record writes one as shown), and back on the first branch
// the index is built again.
func TestVR_T77_Case4_CheckoutOfABranchWithoutTheFileAndBack(t *testing.T) {
	e := vrT77Env(t)
	entries := vrHookEntries(t)
	session := "t77-c4"

	root, err := filepath.EvalSymlinks(e.cwd)
	if err != nil {
		t.Fatal(err)
	}
	graphProject(t, root)
	cfg := filepath.Join(root, filepath.FromSlash(index.ConfigFile))
	committed, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatalf("arrangement: the committed graph.json does not read: %v", err)
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(graph.GraphFile))); err != nil {
		t.Fatalf("arrangement: the committed-index fixture left no index to remove: %v", err)
	}
	vrT77Head(t, root, "a")
	e.cwd = root
	e.start(session)

	vrT77Sync(t, entries, "SessionStart", root, session)
	if !vrT77Has(t, root, graph.GraphFile) {
		t.Fatalf("arrangement: the hook built no %s from the committed graph.json", graph.GraphFile)
	}
	if rec := vrT77Record(t, e, root); rec != vrT77Absent {
		t.Fatalf("arrangement: a first-run record reads %q after the hook built an index from a committed graph.json, want none", rec)
	}

	if err := os.Remove(cfg); err != nil {
		t.Fatalf("arrangement: the checkout leaves no graph.json: %v", err)
	}
	vrT77Head(t, root, "b")
	before := vrSnap(t, root)
	vrT77Sync(t, entries, "SessionStart", root, session)
	after := vrSnap(t, root)
	changes := vrChanges(before, after)
	hasConfig, hasIndex, record := vrT77Has(t, root, index.ConfigFile), vrT77Has(t, root, graph.GraphFile), vrT77Record(t, e, root)
	t.Logf("sync on the branch without graph.json: %d paths created, changed or removed:\n%s", len(changes), strings.Join(changes, "\n"))
	t.Logf("graph.json there %v, index there %v, record %q", hasConfig, hasIndex, record)

	if err := os.WriteFile(cfg, committed, 0o644); err != nil {
		t.Fatalf("arrangement: the checkout back restores graph.json: %v", err)
	}
	vrT77Head(t, root, "a")
	vrT77Sync(t, entries, "SessionStart", root, session)
	builtAgain := vrT77Has(t, root, graph.GraphFile)
	t.Logf("back on the first branch: index there %v, record %q", builtAgain, vrT77Record(t, e, root))

	t.Run("branch-without-graph-json", func(t *testing.T) {
		t.Run("the-sync-writes-no-graph-json", func(t *testing.T) {
			if hasConfig {
				t.Errorf("%s is in the working tree after the sync", index.ConfigFile)
			}
		})
		t.Run("the-index-is-removed", func(t *testing.T) {
			if hasIndex {
				t.Errorf("%s is still in the working tree after the sync", graph.GraphFile)
			}
		})
		t.Run("the-record-reads-shown", func(t *testing.T) {
			if record != "shown" {
				t.Errorf("the first-run record reads %q, want \"shown\"", record)
			}
		})
	})
	t.Run("back-on-the-first-branch-the-index-is-built-again", func(t *testing.T) {
		if !builtAgain {
			t.Errorf("%s is not in the working tree after the checkout back and a sync", graph.GraphFile)
		}
	})
}
