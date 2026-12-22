package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// aliasSession is the session aliasStore records.
const aliasSession = "sess-alias-1"

// aliasStore records, through the pre and post hooks as liveSession does,
// one green `pytest -q` in a git project, in a store whose record scope is v5
// so the declaration names its project. It writes the project's index with
// one entry, required (two sessions, the last a day before now): the family
// the line's runner as written keys at its location, as a record before
// shape.VerdictFlagsRulesVersion learned it. It returns the store, the
// project, and the family the line keys as it ran, which the index has not
// seen.
func aliasStore(t *testing.T, now time.Time) (*store.Store, string, string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("RASHOMON_HOME", root)
	t.Setenv("CLAUDECODE", "")
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	t.Setenv("RASHOMON_MANAGED_SETTINGS_PATH", filepath.Join(t.TempDir(), "managed-settings.json"))
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.WriteRecordScopeMarker(st.Root(), store.RecordScopeV5); err != nil {
		t.Fatal(err)
	}
	c := liveCall{id: "toolu_q", tool: "Bash", input: map[string]any{"command": "pytest -q"}, at: "00:01", done: "00:03",
		response: map[string]any{"stdout": "1 passed in 0.01s", "stderr": "", "interrupted": false, "isImage": false}}
	if err := st.AppendCoverage(store.Coverage{Type: store.TypeCoverage, SchemaVersion: store.SessionSchemaVersion,
		RecordedAtMS: clock(t, c.at).UnixMilli(), SessionID: aliasSession, Phase: store.PhasePost,
		State: store.StateVerified, HookEntry: store.EntryPresentSettings, Probe: store.ProbeFresh}); err != nil {
		t.Fatal(err)
	}
	sig := hook.WatchSignals()
	defer sig.Stop()
	pre, done := clock(t, c.at), clock(t, c.done)
	h := hook.New(st, func() time.Time { return pre })
	h.Close(sig, h.CapturePayload(livePayload(t, aliasSession, "PreToolUse", c, map[string]any{"cwd": project})))
	if err := h.Flush(); err != nil {
		t.Fatal(err)
	}
	p := hook.NewPost(st, func() time.Time { return done })
	p.Close(sig, p.CapturePayload(livePayload(t, aliasSession, "PostToolUse", c,
		map[string]any{"cwd": project, "tool_response": c.response})))
	if err := p.Flush(); err != nil {
		t.Fatal(err)
	}
	run, err := digest.ReadRun(st, aliasSession)
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Declarations) != 1 || run.Declarations[0].CWDDigest == "" {
		t.Fatalf("premise: declarations %+v, want the one call, with a location", run.Declarations)
	}
	input, err := json.Marshal(c.input)
	if err != nil {
		t.Fatal(err)
	}
	s, was := shape.DeriveWritten("Bash", input, st.Key())
	if s.RunnerDigest == nil || was == nil || *s.RunnerDigest == *was {
		t.Fatal("premise: `pytest -q` has no runner digest as written apart from its own")
	}
	loc := run.Declarations[0].CWDDigest
	key := baseline.Key(project)
	idx := &verify.ProjectIndex{ProjectKey: key, Entries: []verify.IndexEntry{{Family: *was + "@" + loc, Kind: shape.RunnerTest,
		Sessions: 2, LastSession: "earlier", FirstSeen: now.Add(-40 * 24 * time.Hour).UnixMilli(), LastSeen: now.Add(-24 * time.Hour).UnixMilli()}}}
	if _, err := verify.WriteIndex(verify.IndexPath(st.Root(), key), idx); err != nil {
		t.Fatal(err)
	}
	return st, project, *s.RunnerDigest + "@" + loc
}

// aliasRow is the row of gates whose family is family, and whether there is
// one.
func aliasRow(gates []verify.GateState, family string) (verify.GateState, bool) {
	for _, g := range gates {
		if g.Family == family {
			return g, true
		}
	}
	return verify.GateState{}, false
}

// TestVF3i_TheStopFindsTheAliasPastTheDigestsRead: the Stop reads the run
// after digest.BuildFrom, whose report.MaskingAsRan puts the execution's
// runner over the declaration's, so the declaration no longer holds the
// runner as written. The index requires `pytest -q` as written; the row of
// the run's family as it ran is still required, by the digest MaskingAsRan
// kept in run.WrittenRunner, and the index the Stop writes starts that family
// from the alias's entry, at three sessions. Premise: after the read the
// declaration holds the execution's runner. Break: keep nothing in
// run.WrittenRunner.
func TestVF3i_TheStopFindsTheAliasPastTheDigestsRead(t *testing.T) {
	now := time.Now()
	st, project, family := aliasStore(t, now)
	run, err := digest.ReadRun(st, aliasSession)
	if err != nil {
		t.Fatal(err)
	}
	d, err := digest.BuildFrom(run, st, aliasSession, "", "", now)
	if err != nil {
		t.Fatal(err)
	}
	if decl := run.Declarations[0]; decl.Shape.RunnerDigest == nil || *decl.Shape.RunnerDigest+"@"+decl.CWDDigest != family {
		t.Fatal("premise: after the digest's read the declaration does not hold the execution's runner")
	}
	p := recapPayload{SessionID: aliasSession, Harness: harnessSignal{HookEventName: install.EventStop}, OK: true, CWD: project}
	turn, err := stopView(st, run, d, p, false, now, nil)
	if err != nil {
		t.Fatal(err)
	}
	if g, ok := aliasRow(turn.view.Snap.Gates, family); !ok || !g.Required {
		t.Errorf("the run's row %+v (%v), want it required by the family as written", g, ok)
	}
	idx, err := verify.ReadIndex(verify.IndexPath(st.Root(), baseline.Key(project)))
	if err != nil || idx == nil {
		t.Fatalf("the index after the Stop: %v (%v)", idx, err)
	}
	found := false
	for _, e := range idx.Entries {
		if e.Family == family {
			found = true
			if e.Sessions != 3 {
				t.Errorf("the Stop wrote the run's family at %d sessions, want 3, the alias's two and this one", e.Sessions)
			}
		}
	}
	if !found {
		t.Errorf("the index after the Stop %+v has no entry for the run's family", idx.Entries)
	}
}

// TestVF3j_TheReplayFindsTheAliasTheStopWould: a replay of the session's last
// Stop (replayLastStop) reads the run as the store holds it, with no
// MaskingAsRan, so the declaration holds the runner as written. With no Stop
// recorded it reads the project's index, and the row of the run's family is
// required by the alias, as the Stop's is. Break: read the alias off the
// execution, or only off run.WrittenRunner.
func TestVF3j_TheReplayFindsTheAliasTheStopWould(t *testing.T) {
	st, _, family := aliasStore(t, time.Now())
	r, err := replayLastStop(st, aliasSession, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Checkpoint != nil {
		t.Fatalf("premise: a Stop is recorded (%+v); the replay reads its pins, not the index", r.Checkpoint)
	}
	if g, ok := aliasRow(r.View.Snap.Gates, family); !ok || !g.Required {
		t.Errorf("the replay's row %+v (%v), want it required by the family as written", g, ok)
	}
}
