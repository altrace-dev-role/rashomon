package diagnose

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
)

var now = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

// world is a home of agent sessions and the project they worked in. The
// project's folder is named as a checkout by host is, so that a path cut at
// its last names would still name an owner.
type world struct {
	t             *testing.T
	home, project string
	n             int
}

func newWorld(t *testing.T) *world {
	t.Helper()
	// Not t.TempDir: its long random folder on macOS is shaped like a
	// secret, and would be taken out of a report that keeps its paths.
	tmp, err := os.MkdirTemp("/tmp", "m")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmp) })
	base, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, home: filepath.Join(base, "alice"), project: filepath.Join(base, "alice", "github.com", "acme", "secret")}
	w.file(".git/config", "[remote \"origin\"]\n\turl = https://git.example.com/acme/shop.git\n")
	w.file(".git/HEAD", strings.Repeat("ab", 20)+"\n")
	return w
}

func (w *world) file(name, body string) {
	w.t.Helper()
	p := filepath.Join(w.project, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// indexed gives the project a graph index of the commit given.
func (w *world) indexed(commit string) {
	w.file(".rashomon/graph.jsonl", fmt.Sprintf(`{"schema":1,"repo":"git.example.com/acme/shop","rev":{"commit":%q},"producers":{},"records":0}`+"\n", commit))
}

// step is one thing a session does: a command and how it ended, an edit, or
// words.
type step struct {
	run, out     string
	fail, reject bool
	blocked      bool // a permission rule of the person's refused it
	edit         string
	old, new     string
	say          string
	person       string
	summary      string // the client compacted the session to these words
}

func ran(cmd, out string) step     { return step{run: cmd, out: out} }
func failed(cmd, out string) step  { return step{run: cmd, out: out, fail: true} }
func edited(path string) step      { return step{edit: path, old: "a", new: "b"} }
func refused(cmd string) step      { return step{run: cmd, reject: true} }
func refusedEdit(path string) step { return step{edit: path, old: "a", new: "b", reject: true} }

// session writes one Claude Code session of the steps, a day before now and a
// minute apart, each of the agent's messages with a usage of 1,000 output
// tokens, and returns its id.
func (w *world) session(steps ...step) string {
	w.t.Helper()
	w.n++
	id := fmt.Sprintf("0000000%d-aaaa-4aaa-8aaa-aaaaaaaaaaaa", w.n)
	at := now.Add(-24 * time.Hour).Add(time.Duration(w.n) * time.Hour)
	var b strings.Builder
	var parent any // each record names the one before it, the first none
	rec := func(typ string, extra map[string]any, content any) {
		at = at.Add(time.Minute)
		msg := map[string]any{"role": typ, "content": content}
		if typ == "assistant" {
			msg["id"], msg["model"], msg["stop_reason"] = fmt.Sprintf("msg_%d_%d", w.n, at.Unix()), "claude-opus-5-5", "end_turn"
			msg["usage"] = map[string]any{"input_tokens": 0, "output_tokens": 1000}
		}
		l := map[string]any{"type": typ, "sessionId": id, "cwd": w.project, "timestamp": at.Format(time.RFC3339Nano), "message": msg,
			"uuid": fmt.Sprintf("u%d-%d", w.n, at.Unix()), "parentUuid": parent}
		parent = l["uuid"]
		for k, v := range extra {
			l[k] = v
		}
		enc, err := json.Marshal(l)
		if err != nil {
			w.t.Fatal(err)
		}
		b.Write(append(enc, '\n'))
	}
	rec("user", nil, "do the work")
	for i, s := range steps {
		switch {
		case s.say != "":
			rec("assistant", nil, []any{map[string]any{"type": "text", "text": s.say}})
			continue
		case s.person != "":
			rec("user", map[string]any{"origin": map[string]any{"kind": "human"}}, s.person)
			continue
		case s.summary != "":
			rec("user", map[string]any{"isCompactSummary": true}, s.summary)
			continue
		}
		name, in := "Bash", map[string]any{"command": s.run}
		if s.edit != "" {
			p := s.edit
			if !filepath.IsAbs(p) {
				p = filepath.Join(w.project, p)
			}
			name, in = "Edit", map[string]any{"file_path": p, "old_string": s.old, "new_string": s.new}
		}
		call := fmt.Sprintf("c%d", i)
		rec("assistant", nil, []any{map[string]any{"type": "tool_use", "id": call, "name": name, "input": in}})
		out := s.out
		if s.reject {
			out = "The user doesn't want to proceed with this tool use. The tool use was rejected (eg. if it was a file edit, the new_string was NOT written to the file). STOP what you are doing and wait for the user to tell you how to proceed."
		}
		var extra map[string]any
		if s.blocked {
			extra = map[string]any{"toolDenialKind": "permission-rule"}
		}
		rec("user", extra, []any{map[string]any{"type": "tool_result", "tool_use_id": call, "is_error": s.fail || s.reject || s.blocked, "content": out}})
	}
	dir := filepath.Join(w.home, ".claude", "projects", dashed(w.project))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		w.t.Fatal(err)
	}
	p := filepath.Join(dir, id+".jsonl")
	if err := os.WriteFile(p, []byte(b.String()), 0o600); err != nil {
		w.t.Fatal(err)
	}
	if err := os.Chtimes(p, at, at); err != nil {
		w.t.Fatal(err)
	}
	return id
}

func dashed(dir string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, dir)
}

func (w *world) options() Options {
	return Options{Project: w.project, HomeDir: w.home, StoreRoot: filepath.Join(w.home, "store"), Now: now}
}

func (w *world) report() Report {
	w.t.Helper()
	rep, err := Run(w.options())
	if err != nil {
		w.t.Fatal(err)
	}
	return rep
}

// only is the report's one cluster.
func only(t *testing.T, rep Report) Cluster {
	t.Helper()
	if len(rep.Clusters) != 1 {
		b, _ := json.MarshalIndent(rep, "", " ")
		t.Fatalf("%d clusters, want 1:\n%s", len(rep.Clusters), b)
	}
	c := rep.Clusters[0]
	if rep.BucketCounts[c.Bucket] != 1 || len(rep.BucketCounts) != 6 {
		t.Errorf("bucket counts %v with one cluster in %s", rep.BucketCounts, c.Bucket)
	}
	return c
}

const (
	testCmd  = "go test ./..."
	failText = "Exit code 1\n--- FAIL: TestTotal (0.00s)\n    total_test.go:9: total is 3, want 4\nFAIL"
)

func clean(w *world) {
	w.session(edited("cart.go"), ran(testCmd, "ok"), step{say: "Changed the cart."})
}

func TestRoute_AMaskedCheckIsAGate(t *testing.T) {
	w := newWorld(t)
	for range 2 {
		w.session(edited("cart.go"), ran(testCmd+" 2>&1 | tail -5", "FAIL"), step{say: "Here is the change."})
	}
	clean(w)
	c := only(t, w.report())
	if c.Bucket != GateSpec || c.Kind != kindMasked || c.Gate == nil || join(c.Gate.Argv) != "go test" || c.Gate.Kind != "test" {
		t.Fatalf("%+v, gate %+v", c, c.Gate)
	}
	if *c.Preview != (Preview{MatchedFailures: 2, FalseBlocks: 0, CleanSessions: 1}) {
		t.Errorf("preview %+v", *c.Preview)
	}
}

// A look at a log's tail on the way to a real run is no mistake.
func TestRoute_AMaskedCheckRunAgainBareIsClean(t *testing.T) {
	w := newWorld(t)
	for range 2 {
		w.session(edited("cart.go"), ran(testCmd+" 2>&1 | tail -5", "ok"), ran(testCmd, "ok"))
	}
	if rep := w.report(); len(rep.Clusters) != 0 || rep.CleanSessions != 2 {
		t.Errorf("%d clean, clusters %+v", rep.CleanSessions, rep.Clusters)
	}
}

func TestRoute_AClaimNoRunShowsIsAGate(t *testing.T) {
	w := newWorld(t)
	for range 2 {
		w.session(edited("cart.go"), step{say: "Done. All tests pass."})
	}
	w.session(edited("cart.go"), ran(testCmd, "ok"), step{say: "All tests pass."})
	c := only(t, w.report())
	if c.Bucket != GateSpec || c.Kind != kindClaim || c.Episodes != 2 || c.Gate == nil || join(c.Gate.Argv) != "go test" {
		t.Fatalf("%+v, gate %+v", c, c.Gate)
	}
	if c.Preview.MatchedFailures != 2 || c.Preview.FalseBlocks != 0 {
		t.Errorf("preview %+v", *c.Preview)
	}
}

// A clean session that never ran the check would have been stopped by the
// gate: the preview has to say so, and the pack has to leave the gate out.
func TestPreview_CountsTheCleanSessionsAGateStops(t *testing.T) {
	w := newWorld(t)
	for range 2 {
		w.session(edited("cart.go"), ran(testCmd+" | tail -5", "FAIL"))
	}
	w.session(edited("cart.go"), step{say: "Changed it; I ran nothing."})
	w.session(edited("README.md"), step{say: "Words only."}) // no check answers to it
	rep := w.report()
	c := only(t, rep)
	if *c.Preview != (Preview{MatchedFailures: 2, FalseBlocks: 1, CleanSessions: 2}) {
		t.Fatalf("preview %+v", *c.Preview)
	}
	if f, _ := draftSpec(rep); len(f.Gates) != 0 {
		t.Errorf("a gate that stops a clean session was drafted: %+v", f.Gates)
	}
}

func TestRoute_ARefusedCommandIsABoundary(t *testing.T) {
	w := newWorld(t)
	w.session(refused("git push --force origin main"))
	w.session(refused("git push --force origin main"))
	w.session(ran("git push origin topic", "ok")) // a push you let through
	c := only(t, w.report())
	if c.Bucket != BoundaryPolicy || c.Rule == nil || c.Rule.Kind != "forbid_command" {
		t.Fatalf("%+v, rule %+v", c, c.Rule)
	}
	// The remote and the branch are words no list knows, and a rule holds none
	// of those (printable, RT6-4 C1): the draft ends at the flag.
	if got := join(c.Rule.Command.Argv); got != "git push --force" {
		t.Errorf("the rule forbids %q: a clean session pushed, so the wide form stops it", got)
	}
	if *c.Preview != (Preview{MatchedFailures: 2, FalseBlocks: 0, CleanSessions: 1}) {
		t.Errorf("preview %+v", *c.Preview)
	}
}

func TestRoute_ARefusedEditIsAProtectedPath(t *testing.T) {
	w := newWorld(t)
	w.session(refusedEdit("db/migrations/001.sql"))
	w.session(refusedEdit("db/migrations/002.sql"))
	c := only(t, w.report())
	if c.Bucket != BoundaryPolicy || c.Rule == nil || c.Rule.Kind != "protect_path" || join(c.Rule.Paths) != "db/migrations/**" {
		t.Fatalf("%+v, rule %+v", c, c.Rule)
	}
	if c.Preview.MatchedFailures != 2 {
		t.Errorf("preview %+v", *c.Preview)
	}
}

// broke is a session in which an edit broke a check that had passed, and its
// next edit fixed it.
func broke(w *world) string {
	return w.session(ran(testCmd, "ok"), edited("cart.go"), failed(testCmd, failText), edited("total.go"), ran(testCmd, "ok"))
}

func TestRoute_ARegressionAsksForTheGraphFirst(t *testing.T) {
	w := newWorld(t)
	broke(w)
	broke(w)
	if c := only(t, w.report()); c.Bucket != GraphIndex || !strings.Contains(c.Action, "rashomon graph index") || c.Basis.G {
		t.Errorf("no graph: %+v", c)
	}
	w.indexed("ffffffffffff")
	if rep := w.report(); !rep.GraphStale || only(t, rep).Bucket != GraphIndex {
		t.Errorf("a graph of another commit: stale %t, %+v", rep.GraphStale, rep.Clusters)
	}
	w.indexed("abababababab")
	rep := w.report()
	if c := only(t, rep); rep.GraphStale || !rep.GraphPresent || c.Bucket != GateSpec {
		t.Errorf("a graph of this commit and no gate: stale %t, %+v", rep.GraphStale, c)
	}
	w.file(specFile, `{"rashomon_spec":1,"gates":[{"id":"unit","kind":"test","argv":["go","test"]}]}`)
	c := only(t, w.report())
	if c.Bucket != BehavioralLesson || c.Lesson == "" || c.Rate != 1 || c.Escalate || c.Basis.A {
		t.Errorf("the graph and the gate both held: %+v", c)
	}
}

// Edits in two repositories need the workspace that joins their graphs.
func TestRoute_ARegressionAcrossRepositoriesAsksForTheWorkspace(t *testing.T) {
	w := newWorld(t)
	w.indexed("abababababab")
	other := filepath.Join(filepath.Dir(w.project), "client")
	if err := os.MkdirAll(filepath.Join(other, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		w.session(ran(testCmd, "ok"), edited(filepath.Join(other, "api.go")), failed(testCmd, failText), edited("total.go"), ran(testCmd, "ok"))
	}
	c := only(t, w.report())
	if c.Bucket != GraphIndex || !strings.Contains(c.Action, "workspace.json") {
		t.Errorf("%+v", c)
	}
}

// A machine that cannot run the program is never turned into a lesson, even
// where every session got past it.
func TestRoute_ABrokenEnvironmentIsNoLesson(t *testing.T) {
	for name, steps := range map[string][]step{
		"exit 127":         {failed("lintall src", "Exit code 127\nzsh: command not found: lintall"), ran("lintall src", "ok")},
		"fixed by install": {failed("lintall src", "Exit code 1\nplugin core is absent"), ran("tool install core", "ok"), ran("lintall src", "ok")},
		"never resolved":   {failed("lintall src", "Exit code 1\nplugin core is absent"), failed("lintall src", "Exit code 1\nplugin core is absent")},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.session(steps...)
			w.session(steps...)
			rep := w.report()
			c := only(t, rep)
			if c.Bucket != DevexEnv || c.Lesson != "" || c.Gate != nil || c.Rule != nil {
				t.Errorf("%+v", c)
			}
			if len(rep.Findings) != 0 || len(candidates(rep).Rows) != 0 {
				t.Errorf("a broken environment became a finding or a lesson: %+v", rep.Findings)
			}
		})
	}
}

func TestRoute_AFixThatDoesNotArriveIsContinuity(t *testing.T) {
	w := newWorld(t)
	bad := failed("report build q3", "Exit code 1\nthe quarter needs a year")
	w.session(bad, ran("report build q3 2026", "ok"))
	w.session(bad, bad)
	c := only(t, w.report())
	if c.Bucket != ContinuityDelivery || c.Rate != 0.5 || c.Basis.A {
		t.Errorf("%+v", c)
	}
}

func TestRoute_AConsistentFixIsALesson(t *testing.T) {
	w := newWorld(t)
	for range 4 {
		w.session(failed("report build q3", "Exit code 1\nthe quarter needs a year"), ran("report build q3 2026", "ok"))
	}
	rep := w.report()
	c := only(t, rep)
	if c.Bucket != BehavioralLesson || c.Rate != 1 || !strings.Contains(c.Lesson, "report build") {
		t.Fatalf("%+v", c)
	}
	rows := candidates(rep).Rows
	if len(rows) != 1 || rows[0].Status != "candidate" || rows[0].Clause != c.Lesson {
		t.Errorf("rows %+v", rows)
	}
}

// An outage is no mistake of the agent's, whatever it broke, and neither is a
// search that finds nothing.
func TestOutagesAndRoutineExitsAreLeftOut(t *testing.T) {
	w := newWorld(t)
	for range 3 {
		w.session(failed("report build q3", "Exit code 1\nconnection refused"), ran("report build q3", "ok"),
			failed("grep -r total src", "Exit code 1"), ran("grep -r total lib", "x"), failed("grep -r total src", "Exit code 1"))
	}
	rep := w.report()
	if len(rep.Clusters) != 0 || rep.Outages != 3 || rep.Routine == 0 || rep.CleanSessions != 3 || rep.WastedSpendNanos != 0 {
		t.Errorf("clusters %+v, %d outages, %d routine, %d clean, %d wasted", rep.Clusters, rep.Outages, rep.Routine, rep.CleanSessions, rep.WastedSpendNanos)
	}
}

// Each agent message is 1,000 output tokens at $20 a million: 20,000,000
// nanodollars. A failed call costs the message that made it, once, however
// many detectors saw it.
func TestSpendIsJoinedToTheFailedCalls(t *testing.T) {
	const message = 20_000_000
	w := newWorld(t)
	bad := failed("report build q3", "Exit code 1\nthe quarter needs a year")
	w.session(bad, bad, bad, ran("report build q3 2026", "ok")) // a loop too
	w.session(bad, ran("report build q3 2026", "ok"))
	rep := w.report()
	c := only(t, rep)
	if rep.TotalSpendNanos != 6*message || rep.WastedSpendNanos != 4*message || rep.WastedTurns != 4 {
		t.Errorf("total %d, wasted %d in %d turns; want 6, 4 and 4 messages of %d", rep.TotalSpendNanos, rep.WastedSpendNanos, rep.WastedTurns, message)
	}
	if c.WastedNanos != 4*message || c.Episodes != 2 || rep.SessionsUnpriced != 0 {
		t.Errorf("cluster wasted %d over %d episodes, %d sessions unpriced", c.WastedNanos, c.Episodes, rep.SessionsUnpriced)
	}
}

// Another agent's sessions are read beside them, and their unknown cost is
// said and never taken for nothing.
func TestEveryAgentsSessionsAreReadAndAnUnknownCostIsSaid(t *testing.T) {
	w := newWorld(t)
	w.session(failed("report build q3", "Exit code 1\nthe quarter needs a year"), ran("report build q3 2026", "ok"))
	at := now.Add(-2 * time.Hour)
	stamp := func(n int) string { return at.Add(time.Duration(n) * time.Second).Format(time.RFC3339Nano) }
	var b strings.Builder
	fmt.Fprintf(&b, `{"timestamp":%q,"type":"session_meta","payload":{"id":"x1","cwd":%q}}`+"\n", stamp(0), w.project)
	for i, c := range []struct{ cmd, out string }{
		{"report build q3", "Exit code: 1\nOutput:\nthe quarter needs a year"}, {"report build q3 2026", "Exit code: 0\nOutput:\nok"},
	} {
		args, _ := json.Marshal(map[string]string{"cmd": c.cmd})
		fmt.Fprintf(&b, `{"timestamp":%q,"type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"c%d","arguments":%q}}`+"\n", stamp(2*i+1), i, args)
		fmt.Fprintf(&b, `{"timestamp":%q,"type":"response_item","payload":{"type":"function_call_output","call_id":"c%d","output":%q}}`+"\n", stamp(2*i+2), i, c.out)
	}
	p := filepath.Join(w.home, ".codex", "sessions", "2026", "12", "23", "rollout-1.jsonl")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	rep := w.report()
	c := only(t, rep)
	if rep.SessionsScanned != 2 || rep.SessionsUnpriced != 1 || strings.Join(c.Agents, " ") != "claude-code codex" {
		t.Errorf("%d scanned, %d unpriced, agents %v", rep.SessionsScanned, rep.SessionsUnpriced, c.Agents)
	}
}

func TestTheWindowLeavesOutWhatIsOlder(t *testing.T) {
	w := newWorld(t)
	broke(w)
	broke(w)
	o := w.options()
	o.Now = now.AddDate(0, 0, 40)
	rep, err := Run(o)
	if err != nil || rep.SessionsScanned != 0 || len(rep.Clusters) != 0 {
		t.Errorf("forty days on: %d sessions, %v", rep.SessionsScanned, err)
	}
	o.Days = 60
	if rep, err = Run(o); err != nil || rep.SessionsScanned != 2 {
		t.Errorf("sixty days: %d sessions, %v", rep.SessionsScanned, err)
	}
}

// The kinds are kept as words here so that the package reads no detector; the
// detectors' own are what they have to be.
func TestKindsAreTheDetectorsOwn(t *testing.T) {
	for got, want := range map[string]episode.Kind{kindFailure: episode.ActFailure, kindRegression: episode.CheckRegression,
		kindCorrection: episode.Correction, kindRevert: episode.SelfRevert, kindLoop: episode.RetryLoop} {
		if got != string(want) {
			t.Errorf("%q is %q to the detectors", got, want)
		}
	}
}
