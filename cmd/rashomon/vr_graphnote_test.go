package main

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/install"
)

// Part 6, T27 and T28: what the report says about a lesson the note carried.
// A lesson declared in the repository's graph file reaches the agent in the
// prompt's graph note (graphBriefWith reads the index that `graph index`
// built from the file's knowledge rows); an approved lesson in the learning
// ledger reaches it as a learned-fact note. The report's sentence about
// lessons counts the second kind only (ovLessons, RC-9). The record is made by
// the real entries the lesson tests use (the session start probe, the prompt's
// recap entry, the tool hooks, the Stop entry, the report verb): no
// hand-written state.
//
// The report reads a session's lessons only from the checkpoint its Stop cut
// (autosteerOf, cmd/rashomon/report_impact.go): a session with no Stop prints
// "Lessons: Not read here", whatever its notes carried. Run 3 (4:08 PM) showed
// that screen for both rows, which was this fixture's fault and not RC-9's, so
// every row here ends its turn in a real Stop and asserts, before its
// predicates, that the report read the lessons.

// vrDeclaredPrompt names sessions.py, a file of the unit services/auth, which
// the specimen's declared lesson INC-212 applies to (graph_test.go).
const vrDeclaredPrompt = "make session expiry in sessions.py respect the org-level timeout override."

// vrFinishTurn ends the turn the way a real one ends: the edit of file lands
// through the real PreToolUse and PostToolUse entries under promptID, then the
// real Stop entry (cmdRecap) runs, which cuts the checkpoint the report reads
// the lessons from. The final message claims nothing.
func (e *lessonEnv) vrFinishTurn(session, promptID, toolUseID, file string) {
	e.t.Helper()
	input, err := json.Marshal(lwEdit(file))
	if err != nil {
		e.t.Fatal(err)
	}
	tool := func(event string, response json.RawMessage) []byte {
		return benchJSON(e.t, benchToolPayload{
			benchHead: benchHead{session, benchTranscript, e.cwd, "default", event},
			PromptID:  promptID, ToolName: "Edit", ToolInput: input, ToolUseID: toolUseID, ToolResponse: response,
		})
	}
	args := []string{install.Marker, e.installID}
	var stderr bytes.Buffer
	if code := preEntry(args, bytes.NewReader(tool("PreToolUse", nil)), &stderr); code != exitOK {
		e.t.Fatalf("pre %s: exit %d, stderr %q", toolUseID, code, stderr.String())
	}
	post := json.RawMessage(`{"stdout":"","stderr":"","interrupted":false,"isImage":false}`)
	if code := cmdPost(args, bytes.NewReader(tool("PostToolUse", post)), io.Discard, &stderr); code != exitOK {
		e.t.Fatalf("post %s: exit %d, stderr %q", toolUseID, code, stderr.String())
	}
	stop := benchJSON(e.t, struct {
		benchHead
		StopHookActive       bool   `json:"stop_hook_active"`
		LastAssistantMessage string `json:"last_assistant_message"`
	}{benchHead{session, benchTranscript, e.cwd, "default", "Stop"}, false, "Done."})
	var stdout bytes.Buffer
	if code := cmdRecap(args, bytes.NewReader(stop), &stdout, &stderr); code != exitOK {
		e.t.Fatalf("recap Stop %s: exit %d, stderr %q", session, code, stderr.String())
	}
}

// vrOverviewOf is the first screen of session as the report verb prints it,
// flattened (the box wraps), logged for the failing row to show.
func vrOverviewOf(t *testing.T, session string) string {
	t.Helper()
	var o, e bytes.Buffer
	if code := run([]string{"report", "--overview", "--session", session}, strings.NewReader(""), &o, &e); code != 0 {
		t.Fatalf("report --overview --session %s: exit %d: %s", session, code, e.String())
	}
	t.Logf("overview (%d bytes):\n%s", o.Len(), o.String())
	return vrFlat(o.String())
}

// vrBelowHeader is the part of the flattened screen after its header, and the
// arrangement's proof that the report looked at the lessons. Two things the
// header's own line would otherwise give a predicate for nothing: it prints the
// project's path, and a temporary directory is named after the test (run 4:
// "declared" matched the path of TestVR_T27_ReportNamesADeclaredLessonAsDeclared).
// A screen that says "Not read here" beside Lessons says nothing about what
// the note carried.
func vrBelowHeader(t *testing.T, ov string) string {
	t.Helper()
	_, body, ok := strings.Cut(ov, "WHAT RASHOMON DID")
	if !ok {
		t.Fatalf("arrangement: the overview has no WHAT RASHOMON DID section; overview:\n%s", ov)
	}
	if strings.Contains(body, "Lessons Not read here") {
		t.Fatalf("arrangement: the report did not read the session's lessons (no Stop checkpoint was found); overview:\n%s", ov)
	}
	return body
}

// vrDeclaredInRashomonFolder is the label's two parts, close together: "declared
// in", then ".rashomon folder" within the next 40 characters of the text with
// its white space folded. The pm's label v2 (4:29:51 PM 12-02) is "declared in
// the repository's .rashomon folder", 18 characters between the two parts. A
// screen that names the folder for another reason, far from "declared in", does
// not pass, so the predicate cannot be satisfied by the word alone.
func vrDeclaredInRashomonFolder(s string) bool {
	low := strings.ToLower(strings.Join(strings.Fields(s), " "))
	for from := 0; ; {
		i := strings.Index(low[from:], "declared in")
		if i < 0 {
			return false
		}
		rest := low[from+i+len("declared in"):]
		if len(rest) > 40 {
			rest = rest[:40]
		}
		if strings.Contains(rest, ".rashomon folder") {
			return true
		}
		from += i + len("declared in")
	}
}

// TestVR_T27_ReportNamesADeclaredLessonAsDeclared: a session whose note
// carried a lesson declared in the graph file, with no lesson approved in the
// ledger (T27; FAILS today, RC-9): the report says a lesson was sent, names it
// as declared, and does not say none was. Predicates, not letters: the words
// are not fixed yet. The count of approved learned lessons as a separate zero
// is logged in the overview and read by the row's author.
func TestVR_T27_ReportNamesADeclaredLessonAsDeclared(t *testing.T) {
	e := newLessonEnv(t)
	root := e.cwd
	graphProject(t, root)
	// Since the trust step an untrusted lesson is not sent: trusted first.
	trustIndexed(t, e.root, root)
	e.cwd = filepath.Join(root, "services", "auth")
	e.start("s1")
	out := e.prompt("s1", "p1", vrDeclaredPrompt)
	if !strings.Contains(out.context, "INC-212") {
		t.Fatalf("arrangement: the prompt's note did not carry the declared lesson INC-212; context:\n%s", out.context)
	}
	e.vrFinishTurn("s1", "p1", "toolu_t27", filepath.Join(e.cwd, "auth", "sessions.py"))
	ov := vrBelowHeader(t, vrOverviewOf(t, "s1"))
	// One subtest per predicate, so the table's parts report apart and a ruling
	// that drops one leaves the others standing.
	t.Run("says-a-lesson-was-sent", func(t *testing.T) {
		// Fails on today's words ("No lesson was sent") and on a report that
		// never says a declared lesson was sent: "declared" must appear with
		// "sent" after it. Words that name only learned lessons ("No learned
		// lesson was sent") pass this predicate only beside the declared count.
		low := strings.ToLower(ov)
		i := strings.Index(low, "declared")
		if strings.Contains(ov, "No lesson was sent") || i < 0 || !strings.Contains(low[i:], "sent") {
			t.Errorf("the report does not say a declared lesson was sent, and the note carried the declared lesson INC-212")
		}
	})
	t.Run("names-its-origin-as-the-rashomon-folder", func(t *testing.T) {
		// The table's own phrase (label v2, ruled 4:29:51 PM 12-02) is "declared
		// in the repository's .rashomon folder". The row looks for two of its
		// parts, close together, so "this repository's" would pass.
		if !vrDeclaredInRashomonFolder(ov) {
			t.Errorf("the report does not name the lesson as declared in the repository's .rashomon folder")
		}
	})
	// "Names it": the row reads the table as the lesson's id appearing. The
	// engineer's words v1 of 4:21:53 PM count declared lessons and print no id;
	// whether the table means the id is the pm's to rule (sent to the pm).
	t.Run("names-the-lesson-by-id", func(t *testing.T) {
		if !strings.Contains(ov, "INC-212") {
			t.Errorf("the report does not name the declared lesson INC-212 the note carried")
		}
	})
}

// TestVR_T28_ReportCountsDeclaredAndLearnedApart: the same session plus one
// approved learned lesson delivered (T28, not evaluated in the table; the
// pm's words: "both are named and counted apart"). The report names the
// declared lesson (FAILS today with T27, RC-9), and the learned lesson stays a
// count of its own: one approved, and not two sent when the declared lesson is
// added to it. Today's report counts learned lessons and never prints a
// lesson's id, so the row asserts the count and not the id go-test-cwd.
func TestVR_T28_ReportCountsDeclaredAndLearnedApart(t *testing.T) {
	e := newLessonEnv(t)
	root := e.cwd
	graphProject(t, root)
	// Since the trust step an untrusted lesson is not sent: trusted first.
	trustIndexed(t, e.root, root)
	e.cwd = filepath.Join(root, "services", "auth")
	e.project = strings.TrimSuffix(baseline.FileName(baseline.Key(e.cwd)), baseline.FileExt)
	e.ledger([][2]string{{"go-test-cwd", cwdLesson}}, "go-test-cwd")
	e.start("s1")
	declared := e.prompt("s1", "p1", vrDeclaredPrompt)
	learned := e.prompt("s1", "p2", "continue please")
	if !strings.Contains(declared.context, "INC-212") {
		t.Fatalf("arrangement: the first prompt's note did not carry the declared lesson INC-212; context:\n%s", declared.context)
	}
	if !strings.Contains(declared.context+learned.context, cwdLesson) {
		t.Fatalf("arrangement: no prompt's note carried the approved learned lesson %q; contexts:\n%s\n---\n%s", cwdLesson, declared.context, learned.context)
	}
	e.vrFinishTurn("s1", "p2", "toolu_t28", filepath.Join(e.cwd, "auth", "sessions.py"))
	ov := vrBelowHeader(t, vrOverviewOf(t, "s1"))
	t.Run("names-the-declared-lesson-by-id", func(t *testing.T) {
		if !strings.Contains(ov, "INC-212") {
			t.Errorf("the report does not name the declared lesson INC-212")
		}
	})
	t.Run("counts-the-learned-lesson-apart", func(t *testing.T) {
		if !strings.Contains(ov, "1 approved") {
			t.Errorf("the report does not count the one approved learned lesson apart")
		}
		if strings.Contains(ov, "2 approved") || strings.Contains(ov, "2 were sent") {
			t.Errorf("the report folds the declared lesson into the learned count")
		}
	})
}
