package xray

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// TestATranscriptOfNoReadableLineIsCounted (W11-A1-M5): a file of lines that
// do not read holds no step, and its lines are counted all the same. Break:
// leave the file before its lines are counted, and the page says it read all.
func TestATranscriptOfNoReadableLineIsCounted(t *testing.T) {
	files, err := Transcripts(agentsHome(t, map[string]string{"a.jsonl": "not json\nnor this\n", "b.jsonl": fmt.Sprintf(claudeOf, "/w")}))
	if err != nil {
		t.Fatal(err)
	}
	if ss, unread := LoadSessions(files); len(ss) != 1 || unread != 2 {
		t.Errorf("%d sessions and %d unread, want 1 and the 2 lines", len(ss), unread)
	}
}

// TestAForkedSessionsMistakesAreCountedOnce (W11-A1-M6): a resumed or forked
// session's file repeats its parent's records, and a mistake in both was made
// once. The fix only one of them shows is the mistake's. Two mistakes of one
// file are two, whatever their stamps, and so are two with no stamp. Break:
// count each file's by itself, and one failure in two files is a repeated one.
func TestAForkedSessionsMistakesAreCountedOnce(t *testing.T) {
	at := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	failure := func(at time.Time, fix *episode.Resolution) episode.Episode {
		return episode.Episode{Key: episode.Key{Kind: episode.ActFailure, Act: episode.ActSig{Class: trace.ActExec, Program: "tool", Verb: "run"}},
			At: at, Template: "no such widget", Resolution: fix}
	}
	fix := &episode.Resolution{Edited: []string{"a.go"}}
	first, forked := failure(at, nil), failure(at, fix)
	m := FindMistakes([]Session{{Path: "a", Episodes: []episode.Episode{first}, External: []episode.Episode{first}},
		{Path: "b", Episodes: []episode.Episode{forked}, External: []episode.Episode{first}}})
	if m.OneOff != 1 || m.Failures != 0 || len(m.List) != 0 || m.External != 1 {
		t.Errorf("one failure in two files: %+v", m)
	}
	later := failure(at.Add(time.Hour), nil)
	m = FindMistakes([]Session{{Path: "a", Episodes: []episode.Episode{first}}, {Path: "b", Episodes: []episode.Episode{forked, later}}})
	if len(m.List) != 1 || m.List[0].Times != 2 || m.List[0].Fixed != 1 || len(m.List[0].Edited) != 1 {
		t.Errorf("the fork made it again: %+v, want 2 times and the fix the fork's file shows", m.List)
	}
	m = FindMistakes([]Session{{Path: "a", Episodes: []episode.Episode{first, first}}})
	if m.Failures != 2 {
		t.Errorf("two of one file: %+v, want 2", m)
	}
	unstamped := failure(time.Time{}, nil)
	m = FindMistakes([]Session{{Path: "a", Episodes: []episode.Episode{unstamped}}, {Path: "b", Episodes: []episode.Episode{unstamped}}})
	if m.Failures != 2 {
		t.Errorf("two with no stamp: %+v, want 2: nothing says they are one", m)
	}
}

// The edits of a forked session's file are its parent's in the same way.
func TestAForkedSessionsEditsAreCountedOnce(t *testing.T) {
	at := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	edit := func(at time.Time, to string) trace.Step {
		return trace.Step{At: at, Call: &trace.CallStep{Changes: []trace.Change{{Path: "/w/a/x.go", Old: "1", New: to}}}}
	}
	count := func(ss ...Session) Touched {
		t.Helper()
		hs := FindHotspots(graph.NewStore(), graph.RevCommit("c1"), ss)
		if len(hs) != 1 {
			t.Fatalf("premise: hotspots %+v, want one", hs)
		}
		return hs[0].A
	}
	session := func(path string, steps ...trace.Step) Session { return Session{Path: path, Root: "/w", Steps: steps} }
	if got := count(session("a", edit(at, "2")), session("b", edit(at, "2"), edit(at.Add(time.Hour), "3"))); got.Edits != 2 || got.Sessions != 2 {
		t.Errorf("an edit in two files and one more: %+v, want 2 edits", got)
	}
	if got := count(session("a", edit(at, "2")), session("b", edit(at, "2"))); got.Edits != 1 || got.Sessions != 1 {
		t.Errorf("an edit in two files: %+v, want 1 edit of 1 session", got)
	}
	if got := count(session("a", edit(at, "2"), edit(at, "2"))); got.Edits != 2 {
		t.Errorf("two edits of one file: %+v, want 2", got)
	}
	if got := count(session("a", edit(time.Time{}, "2")), session("b", edit(time.Time{}, "2"))); got.Edits != 2 {
		t.Errorf("two edits with no stamp: %+v, want 2", got)
	}
}

// TestTheStripShowsBothColoursWhereBothHappened (W11-A1-L3): the headline is
// never 0% where a rule was dropped nor 100% where one was kept, and the strip
// under it says the same. Break: draw the rounded share as it is.
func TestTheStripShowsBothColoursWhereBothHappened(t *testing.T) {
	for _, c := range []struct{ dropped, checks, red int }{{1, 201, 1}, {200, 201, 59}, {0, 201, 0}, {201, 201, 60}, {1, 2, 30}} {
		svg := Card{Sessions: 1, Score: 1, Checks: c.checks, Dropped: c.dropped}.SVG()
		if got := strings.Count(svg, `fill="#eb6263"`); got != c.red {
			t.Errorf("%d dropped of %d: %d red cells, want %d", c.dropped, c.checks, got, c.red)
		}
	}
}
