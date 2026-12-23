package learn

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// A failure of a tool an external server provides is no mistake of the
// agent's that a session can show (episode.Key.External). The replay counts
// such failures apart, and neither it nor the miner makes a candidate of
// them. Measured on 30 days of sessions on 2026-12-22: the two candidates
// with the most episodes of 22 were one server's failures, 65 and 26
// episodes, each at consistency 1.00.

const downLine = "The remote service did not answer this request"

// extKey is the key of an external tool's failure with fingerprint fp.
func extKey(fp string) episode.Key {
	return episode.Key{V: episode.KeyVersion, Kind: episode.ActFailure,
		Act: episode.ActSig{Class: trace.ActExternal}, FP: fp, FPV: episode.FingerprintVersion}
}

func extEp(fp, template string, day, h int) episode.Episode {
	e := replayEp(extKey(fp), day, h, nil)
	e.Template = template
	return e
}

// TestReplay_ExternalFailuresAreCountedApart: three sessions on three days,
// each with one mistake of the agent's and two failures of an external tool.
// Grouped, the failures pass the gate with twice the episodes of the
// mistake. They are counted, by the line they printed, and change no other
// number of the report.
func TestReplay_ExternalFailuresAreCountedApart(t *testing.T) {
	own := replayKey("a")
	var with, without []ReplaySession
	for day, id := range []string{"s1", "s2", "s3"} {
		s := replaySess(id, day, replayEp(own, day, 1, nil))
		without = append(without, s)
		s.External = []episode.Episode{extEp("f1", downLine, day, 2), extEp("f1", downLine, day, 3)}
		with = append(with, s)
	}
	with[2].External = append(with[2].External, extEp("f2", "upstream closed the stream", 2, 4))

	rep, plain := Replay(with), Replay(without)
	want := ExternalCount{Episodes: 7, Sessions: 3, Top: []ExternalLine{
		{Text: downLine, Episodes: 6, Sessions: 3},
		{Text: "upstream closed the stream", Episodes: 1, Sessions: 1},
	}}
	if !reflect.DeepEqual(rep.External, want) {
		t.Errorf("external = %+v, want %+v", rep.External, want)
	}
	if len(rep.Candidates) != 1 || rep.Candidates[0].Key != own {
		t.Errorf("candidates = %+v, want the agent's one", rep.Candidates)
	}
	rep.External = ExternalCount{}
	rep.episodes, plain.episodes = nil, nil
	if !reflect.DeepEqual(rep, plain) {
		t.Errorf("the failures kept apart changed the report:\n with    %+v\n without %+v", rep, plain)
	}
}

// TestReplay_AnExternalRowKeptBeforeTheRuleMakesNoCandidate: the miner makes
// its candidates of the rows in episodes.ndjson (propose), and a store mined
// before the rule holds rows of external keys. Given as episodes, they are
// counted apart as the rest are.
func TestReplay_AnExternalRowKeptBeforeTheRuleMakesNoCandidate(t *testing.T) {
	var ss []ReplaySession
	for day, id := range []string{"s1", "s2", "s3"} {
		ss = append(ss, replaySess(id, day, extEp("f1", downLine, day, 1)))
	}
	rep := Replay(ss)
	if len(rep.Candidates) != 0 || rep.Keys != 0 || len(rep.Kinds) != 0 {
		t.Errorf("candidates %+v, keys %d, kinds %+v: want none of an external key", rep.Candidates, rep.Keys, rep.Kinds)
	}
	if rep.External.Episodes != 3 || rep.External.Sessions != 3 {
		t.Errorf("external = %+v, want 3 episodes in 3 sessions", rep.External)
	}
	if rows := rep.Sample(5, 5); len(rows) != 0 {
		t.Errorf("the label sample holds %d rows; a failure kept apart is no mistake to mark", len(rows))
	}
}

// TestReplayWrite_PrintsExternalFailuresApart: the report names the count,
// then the most frequent lines, each through the screen a candidate's text
// passes, and says how many lines it left out. A report with none says
// nothing of them.
func TestReplayWrite_PrintsExternalFailuresApart(t *testing.T) {
	const secret = "ghp_" + "abcdefghijklmnopqrstuvwxyz0123456789"
	s := replaySess("s1", 0)
	for i, line := range []string{downLine, downLine, downLine, "bad value " + secret, "bad value " + secret,
		"wrong password hunter2", "wrong password hunter2", "stream closed early", "quota spent today"} {
		s.External = append(s.External, extEp(fmt.Sprint("f", i), line, 0, i))
	}
	var out bytes.Buffer
	if err := Replay([]ReplaySession{s}).Write(&out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	// The three lines with the most episodes print; both lines that held a
	// typed secret are among them, so the screen is read here, not skipped.
	for _, want := range []string{
		"1 sessions read; 0 episodes",
		"9 failures of external tools in 1 sessions are counted apart",
		`  3 in 1 sessions: "` + downLine + `"`,
		`  2 in 1 sessions: "bad value `,
		`  2 in 1 sessions: "wrong password <*>"`,
		"and 2 more lines",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	for _, typed := range []string{secret, "hunter2"} {
		if strings.Contains(got, typed) {
			t.Errorf("the report prints %q:\n%s", typed, got)
		}
	}
	out.Reset()
	if err := Replay([]ReplaySession{replaySess("s1", 0, replayEp(replayKey("a"), 0, 1, nil))}).Write(&out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "external") {
		t.Errorf("a report with no external failure names them:\n%s", out.String())
	}
}

// mineExternal is a transcript of one session in which an external server's
// tool failed and another server's tool was then called.
func mineExternal(session string, at time.Time) string {
	rec := func(typ string, off int, body string) string {
		return fmt.Sprintf(`{"type":%q,"sessionId":%q,"timestamp":%q,"cwd":"/w","message":{"content":%s}}`+"\n",
			typ, session, at.Add(time.Duration(off)*time.Second).Format(time.RFC3339), body)
	}
	call := func(id, name string) string {
		return `[{"type":"tool_use","id":"` + id + `","name":"` + name + `","input":{"q":"a"}}]`
	}
	res := func(id, out string, bad bool) string {
		return fmt.Sprintf(`[{"type":"tool_result","tool_use_id":%q,"is_error":%t,"content":%q}]`, id, bad, out)
	}
	return rec("assistant", 1, call("c1", "mcp__notes__search")) + rec("user", 2, res("c1", downLine, true)) +
		rec("assistant", 3, call("c2", "mcp__tracker__get")) + rec("user", 4, res("c2", "ticket 7: open", false))
}

// TestMine_KeepsNoExternalFailure: three sessions on three days, each with
// an external server's failure, keep no episode and propose no lesson. The
// control is mineDir's three sessions, whose command's failure does both.
func TestMine_KeepsNoExternalFailure(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "m")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	var src []MineSource
	for i := 0; i < 3; i++ {
		id := fmt.Sprintf("x%d", i)
		p := filepath.Join(dir, id+".jsonl")
		if err := os.WriteFile(p, []byte(mineExternal(id, replayT0.AddDate(0, 0, i))), 0o600); err != nil {
			t.Fatal(err)
		}
		src = append(src, MineSource{Path: p, Session: id})
	}
	res := mineRun(t, t.TempDir(), src, MineOptions{})
	if res.Read != 3 || res.Episodes != 0 || res.Candidates != 0 || res.Proposed != 0 {
		t.Errorf("run: %+v, want 3 read, and no episode, candidate or lesson", res)
	}
	if ctl := mineRun(t, t.TempDir(), mineDir(t, 3), MineOptions{}); ctl.Episodes != 3 || ctl.Proposed != 1 {
		t.Errorf("control: %+v, want 3 episodes and a lesson of the command's failure", ctl)
	}
}
