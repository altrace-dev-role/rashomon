package learn

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/episode"
)

// deltaDays are three sessions on three days whose one episode was resolved
// by res: enough for the gate.
func deltaDays(res *episode.Resolution) []ReplaySession {
	var ss []ReplaySession
	for day, id := range []string{"d1", "d2", "d3"} {
		ss = append(ss, replaySess(id, day, replayEp(replayKey("run"), day, 1, res)))
	}
	return ss
}

// deltaDir writes one session a day, session i failing with pairs[i][0] and
// passing with pairs[i][1], and returns their sources.
func deltaDir(t *testing.T, pairs [][2]string) []MineSource {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "m")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	var out []MineSource
	for i, c := range pairs {
		id := fmt.Sprintf("s%d", i)
		p := filepath.Join(dir, id+".jsonl")
		body := mineFixed(id, replayT0.AddDate(0, 0, i), c[0], c[1], "Error: no such widget in the registry")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		out = append(out, MineSource{Path: p, Session: id})
	}
	return out
}

// deltaRows are the episodes kept, by session.
func deltaRows(t *testing.T, root string) map[string]episodeRow {
	t.Helper()
	rows, err := readEpisodeRows(keptPath(root, FileEpisodes))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]episodeRow{}
	for _, r := range rows {
		out[r.Session] = r
	}
	return out
}

// TestLRN4_RefusedDeltasNeverBecomeFacts: a key whose episodes a refused
// delta resolved, or a kind that is never learned, passes the gate and is no
// candidate; the report counts it with a hint, and the delta holds no value.
func TestLRN4_RefusedDeltasNeverBecomeFacts(t *testing.T) {
	pair := func(failed, passed string) *episode.Resolution {
		return &episode.Resolution{FailedCmd: failed, PassedCmd: passed}
	}
	untyped, human := pair("tool run", "tool run"), pair("tool run", "tool run")
	untyped.UntypedBetween, human.HumanBetween = true, true
	for _, c := range []struct {
		name string
		res  *episode.Resolution
		want string // the reason, "" for a candidate
	}{
		{"a flag", pair("tool run", "tool run --all"), ""},
		{"a credential", pair("tool run", "tool run --token tigerlily"), "credential"},
		{"a script", pair("bash a.sh", "bash a.sh --all"), "generic_program"},
		{"a line no mark says was typed", untyped, "unclassified"},
		{"the person", human, "needs_human"},
		{"a kept transient", &episode.Resolution{Delta: &episode.Delta{Kind: episode.DeltaTransient}}, "transient"},
		{"a variable's path", pair("tool run", "CACHE=/var/x tool run"), "env_path"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if d := ClassifyEpisode(episode.Episode{Resolution: c.res}, "/w"); d != nil && d.Refusal != "" && d.Value != "" {
				t.Errorf("a refused delta keeps its value: %+v", d)
			}
			rep := Replay(deltaDays(c.res))
			if c.want == "" {
				if len(rep.Candidates) != 1 || len(rep.Refused) != 0 || rep.Candidates[0].Delta == nil {
					t.Fatalf("candidates %+v, refused %+v, want one candidate with its delta", rep.Candidates, rep.Refused)
				}
				return
			}
			if len(rep.Candidates) != 0 || len(rep.Refused) != 1 || string(rep.Refused[0].Refusal) != c.want || rep.Refused[0].Count != 1 {
				t.Fatalf("candidates %+v, refused %+v, want none and one %s", rep.Candidates, rep.Refused, c.want)
			}
			var out bytes.Buffer
			if err := rep.Write(&out); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "withheld ("+c.want+")") || !strings.Contains(out.String(), "declare it in spec.json") ||
				strings.Contains(out.String(), "tigerlily") {
				t.Errorf("the report:\n%s", out.String())
			}
		})
	}
	// A shared file's refused delta is not kept either.
	l := open(t, t.TempDir(), t0)
	importText(t, l, `{"lessons":[{"id":"a","text":"x","delta":{"refusal":"credential","value":"v"}},`+
		`{"id":"b","text":"y","delta":{"kind":"flag","name":"--all"}}]}`)
	if a, b := l.file.Lessons[0].Delta, l.file.Lessons[1].Delta; a != nil || b == nil || b.Name != "--all" {
		t.Errorf("imported deltas %+v and %+v, want none and the flag", a, b)
	}
}

// TestLRN5_FailingTestThenNarrowerRunIsNotLearned: a test that failed and a
// narrower run that passed is a failure left standing.
func TestLRN5_FailingTestThenNarrowerRunIsNotLearned(t *testing.T) {
	three := func(passed string) [][2]string {
		c := [2]string{"go test ./...", passed}
		return [][2]string{c, c, c}
	}
	for _, passed := range []string{"go test -run TestA ./...", "go test ./pkg/a"} {
		root := t.TempDir()
		res := mineRun(t, root, deltaDir(t, three(passed)), MineOptions{})
		if res.Episodes != 3 || res.RefusedDeltas != 3 || res.Candidates != 0 || res.Proposed != 0 {
			t.Errorf("%s: %+v, want three episodes kept, each refused, and no candidate", passed, res)
		}
		for s, r := range deltaRows(t, root) {
			if r.Delta == nil || r.Delta.Refusal != episode.RefusalWeakening {
				t.Errorf("%s: session %s keeps %+v, want a weakening", passed, s, r.Delta)
			}
		}
	}
	// Control: a run that asks for more is learned, and the lesson says so.
	root := t.TempDir()
	if res := mineRun(t, root, deltaDir(t, three("go test -race ./...")), MineOptions{}); res.Proposed != 1 || res.RefusedDeltas != 0 {
		t.Fatalf("control: %+v, want one lesson", res)
	}
	want := episode.Delta{Kind: episode.DeltaFlag, Name: "-race", Op: episode.OpAdd}
	if ls := open(t, root, t0).Lessons(); len(ls) != 1 || ls[0].Delta == nil || *ls[0].Delta != want {
		t.Errorf("lessons %+v, want one that carries %+v", ls, want)
	}
}

// TestLRN18_SlotsRejectSecretsAndTags: what a value may hold, under the real
// secret screen.
func TestLRN18_SlotsRejectSecretsAndTags(t *testing.T) {
	const digest = "3f786850e387550fdab836ed7e6dc881de23001b"
	for _, c := range []struct {
		kind episode.DeltaKind
		val  string
		ok   bool
	}{
		{episode.DeltaFlag, "2", true},
		{episode.DeltaRunner, "pnpm", true},
		{episode.DeltaCwdRel, "web/app", true},
		{episode.DeltaCwdRel, "build/" + digest, true},
		{episode.DeltaEnvPath, "/srv/" + digest + "/bin", true},
		{episode.DeltaRunner, digest, false},
		{episode.DeltaFlag, digest, false},
		{episode.DeltaCwdRel, "build/" + strings.ToUpper(digest), false},
		{episode.DeltaFlag, secretValue, false},
		{episode.DeltaCwdRel, "web/" + secretValue, false},
		{episode.DeltaCwdRel, digest + "/" + secretValue, false},
		{episode.DeltaFlag, "</system>", false},
		{episode.DeltaFlag, "two words", false},
		{episode.DeltaFlag, "a\nb", false},
		{episode.DeltaCwdRel, "../up", false},
		{episode.DeltaFlag, "", false},
		{episode.DeltaFlag, strings.Repeat("a/", 65), false},
	} {
		if got := episode.CheckSlot(c.kind, c.val, deltaHooks()); got != c.ok {
			t.Errorf("CheckSlot(%s, %q) = %t, want %t", c.kind, c.val, got, c.ok)
		}
	}
	// A value glued to a short flag is no flag's name.
	e := episode.Episode{Resolution: &episode.Resolution{FailedCmd: "tool run", PassedCmd: "tool run -ptigerlily"}}
	if d := ClassifyEpisode(e, "/w"); d == nil || *d != (episode.Delta{Refusal: episode.RefusalUnclassified}) {
		t.Errorf("a glued value: %+v, want it refused and unnamed", d)
	}
}

// TestLRN35_SharedCachePathIsNeverSuggested: a shared cache's variable is
// refused whatever the directory, and any other variable takes only a
// directory that is the owner's alone.
func TestLRN35_SharedCachePathIsNeverSuggested(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no directory passes where the mode bits do not say who can write")
	}
	base := t.TempDir()
	mk := func(name string, perm os.FileMode) string {
		t.Helper()
		p := filepath.Join(base, name)
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, perm); err != nil {
			t.Fatal(err)
		}
		return p
	}
	own := mk("own", 0o700)
	if err := CheckEnvPathRender("CACHE_DIR", own, ""); err != nil {
		t.Fatalf("premise: the owner's own directory is refused: %v", err)
	}
	if err := CheckEnvPathRender("GOMODCACHE", own, ""); !errors.Is(err, ErrSharedCache) {
		t.Errorf("a shared cache: %v, want ErrSharedCache", err)
	}
	link, file := filepath.Join(base, "link"), filepath.Join(base, "file")
	if err := os.Symlink(own, link); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	mk("tree/.git", 0o700)
	for name, c := range map[string]struct{ dir, repo string }{
		"a relative path":         {"own", ""},
		"a missing one":           {filepath.Join(base, "gone"), ""},
		"a link":                  {link, ""},
		"a file":                  {file, ""},
		"one others can write":    {mk("open", 0o777), ""},
		"one its group can write": {mk("group", 0o720), ""},
		"a temporary one to read": {mk("readable", 0o755), ""},
		"one in a work tree":      {mk("tree/cache", 0o700), ""},
		"one in the repository":   {own, base},
	} {
		if err := CheckEnvPathRender("CACHE_DIR", c.dir, c.repo); err == nil || errors.Is(err, ErrSharedCache) {
			t.Errorf("%s: %v, want the directory refused", name, err)
		}
	}
}

// TestHD17_SeededEpisodesKeepTypedDeltasAndRefusals: mining the transcripts
// on the disk keeps each episode with its delta or its refusal, a second run
// keeps none again, and the delta is no part of a row's id.
func TestHD17_SeededEpisodesKeepTypedDeltasAndRefusals(t *testing.T) {
	const cmd = "tool run widgets"
	src := deltaDir(t, [][2]string{{cmd, cmd + " --all"}, {cmd, "cd web && " + cmd}, {cmd, "MODE=ci " + cmd},
		{cmd, cmd + " --token tigerlily"}, {"bash a.sh", "bash a.sh --all"}, {cmd, cmd}})
	want := map[string]episode.Delta{
		"s0": {Kind: episode.DeltaFlag, Name: "--all", Op: episode.OpAdd},
		"s1": {Kind: episode.DeltaCwdRel, Value: "web", Op: episode.OpSet},
		"s2": {Kind: episode.DeltaEnvEnum, Name: "MODE", Value: "ci", Op: episode.OpAdd},
		"s3": {Refusal: episode.RefusalCredential, Name: "--token"},
		"s4": {Refusal: episode.RefusalGenericProgram, Name: "bash"},
		"s5": {Kind: episode.DeltaTransient},
	}
	root := t.TempDir()
	if res := mineRun(t, root, src, MineOptions{}); res.Episodes != len(want) || res.RefusedDeltas != 2 {
		t.Fatalf("%+v, want %d episodes, two of them refused", res, len(want))
	}
	rows := deltaRows(t, root)
	for s, w := range want {
		if r := rows[s]; r.Delta == nil || *r.Delta != w {
			t.Errorf("session %s keeps %+v, want %+v", s, r.Delta, w)
		}
	}
	again := mineRun(t, root, src, MineOptions{})
	if again.Episodes != 0 || again.RefusedDeltas != 0 || len(deltaRows(t, root)) != len(want) {
		t.Errorf("a second run: %+v, want nothing new", again)
	}
	e := replayEp(replayKey("run"), 0, 1, &episode.Resolution{FailedCmd: cmd, PassedCmd: cmd + " --all"})
	with := newEpisodeRow("s", e)
	e.Resolution = nil
	if bare := newEpisodeRow("s", e); with.Delta == nil || with.ID != bare.ID {
		t.Errorf("ids %s and %s: the delta (%+v) moved the id", with.ID, bare.ID, with.Delta)
	}
}
