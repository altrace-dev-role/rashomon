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

// TestMCP_AnIndexAboveTheProjectServedIsNotRead (Wave X-C M3): an index may sit
// in a folder of several repositories, and an answer from it holds the others'
// names, which the directory check refuses to hand over. Serving that folder is
// how a person asks for it. Break: take the nearest index at any height.
func TestMCP_AnIndexAboveTheProjectServedIsNotRead(t *testing.T) {
	above := mcpFx(t) // holds internal/graph, whose symbols are not the project's
	project := filepath.Join(above, "public")
	for _, dir := range []string{filepath.Join(project, ".git"), filepath.Join(project, "src")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ask := map[string]map[string]any{
		"autosteer_impact":          {"target": "../internal/graph/g.go"},
		"autosteer_brief":           {"prompt": "change how FooBar works"},
		"autosteer_check_conflicts": {"plan": "edit internal/graph/g.go and call FooBar"},
	}
	for tool, args := range ask {
		for _, dir := range []string{"", "src"} {
			args["dir"] = dir
			got, isErr := mcpText(t, project, tool, args)
			if !strings.Contains(got, mcpIndexAbove) || strings.Contains(got, "HookIt") || isErr == (tool == "autosteer_brief") {
				t.Errorf("%s from %q: %v\n%s", tool, dir, isErr, got)
			}
		}
		// The folder itself is served, and the project in it asked about.
		args["dir"] = "public/src"
		if got, _ := mcpText(t, above, tool, args); strings.Contains(got, mcpIndexAbove) {
			t.Errorf("%s with the folder served:\n%s", tool, got)
		}
	}
	if got, isErr := mcpText(t, above, "autosteer_impact", map[string]any{"target": "FooBar", "dir": "public"}); isErr || !strings.Contains(got, "HookIt") {
		t.Errorf("with the folder served: %v\n%s", isErr, got)
	}
}

// TestMCP_ADirectorySpelledAsTheOneServedIsChecked (Wave X-C M4): with --dir
// src, a call's "src" is src/src, which may be a link out of the project.
// Break: skip the check for a name equal to the one served.
func TestMCP_ADirectorySpelledAsTheOneServedIsChecked(t *testing.T) {
	outside, root := mcpFx(t), t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "src", "src")); err != nil {
		t.Skipf("no link can be made: %v", err)
	}
	t.Chdir(root)
	got, isErr := mcpText(t, "src", "autosteer_impact", map[string]any{"dir": "src", "target": "FooBar"})
	if want := `"src" is not a directory of the project served that this process can read`; !isErr || got != want {
		t.Errorf("%v %q, want %q", isErr, got, want)
	}
}

// TestMCP_ADirectoryIsGivenBackResolved (Wave X-C M4): what was checked is what
// is read, so a link moved in between is not followed. Break: give back the
// directory as it was named.
func TestMCP_ADirectoryIsGivenBackResolved(t *testing.T) {
	root := resolvedOr(t.TempDir())
	for _, dir := range []string{".git", "real"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("real", filepath.Join(root, "link")); err != nil {
		t.Skipf("no link can be made: %v", err)
	}
	t.Chdir(root)
	for _, c := range [][3]string{{".", "link", "real"}, {".", filepath.Join(root, "link"), "real"}, {"link", "", "link"}, {"link", ".", "real"}, {".", "", "."}} {
		m := newMCPServer(c[0])
		if !filepath.IsAbs(m.dir) {
			t.Errorf("%q is served as %q", c[0], m.dir)
		}
		abs, project, err := m.at(c[1])
		if want := filepath.Join(root, c[2]); err != nil || abs != want || project != root {
			t.Errorf("%q from %q is %q of %q, %v; want %q of %q", c[1], c[0], abs, project, err, want, root)
		}
	}
}

// TestMCP_AFileSpelledThroughALinkToTheProjectIsFound: an agent names files as
// its own directory is spelled, which on macOS is often through a link (/tmp),
// and a call that names a directory is answered from the resolved one. Break:
// compare the two spellings.
func TestMCP_AFileSpelledThroughALinkToTheProjectIsFound(t *testing.T) {
	home, real, link := mcpStore(t), mcpFx(t), filepath.Join(t.TempDir(), "link")
	mcpSpec(t, home, real)
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("no link can be made: %v", err)
	}
	file := filepath.Join(link, "internal", "graph", "g.go")
	for _, dir := range []string{"", ".", "internal", link} {
		if got, isErr := mcpText(t, link, "autosteer_impact", map[string]any{"dir": dir, "target": file}); isErr || !strings.Contains(got, "called by 1:") {
			t.Errorf("impact from %q: %v\n%s", dir, isErr, got)
		}
		if got, isErr := mcpText(t, link, "autosteer_check_conflicts", map[string]any{"dir": dir, "paths": []string{file}}); isErr || !strings.Contains(got, "no-graph") {
			t.Errorf("conflicts from %q: %v\n%s", dir, isErr, got)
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
	if took > 45*time.Second {
		t.Errorf("the answer took %v", took)
	}
}
