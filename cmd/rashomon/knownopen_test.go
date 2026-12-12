package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The known-open registry (ruling 237, on the form of ruling 235 item 4(1)):
// the leaves of four verify rows that stay red through the 1.1 tag as stated
// limits. In every run but one each listed leaf skips with its ruling's own
// words, so `go test ./...` does not read red for them. ci.yaml's strict step
// sets KnownOpenStrictEnv to "1": there the leaves run and each must FAIL, so
// a leaf that turns green, skips or is gone fails that step until its entry
// leaves this registry in the same commit.

// KnownOpenStrictEnv names the variable that makes each registry leaf run and
// fail as it is: at "1", as ci.yaml's strict step sets it. Any other value is
// the default, where the leaf skips.
const KnownOpenStrictEnv = "RASHOMON_KNOWN_OPEN_STRICT"

// knownOpenLeafMark opens each line TestKnownOpen_List logs; the strict step
// reads the leaf names from those lines and from nowhere else.
const knownOpenLeafMark = "KNOWN-OPEN LEAF "

// knownOpenEntry is one stated limit: the leaf's test path without the
// history segment vrHistories adds, and the words its skip prints, quoted
// from the ruling's own entry in the record.
type knownOpenEntry struct {
	path string
	why  string
}

var knownOpenRegistry = []knownOpenEntry{
	{"TestVR_T10_SameCallRunThenWrite/the-write-lands-in-a-git-ignored-file",
		`ruling 46: "stays red and known-open through the 1.1 tag, with a stated limit"`},
	{"TestVR_T60_Case4_GoTestPassesThenVetFails/no-line-says-not-run-since-the-edit",
		`ruling 114: "red and known-open through the tag, named with T65"; ruling 115: "Neither history reads verified"`},
	{"TestVR_T60_Case4_GoTestPassesThenVetFails/next-prompt-note-names-no-package",
		`ruling 114: "red and known-open through the tag, named with T65"; ruling 115: "Neither history reads verified"`},
	{"TestVR_T65_GoTestHiddenBehindASecondRunnerOnItsLine/no-line-says-go-test-not-run-since-the-edit",
		`ruling 86: "a stated limit through the tag, red and known-open"`},
	{"TestVR_T65_GoTestHiddenBehindASecondRunnerOnItsLine/next-prompt-note-names-no-package",
		`ruling 86: "a stated limit through the tag, red and known-open"`},
	{"TestVR_T46_RelativeWriteIntoASiblingIsNeverSilent/case-2-no-call-is-keyed-to-the-sibling/line-is-not-silent",
		`ruling 44: "if the owner says yes; a cost ask until then, and nothing is built"`},
}

// knownOpenPath is t.Name() with every history segment dropped.
func knownOpenPath(name string) string {
	parts := strings.Split(name, "/")
	kept := parts[:0]
	for _, p := range parts {
		if !strings.HasPrefix(p, "history=") {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, "/")
}

func knownOpenEntryFor(name string) (knownOpenEntry, bool) {
	path := knownOpenPath(name)
	for _, e := range knownOpenRegistry {
		if e.path == path {
			return e, true
		}
	}
	return knownOpenEntry{}, false
}

// knownOpen is the first statement of each registry leaf. With no entry for
// the leaf it returns, so a closure two cases share still runs for the case
// the registry does not name. With an entry it skips with the ruling's words,
// unless KnownOpenStrictEnv is "1", where it returns and the leaf runs.
func knownOpen(t *testing.T) {
	t.Helper()
	e, ok := knownOpenEntryFor(t.Name())
	if !ok || os.Getenv(KnownOpenStrictEnv) == "1" {
		return
	}
	t.Skipf("known-open, a stated limit through the 1.1 tag: %s (%s=1 runs it)", e.why, KnownOpenStrictEnv)
}

// knownOpenLeaves crosses each registry path with the history segments that
// vrHistories itself names, read by running it, so a history added there is
// listed here with no edit to this file.
func knownOpenLeaves(t *testing.T) []string {
	t.Helper()
	var segs []string
	vrHistories(t, func(t *testing.T, _ vrHistory) {
		name := t.Name()
		segs = append(segs, name[strings.LastIndex(name, "/")+1:])
	})
	if len(segs) == 0 {
		t.Fatal("vrHistories ran no history, so no known-open leaf can be named")
	}
	var leaves []string
	for _, e := range knownOpenRegistry {
		top, rest, ok := strings.Cut(e.path, "/")
		if !ok {
			t.Fatalf("registry path %q names no leaf under its test", e.path)
		}
		for _, s := range segs {
			leaves = append(leaves, top+"/"+s+"/"+rest)
		}
	}
	return leaves
}

// TestKnownOpen_List logs every registry leaf by its full name. ci.yaml's
// strict step reads these lines and demands a --- FAIL line for each.
func TestKnownOpen_List(t *testing.T) {
	for _, leaf := range knownOpenLeaves(t) {
		t.Log(knownOpenLeafMark + leaf)
	}
}

// TestKnownOpen_HelperSkipsOnlyARegistryLeaf: the path drops each history
// segment and nothing else; a registry path is found under every history and
// a sibling case under the same closure is not; the skip names its ruling.
func TestKnownOpen_HelperSkipsOnlyARegistryLeaf(t *testing.T) {
	const t46 = "TestVR_T46_RelativeWriteIntoASiblingIsNeverSilent"
	for _, c := range []struct {
		name string
		want bool
	}{
		{t46 + "/history=none/case-2-no-call-is-keyed-to-the-sibling/line-is-not-silent", true},
		{t46 + "/history=home-established/case-2-no-call-is-keyed-to-the-sibling/line-is-not-silent", true},
		{t46 + "/history=none/case-1-an-earlier-call-is-keyed-to-the-sibling/line-is-not-silent", false},
		{t46 + "/history=none/case-2-no-call-is-keyed-to-the-sibling/line-names-the-sibling-or-withholds-verified", false},
		{"TestVR_T10_SameCallRunThenWrite/history=none/the-write-leaves-the-file-as-it-was", false},
	} {
		if _, got := knownOpenEntryFor(c.name); got != c.want {
			t.Errorf("knownOpenEntryFor(%q) = %v, want %v", c.name, got, c.want)
		}
	}
	if got := knownOpenPath("A/history=none/b/history=x/c"); got != "A/b/c" {
		t.Errorf("knownOpenPath drops history segments only: got %q", got)
	}
	for _, e := range knownOpenRegistry {
		if !strings.HasPrefix(e.why, "ruling ") || !strings.Contains(e.why, `"`) {
			t.Errorf("%s: its skip must name its ruling and quote it: %q", e.path, e.why)
		}
	}
	if n := len(knownOpenLeaves(t)); n != 2*len(knownOpenRegistry) {
		t.Errorf("%d leaves listed for %d entries under vrHistories' two histories", n, len(knownOpenRegistry))
	}
}

// TestKnownOpen_TheStrictStepRunsEveryEntry: the switch's name is the one
// ci.yaml sets, at "1", in the step that runs the listing test and every test
// the registry names, so an entry whose test the step leaves out cannot pass.
func TestKnownOpen_TheStrictStepRunsEveryEntry(t *testing.T) {
	if KnownOpenStrictEnv != "RASHOMON_KNOWN_OPEN_STRICT" {
		t.Errorf("KnownOpenStrictEnv = %q, the name ci.yaml sets", KnownOpenStrictEnv)
	}
	root := filepath.Join("..", "..")
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("module root not at %s: %v", root, err)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	step := ""
	for _, s := range strings.SplitAfter(string(raw), "\n      - name: ") {
		if strings.Contains(s, "\n          "+KnownOpenStrictEnv+": \"1\"\n") {
			if step != "" {
				t.Fatalf("more than one step sets %s", KnownOpenStrictEnv)
			}
			step = s
		}
	}
	if step == "" {
		t.Fatalf("no step of ci.yaml sets %s: \"1\" in its env: block", KnownOpenStrictEnv)
	}
	if !strings.Contains(step, "TestKnownOpen_List") {
		t.Error("the strict step does not run TestKnownOpen_List, so it reads no leaf name")
	}
	for _, e := range knownOpenRegistry {
		top, _, _ := strings.Cut(e.path, "/")
		if !strings.Contains(step, top) {
			t.Errorf("the strict step does not run %s, so its known-open leaf would read as gone", top)
		}
	}
}
