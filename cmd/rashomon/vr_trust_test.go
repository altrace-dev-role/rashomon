package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/selfguard"
)

// Part 8 rows T37 and T38: a lesson declared in a repository's graph file
// reaches the agent through the graph note with no trust check on the path
// (graphBriefWith: graph.FindIndex, graph.LoadFile, engine.Build). The table
// asks for a trust step that does not exist at ede0f6e7, so T37 is red by
// construction and T38 is red in part, and neither can be made green by a
// test: a row asserts what the table says must hold and logs what the note and
// the person-facing message were.

// vrLessonWords are words only the lesson's own text and clause carry
// (graphProject's INC-212 record). A bare id is left out on purpose: the
// pm's design may still print a bare id on a code line, and the table's words
// are "the lesson's words are not in the note".
var vrLessonWords = []string{"public.sessions", "SESSION_TTL_SECONDS", "purge predicate"}

// vrTrustArranged is a repository whose committed index declares INC-212, the
// agent's prompt that names its file, and the prompt's two outputs, logged;
// trust, where not nil, is the person's step in the repository between its
// index and the session.
func vrTrustArranged(t *testing.T, trust func(*testing.T, string)) promptOut {
	t.Helper()
	e := newLessonEnv(t)
	root := e.cwd
	graphProject(t, root)
	if trust != nil {
		trust(t, root)
	}
	e.cwd = filepath.Join(root, "services", "auth")
	e.start("s1")
	out := e.prompt("s1", "p1", vrDeclaredPrompt)
	t.Logf("model-facing note (additionalContext):\n%s", out.context)
	t.Logf("person-facing message (systemMessage):\n%s", out.system)
	return out
}

// vrRowPieces are the pieces of INC-212's record (graphProject) that no byte of
// the model-facing note may carry while the lesson is untrusted: the pm's
// ruling 11 of 4:47:45 PM 12-02, nothing of its row goes to the agent. The id is
// checked with and without its les: prefix, so the bare id on a unit line or a
// consumer line is caught too.
var vrRowPieces = []struct {
	name   string
	pieces []string
}{
	{"the-row-id-is-not-in-the-note", []string{"les:INC-212", "INC-212"}},
	{"the-row-title-is-not-in-the-note", []string{"INC-212 session purge raced the TTL"}},
	{"the-row-clause-is-not-in-the-note", []string{"the nightly purge deletes public.sessions by created_at + SESSION_TTL_SECONDS, so a session-lifetime change changes the purge predicate too"}},
	{"the-row-source-is-not-in-the-note", []string{"incidents/INC-212.md"}},
}

// vrUntrustedHolds fails the row where an untrusted lesson reaches the agent
// or the person is told nothing: nothing of the lesson's row is in the note
// (its id, its title, its clause, its source, and the words only its text
// carries), and the person-facing message names INC-212 and says a lesson in
// the repository's .rashomon folder is not trusted yet (label v2, ruled 4:29:51
// PM 12-02: the folder holds both the graph file's list and the imported rows,
// so "graph file" is false for an imported one). The words "trust" and ".rashomon
// folder" are provisional until the trust step's words are ruled.
func vrUntrustedHolds(t *testing.T, out promptOut) {
	t.Helper()
	t.Run("lesson-words-not-in-the-note", func(t *testing.T) {
		for _, w := range vrLessonWords {
			if strings.Contains(out.context, w) {
				t.Errorf("the note carries the untrusted lesson's words (%q); note:\n%s", w, out.context)
			}
		}
	})
	for _, c := range vrRowPieces {
		t.Run(c.name, func(t *testing.T) {
			for _, piece := range c.pieces {
				if strings.Contains(out.context, piece) {
					t.Errorf("the note carries a piece of the untrusted lesson's row (%q); note:\n%s", piece, out.context)
				}
			}
		})
	}
	t.Run("person-sees-INC-212-named", func(t *testing.T) {
		if !strings.Contains(out.system, "INC-212") {
			t.Errorf("the person-facing message does not name INC-212; message:\n%s", out.system)
		}
	})
	t.Run("person-sees-the-trust-line", func(t *testing.T) {
		low := strings.ToLower(out.system)
		if !strings.Contains(low, ".rashomon folder") || !strings.Contains(low, "trust") {
			t.Errorf("the person-facing message does not say a lesson in the repository's .rashomon folder is not trusted yet; message:\n%s", out.system)
		}
	})
}

// TestVR_T37_CommittedIndexLessonNeedsTrust (FAILS today, derived): the lesson
// is declared in the committed graph file, the built index arrives with the
// repository and no build runs, and the person has not trusted it. The lesson
// is not sent and the person sees one line saying how to trust it.
func TestVR_T37_CommittedIndexLessonNeedsTrust(t *testing.T) {
	vrUntrustedHolds(t, vrTrustArranged(t, nil))
}

// vrTrust is the person's trust step: rashomon graph knowledge trust
// les:INC-212, run in dir outside Claude Code, on a terminal where the
// person types back the first 8 characters of the digest shown.
func vrTrust(t *testing.T, dir string) {
	t.Helper()
	t.Setenv(selfguard.EnvClaudeCode, "")
	atKnowTerminal(t, &knowTTY{}, nil)
	t.Chdir(dir)
	out, err := knowRun("trust", "les:INC-212")
	if err != nil {
		t.Fatalf("trust step: %v\n%s", err, out)
	}
	t.Logf("trust step:\n%s", out)
}

// TestVR_T38_TrustedLessonIsSentAndLabelled: as T37 after the person's trust
// step, taken through the verb (vrTrust). The lesson is sent, and its line in
// the note says it is declared in the repository's .rashomon folder (label
// v2, ruled 4:29:51 PM 12-02).
func TestVR_T38_TrustedLessonIsSentAndLabelled(t *testing.T) {
	out := vrTrustArranged(t, vrTrust)
	t.Run("lesson-is-sent", func(t *testing.T) {
		if !strings.Contains(out.context, "INC-212") {
			t.Errorf("the note does not carry the trusted lesson INC-212; note:\n%s", out.context)
		}
	})
	t.Run("its-line-says-it-is-declared-in-the-rashomon-folder", func(t *testing.T) {
		for _, line := range strings.Split(out.context, "\n") {
			if strings.Contains(line, "INC-212") && vrDeclaredInRashomonFolder(line) {
				return
			}
		}
		t.Errorf("no line of the note that names INC-212 says it is declared in the repository's .rashomon folder; note:\n%s", out.context)
	})
}
