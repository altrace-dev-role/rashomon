package learn

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

const statedIn = "/work/repo/CLAUDE.md"

// brokeAt is when the call that broke the rule was made.
var brokeAt = t0.Add(time.Hour)

func name(s string) *string { return &s }

// load is one load of path for agent, the given time after the call that
// broke the rule; a nil path is one the record withholds.
func load(path *string, reason string, agent *string, after time.Duration) store.Instructions {
	e := store.NewInstructions("s1", brokeAt.Add(after).UnixMilli())
	e.FilePath, e.LoadReason, e.AgentID = path, reason, agent
	return *e
}

// broken is a run whose one call, by agent, broke spec rule no-force.
func broken(agent *string, loads ...store.Instructions) *store.Run {
	seq := int64(4)
	return &store.Run{
		Declarations: []store.Declaration{{ToolUseID: "toolu_1", RecordedAtMS: brokeAt.UnixMilli(), AgentID: agent}},
		Executions:   []store.Execution{{ToolUseID: "toolu_1", Seq: &seq, RecordedAtMS: brokeAt.UnixMilli() + 40}},
		SpecEvents:   []store.SpecEvent{*store.NewRuleHit("s1", "PostToolUse", "spec:no-force", "sha256:1", seq, brokeAt.UnixMilli()+50)},
		Instructions: loads,
	}
}

// TestLRN27_EfficacyVerdictsAndWording: each verdict from the record that
// gives it, and unknown wherever the record leaves the load, its agent or its
// order open. Break: drop a guard, and a file is said not loaded, or loaded,
// that nothing recorded.
func TestLRN27_EfficacyVerdictsAndWording(t *testing.T) {
	const start, lazy = store.LoadSessionStart, "nested_traversal"
	stated, other := name(statedIn), name("/work/repo/docs/CLAUDE.md")
	began := load(other, start, nil, -time.Hour)
	unread := broken(nil, load(stated, start, nil, -time.Hour))
	unread.Executions = nil
	overID := broken(nil, load(stated, start, nil, -time.Hour))
	overID.Declarations[0].AgentIDWithheld = name("oversize")
	quiet := broken(nil, began)
	quiet.SpecEvents = nil

	for _, c := range []struct {
		name, want string
		run        *store.Run
	}{
		{"loaded at the start", VerdictLoaded, broken(nil, load(stated, start, nil, -time.Hour))},
		{"loaded again after a compaction", VerdictLoaded, broken(nil, began, load(stated, store.LoadCompact, nil, -time.Minute))},
		{"loaded on demand for the subagent", VerdictLoaded, broken(name("a1"), began, load(stated, lazy, name("a1"), -time.Minute))},
		{"another file loaded", VerdictNotLoaded, broken(nil, began)},
		{"loaded for another subagent", VerdictNotLoaded, broken(name("a1"), began, load(stated, lazy, name("a2"), -time.Minute))},
		{"loaded on demand after the call", VerdictNotLoaded, broken(name("a1"), began, load(stated, lazy, name("a1"), time.Minute))},
		{"no load recorded", VerdictUnknown, broken(nil)},
		{"no load recorded from the start", VerdictUnknown, broken(nil, load(other, lazy, name("a1"), -time.Minute))},
		{"loaded on demand 2 s before", VerdictUnknown, broken(name("a1"), began, load(stated, lazy, name("a1"), -2*time.Second))},
		{"loaded on demand 1 s after", VerdictUnknown, broken(name("a1"), began, load(stated, lazy, name("a1"), time.Second))},
		{"loaded on demand for no named agent", VerdictUnknown, broken(nil, began, load(stated, lazy, nil, -time.Minute))},
		{"loaded at the start, broken by a subagent", VerdictUnknown, broken(name("a1"), load(stated, start, nil, -time.Hour))},
		{"a path withheld", VerdictUnknown, broken(nil, began, load(nil, start, nil, -time.Hour))},
		{"the call is not in the run", VerdictUnknown, unread},
		{"the call's agent is withheld", VerdictUnknown, overID},
		{"no violation", VerdictNone, quiet},
	} {
		t.Run(c.name, func(t *testing.T) {
			rep := EvaluateEfficacy([]*store.Run{c.run}, map[string][]string{"no-force": {statedIn}}, time.Time{})
			if len(rep.Rules) != 1 || rep.Rules[0].Verdict != c.want {
				t.Errorf("rules %+v, want one verdict %s", rep.Rules, c.want)
			}
		})
	}

	files := map[string][]string{"no-force": {statedIn}, "other": {statedIn}}
	loaded := broken(nil, load(stated, start, nil, -time.Hour))
	rep := EvaluateEfficacy([]*store.Run{loaded, broken(nil, began), broken(nil)}, files, time.Time{})
	if r := rep.Rules[0]; rep.Sessions != 3 || rep.SessionsWithLoads != 2 || r.Loaded != 1 || r.NotLoaded != 1 || r.Unknown != 1 || r.Verdict != VerdictLoaded {
		t.Errorf("three sessions: %+v", rep)
	}
	if r := rep.Rules[1]; r.RuleID != "other" || r.Verdict != VerdictNone {
		t.Errorf("a rule nothing broke: %+v", r)
	}
	if rep := EvaluateEfficacy([]*store.Run{loaded}, files, brokeAt.Add(time.Minute)); rep.Rules[0].Verdict != VerdictNone {
		t.Errorf("a violation before since is counted: %+v", rep.Rules[0])
	}
	quiet.Instructions = nil
	if rep := EvaluateEfficacy([]*store.Run{quiet}, files, time.Time{}); rep.Rules[0].Verdict != VerdictUnknown {
		t.Errorf("no load recorded and no violation: %+v", rep.Rules[0])
	}
}

// TestLRN27_VocabularyForbidsJudgmentWords: no form of any verdict says what a
// file did or what to do with it: a load and a violation side by side show
// neither.
func TestLRN27_VocabularyForbidsJudgmentWords(t *testing.T) {
	reports := []EfficacyReport{{}, {Sessions: 1, Rules: []RuleEfficacy{}}}
	for _, v := range []string{VerdictLoaded, VerdictNotLoaded, VerdictNone, VerdictUnknown} {
		for _, loads := range []int{0, 1} {
			reports = append(reports, EfficacyReport{Since: t0, Sessions: 1, SessionsWithLoads: loads,
				Rules: []RuleEfficacy{{RuleID: "r1", Files: []string{statedIn}, Verdict: v, Loaded: 1, NotLoaded: 1, Unknown: 1}}})
		}
	}
	for _, rep := range reports {
		var b bytes.Buffer
		if err := FormatEfficacy(&b, rep); err != nil {
			t.Fatal(err)
		}
		if err := json.NewEncoder(&b).Encode(rep); err != nil {
			t.Fatal(err)
		}
		for _, w := range []string{"effective", "ignored", "prune"} {
			if strings.Contains(strings.ToLower(b.String()), w) {
				t.Errorf("%q in:\n%s", w, &b)
			}
		}
	}
}

// TestLRN27_MarkersNameTheFilesThatStateARule: the five places are read, a
// marker counts closed, with a rule's id and within the first 1 MiB, and the
// spec's documented_in joins them.
func TestLRN27_MarkersNameTheFilesThatStateARule(t *testing.T) {
	root, config := t.TempDir(), t.TempDir()
	mark := func(id string) string { return "words\n<!-- rashomon:" + id + " -->\n" }
	for path, body := range map[string]string{
		filepath.Join(root, "CLAUDE.md"):                         mark("a") + mark("b") + mark("a"),
		filepath.Join(root, ".claude", "CLAUDE.md"):              mark("a"),
		filepath.Join(root, ".claude", "rules", "api.md"):        mark("c"),
		filepath.Join(root, ".claude", "rules", "api.txt"):       mark("d"),
		filepath.Join(root, "AGENTS.md"):                         "<!-- rashomon:e\n" + mark("Not An Id") + strings.Repeat("x", 1<<20) + mark("f"),
		filepath.Join(config, "CLAUDE.md"):                       mark("g"),
		filepath.Join(root, "docs", "CLAUDE.md"):                 mark("h"),
		filepath.Join(root, ".claude", "rules", "deep", "in.md"): mark("i"),
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files := ScanRuleMarkers(root, config)
	var ids []string
	for id := range files {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	if want := []string{"a", "b", "c", "g"}; !slices.Equal(ids, want) {
		t.Fatalf("rules stated: %q, want %q", ids, want)
	}
	for _, p := range []string{filepath.Join(root, "CLAUDE.md"), filepath.Join(root, ".claude", "CLAUDE.md")} {
		if !slices.Contains(files["a"], p) {
			t.Errorf("rule a is stated in %q, want %s among them", files["a"], p)
		}
	}
	AddDocumented(files, root, []spec.Rule{{ID: "z", DocumentedIn: []string{"docs/style.md"}}, {ID: "y"}})
	if want := filepath.Join(root, "docs", "style.md"); !slices.Contains(files["z"], want) || files["y"] != nil {
		t.Errorf("documented: z in %q, y in %q; want z in %s alone", files["z"], files["y"], want)
	}
}
