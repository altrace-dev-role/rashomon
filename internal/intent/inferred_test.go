package intent_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/intent"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// inferredProject is the small repository with no spec and name as the test
// command inferred for it.
func inferredProject(t *testing.T, name string) intent.Project {
	t.Helper()
	p := projectOf(projectTree(t), nil, nil)
	p.Inferred = name
	return p
}

const inferredAsk = "fix the nil check in internal/verify/stop.go before lunch"

// gatesCaveat is the clause that ends every gates line a note lists, as it
// prints: what can hide a test's result, named for no runner and no language.
const gatesCaveat = "; a pipe without pipefail, a later command in the same call, or another way of running the same tests can hide the result"

// TestInferred_NoSpecNoteListsTheInferredGateAndReachesTheAgent: with no spec,
// a request naming a file gets the inferred test command as a gate, marked
// inferred, and the note is a nudge, so the agent is sent it. Break: take the
// note's gates from a trusted spec alone, and the note lists paths only and
// stays a flag the agent never reads (a first-run test on 12-15).
func TestInferred_NoSpecNoteListsTheInferredGateAndReachesTheAgent(t *testing.T) {
	p := inferredProject(t, "go test")
	f, ok := intent.Finding(intent.Resolve([]byte(inferredAsk), false, p), givenBrief(), nil, 1)
	if !ok {
		t.Fatal("no finding")
	}
	want := "rashomon record: preflight for this request from the repository; the request text is not kept.\n" +
		"paths named: 'internal/verify/stop.go'\n" +
		"gates before done: 'go test' (inferred)" + gatesCaveat
	if got := f.Message.Text(); got != want {
		t.Errorf("note =\n%s\nwant\n%s", got, want)
	}
	if f.MaxLevel != steer.LevelNudge {
		t.Errorf("level = %s, want a nudge: a note that lists a gate tells the agent something the request did not", f.MaxLevel)
	}
}

// TestInferred_NoInferredCommandKeepsTheNoteAFlag: with no spec and no
// inferred command the note lists the named path alone and is a flag, as
// before.
func TestInferred_NoInferredCommandKeepsTheNoteAFlag(t *testing.T) {
	p := inferredProject(t, "")
	f, ok := intent.Finding(intent.Resolve([]byte(inferredAsk), false, p), givenBrief(), nil, 1)
	if !ok {
		t.Fatal("no finding")
	}
	if strings.Contains(f.Message.Text(), "gates before done") || f.MaxLevel != steer.LevelFlag {
		t.Errorf("note = %q at %s, want no gates line, a flag", f.Message.Text(), f.MaxLevel)
	}
}

// TestInferred_ListedOnceASession: the inferred gate is listed on the note it
// is new to. A later request naming another file, in a session a note already
// gave the gate to, lists that file alone and is a flag again, so the prompt's
// one note to the agent stays free for the repository graph's brief. Break:
// list the inferred gate on every note, and each one is a nudge that takes
// the brief's place.
func TestInferred_ListedOnceASession(t *testing.T) {
	p := inferredProject(t, "go test")
	given := givenBrief()
	given.Gates = map[string]bool{"go test": true}
	f, ok := intent.Finding(intent.Resolve([]byte("now fix internal/verify/index.go too"), false, p), given, nil, 2)
	if !ok {
		t.Fatal("no finding for a request naming a new path")
	}
	if strings.Contains(f.Message.Text(), "gates before done") || f.MaxLevel != steer.LevelFlag {
		t.Errorf("note = %q at %s, want the new path alone, a flag", f.Message.Text(), f.MaxLevel)
	}
}

// TestInferred_ADocumentRequestGetsNoGate: a request to document runs no gate
// before done, inferred or declared.
func TestInferred_ADocumentRequestGetsNoGate(t *testing.T) {
	p := inferredProject(t, "go test")
	in := intent.Resolve([]byte("document internal/verify/stop.go"), false, p)
	if in.Verb != intent.VerbDocument || len(in.Gates) != 0 {
		t.Errorf("Resolve = verb %q, gates %v; want document and no gate", in.Verb, in.Gates)
	}
}

// TestInferred_ASpecGateOfTheSameWordsIsListedOnce: where a trusted spec's
// gate has the inferred command's words, the note lists the spec's gate, with
// its trust, and adds no inferred one beside it.
func TestInferred_ASpecGateOfTheSameWordsIsListedOnce(t *testing.T) {
	root := projectTree(t)
	p := projectOf(root, specOf(root, spec.Trusted), indexOf())
	p.Inferred = "go test"
	in := intent.Resolve([]byte(inferredAsk), false, p)
	if len(in.Gates) != 1 || in.Gates[0].Trust != spec.Trusted || in.Gates[0].ID != "spec:unit" {
		t.Errorf("gates = %+v, want the spec's one trusted gate", in.Gates)
	}
}

// TestGates_ARunnerRowNamesAGateWhole: a declared gate is named by its
// runner's row where its argv opens with one, the three-word row before the
// two-word one, and by its first two argv words where it opens with none.
// Two gates run through the interpreter's -m are then two commands, each
// named whole, and the inferred command of the same row is not listed beside
// the spec's; a gate id declared twice is listed once, by its first
// declaration. Break: name a gate by its first two argv words alone, and
// both -m gates are "python3 -m", which the slot refuses as an argument: the
// note names neither, lists one, and lists the inferred command again.
func TestGates_ARunnerRowNamesAGateWhole(t *testing.T) {
	root := projectTree(t)
	required := true
	gate := func(id string, argv ...string) spec.Declared {
		return spec.Declared{ID: "spec:" + id, Gate: spec.Gate{ID: id, Kind: "test", Argv: argv, Required: &required}}
	}
	sp := specOf(root, spec.Trusted)
	sp.Gates = []spec.Declared{
		gate("unit", "python3", "-m", "pytest", "tests/unit"),
		gate("legacy", "python3", "-m", "unittest", "discover"),
		gate("go", "go", "test", "-count=1", "./..."),
		gate("unit", "make", "check"),
		gate("smoke", "tools/smoke", "run", "--all"),
	}
	p := projectOf(root, sp, nil)
	p.Inferred = "python3 -m pytest"
	in := intent.Resolve([]byte(inferredAsk), false, p)
	want := []intent.Gate{
		{ID: "spec:unit", Words: "python3 -m pytest", Trust: spec.Trusted},
		{ID: "spec:legacy", Words: "python3 -m unittest", Trust: spec.Trusted},
		{ID: "spec:go", Words: "go test", Trust: spec.Trusted},
		{ID: "spec:smoke", Words: "tools/smoke run", Trust: spec.Trusted},
	}
	if !slices.Equal(in.Gates, want) {
		t.Errorf("gates = %+v\nwant   %+v", in.Gates, want)
	}
	for _, g := range in.Gates[:3] {
		if err := slot.Gate(g.Words).Validate(); err != nil {
			t.Errorf("the slot refuses the gate %q: %v", g.Words, err)
		}
	}
	got := intent.DoneGates(p).Text()
	if !strings.HasPrefix(got, "'python3 -m pytest' (trusted); 'python3 -m unittest' (trusted); 'go test' (trusted)") || strings.Contains(got, "inferred") {
		t.Errorf("DoneGates = %q, want the three runners named whole and no inferred gate", got)
	}
}

// TestInferred_DoneGatesAreTheGatesANoteLists: the gates the done note names
// are the ones a request's note lists, the inferred command marked inferred;
// with none there is nothing to list.
func TestInferred_DoneGatesAreTheGatesANoteLists(t *testing.T) {
	if got := intent.DoneGates(inferredProject(t, "python3 -m pytest")).Text(); got != "'python3 -m pytest' (inferred)" {
		t.Errorf("DoneGates = %q, want the inferred command, marked", got)
	}
	if g := intent.DoneGates(inferredProject(t, "")); g.Lists() {
		t.Errorf("DoneGates with no inferred command lists %q", g.Text())
	}
	root := projectTree(t)
	if got := intent.DoneGates(projectOf(root, specOf(root, spec.Trusted), nil)).Text(); got != "'go test' (trusted)" {
		t.Errorf("DoneGates = %q, want the trusted spec's test gate", got)
	}
}
