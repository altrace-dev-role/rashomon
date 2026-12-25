package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// mcpReply is one line the server wrote.
type mcpReply struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  map[string]any  `json:"result"`
	Error   *struct {
		Code    int            `json:"code"`
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	} `json:"error"`
}

// mcpTalk serves lines from dir and returns the replies, each checked to be
// one JSON-RPC object on a line of its own.
func mcpTalk(t *testing.T, dir string, lines ...string) []mcpReply {
	t.Helper()
	var out bytes.Buffer
	m := newMCPServer(dir)
	m.now = func() time.Time { return time.UnixMilli(1_790_000_000_000) }
	if err := m.serve(strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatalf("serve: %v", err)
	}
	var got []mcpReply
	for _, l := range strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n") {
		if l == "" {
			continue
		}
		var r mcpReply
		if err := json.Unmarshal([]byte(l), &r); err != nil || r.JSONRPC != "2.0" || (r.Result == nil) == (r.Error == nil) {
			t.Fatalf("not one JSON-RPC reply on a line: %q (%v)", l, err)
		}
		got = append(got, r)
	}
	return got
}

// mcpCall is a tools/call line of the handshake era.
func mcpCall(t *testing.T, tool string, args map[string]any) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 7, "method": "tools/call",
		"params": map[string]any{"name": tool, "arguments": args}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// mcpText calls one tool from dir and gives its text and isError.
func mcpText(t *testing.T, dir, tool string, args map[string]any) (string, bool) {
	t.Helper()
	got := mcpTalk(t, dir, mcpCall(t, tool, args))
	if len(got) != 1 || got[0].Error != nil {
		t.Fatalf("%s: %+v, want one result", tool, got)
	}
	c, _ := got[0].Result["content"].([]any)
	if len(c) != 1 {
		t.Fatalf("%s: content %v, want one block", tool, got[0].Result["content"])
	}
	block, _ := c[0].(map[string]any)
	if block["type"] != "text" {
		t.Fatalf("%s: block %v, want text", tool, block)
	}
	isErr, _ := got[0].Result["isError"].(bool)
	return block["text"].(string), isErr
}

// mcpFx is newPlanFx's repository with a caller, a possible caller and an
// importer of internal/graph in internal/hookio, and one caller inside the
// file, with the working tree at another commit than the index's.
func mcpFx(t *testing.T) string {
	t.Helper()
	p := newPlanFx(t)
	foo, hook := graph.SymID("go", "internal/graph", "func", "FooBar"), graph.SymID("go", "internal/hookio", "func", "HookIt")
	own := graph.SymID("go", "internal/graph", "method", "T.Do")
	p.s.AssertNode(graph.Node{ID: own, Kind: "sym", Attrs: map[string]string{"name": "Do", "symkind": "method", "line": "8"}, Rev: p.rev})
	p.s.AssertEdge(graph.Edge{Src: "file:internal/graph/g.go", Pred: graph.Declares, Dst: own, Rev: p.rev})
	p.s.AssertNode(graph.Node{ID: "unit:go:internal/graph", Kind: "unit", Attrs: map[string]string{"path": "internal/graph"}, Rev: p.rev})
	p.s.AssertEdge(graph.Edge{Src: own, Pred: graph.Calls, Dst: foo, Rev: p.rev})
	p.s.AssertEdge(graph.Edge{Src: hook, Pred: graph.Calls, Dst: foo, Rev: p.rev})
	p.s.AssertEdge(graph.Edge{Src: hook, Pred: graph.MayCall, Dst: own, Rev: p.rev})
	p.s.AssertEdge(graph.Edge{Src: "file:internal/hookio/h.go", Pred: graph.Imports, Dst: "unit:go:internal/graph", Rev: p.rev})
	for _, f := range []graph.ID{"file:internal/graph/g.go", "file:internal/hookio/h.go"} {
		p.s.AssertNode(graph.Node{ID: f, Kind: "file", Rev: p.rev, Prov: graph.Prov{Extractor: "pgraph"}})
	}
	if err := graph.SaveFile(p.root, p.s, graph.Header{Repo: p.rid, Rev: graph.HeaderRev{Commit: "c1"}}); err != nil {
		t.Fatal(err)
	}
	return p.root
}

// mcpLines is every exposure line under root's store, decoded.
func mcpLines(t *testing.T, root string) []steer.Line {
	t.Helper()
	st, err := store.OpenExisting(root)
	if err != nil {
		t.Fatal(err)
	}
	runs, err := st.ServerRuns()
	if err != nil {
		t.Fatal(err)
	}
	var out []steer.Line
	for _, r := range runs {
		raw, skipped, err := st.ReadSteer(r)
		if err != nil || skipped != 0 {
			t.Fatalf("ReadSteer(%s): %d skipped, %v", r, skipped, err)
		}
		for _, b := range raw {
			var l steer.Line
			if err := json.Unmarshal(b, &l); err != nil {
				t.Fatal(err)
			}
			out = append(out, l)
		}
	}
	return out
}

// mcpStore is a store at RASHOMON_HOME, outside any lab arm.
func mcpStore(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "store")
	t.Setenv("RASHOMON_HOME", root)
	if _, err := store.Open(root); err != nil {
		t.Fatal(err)
	}
	return root
}

// mcpRules is a spec whose one rule, no-graph, protects internal/graph.
const mcpRules = `{"rashomon_spec": 1, "rules": [{"id": "no-graph", "kind": "protect_path", "paths": ["internal/graph/*.go"], "why": "w", "hard_control": "h"}]}`

// mcpSpec gives root mcpRules, trusted in the store at home as `rashomon spec
// trust` trusts it, and no managed spec.
func mcpSpec(t *testing.T, home, root string) {
	t.Helper()
	t.Setenv("RASHOMON_MANAGED_SETTINGS_PATH", filepath.Join(t.TempDir(), "absent"))
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	root, err := filepath.EvalSymlinks(root) // the form discovery compares
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfBindSpecText(t, home, root, mcpRules)
}

// writeRepoSpec writes doc as root's spec, trusted by nobody.
func writeRepoSpec(t *testing.T, root, doc string) {
	t.Helper()
	path := filepath.Join(root, ".claude", "rashomon", "spec.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
}

const mcpModernMeta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"ExampleClient","version":"1.0.0"},"io.modelcontextprotocol/clientCapabilities":{}}`

// TestMCP_TheHandshakeAnswersAVersionTheServerSpeaks: initialize gives the
// version asked for when the server speaks it and its newest handshake
// version when it does not; initialized gets no answer and ping an empty one.
// Break: echo whatever was asked, and a client believes a version unspoken.
func TestMCP_TheHandshakeAnswersAVersionTheServerSpeaks(t *testing.T) {
	for asked, want := range map[string]string{"2025-06-18": "2025-06-18", "2024-11-05": "2024-11-05", "2025-11-25": "2025-11-25",
		"1999-01-01": "2025-11-25", "2026-07-28": "2025-11-25"} {
		got := mcpTalk(t, t.TempDir(),
			`{"jsonrpc":"2.0","id":"a","method":"initialize","params":{"protocolVersion":"`+asked+`","capabilities":{},"clientInfo":{"name":"c","version":"1"}}}`,
			`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
			`{"jsonrpc":"2.0","id":2,"method":"ping"}`)
		if len(got) != 2 {
			t.Fatalf("%s: %d replies, want 2: %+v", asked, len(got), got)
		}
		r := got[0].Result
		if string(got[0].ID) != `"a"` || r["protocolVersion"] != want {
			t.Errorf("%s: id %s, version %v; want \"a\", %s", asked, got[0].ID, r["protocolVersion"], want)
		}
		if _, ok := r["capabilities"].(map[string]any)["tools"]; !ok {
			t.Errorf("%s: no tools capability: %v", asked, r)
		}
		if info, _ := r["serverInfo"].(map[string]any); info["name"] != "rashomon" || info["version"] != buildVersion() {
			t.Errorf("%s: serverInfo %v", asked, info)
		}
		if len(got[1].Result) != 0 || string(got[1].ID) != "2" {
			t.Errorf("%s: ping: %+v", asked, got[1])
		}
	}
}

// TestMCP_ARequestThatNamesItsVersionNeedsNoHandshake: revision 2026-07-28
// has no handshake. server/discover answers, every result carries resultType,
// a version not spoken is refused with the list, and a request naming a
// version without its capabilities is refused; the handshake era's results
// keep their own keys. Break: drop the version check, and an unknown version
// is served as if understood.
func TestMCP_ARequestThatNamesItsVersionNeedsNoHandshake(t *testing.T) {
	got := mcpTalk(t, t.TempDir(),
		`{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{`+mcpModernMeta+`}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{`+mcpModernMeta+`}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{`+strings.Replace(mcpModernMeta, "2026-07-28", "2099-01-01", 1)+`}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/list","params":{"_meta":{"progressToken":1}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"server/discover"}`)
	if len(got) != 6 {
		t.Fatalf("%d replies, want 6", len(got))
	}
	for i, r := range got[:2] {
		if r.Error != nil || r.Result["resultType"] != "complete" || r.Result["ttlMs"] == nil || r.Result["cacheScope"] == nil {
			t.Errorf("reply %d lacks the revision's keys: %+v", i+1, r)
		}
		meta, _ := r.Result["_meta"].(map[string]any)
		if meta["io.modelcontextprotocol/serverInfo"] == nil {
			t.Errorf("reply %d does not name the server: %v", i+1, meta)
		}
	}
	if v, _ := got[0].Result["supportedVersions"].([]any); !slices.Contains(v, any("2026-07-28")) {
		t.Errorf("discover: supportedVersions %v", v)
	}
	if e := got[2].Error; e == nil || e.Code != -32022 || e.Data["requested"] != "2099-01-01" || e.Data["supported"] == nil {
		t.Errorf("an unspoken version: %+v", got[2])
	}
	if e := got[3].Error; e == nil || e.Code != -32602 {
		t.Errorf("no capabilities: %+v", got[3])
	}
	if got[4].Error != nil || got[4].Result["resultType"] != nil || got[4].Result["ttlMs"] != nil {
		t.Errorf("the handshake era's list: %+v", got[4])
	}
	if e := got[5].Error; e == nil || e.Code != -32602 {
		t.Errorf("discover with no version: %+v", got[5])
	}
}

// TestMCP_TheListNamesFourReadOnlyTools, each with a closed object schema, in
// one fixed order. Break: leave additionalProperties open, and a misspelled
// argument is dropped unseen.
func TestMCP_TheListNamesFourReadOnlyTools(t *testing.T) {
	got := mcpTalk(t, t.TempDir(), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	tools, _ := got[0].Result["tools"].([]any)
	var names []string
	for _, x := range tools {
		tool := x.(map[string]any)
		names = append(names, tool["name"].(string))
		s, _ := tool["inputSchema"].(map[string]any)
		if s["type"] != "object" || s["additionalProperties"] != false || tool["description"] == "" {
			t.Errorf("%s: schema %v", tool["name"], s)
		}
		if a, _ := tool["annotations"].(map[string]any); a["readOnlyHint"] != true || a["openWorldHint"] != false {
			t.Errorf("%s: annotations %v", tool["name"], a)
		}
	}
	if want := []string{"autosteer_brief", "autosteer_impact", "autosteer_check_conflicts", "autosteer_audit"}; !slices.Equal(names, want) || !slices.Equal(steer.ExposureTools(), want) {
		t.Errorf("tools %q, exposure tools %q, want %q", names, steer.ExposureTools(), want)
	}
}

// TestMCP_ABadMessageIsAnsweredAndTheServerGoesOn: each malformed line gets
// the code JSON-RPC gives it, a notification and a response get nothing, and
// the ping after them all is answered. Break: return on a parse error, and
// one bad line ends the session.
func TestMCP_ABadMessageIsAnsweredAndTheServerGoesOn(t *testing.T) {
	big := `{"jsonrpc":"2.0","id":9,"method":"ping","params":{"x":"` + strings.Repeat("a", mcpMaxMessage) + `"}}`
	got := mcpTalk(t, t.TempDir(),
		`{not json`,
		`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`,
		`{"jsonrpc":"1.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":{},"method":"ping"}`,
		`{"jsonrpc":"2.0","id":null,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":4,"method":"no/such"}`,
		mcpCall(t, "no_such_tool", nil),
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":[]}`,
		big,
		"",
		`{"jsonrpc":"2.0","method":"no/such"}`,
		`{"jsonrpc":"2.0","id":5,"result":{}}`,
		`{"jsonrpc":"2.0","id":10,"method":"ping"}`)
	want := []struct {
		id   string
		code int
	}{{"null", -32700}, {"null", -32600}, {"2", -32600}, {"null", -32600}, {"null", -32600}, {"4", -32601}, {"7", -32602}, {"6", -32602}, {"null", -32600}, {"10", 0}}
	if len(got) != len(want) {
		t.Fatalf("%d replies, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		code := 0
		if got[i].Error != nil {
			code = got[i].Error.Code
		}
		if string(got[i].ID) != w.id || code != w.code {
			t.Errorf("reply %d: id %s code %d, want %s %d", i, got[i].ID, code, w.id, w.code)
		}
	}
}

// TestMCP_ALastLineWithNoNewlineIsServed: input that closes right after a
// message still gets its answer, and closing is no error.
func TestMCP_ALastLineWithNoNewlineIsServed(t *testing.T) {
	var out bytes.Buffer
	if err := newMCPServer(t.TempDir()).serve(strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`), &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != `{"jsonrpc":"2.0","id":1,"result":{}}`+"\n" {
		t.Errorf("got %q", out.String())
	}
}

// TestMCP_ImpactNamesWhoCallsAndImports: a symbol's callers with the possible
// ones apart; a file's and a package's from outside it alone; a name the
// index lacks is an error the agent can act on. Break: list a file's own
// callers, and a private helper reads as shared.
func TestMCP_ImpactNamesWhoCallsAndImports(t *testing.T) {
	root := mcpFx(t)
	sym, isErr := mcpText(t, root, "autosteer_impact", map[string]any{"target": "FooBar"})
	if isErr || !strings.Contains(sym, "FooBar (func), internal/graph/g.go\n") || !strings.Contains(sym, "called by 2:\n") ||
		!strings.Contains(sym, "T.Do, internal/graph/g.go:8") || !strings.Contains(sym, "HookIt, internal/hookio/h.go") {
		t.Errorf("symbol: %v\n%s", isErr, sym)
	}
	if may, _ := mcpText(t, root, "autosteer_impact", map[string]any{"target": "T.Do"}); !strings.Contains(may, "called by: none in the index") || strings.Contains(may, "not read") ||
		!strings.Contains(may, "may be called by 1 (not certain):") {
		t.Errorf("a possible caller:\n%s", may)
	}
	for _, target := range []string{"internal/graph/g.go", "./internal/graph/g.go", filepath.Join(root, "internal", "graph", "g.go"), "internal/graph"} {
		got, isErr := mcpText(t, root, "autosteer_impact", map[string]any{"target": target})
		if isErr || !strings.Contains(got, "imported by 1:\n") || !strings.Contains(got, "called by 1:\n") || strings.Contains(got, "T.Do, internal/graph/g.go:8") {
			t.Errorf("%s: %v\n%s", target, isErr, got)
		}
	}
	// From a directory inside the repository, paths are the ones it opens.
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil { // what makes the directory one inside it
		t.Fatal(err)
	}
	if got, _ := mcpText(t, filepath.Join(root, "internal", "hookio"), "autosteer_impact", map[string]any{"target": "../graph/g.go"}); !strings.Contains(got, "HookIt, h.go") {
		t.Errorf("relative to the directory:\n%s", got)
	}
	if got, isErr := mcpText(t, root, "autosteer_impact", map[string]any{"target": "Nowhere"}); !isErr || !strings.Contains(got, `"Nowhere"`) {
		t.Errorf("an unknown name: %v %q", isErr, got)
	}
	if got, isErr := mcpText(t, t.TempDir(), "autosteer_impact", map[string]any{"target": "FooBar"}); !isErr || !strings.Contains(got, "rashomon graph index") {
		t.Errorf("no index: %v %q", isErr, got)
	}
}

// TestMCP_ImpactNeverSaysNoneOfCallsItDidNotRead: TypeScript and PHP list
// their algorithmic callers with no unread warning; where a file of the
// language was refused, a symbol no other file calls is called by: not known,
// never none, and the refused file is named.
func TestMCP_ImpactNeverSaysNoneOfCallsItDidNotRead(t *testing.T) {
	_, dir := agentHome(t)
	for _, target := range []string{"loadIndex", "src/graph/load.ts"} {
		got, isErr := mcpText(t, dir, "autosteer_impact", map[string]any{"target": target})
		if isErr || !strings.Contains(got, "called by 2:") || strings.Contains(got, "not read") {
			t.Errorf("%s: %v\n%s", target, isErr, got)
		}
	}
	for _, c := range []struct {
		name, rel, text string // the second file, beside the one that declares loadIndex
		want, not       []string
	}{
		{"a caller that was read", "src/Main.php", "<?php\nrequire 'Load.php';\nloadIndex();\n",
			[]string{"called by 1:\n  src/Main.php\n"}, []string{"not read", "not known"}},
		{"a file that was refused", "src/Broken.php", "<?php function f( {",
			[]string{"called by: not known\n", "(calls): src/Broken.php\n"}, []string{"called by: none"}},
	} {
		php := resolvedOr(t.TempDir())
		putFiles(t, php, map[string]string{
			"composer.json": `{"name": "acme/web"}`,
			"src/Load.php":  "<?php\nfunction loadIndex() { return 1; }\n",
			c.rel:           c.text,
		})
		if err := graphIndex([]string{php}, io.Discard); err != nil {
			t.Fatal(err)
		}
		for _, target := range []string{"loadIndex", "src/Load.php"} {
			got, isErr := mcpText(t, php, "autosteer_impact", map[string]any{"target": target})
			if isErr {
				t.Errorf("php, %s, %s: an error: %s", c.name, target, got)
			}
			for _, w := range c.want {
				if !strings.Contains(got, w) {
					t.Errorf("php, %s, %s: no %q in\n%s", c.name, target, w, got)
				}
			}
			for _, n := range c.not {
				if strings.Contains(got, n) {
					t.Errorf("php, %s, %s: %q in\n%s", c.name, target, n, got)
				}
			}
		}
	}
}

// TestMCP_ImpactSaysWhenTheIndexIsBehind: the answer names the index's commit
// and, where the repository's HEAD is another, says so; where the target's
// file no longer has the digest the index read, it says that too. Break: drop
// the check, and callers of an old commit read as today's.
func TestMCP_ImpactSaysWhenTheIndexIsBehind(t *testing.T) {
	root := mcpFx(t)
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "HEAD"), []byte("0123456789abcdef0123456789abcdef01234567\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, _ := mcpText(t, root, "autosteer_impact", map[string]any{"target": "FooBar"})
	if !strings.Contains(got, "index at commit c1") || !strings.Contains(got, "HEAD is 0123456789ab") {
		t.Errorf("behind HEAD:\n%s", got)
	}
	s, h, err := graph.LoadFile(root)
	if err != nil {
		t.Fatal(err)
	}
	rev := graph.RevCommit("c1")
	set := func(digest string) string {
		s.AssertNode(graph.Node{ID: "file:internal/graph/g.go", Kind: "file", Attrs: map[string]string{"digest": digest}, Rev: rev})
		if err := graph.SaveFile(root, s, h); err != nil {
			t.Fatal(err)
		}
		got, _ := mcpText(t, root, "autosteer_impact", map[string]any{"target": "FooBar"})
		return got
	}
	const edited = "internal/graph/g.go has changed since the index read it"
	if got := set(graph.ContentDigest([]byte("package x\n"))); strings.Contains(got, edited) {
		t.Errorf("an unchanged file reads as changed:\n%s", got)
	}
	if got := set("other"); !strings.Contains(got, edited) {
		t.Errorf("a changed file is not said:\n%s", got)
	}
}

// TestMCP_ConflictsNamesEachRuleAPlanMeets: a protected path named in the
// plan's text or in paths gives its rule; a plan that meets none says what
// was checked, and a plan that names nothing here is not a clean answer.
// Break: answer "no conflict" for all three, and a typo reads as permission.
func TestMCP_ConflictsNamesEachRuleAPlanMeets(t *testing.T) {
	home := mcpStore(t)
	root := mcpFx(t)
	mcpSpec(t, home, root)
	for name, args := range map[string]map[string]any{
		"text":  {"plan": "edit internal/graph/g.go and call FooBar"},
		"paths": {"paths": []string{"internal/graph/g.go"}},
	} {
		got, isErr := mcpText(t, root, "autosteer_check_conflicts", args)
		if isErr || !strings.Contains(got, "internal/graph/g.go") || !strings.Contains(got, "rule no-graph") {
			t.Errorf("%s: %v\n%s", name, isErr, got)
		}
	}
	if got, isErr := mcpText(t, root, "autosteer_check_conflicts", map[string]any{"paths": []string{"internal/hookio/h.go"}}); isErr ||
		!strings.Contains(got, "no rule") || !strings.Contains(got, "1 file") {
		t.Errorf("no conflict: %v\n%s", isErr, got)
	}
	if got, isErr := mcpText(t, root, "autosteer_check_conflicts", map[string]any{"plan": "think about it"}); !isErr || strings.Contains(got, "no rule") {
		t.Errorf("a plan naming nothing: %v\n%s", isErr, got)
	}
	if got, isErr := mcpText(t, root, "autosteer_check_conflicts", map[string]any{}); !isErr {
		t.Errorf("no plan and no paths: %v\n%s", isErr, got)
	}
	if got, isErr := mcpText(t, t.TempDir(), "autosteer_check_conflicts", map[string]any{"plan": "edit a.go"}); !isErr || !strings.Contains(got, "rashomon graph index") {
		t.Errorf("no index: %v\n%s", isErr, got)
	}
}

// TestMCP_ConflictsSaysWhatItDidNotRead: rules in a spec nobody trusted, a
// spec that does not parse, no rule at all, a path that is not here and a plan past the text's cap each
// say so. Break: leave the withheld rules out, and a protected path in an
// untrusted spec reads as clear.
func TestMCP_ConflictsSaysWhatItDidNotRead(t *testing.T) {
	home := mcpStore(t)
	t.Setenv("RASHOMON_MANAGED_SETTINGS_PATH", filepath.Join(t.TempDir(), "absent"))
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	root := mcpFx(t)
	args := map[string]any{"paths": []string{"internal/graph/g.go"}}
	if got, isErr := mcpText(t, root, "autosteer_check_conflicts", args); isErr || !strings.Contains(got, "nothing to check against") || strings.Contains(got, "no rule covers") {
		t.Errorf("no rule declared: %v\n%s", isErr, got)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeRepoSpec(t, root, mcpRules)
	if got, isErr := mcpText(t, root, "autosteer_check_conflicts", args); isErr || !strings.Contains(got, "not read: 1 rule in a spec the person has not trusted") || strings.Contains(got, "no rule covers") {
		t.Errorf("an untrusted spec: %v\n%s", isErr, got)
	}
	writeRepoSpec(t, root, `{"rashomon_spec": 1, "rules": [`)
	if got, isErr := mcpText(t, root, "autosteer_check_conflicts", args); isErr || !strings.Contains(got, "not read: 1 spec file") || strings.Contains(got, "no rule covers") {
		t.Errorf("a spec that does not parse: %v\n%s", isErr, got)
	}
	mcpSpec(t, home, root)
	paths := []string{"internal/hookio/h.go", "internal/graph/new.go", "nowhere/x.go"}
	if got, _ := mcpText(t, root, "autosteer_check_conflicts", map[string]any{"paths": paths}); !strings.Contains(got, "not checked: nowhere/x.go") ||
		!strings.Contains(got, "the plan adds internal/graph/new.go; rule no-graph") {
		t.Errorf("a planned file and one that is nowhere:\n%s", got)
	}
	long := "edit " + strings.Repeat("internal/hookio/h.go ", 9)
	if got, _ := mcpText(t, root, "autosteer_check_conflicts", map[string]any{"plan": long}); !strings.Contains(got, "not checked: the rest of the plan") {
		t.Errorf("a plan past the cap:\n%s", got)
	}
}

// TestMCP_ARowNobodyTrustedIsCounted: with two knowledge rows held, the plan
// check and the brief each say two were not read, and neither quotes one.
// Break: leave the count out, and a repository whose lessons wait for trust
// reads as one with none.
func TestMCP_ARowNobodyTrustedIsCounted(t *testing.T) {
	_, dir := newKnowRepo(t)
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	got, isErr := mcpText(t, dir, "autosteer_check_conflicts", map[string]any{"paths": []string{"services/auth/sessions.py"}})
	if isErr || !strings.Contains(got, "not read: 2 rows of the .rashomon folder") || strings.Contains(got, knowClause) {
		t.Errorf("conflicts: %v\n%s", isErr, got)
	}
	got, isErr = mcpText(t, dir, "autosteer_brief", map[string]any{"prompt": "change how services/auth/sessions.py sets the session lifetime"})
	if isErr || !strings.Contains(got, "2 rows of the repository's .rashomon folder are left out") || strings.Contains(got, knowClause) {
		t.Errorf("brief: %v\n%s", isErr, got)
	}
}

// TestMCP_BriefIsTheVerbsAndWritesNothing: with no prompt the answer is what
// `rashomon brief` prints; with one, the index's lines for it follow, or the
// words that there are none. Nothing but the exposure lines is written under
// the store. Break: pass the store's scope through, and an evidence file
// holding the prompt's names is left behind.
func TestMCP_BriefIsTheVerbsAndWritesNothing(t *testing.T) {
	home := mcpStore(t)
	root := t.TempDir()
	graphProject(t, root)
	if err := os.WriteFile(filepath.Join(home, store.FileRecordScope), []byte(store.RecordScopeV5), 0o600); err != nil {
		t.Fatal(err)
	}
	before := storeFiles(t, home)
	var verb bytes.Buffer
	if err := cmdBrief([]string{root}, &verb); err != nil {
		t.Fatal(err)
	}
	plain, isErr := mcpText(t, root, "autosteer_brief", nil)
	if isErr || plain != strings.TrimSuffix(verb.String(), "\n") {
		t.Errorf("brief: %v\n%s\nwant\n%s", isErr, plain, verb.String())
	}
	with, _ := mcpText(t, root, "autosteer_brief", map[string]any{"prompt": "change how services/auth/sessions.py sets the session lifetime"})
	if !strings.HasPrefix(with, plain) || !strings.Contains(with[len(plain):], "jobs/purge_sessions.py") {
		t.Errorf("with a prompt:\n%s", with)
	}
	if none, _ := mcpText(t, root, "autosteer_brief", map[string]any{"prompt": "hello"}); !strings.Contains(none, "nothing for that task") {
		t.Errorf("a prompt the index has nothing for:\n%s", none)
	}
	for _, f := range storeFiles(t, home) {
		if !slices.Contains(before, f) && filepath.Base(f) != store.FileSteer {
			t.Errorf("the call wrote %s", f)
		}
	}
}

// storeFiles is every regular file under root, relative to it.
func storeFiles(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			rel, _ := filepath.Rel(root, p)
			out = append(out, rel)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestMCP_AuditIsTheVerbsCard for the days asked for, and a number of days
// the verb refuses is refused here in the same words.
func TestMCP_AuditIsTheVerbsCard(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	var verb bytes.Buffer
	if err := cmdAudit([]string{"--days", "3"}, &verb); err != nil {
		t.Fatal(err)
	}
	if got, isErr := mcpText(t, t.TempDir(), "autosteer_audit", map[string]any{"days": 3}); isErr || got != strings.TrimSuffix(verb.String(), "\n") {
		t.Errorf("audit: %v\n%s\nwant\n%s", isErr, got, verb.String())
	}
	if got, isErr := mcpText(t, t.TempDir(), "autosteer_audit", map[string]any{"days": 0}); !isErr || !strings.Contains(got, "whole number of days") {
		t.Errorf("0 days: %v %q", isErr, got)
	}
}

// TestMCP_ABadArgumentIsToldToTheAgent: an unknown key, a wrong type, an
// empty target and a directory that is not one are results with isError, not
// protocol errors, so the agent can correct itself.
func TestMCP_ABadArgumentIsToldToTheAgent(t *testing.T) {
	for name, c := range map[string]struct {
		tool string
		args map[string]any
		want string
	}{
		"unknown key": {"autosteer_impact", map[string]any{"taget": "x"}, "taget"},
		"wrong type":  {"autosteer_audit", map[string]any{"days": "x"}, "days"},
		"no target":   {"autosteer_impact", map[string]any{"target": " "}, "target"},
		"bad dir":     {"autosteer_brief", map[string]any{"dir": "no-such-dir"}, "no-such-dir"},
	} {
		if got, isErr := mcpText(t, t.TempDir(), c.tool, c.args); !isErr || !strings.Contains(got, c.want) {
			t.Errorf("%s: isError %v, %q; want it to name %q", name, isErr, got, c.want)
		}
	}
}

// TestMCP_EachCallLeavesOneExposureLine: the line names the tool, the client
// and the rules an answer named, with the answer's size and keyed digest and
// no word of the question or the answer; its session is the server's own and
// it has no prompt, so it is charged to no budget. A protocol error leaves
// none. Break: write the text, and the log holds code names at every scope.
func TestMCP_EachCallLeavesOneExposureLine(t *testing.T) {
	home := mcpStore(t)
	root := mcpFx(t)
	mcpSpec(t, home, root)
	mcpTalk(t, root,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"codex mcp\nclient","version":"0.9"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		mcpCall(t, "autosteer_impact", map[string]any{"target": "FooBar"}),
		mcpCall(t, "autosteer_check_conflicts", map[string]any{"paths": []string{"internal/graph/g.go"}}),
		mcpCall(t, "autosteer_impact", map[string]any{"target": "SecretName"}),
		mcpCall(t, "no_such_tool", nil))
	got := mcpLines(t, home)
	if len(got) != 3 {
		t.Fatalf("%d lines, want 3", len(got))
	}
	tools := []string{"autosteer_impact", "autosteer_check_conflicts", "autosteer_impact"}
	for i, l := range got {
		if l.Type != steer.LineType || l.Pattern != tools[i] || l.Channel != steer.ChannelMCP || l.Event != string(steer.EventMCPCall) ||
			l.State != steer.LineStateDelivered || l.Delivery == nil || *l.Delivery != steer.DeliveryDelivered || l.MirroredToUser {
			t.Errorf("line %d: %+v", i, l)
		}
		if l.PromptID != nil || !store.IsServerRun(l.SessionID) || l.SessionID != got[0].SessionID || l.ID == "" || l.ID != l.SteerID {
			t.Errorf("line %d: session %q prompt %v id %q", i, l.SessionID, l.PromptID, l.ID)
		}
		if l.HarnessID != "codex_mcp_client" || l.ClientVersion != "0.9" || l.AtUnixMS != 1_790_000_000_000 || l.ModelText != "" || l.UserText != "" {
			t.Errorf("line %d: harness %q version %q at %d text %q", i, l.HarnessID, l.ClientVersion, l.AtUnixMS, l.ModelText)
		}
		b, _ := json.Marshal(l)
		if strings.Contains(string(b), "FooBar") || strings.Contains(string(b), "SecretName") || strings.Contains(string(b), "g.go") {
			t.Errorf("line %d holds a word of the call: %s", i, b)
		}
		if len(l.Slots["answer_digest"]) != 66 || string(l.Slots["answer_bytes"]) == "0" || l.Slots["answer_bytes"] == nil {
			t.Errorf("line %d: slots %s", i, b)
		}
	}
	if string(got[1].Slots["rule_ids"]) != `["no-graph"]` || got[0].Slots["rule_ids"] != nil {
		t.Errorf("rule ids: %s and %s", got[0].Slots["rule_ids"], got[1].Slots["rule_ids"])
	}
	if string(got[0].Slots["is_error"]) != "false" || string(got[2].Slots["is_error"]) != "true" {
		t.Errorf("is_error: %s and %s", got[0].Slots["is_error"], got[2].Slots["is_error"])
	}
}

// TestMCP_NoStoreAndAPauseRecordNothing: the tools answer all the same, and
// asking makes no store. Break: open the store to record, and a machine that
// never agreed to a store has one.
func TestMCP_NoStoreAndAPauseRecordNothing(t *testing.T) {
	root := mcpFx(t)
	home := filepath.Join(t.TempDir(), "none")
	t.Setenv("RASHOMON_HOME", home)
	if got, isErr := mcpText(t, root, "autosteer_impact", map[string]any{"target": "FooBar"}); isErr || !strings.Contains(got, "called by 2") {
		t.Errorf("no store: %v %q", isErr, got)
	}
	if _, err := os.Stat(home); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("asking made a store: %v", err)
	}
	paused := mcpStore(t)
	if _, _, err := store.Pause(paused, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got, isErr := mcpText(t, root, "autosteer_impact", map[string]any{"target": "FooBar"}); isErr || !strings.Contains(got, "called by 2") {
		t.Errorf("paused: %v %q", isErr, got)
	}
	if n := len(mcpLines(t, paused)); n != 0 {
		t.Errorf("paused: %d lines, want none", n)
	}
}

// TestMCP_TheOffArmGetsNoAnswer: on a lab store with the off arm forced, the
// paired run's agent is given nothing here either, and the line says why.
// Break: answer, and the off arm is steered through the side door.
func TestMCP_TheOffArmGetsNoAnswer(t *testing.T) {
	home := mcpStore(t)
	if err := store.WriteLab(home); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RASHOMON_STEER_ARM", "off")
	got, isErr := mcpText(t, mcpFx(t), "autosteer_impact", map[string]any{"target": "FooBar"})
	if !isErr || strings.Contains(got, "HookIt") {
		t.Errorf("the off arm was answered: %v %q", isErr, got)
	}
	l := mcpLines(t, home)
	if len(l) != 1 || l[0].State != steer.LineStateSuppressed || l[0].SuppressedBy == nil || *l[0].SuppressedBy != steer.SuppressedByArmOff ||
		l[0].Delivery == nil || *l[0].Delivery != steer.DeliveryShadow || l[0].Arm != steer.ArmOff {
		t.Errorf("lines %+v", l)
	}
}

// TestMCP_OnlyTheSteerLogShowsAnExposure: `steer log` lists the call by its
// tool; the scorecard, which counts what the router decided, and the report,
// which lists sessions, do not see the server's run. Break: let Runs return
// it, and the report shows a session that never was.
func TestMCP_OnlyTheSteerLogShowsAnExposure(t *testing.T) {
	mcpStore(t)
	mcpText(t, mcpFx(t), "autosteer_impact", map[string]any{"target": "FooBar"})
	out := func(args ...string) string {
		var stdout, stderr bytes.Buffer
		if code := run(args, strings.NewReader(""), &stdout, &stderr); code != exitOK {
			t.Fatalf("%v: exit %d: %s", args, code, stderr.String())
		}
		return stdout.String()
	}
	if log := out("steer", "log"); !strings.Contains(log, "mcp_call  autosteer_impact  level nudge  delivered") {
		t.Errorf("steer log:\n%s", log)
	}
	if sc := out("scorecard"); !strings.Contains(sc, "no decisions recorded") {
		t.Errorf("scorecard:\n%s", sc)
	}
	if ex := out("steer", "explain"); !strings.Contains(ex, "no decisions recorded") {
		t.Errorf("steer explain:\n%s", ex)
	}
	if rep := out("report"); strings.Contains(rep, "mcp-") {
		t.Errorf("report:\n%s", rep)
	}
	for _, tool := range steer.ExposureTools() {
		if pattern.Valid(pattern.ID(tool)) {
			t.Errorf("%s is a pattern, so share would count it as a note", tool)
		}
	}
}

// TestMCP_TheDirectoryServed: --dir, else CLAUDE_PROJECT_DIR, else the
// working directory; anything else on the command line is refused before a
// byte is read. Break: swap the order, and a client that names its folder is
// answered about another.
func TestMCP_TheDirectoryServed(t *testing.T) {
	env := t.TempDir()
	t.Setenv("CLAUDE_PROJECT_DIR", env)
	if got, err := mcpDir([]string{"--dir", "/x"}); err != nil || got != "/x" {
		t.Errorf("--dir: %q %v", got, err)
	}
	if got, err := mcpDir(nil); err != nil || got != env {
		t.Errorf("CLAUDE_PROJECT_DIR: %q %v", got, err)
	}
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	if got, err := mcpDir(nil); err != nil || got != "." {
		t.Errorf("neither: %q %v", got, err)
	}
	for _, args := range [][]string{{"--dir"}, {"--port", "1"}, {"x"}} {
		if _, err := mcpDir(args); err == nil {
			t.Errorf("%q was taken", args)
		}
	}
	if verbNamed("mcp") == nil || !strings.Contains(verbUsage, "rashomon mcp [--dir DIR]") {
		t.Error("mcp is not a command with a usage entry")
	}
}
