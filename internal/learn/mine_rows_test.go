package learn

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
)

// mineTwice is a transcript of one session in which failCmd failed twice with
// errLine and passCmd, the same kind of act, then passed. Its first four lines
// are an episode already, with no resolution: the act was run again and failed.
func mineTwice(session string, at time.Time, failCmd, passCmd, errLine string) string {
	rec := func(typ string, off int, body string) string {
		return fmt.Sprintf(`{"type":%q,"sessionId":%q,"timestamp":%q,"cwd":"/w","message":{"content":%s}}`+"\n",
			typ, session, at.Add(time.Duration(off)*time.Second).Format(time.RFC3339), body)
	}
	call := func(id, cmd string) string {
		in, _ := json.Marshal(map[string]string{"command": cmd})
		return `[{"type":"tool_use","id":"` + id + `","name":"Bash","input":` + string(in) + `}]`
	}
	res := func(id, out string, bad bool) string {
		return fmt.Sprintf(`[{"type":"tool_result","tool_use_id":%q,"is_error":%t,"content":%q}]`, id, bad, out)
	}
	return rec("assistant", 1, call("c1", failCmd)) + rec("user", 2, res("c1", errLine, true)) +
		rec("assistant", 3, call("c2", failCmd)) + rec("user", 4, res("c2", errLine, true)) +
		rec("assistant", 5, call("c3", passCmd)) + rec("user", 6, res("c3", "all done", false))
}

// TestMine_AnEpisodeKeptOpenTakesItsLaterResolution: an act that failed twice
// before the mark is an episode then, kept with no resolution. The run that
// reads its fix finds the same episode, under the same id, resolved: its row
// comes to hold the resolution, and the episodes kept are the ones a single run
// over the finished transcripts keeps. Break: drop a row whose id is kept
// whatever it holds (keep), and every row stays without its fix for good.
func TestMine_AnEpisodeKeptOpenTakesItsLaterResolution(t *testing.T) {
	const errLine, failCmd, passCmd = "Error: no such widget in the registry", "tool run widgets", "tool run widgets --all"
	src := mineDir(t, 3)
	whole := make([]string, len(src))
	for i := range src {
		whole[i] = mineTwice(src[i].Session, replayT0.AddDate(0, 0, i), failCmd, passCmd, errLine)
		failures := strings.Join(strings.SplitAfter(whole[i], "\n")[:4], "")
		if err := os.WriteFile(src[i].Path, []byte(failures), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	if res := mineRun(t, root, src, MineOptions{}); res.Read != 3 || res.Episodes != 3 || res.Resolved != 0 {
		t.Fatalf("premise: the failures alone: %+v", res)
	}
	rows, _ := minedState(t, root)
	if len(rows) != 3 || slices.ContainsFunc(rows, episodeRow.resolved) {
		t.Fatalf("premise: three rows kept with no resolution, got %+v", rows)
	}
	for i := range src {
		if err := os.WriteFile(src[i].Path, []byte(whole[i]), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	res := mineRun(t, root, src, MineOptions{})
	if res.Read != 3 || res.Restarted != 0 || res.Resolved != 3 || res.Episodes != 0 || res.Known != 0 {
		t.Fatalf("the fixes: %+v; want 3 rows resolved, none new and none passed over as known", res)
	}
	var said strings.Builder
	if err := res.Write(&said); err != nil || !strings.Contains(said.String(), "3 kept before were resolved since") {
		t.Errorf("the run says %q, %v", said.String(), err)
	}
	rows, _ = minedState(t, root)
	if len(rows) != 3 {
		t.Fatalf("%d rows read, want each episode once: %+v", len(rows), rows)
	}
	for _, r := range rows {
		if !slices.Equal(r.Added, []string{"--all"}) || r.Delta == nil || r.episode().Resolution == nil {
			t.Errorf("row %s of %s holds no resolution: %+v", r.ID, r.Session, r)
		}
	}
	// The file grew by a row for each, and was never rewritten.
	if n := lineCount(t, keptPath(root, FileEpisodes)); n != 6 {
		t.Errorf("episodes.ndjson holds %d lines, want the 3 kept open and the 3 resolved", n)
	}
	fresh := t.TempDir()
	if res := mineRun(t, fresh, src, MineOptions{}); res.Episodes != 3 || res.Resolved != 0 {
		t.Fatalf("premise: one run over the finished files: %+v", res)
	}
	if want, _ := minedState(t, fresh); !reflect.DeepEqual(rows, want) {
		t.Errorf("episodes differ:\nas they grew  %+v\nfrom scratch  %+v", rows, want)
	}
	// A transcript read again from its start offers rows that add nothing.
	at := replayT0.AddDate(-1, 0, 0)
	if err := os.Chtimes(src[0].Path, at, at); err != nil {
		t.Fatal(err)
	}
	if res := mineRun(t, root, src, MineOptions{}); res.Restarted != 1 || res.Known != 1 || res.Resolved != 0 || res.Episodes != 0 {
		t.Errorf("read again: %+v; want the resolved row known and written once", res)
	}
	if n := lineCount(t, keptPath(root, FileEpisodes)); n != 6 {
		t.Errorf("episodes.ndjson holds %d lines after a read that added nothing, want 6", n)
	}
}

// TestEpisodeRows_ALaterResolvedRowStandsWhereTheFirstDid: read back, a row
// written again under its id with the resolution the first lacked takes the
// first's place, in its place; a row that adds no resolution to the one kept
// replaces nothing. Break: append every row read (readEpisodeRows), and the
// episode is read twice, once of them unresolved.
func TestEpisodeRows_ALaterResolvedRowStandsWhereTheFirstDid(t *testing.T) {
	failure := func(session string) episode.Episode {
		return episode.Episode{Session: session, At: replayT0, Template: "no such widget in the registry",
			Key: episode.Key{V: episode.KeyVersion, Kind: episode.ActFailure, Act: episode.ActSig{Program: "tool", Verb: "run"}}}
	}
	kept, other := newEpisodeRow("s1", failure("s1")), newEpisodeRow("s2", failure("s2"))
	fixed := failure("s1")
	fixed.Resolution = &episode.Resolution{Added: []string{"--all"}}
	later := newEpisodeRow("s1", fixed)
	if later.ID != kept.ID || kept.resolved() || !later.resolved() {
		t.Fatalf("premise: one id, resolved only later: %+v, %+v", kept, later)
	}
	for _, c := range []struct {
		r, old episodeRow
		want   bool
	}{{later, kept, true}, {kept, later, false}, {later, later, false}, {kept, kept, false}, {later, other, false}} {
		if got := c.r.supersedes(c.old); got != c.want {
			t.Errorf("supersedes(%v over %v) = %t, want %t", c.r.resolved(), c.old.resolved(), got, c.want)
		}
	}
	root := t.TempDir()
	for _, r := range []episodeRow{kept, other, later, kept} {
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if err := AppendRow(root, project, FileEpisodes, b); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := readEpisodeRows(keptPath(root, FileEpisodes))
	if err != nil {
		t.Fatal(err)
	}
	// The resolved row is first, where the open one stood; the open row written
	// after it is a line of a file this miner never writes, and is left as read.
	if len(rows) != 3 || rows[0].ID != kept.ID || !rows[0].resolved() || rows[1].ID != other.ID || rows[2].resolved() {
		t.Errorf("rows read: %+v", rows)
	}
}
