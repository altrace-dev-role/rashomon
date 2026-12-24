package learn

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

var replayT0 = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func replayKey(verb string) episode.Key {
	return episode.Key{V: episode.KeyVersion, Kind: episode.ActFailure,
		Act: episode.ActSig{Class: trace.ActExec, Program: "tool", Verb: verb}}
}

// replayEp is an episode of key k at day d, hour h.
func replayEp(k episode.Key, day, h int, res *episode.Resolution) episode.Episode {
	return episode.Episode{Key: k, At: replayT0.AddDate(0, 0, day).Add(time.Duration(h) * time.Hour),
		Template: "no such widget", Resolution: res}
}

// replaySess is a session starting at day d holding one episode per key.
func replaySess(id string, day int, eps ...episode.Episode) ReplaySession {
	return ReplaySession{ID: id, Start: replayT0.AddDate(0, 0, day), Episodes: eps}
}

func TestReplay_BucketsKeysBySessionsSeenIn(t *testing.T) {
	a, b, c := replayKey("a"), replayKey("b"), replayKey("c")
	rep := Replay([]ReplaySession{
		replaySess("s1", 0, replayEp(a, 0, 1, nil), replayEp(a, 0, 2, nil), replayEp(b, 0, 3, nil)),
		replaySess("s2", 1, replayEp(a, 1, 1, nil), replayEp(b, 1, 1, nil)),
		replaySess("s3", 2, replayEp(a, 2, 1, nil)),
		replaySess("s4", 3, replayEp(c, 3, 1, nil)),
		replaySess("s5", 4),
	})
	if rep.Sessions != 5 || rep.Keys != 3 || rep.Seen != [3]int{1, 1, 1} {
		t.Fatalf("sessions %d keys %d seen %v", rep.Sessions, rep.Keys, rep.Seen)
	}
	if want := []KindCount{{episode.ActFailure, 7}}; !reflect.DeepEqual(rep.Kinds, want) {
		t.Errorf("kinds = %v, want %v", rep.Kinds, want)
	}
}

func TestReplay_BaseRateIsRecurrenceInALaterSession(t *testing.T) {
	a, b, c := replayKey("a"), replayKey("b"), replayKey("c")
	// a: s1 s2 s3 (s1 and s2 recur, s3 has no later occurrence); b: s1 only;
	// c: s4, the last session, whose pair has no later session to recur in.
	rep := Replay([]ReplaySession{
		replaySess("s3", 2, replayEp(a, 2, 1, nil)),
		replaySess("s1", 0, replayEp(a, 0, 1, nil), replayEp(b, 0, 1, nil)),
		replaySess("s4", 3, replayEp(c, 3, 1, nil)),
		replaySess("s2", 1, replayEp(a, 1, 1, nil)),
	})
	if rep.Occurred != 4 || rep.Recurred != 2 {
		t.Fatalf("occurred %d recurred %d, want 4 and 2", rep.Occurred, rep.Recurred)
	}
	if rate, ok := rep.RecurrenceRate(); !ok || rate != 0.5 {
		t.Errorf("rate %v %v", rate, ok)
	}
	if _, ok := Replay([]ReplaySession{replaySess("s1", 0, replayEp(a, 0, 1, nil))}).RecurrenceRate(); ok {
		t.Error("one session has no later session, yet a rate was given")
	}
}

func TestReplay_GateBoundary(t *testing.T) {
	k := replayKey("a")
	three := func(days [3]int, sessions [3]string) []ReplaySession {
		var out []ReplaySession
		for i := range days {
			out = append(out, replaySess(sessions[i], days[i], replayEp(k, days[i], 1, nil)))
		}
		return out
	}
	if got := Replay(three([3]int{0, 0, 1}, [3]string{"s1", "s2", "s3"})).Candidates; len(got) != 1 {
		t.Fatalf("3 episodes, 3 sessions, 2 days: %d candidates, want 1", len(got))
	}
	if got := Replay(three([3]int{0, 0, 0}, [3]string{"s1", "s2", "s3"})).Candidates; len(got) != 0 {
		t.Errorf("one day only: %d candidates", len(got))
	}
	two := Replay([]ReplaySession{
		replaySess("s1", 0, replayEp(k, 0, 1, nil), replayEp(k, 0, 2, nil)),
		replaySess("s2", 1, replayEp(k, 1, 1, nil)),
	})
	if len(two.Candidates) != 0 {
		t.Errorf("3 episodes in 2 sessions: %d candidates", len(two.Candidates))
	}
}

func TestReplay_ConsistencyIsAgreementOnTheResolution(t *testing.T) {
	k := replayKey("a")
	fix := &episode.Resolution{Added: []string{"--force"}}
	other := &episode.Resolution{Added: []string{"--quiet"}}
	build := func(rs ...*episode.Resolution) ReplayReport {
		var ss []ReplaySession
		for i, r := range rs {
			ss = append(ss, replaySess("s"+string(rune('a'+i)), i, replayEp(k, i, 1, r)))
		}
		return Replay(ss)
	}
	// Three of four agree: 0.75 passes; two of four do not.
	if rep := build(fix, fix, fix, other); len(rep.Candidates) != 1 || rep.Candidates[0].Evidence.Consistency != 0.75 {
		t.Errorf("3 of 4 agree: %+v", rep.Candidates)
	}
	if rep := build(fix, fix, other, other); len(rep.Candidates) != 0 {
		t.Errorf("2 of 4 agree: %+v", rep.Candidates)
	}
	rep := build(fix, fix, fix)
	if got := rep.Candidates[0].Text; !strings.Contains(got, `added "--force"`) || strings.Contains(got, "you") {
		t.Errorf("text = %q", got)
	}
}

// TestReplay_ResolutionsThatInvertEachOtherMakeNoCandidate: a word one
// episode's fix added and another's removed is a contradiction, and one is
// enough to hold the key back where the consistency alone would pass it.
// Break: leave Contradictions out of the Evidence.
func TestReplay_ResolutionsThatInvertEachOtherMakeNoCandidate(t *testing.T) {
	res := func(added, removed string) *episode.Resolution {
		return &episode.Resolution{Added: strings.Fields(added), Removed: strings.Fields(removed)}
	}
	for _, c := range []struct {
		name       string
		fix, other *episode.Resolution
		want       int
	}{
		{"a swap and its reverse", res("--fast", "--slow"), res("--slow", "--fast"), 1},
		{"the other removes what the fix added", res("--fast", ""), res("", "--fast"), 1},
		{"the other adds what the fix removed", res("", "--fast"), res("--fast", ""), 1},
		{"one word of several", res("--all --fast", ""), res("--quiet", "--dry --fast"), 1},
		{"other words", res("--fast", "--slow"), res("--quiet", "--loud"), 0},
		{"both add the word", res("--fast", ""), res("--fast --all", ""), 0},
		{"both remove the word", res("", "--slow"), res("--all", "--slow"), 0},
		{"nothing resolved the other", res("--fast", "--slow"), nil, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			first := map[string]*episode.Resolution{resolutionSig(c.fix): c.fix, resolutionSig(c.other): c.other}
			if got := contradictions(first); got != c.want {
				t.Errorf("%d contradictions, want %d", got, c.want)
			}
			// Three of four agree, so the consistency passes either way.
			k := replayKey("a")
			var ss []ReplaySession
			for i, r := range []*episode.Resolution{c.fix, c.fix, c.fix, c.other} {
				ss = append(ss, replaySess("s"+string(rune('a'+i)), i, replayEp(k, i, 1, r)))
			}
			got := Replay(ss).Candidates
			if len(got) != 1-c.want {
				t.Fatalf("%d candidates, want %d: %+v", len(got), 1-c.want, got)
			}
			if c.want == 0 && (got[0].Evidence.Contradictions != 0 || got[0].Evidence.Consistency != 0.75) {
				t.Errorf("evidence = %+v", got[0].Evidence)
			}
		})
	}
	// Each pair counts once: a with b and a with c, and not b with c.
	three := map[string]*episode.Resolution{"a": res("--fast", ""), "b": res("", "--fast"), "c": res("--all", "--fast"), "": nil}
	if got := contradictions(three); got != 2 {
		t.Errorf("%d contradictions among three resolutions, want 2", got)
	}
}

func TestReplay_DeterministicInAnyOrder(t *testing.T) {
	k := replayKey("a")
	ss := []ReplaySession{
		replaySess("s1", 0, replayEp(k, 0, 1, nil)),
		replaySess("s2", 1, replayEp(k, 1, 1, nil)),
		replaySess("s3", 2, replayEp(k, 2, 1, nil)),
	}
	rev := []ReplaySession{ss[2], ss[0], ss[1]}
	a, b := Replay(ss), Replay(rev)
	if !reflect.DeepEqual(a.Sample(2, 1), b.Sample(2, 1)) {
		t.Error("the sample depends on the order of sessions")
	}
}

func TestReplaySample_CapsAndHoldsNoIdentity(t *testing.T) {
	var ss []ReplaySession
	for i := 0; i < 6; i++ {
		ss = append(ss, replaySess("session-"+string(rune('a'+i)), i, replayEp(replayKey("a"), i, 1, nil)))
	}
	rep := Replay(ss)
	rows := rep.Sample(4, 5)
	var eps, cands int
	for _, r := range rows {
		if r.Mark != "" || strings.Contains(r.Text, "session-") {
			t.Errorf("row %+v is marked or names a session", r)
		}
		if r.Type == LabelEpisode {
			eps++
		} else {
			cands++
		}
	}
	if eps != 4 || cands != 1 {
		t.Errorf("%d episode rows and %d candidate rows, want 4 and 1", eps, cands)
	}
	if !reflect.DeepEqual(rows, rep.Sample(4, 5)) {
		t.Error("two samples of one report differ")
	}
}

func TestReplaySample_ScreensSecrets(t *testing.T) {
	k := replayKey("a")
	const secret = "ghp_" + "abcdefghijklmnopqrstuvwxyz0123456789"
	e := replayEp(k, 0, 1, nil)
	e.Template = "bad value " + secret
	rows := Replay([]ReplaySession{replaySess("s1", 0, e)}).Sample(5, 5)
	if len(rows) != 1 || strings.Contains(rows[0].Text, secret) {
		t.Errorf("rows = %+v", rows)
	}
}

// TestReplayWrite_ScreensSecrets: the printed report screens a candidate's
// text as Sample does. The secret sits in both places a candidate's text is
// made of: the words the passing run added, where maskWord masks it before
// the screen, and the template, behind a word that names no secret, where
// only the screen can find it.
func TestReplayWrite_ScreensSecrets(t *testing.T) {
	k := replayKey("a")
	const secret = "ghp_" + "abcdefghijklmnopqrstuvwxyz0123456789"
	res := &episode.Resolution{Added: []string{"--token", secret}}
	var ss []ReplaySession
	for day, id := range []string{"s1", "s2", "s3"} {
		e := replayEp(k, day, 1, res)
		e.Template = "bad value " + secret
		ss = append(ss, replaySess(id, day, e))
	}
	rep := Replay(ss)
	if len(rep.Candidates) != 1 || strings.Count(rep.Candidates[0].Text, secret) != 1 {
		t.Fatalf("candidates = %+v, want one whose text holds the secret once, in the template", rep.Candidates)
	}
	var out bytes.Buffer
	if err := rep.Write(&out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), secret) {
		t.Errorf("the report prints the secret:\n%s", out.String())
	}
	for _, want := range []string{"1 candidates pass the gate", "  1. <*> <*> in the whole repository failed with", `the run that passed added "--token <*>"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in\n%s", want, out.String())
		}
	}
}

func TestReplayLabels_RoundTripThroughScore(t *testing.T) {
	rows := []LabelRow{{LabelEpisode, "x", "yes"}, {LabelEpisode, "y", "no"}, {LabelEpisode, "z", "YES"},
		{LabelCandidate, "w", "no"}, {LabelCandidate, "v", ""}}
	var buf bytes.Buffer
	if err := WriteLabels(&buf, rows); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(buf.String(), "#") {
		t.Error("no header")
	}
	s, err := ReadScore(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if s.Episodes != (Precision{2, 1}) || s.Candidates != (Precision{0, 1}) || s.Unmarked != 1 || s.Malformed != 0 {
		t.Errorf("score = %+v", s)
	}
}

func TestReadScore_CountsMalformedLines(t *testing.T) {
	in := "# note\n\n" +
		`{"type":"episode","text":"a","mark":"yes"}` + "\n" +
		"not json\n" +
		`{"type":"episode","text":"b","mark":"maybe"}` + "\n" +
		`{"type":"lesson","text":"c","mark":"yes"}` + "\n" +
		`{"type":"candidate","text":"d","mark":"no"}` + "\n"
	s, err := ReadScore(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if s.Episodes != (Precision{1, 0}) || s.Candidates != (Precision{0, 1}) || s.Malformed != 3 || s.FirstMalformed != 4 {
		t.Errorf("score = %+v", s)
	}
	var out bytes.Buffer
	if err := s.Write(&out); err != nil || !strings.Contains(out.String(), "first is line 4") ||
		!strings.Contains(out.String(), "precision 1.000") {
		t.Errorf("%v\n%s", err, out.String())
	}
}

func TestReplayWrite_NamesEverySection(t *testing.T) {
	k := replayKey("a")
	rep := Replay([]ReplaySession{
		replaySess("s1", 0, replayEp(k, 0, 1, nil)),
		replaySess("s2", 1, replayEp(k, 1, 1, nil)),
		replaySess("s3", 2, replayEp(k, 2, 1, nil)),
	})
	var out bytes.Buffer
	if err := rep.Write(&out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"3 sessions read; 3 episodes", "act_failure", "1 keys: 0 seen in 1 session, 0 in 2 sessions, 1 in 3 or more",
		"1 candidates pass the gate", "<*> <*> in the whole repository failed with", "base rate: 2 of 2"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in\n%s", want, out.String())
		}
	}
}
