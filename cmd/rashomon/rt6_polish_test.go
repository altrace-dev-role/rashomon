package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

func TestRT64_LearnImportRefusesMinedPrefixAndGuardsEnv(t *testing.T) {
	home := t.TempDir()
	f := filepath.Join(home, "imp.json")
	if err := os.WriteFile(f, []byte(`{"lessons":[{"id":"mined-forged","text":"bad"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	l := &learn.Ledger{}
	var buf bytes.Buffer
	err := importLessons(l, f, &buf)
	if err == nil || !strings.Contains(err.Error(), "mined-") {
		t.Fatalf("expected mined- refusal, got %v", err)
	}

	t.Setenv("CLAUDECODE", "1")
	for _, args := range [][]string{{"import", f}, {"label", "s1"}} {
		if err := cmdLearn(args, &buf); err == nil || !strings.Contains(err.Error(), "CLAUDECODE") {
			t.Errorf("learn %v under CLAUDECODE: got %v, want agent-signal refusal", args, err)
		}
	}
}

func TestRT62_TestSeqsAroundWriteRejectsBadGateOutputAndMarksUnnamedWrite(t *testing.T) {
	root := t.TempDir()
	seq2, seq4 := int64(2), int64(4)
	run := &store.Run{
		Declarations: []store.Declaration{
			{Seq: 1, ToolUseID: "t1", ToolName: "Bash", DeclarationV5: store.DeclarationV5{CWD: &root}, Shape: shape.Shape{VerbClass: shape.VerbTest}},
			{Seq: 3, ToolUseID: "t2", ToolName: "Bash", DeclarationV5: store.DeclarationV5{CWD: &root}, Shape: shape.Shape{VerbClass: shape.VerbTest}},
			{Seq: 5, ToolUseID: "t3", ToolName: "Bash", DeclarationV5: store.DeclarationV5{CWD: &root}, Shape: shape.Shape{MayWrite: true}},
		},
		Executions: []store.Execution{
			{Seq: &seq2, ToolUseID: "t1", Outcome: store.ExecOK, ExecutionV5: store.ExecutionV5{GateOutput: &store.GateOutput{Kind: "summary_fail"}}},
			{Seq: &seq4, ToolUseID: "t2", Outcome: store.ExecOK, ExecutionV5: store.ExecutionV5{GateOutput: &store.GateOutput{Kind: "summary_pass"}}},
		},
	}
	// t1 has ExecOK + summary_fail, so it must NOT count as green; t2 counts as green; t3 makes known=false.
	red, green, known := testSeqsAroundWrite(run, root, 2, 6)
	if red != 0 || green != 3 || known {
		t.Errorf("got red=%d green=%d known=%v, want 0, 3, false", red, green, known)
	}
	// Stop at seq 4 (before t3): known must be true.
	_, green2, known2 := testSeqsAroundWrite(run, root, 2, 4)
	if green2 != 3 || !known2 {
		t.Errorf("at seq 4: got green=%d known=%v, want 3, true", green2, known2)
	}
}
