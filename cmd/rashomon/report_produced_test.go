package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

func TestPG5_LedgerReplayEmitsProposedCheckRowsFromGraphKnowledge(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	t.Setenv("RASHOMON_HOME", home)
	st, err := store.Open(home)
	if err != nil {
		t.Fatal(err)
	}
	storeRoot := st.Root()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "config"), []byte("[remote \"origin\"]\n\turl = https://example.com/org/repo.git\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "src", "a.py"), []byte("def a():\n    return 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgJSON := []byte(`{"units":[{"path":"src","mod_root":"src","modules":["a"],"lang":"py"}]}`)
	if err := os.MkdirAll(filepath.Join(repo, ".rashomon"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".rashomon", "graph.json"), cfgJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := graphIndex([]string{repo}, io.Discard); err != nil {
		t.Fatalf("graph index: %v", err)
	}
	rid, _ := baseline.RepoID(repo)
	if rid == "" {
		t.Fatal("expected non-empty repo id")
	}
	cfg, err := index.ReadConfig(repo)
	if err != nil {
		t.Fatal(err)
	}
	unitFn, _ := index.UnitOf(cfg)
	localUnit, ok := unitFn(repo, "src/a.py")
	if !ok {
		t.Fatal("expected unit for src/a.py")
	}
	globalUnit := string(graph.GlobalID(rid, localUnit))
	reqRow := knowledge.Row{
		Schema:    knowledge.Schema,
		ID:        "PF-TEST1",
		Kind:      knowledge.KindRequirement,
		Title:     "Test requirement",
		Clause:    "A must stay tested.",
		Text:      "A must stay tested.",
		AppliesTo: []string{globalUnit},
		Status:    knowledge.StatusApproved,
		Tier:      knowledge.TierDeclared,
		Source:    knowledge.Source{File: "truth_table.json", Row: "PF-TEST1", Digest: "sha256:0"},
	}
	knowDir := filepath.Join(repo, knowledge.Dir)
	if err := os.MkdirAll(knowDir, 0o700); err != nil {
		t.Fatal(err)
	}
	untrustedRow := knowledge.Row{
		Schema:    knowledge.Schema,
		ID:        "PF-UNTRUSTED",
		Kind:      knowledge.KindRequirement,
		Title:     "Untrusted requirement",
		Clause:    "Should not reach the ledger.",
		Text:      "Should not reach the ledger.",
		AppliesTo: []string{globalUnit},
		Status:    knowledge.StatusApproved,
		Tier:      knowledge.TierDeclared,
		Source:    knowledge.Source{File: "truth_table.json", Row: "PF-UNTRUSTED", Digest: "sha256:1"},
	}
	kf, err := json.Marshal(knowledge.File{Schema: knowledge.Schema, Rows: []knowledge.Row{reqRow, untrustedRow}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(knowDir, "truth.json"), kf, 0o600); err != nil {
		t.Fatal(err)
	}
	// Re-index so the knowledge row is in the graph store too.
	if err := graphIndex([]string{repo}, io.Discard); err != nil {
		t.Fatalf("graph re-index: %v", err)
	}
	s, h, err := graph.LoadFile(repo)
	if err != nil {
		t.Fatal(err)
	}
	rev := graph.RevCommit(h.Rev.Commit)
	items := hook.KnowState(s, rev, []knowledge.Row{reqRow, untrustedRow})
	var bindItem *hook.KnowItem
	for i := range items {
		if string(items[i].ID) == "req:PF-TEST1" {
			bindItem = &items[i]
			break
		}
	}
	if bindItem == nil {
		t.Fatalf("expected req:PF-TEST1 in know items, got %+v", items)
	}
	b := &hook.KnowBindings{}
	b.Bind(bindItem.Binding(baseline.Key(repo), time.Now().UnixMilli()))
	if err := hook.WriteKnowBindings(storeRoot, b); err != nil {
		t.Fatal(err)
	}

	writePath := filepath.Join(repo, "src", "a.py")
	seq1, seq2, seq3 := int64(1), int64(2), int64(3)
	run := &store.Run{
		Declarations: []store.Declaration{
			{Seq: 1, ToolUseID: "t1", ToolName: "Bash", Shape: shape.Shape{VerbClass: shape.VerbTest}},
			{Seq: 2, ToolUseID: "w1", ToolName: "Write", DeclarationV5: store.DeclarationV5{FilePath: &writePath}, Shape: shape.Shape{VerbClass: shape.VerbWrite}},
			{Seq: 3, ToolUseID: "t2", ToolName: "Bash", Shape: shape.Shape{VerbClass: shape.VerbTest}},
		},
		Executions: []store.Execution{
			{Seq: &seq1, ToolUseID: "t1", Outcome: store.ExecFailed},
			{Seq: &seq2, ToolUseID: "w1", Outcome: store.ExecOK},
			{Seq: &seq3, ToolUseID: "t2", Outcome: store.ExecOK},
		},
	}
	rows := producedAtReplay(storeRoot, repo, run, 3)
	if len(rows) != 1 {
		t.Fatalf("expected 1 produced row, got %+v", rows)
	}
	if !rows[0].Met || !rows[0].Known || rows[0].Kind != verify.ProposedCheck || rows[0].Subject != "PF-TEST1" {
		t.Errorf("unexpected produced row: %+v", rows[0])
	}
	unmet := producedAtReplay(storeRoot, repo, run, 2)
	if len(unmet) != 1 || unmet[0].Met {
		t.Errorf("expected unmet row before green test, got %+v", unmet)
	}
}
