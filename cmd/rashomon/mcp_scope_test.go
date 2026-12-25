package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// TestMCP_ADirectoryOutsideTheProjectServedIsRefused: the server may run where
// the agent asking cannot read, so dir is one of the project served, its links
// followed, and the refusal is one sentence for a directory that is there and
// one that is not. Break: take any directory, and another repository's index
// is read out.
func TestMCP_ADirectoryOutsideTheProjectServedIsRefused(t *testing.T) {
	outside, root := mcpFx(t), mcpFx(t)
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	dirs := map[string]string{"absolute": outside, "by dots": "../" + filepath.Base(outside), "not there": outside + "-none"}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("internal", filepath.Join(root, "own")); err != nil {
			t.Fatal(err)
		}
		dirs["by a link"] = "link"
		if got, isErr := mcpText(t, root, "autosteer_impact", map[string]any{"dir": "own/graph", "target": "FooBar"}); isErr {
			t.Errorf("a link inside the project is refused: %s", got)
		}
	}
	for name, dir := range dirs {
		got, isErr := mcpText(t, root, "autosteer_impact", map[string]any{"dir": dir, "target": "FooBar"})
		if want := fmt.Sprintf("%q is not a directory of the project served that this process can read", dir); !isErr || got != want {
			t.Errorf("%s: %v %q, want %q", name, isErr, got, want)
		}
	}
	// The served directory may be one inside the project: the project is served.
	for _, dir := range []string{"", ".", "../hookio", root} {
		if got, isErr := mcpText(t, filepath.Join(root, "internal", "graph"), "autosteer_impact", map[string]any{"dir": dir, "target": "FooBar"}); isErr {
			t.Errorf("dir %q of the project served is refused: %s", dir, got)
		}
	}
}

// TestMCP_AnIndexThatDoesNotLoadIsNotAnEmptyOne: Break: say the index holds
// nothing, and the agent takes a corrupt file for a finding.
func TestMCP_AnIndexThatDoesNotLoadIsNotAnEmptyOne(t *testing.T) {
	root := mcpFx(t)
	ask := map[string]any{"prompt": "change how FooBar works"}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(graph.GraphFile)), []byte("not an index\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, _ := mcpText(t, root, "autosteer_brief", ask); !strings.Contains(got, "does not read") || strings.Contains(got, "holds nothing") {
		t.Errorf("a corrupt index:\n%s", got)
	}
}

// TestMCP_ConflictsNamesWhatOfThePlanItPassedOver: a path that is nowhere, a
// symbol past the first four and the matches of a name past its first four are
// each said, and a word the index does not hold is not. Break: say nothing,
// and "no rule covers what was named" covers what was never looked at.
func TestMCP_ConflictsNamesWhatOfThePlanItPassedOver(t *testing.T) {
	home := mcpStore(t)
	p := newPlanFx(t)
	for i := range 6 {
		id := graph.SymID("go", "internal/graph", "method", fmt.Sprintf("T%d.CloseIt", i))
		p.s.AssertNode(graph.Node{ID: id, Kind: "sym", Attrs: map[string]string{"name": fmt.Sprintf("T%d.CloseIt", i), "symkind": "method"}, Rev: p.rev})
	}
	if err := graph.SaveFile(p.root, p.s, graph.Header{Repo: p.rid, Rev: graph.HeaderRev{Commit: "c1"}}); err != nil {
		t.Fatal(err)
	}
	mcpSpec(t, home, p.root)
	for name, c := range map[string]struct {
		plan      string
		want, not []string
	}{
		"a path that is nowhere": {"edit internal/hookio/h.go and nowhere/x.go", []string{"not checked: nowhere/x.go"}, []string{"h.go,"}},
		"a fifth symbol": {"edit internal/hookio/h.go with oneName twoName threeName fourName fiveName and FooBar",
			[]string{"not checked: FooBar"}, []string{"fiveName"}},
		"over four of one name": {"edit internal/hookio/h.go and rework CloseIt", []string{"2 more of the symbols named CloseIt"}, nil},
		"nothing passed over":   {"edit internal/hookio/h.go and call FooBar", nil, []string{"not checked"}},
	} {
		got, isErr := mcpText(t, p.root, "autosteer_check_conflicts", map[string]any{"plan": c.plan})
		if isErr {
			t.Errorf("%s: an error: %s", name, got)
		}
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: no %q in\n%s", name, w, got)
			}
		}
		for _, n := range c.not {
			if strings.Contains(got, n) {
				t.Errorf("%s: %q in\n%s", name, n, got)
			}
		}
	}
}

// TestMCP_AWithdrawnRevisionIsNotSpoken: 2025-03-26 asks for JSON-RPC batches,
// which the server refuses, so it answers with its newest version instead.
func TestMCP_AWithdrawnRevisionIsNotSpoken(t *testing.T) {
	got := mcpTalk(t, t.TempDir(),
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"c","version":"1"}}}`)
	if len(got) != 1 || got[0].Result["protocolVersion"] != "2025-11-25" {
		t.Errorf("%+v, want version 2025-11-25", got)
	}
}

// TestMCP_ImpactSaysWhatItCouldNotCompare: a HEAD or a file that does not read
// leaves whether the index is behind unknown, which is not "up to date".
func TestMCP_ImpactSaysWhatItCouldNotCompare(t *testing.T) {
	root := mcpFx(t)
	if err := os.MkdirAll(filepath.Join(root, ".git", "HEAD"), 0o755); err != nil { // a directory: not a HEAD
		t.Fatal(err)
	}
	p := filepath.Join(root, "internal", "graph", "g.go")
	s, h, err := graph.LoadFile(root)
	if err != nil {
		t.Fatal(err)
	}
	s.AssertNode(graph.Node{ID: "file:internal/graph/g.go", Kind: "file", Attrs: map[string]string{"digest": "d"}, Rev: graph.RevCommit("c1")})
	if err := graph.SaveFile(root, s, h); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p, 0o755); err != nil { // there, and no file
		t.Fatal(err)
	}
	got, _ := mcpText(t, root, "autosteer_impact", map[string]any{"target": "FooBar"})
	for _, want := range []string{"HEAD could not be read", "internal/graph/g.go could not be read, so whether it has changed since is unknown"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}

// TestMCP_ImpactOfAWholePackageIsBounded: each edge of the index is looked up
// among the package's files, and each possible caller among the certain ones,
// so the time is the edges' and not the edges' times the files'. Break: scan
// the list for each, and this one takes minutes.
func TestMCP_ImpactOfAWholePackageIsBounded(t *testing.T) {
	root, rev, s := t.TempDir(), graph.RevCommit("c1"), graph.NewStore()
	unit := graph.UnitID("go", "big")
	s.AssertNode(graph.Node{ID: unit, Kind: "unit", Attrs: map[string]string{"path": "big"}, Rev: rev})
	const files, callers = 12_000, 12_000
	target := graph.SymID("go", "big", "func", "F0")
	for i := range files {
		f, sym := graph.FileID(fmt.Sprintf("big/f%05d.go", i)), graph.SymID("go", "big", "func", fmt.Sprintf("F%d", i))
		s.AssertNode(graph.Node{ID: f, Kind: "file", Rev: rev})
		s.AssertEdge(graph.Edge{Src: unit, Pred: graph.Contains, Dst: f, Rev: rev})
		s.AssertNode(graph.Node{ID: sym, Kind: "sym", Attrs: map[string]string{"name": fmt.Sprintf("F%d", i), "symkind": "func"}, Rev: rev})
		s.AssertEdge(graph.Edge{Src: f, Pred: graph.Declares, Dst: sym, Rev: rev})
	}
	for i := range callers {
		f, sym := graph.FileID(fmt.Sprintf("use/u%05d.go", i)), graph.SymID("go", "use", "func", fmt.Sprintf("U%d", i))
		s.AssertNode(graph.Node{ID: f, Kind: "file", Rev: rev})
		s.AssertNode(graph.Node{ID: sym, Kind: "sym", Attrs: map[string]string{"name": fmt.Sprintf("U%d", i), "symkind": "func"}, Rev: rev})
		s.AssertEdge(graph.Edge{Src: f, Pred: graph.Declares, Dst: sym, Rev: rev})
		s.AssertEdge(graph.Edge{Src: sym, Pred: graph.Calls, Dst: target, Rev: rev})
		s.AssertEdge(graph.Edge{Src: sym, Pred: graph.MayCall, Dst: target, Rev: rev})
	}
	if err := graph.SaveFile(root, s, graph.Header{Repo: planRID, Rev: graph.HeaderRev{Commit: "c1"}}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "big"), 0o755); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	got, isErr := mcpText(t, root, "autosteer_impact", map[string]any{"target": "big"})
	took := time.Since(start)
	if isErr || !strings.Contains(got, fmt.Sprintf("called by %d:", callers)) || strings.Contains(got, "may be called by") {
		t.Errorf("%v\n%.600s", isErr, got)
	}
	t.Logf("%d files, %d callers: %v", files, callers, took)
	if took > 20*time.Second {
		t.Errorf("the answer took %v", took)
	}
}
