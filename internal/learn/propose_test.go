package learn

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// proposeReport is a replay with one candidate of key k, its three episodes
// failing with template tmpl and resolved by res.
func proposeReport(k episode.Key, tmpl string, res *episode.Resolution) ReplayReport {
	ep := func(day int) episode.Episode {
		e := replayEp(k, day, 1, res)
		e.Template = tmpl
		return e
	}
	return Replay([]ReplaySession{replaySess("s1", 0, ep(0)), replaySess("s2", 1, ep(1)), replaySess("s3", 2, ep(2))})
}

func TestLessonText_ApprovableWithNoQuoteOrMask(t *testing.T) {
	k := episode.Key{V: episode.KeyVersion, Kind: episode.ActFailure,
		Act:   episode.ActSig{Class: trace.ActExec, Program: "uv", Verb: "run"},
		Scope: episode.Scope{Dir: "backend/tests", Ext: ".py"}}
	text := LessonText(k, `No module named <*> [E] "x"`, &episode.Resolution{Added: []string{"--rootdir", "backend"}})
	want := "uv run in backend/tests .py failed with: No module named ... E x; the passing run added: --rootdir backend"
	if text != want {
		t.Errorf("text = %q\nwant %q", text, want)
	}
	if strings.ContainsAny(text, "\"<>*[]") || len(text) > lessonTextMax {
		t.Errorf("text %q holds a refused character or is over %d", text, lessonTextMax)
	}
	if _, err := Message(Lesson{ID: ProposalID(k), Text: text}); err != nil {
		t.Errorf("Message refuses %q: %v", text, err)
	}
}

func TestLessonText_ShortensALongTemplateFromItsEnd(t *testing.T) {
	k := replayKey("build")
	long := strings.Repeat("compile step reported trouble ", 12)
	text := LessonText(k, long, &episode.Resolution{Added: []string{"--clean"}})
	want := "tool build failed with: compile step reported trouble compile step reported trouble compile step reported trouble compile ...; the passing run added: --clean"
	if text != want || len(text) > lessonTextMax {
		t.Errorf("text = %q (%d bytes)\nwant %q", text, len(text), want)
	}
	if _, err := Message(Lesson{ID: ProposalID(k), Text: text}); err != nil {
		t.Errorf("Message refuses %q: %v", text, err)
	}
}

func TestLessonText_KeepsSomeOfTheErrorBeforeTheResolution(t *testing.T) {
	k := replayKey("build")
	added := strings.Fields(strings.Repeat("--flag ", 22))
	text := LessonText(k, "ModuleNotFoundError No module named <*> collection", &episode.Resolution{Added: added})
	want := "tool build failed with: ModuleNotFoundError No module named ... collection"
	if text != want {
		t.Errorf("text = %q\nwant %q: the resolution goes before the error is cut below %d words", text, want, minTemplateWords)
	}
}

func TestProposalID_StableAndInTheSlotForm(t *testing.T) {
	a, b := replayKey("a"), replayKey("b")
	if ProposalID(a) != ProposalID(a) || ProposalID(a) == ProposalID(b) {
		t.Errorf("ids %q %q %q: not stable per key or not distinct", ProposalID(a), ProposalID(a), ProposalID(b))
	}
	keys := []episode.Key{{V: episode.KeyVersion, Kind: episode.CheckRegression}, {V: episode.KeyVersion, Kind: episode.RetryLoop}}
	for i := range 500 {
		keys = append(keys, replayKey(strings.Repeat("v", i%7)+string(rune('a'+i%26))+strings.Repeat("x", i/26)))
	}
	for _, k := range keys {
		id := ProposalID(k)
		if !idForm(id) || !strings.HasPrefix(id, "ep:") {
			t.Errorf("id %q is not in the slot form", id)
		}
		if err := slot.LessonID(id).Validate(); err != nil {
			t.Errorf("id %q: %v", id, err)
		}
	}
}

func TestProposals_ImportAddsThemAtProposedOnce(t *testing.T) {
	rep := proposeReport(replayKey("run"), "no such widget", nil)
	lessons, left := rep.Proposals()
	if len(lessons) != 1 || left != 0 {
		t.Fatalf("lessons %+v, left %d; want one", lessons, left)
	}
	var buf bytes.Buffer
	if err := WriteProposals(&buf, lessons); err != nil {
		t.Fatal(err)
	}
	l := open(t, t.TempDir(), t0)
	added, skipped, err := l.Import(bytes.NewReader(buf.Bytes()), t0)
	if err != nil || added != 1 || skipped != 0 {
		t.Fatalf("import: added %d, skipped %d, %v", added, skipped, err)
	}
	got := l.Lessons()
	if len(got) != 1 || got[0].ID != lessons[0].ID || got[0].Tier != TierProposed || got[0].Text != lessons[0].Text {
		t.Errorf("ledger holds %+v", got)
	}
	if added, skipped, _ = l.Import(bytes.NewReader(buf.Bytes()), t0); added != 0 || skipped != 1 {
		t.Errorf("a second import of the same proposals: added %d, skipped %d; want 0 and 1", added, skipped)
	}
	if err := l.Approve(lessons[0].ID, t0); err != nil {
		t.Errorf("an imported proposal cannot be approved: %v", err)
	}
}

func TestProposals_LeaveOutWhatCouldNeverBeApproved(t *testing.T) {
	token := "ghp_" + strings.Repeat("aB3dE5fG7h", 4)[:36]
	secret := episode.Key{V: episode.KeyVersion, Kind: episode.ActFailure, Act: episode.ActSig{Class: trace.ActExec, Program: "curl", Verb: token}}
	if lessons, left := proposeReport(secret, "denied", nil).Proposals(); len(lessons) != 0 || left != 1 {
		t.Errorf("a secret-shaped act: lessons %+v, left %d; want none and 1", lessons, left)
	}
	banned := episode.Key{V: episode.KeyVersion, Kind: episode.ActFailure, Act: episode.ActSig{Class: trace.ActExec, Program: "tool", Verb: "system"}}
	if lessons, left := proposeReport(banned, "denied", nil).Proposals(); len(lessons) != 0 || left != 1 {
		t.Errorf("a banned word: lessons %+v, left %d; want none and 1", lessons, left)
	}
}

func TestWriteProposals_EmptyIsALessonsFile(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteProposals(&buf, nil); err != nil {
		t.Fatal(err)
	}
	var f lessonsFile
	if err := json.Unmarshal(buf.Bytes(), &f); err != nil || f.Schema != SchemaLessons || f.Lessons == nil || len(f.Lessons) != 0 {
		t.Errorf("file %s: %+v %v", buf.String(), f, err)
	}
}
