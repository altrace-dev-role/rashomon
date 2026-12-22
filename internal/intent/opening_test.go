package intent_test

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/intent"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
)

// openingAsk names no path and no identifier, as a session's first request
// often does.
const openingAsk = "fix the failing parser test"

// opening is p marked as the project of a session's typed first request.
func opening(p intent.Project) intent.Project {
	p.Opening = true
	return p
}

// openingNote resolves ask in p as an opening request and returns its finding,
// failing the contract check a routed finding must pass.
func openingNote(t *testing.T, ask string, p intent.Project, d intent.Delivered) (steer.Finding, bool) {
	t.Helper()
	f, ok := intent.Finding(intent.Resolve([]byte(ask), false, opening(p)), d, nil, 1)
	if ok {
		if err := f.Check(); err != nil {
			t.Fatalf("finding fails its contract: %v", err)
		}
	}
	return f, ok
}

// TestOpening_ARequestNamingNothingGetsTheProjectsChecks: the session's first
// typed request, with no path and no identifier in it, gets the note a request
// that names a file gets, less the paths line: the header and the checks line,
// a nudge the agent is sent. Break: drop a request that names nothing whatever
// opens the session, and it gets no note.
func TestOpening_ARequestNamingNothingGetsTheProjectsChecks(t *testing.T) {
	p := inferredProject(t, "go test")
	if in := intent.Resolve([]byte(openingAsk), false, opening(p)); !in.Opening || in.Named {
		t.Fatalf("Resolve: opening %v, named %v; want an opening request that names nothing", in.Opening, in.Named)
	}
	f, ok := openingNote(t, openingAsk, p, givenBrief())
	if !ok {
		t.Fatal("no finding")
	}
	lines := strings.Split(f.Message.Text(), "\n")
	if len(lines) != 2 || lines[1] != "checks to run before done: 'go test' (inferred)"+gatesCaveat {
		t.Errorf("note = %q, want its header and the checks line alone", f.Message.Text())
	}
	if f.MaxLevel != steer.LevelNudge {
		t.Errorf("level = %s, want a nudge: the checks line tells the agent something the request did not", f.MaxLevel)
	}
}

// TestOpening_OnlyARequestThatNamesNothingIsChanged: a request that names a
// file gets the note it got before, whether or not it opens the session, and
// Opening says nothing of it.
func TestOpening_OnlyARequestThatNamesNothingIsChanged(t *testing.T) {
	p := inferredProject(t, "go test")
	if in := intent.Resolve([]byte(inferredAsk), false, opening(p)); in.Opening || !in.Named {
		t.Errorf("Resolve: opening %v, named %v; want a named request that is not standing", in.Opening, in.Named)
	}
	want, _ := noteParts(t, inferredAsk, p, givenBrief(), nil)
	got, _ := noteParts(t, inferredAsk, opening(p), givenBrief(), nil)
	if got != want {
		t.Errorf("a named request's note changed:\n%s\nwant\n%s", got, want)
	}
}

// TestOpening_WithNothingToGiveTheRequestGetsNoNote: a note for a request that
// names nothing needs a check or a rule to list. The class's evidence, the
// unknowns and a cut request are lines for the person, and a note with none of
// the others stays unsent. Break: let any fresh item make the note, and each
// row below prints a line for the person alone.
func TestOpening_WithNothingToGiveTheRequestGetsNoNote(t *testing.T) {
	root := projectTree(t)
	pathsOnly := specOf(root, spec.Trusted)
	pathsOnly.Gates, pathsOnly.Rules = nil, pathsOnly.Rules[:2]
	for _, row := range []struct {
		name string
		p    intent.Project
		ask  string
		cut  bool
	}{
		{"no check", inferredProject(t, ""), openingAsk, false},
		{"a document request", inferredProject(t, "go test"), "document how this project works", false},
		{"an untrusted spec", projectOf(root, specOf(root, spec.Untrusted), nil), openingAsk, false},
		{"rules that cover paths only", projectOf(root, pathsOnly, nil), openingAsk, false},
		{"a request the reader cut", inferredProject(t, ""), openingAsk, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			in := intent.Resolve([]byte(row.ask), row.cut, opening(row.p))
			if f, ok := intent.Finding(in, givenBrief(), nil, 1); ok {
				t.Errorf("got a note:\n%s", f.Message.Text())
			}
		})
	}
}

// TestOpening_ATrustedRuleForEveryRequestIsListed: a trusted rule that covers
// every request (require_evidence) is listed for a request that names
// nothing, the rules that cover paths are not, and a note that lists a rule
// and no check is still a nudge.
func TestOpening_ATrustedRuleForEveryRequestIsListed(t *testing.T) {
	root := projectTree(t)
	sp := specOf(root, spec.Trusted)
	sp.Gates = nil
	in := intent.Resolve([]byte(openingAsk), false, opening(projectOf(root, sp, nil)))
	if len(in.Rules) != 1 || in.Rules[0].ID != "proof" {
		t.Fatalf("rules = %+v, want the one require_evidence rule", in.Rules)
	}
	f, ok := intent.Finding(in, givenBrief(), nil, 1)
	if !ok {
		t.Fatal("no finding")
	}
	text := f.Message.Text()
	if !strings.Contains(text, "a done claim carries a test run") || strings.Contains(text, "errors are wrapped") || strings.Contains(text, "CI files belong") {
		t.Errorf("note = %q, want the rule for every request and no rule over a path", text)
	}
	if f.MaxLevel != steer.LevelNudge {
		t.Errorf("level = %s, want a nudge", f.MaxLevel)
	}
}

// TestOpening_TheChecksAreGivenOncePerSession: once the session has been given
// the checks and the rule, a second request that names nothing gets no note,
// though its class's evidence has not been given. A rule not yet given is a
// note on its own.
func TestOpening_TheChecksAreGivenOncePerSession(t *testing.T) {
	root := projectTree(t)
	p := projectOf(root, specOf(root, spec.Trusted), nil)
	given := givenBrief()
	given.Gates = map[string]bool{"go test": true}
	given.Rules = map[string]bool{"proof": true}
	if f, ok := openingNote(t, openingAsk, p, given); ok {
		t.Errorf("a second request got a note:\n%s", f.Message.Text())
	}
	given.Rules = nil
	if _, ok := openingNote(t, openingAsk, p, given); !ok {
		t.Error("a rule not yet given made no note")
	}
}
