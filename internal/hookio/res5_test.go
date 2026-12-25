package hookio

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// res5Dirs are the hook-path packages, relative to the module root. A listed
// package that does not exist on this tree yet is skipped by name.
var res5Dirs = []string{
	"internal/hook", "internal/shape", "internal/verify", "internal/steer",
	"internal/harness", "internal/learn", "cmd/rashomon", "internal/intent", "internal/receipt",
	"internal/directive", "internal/graph/index", "internal/graph/lexicon", "internal/graph/knowledge",
	"internal/hookio",
}

// res5Allowed are the decodes a hook path may still make, named by package
// and function. canonical's `var v any` over tool_input is kept for digest
// compatibility until a streaming canonicaliser passes RES-48.
// verify.ReadIndex decodes no payload and no tool_input span but rashomon's
// own project index under the store root, capped at MaxIndexBytes with a
// closed shape, the trust boundary of the record-scope marker (D32 item 7).
// Its per-call cost (218156 B/op at the cap, 58 percent the decoder's read
// buffer) is ruled where it is called: once per turn by recap's Stop view and
// once per prompt by the catch-up's preflight, both in BenchmarkRecapPending.
// learn.decode reads the lesson ledger's own files read whole and an import
// file (card P6); only the learn verb calls it. learn.decodeActive is the one
// decode on a hook path (recap pending, LEARN-DELIVER1): active.json, the
// file Save keeps under ActiveMaxBytes (64 KiB), limited to it before the
// decoder sees it, after its manifest checked. Each is allowed by name, so a
// hook-path caller of Open or decode shows up as a new name. Neither the hook
// nor the store links internal/learn (TestP6_HookAndStoreImportNoLearner).
// cmd/rashomon.steerRows decodes the steer log's own lines for `steer log`,
// `steer explain` and `scorecard` (card STEER-CLI1): CLI verbs alone, never
// called from a hook entry.
// receipt.decodeHead reads one checkpoint line, rashomon's own record cut at
// CheckpointMaxBytes, for the startup line SessionStart prints (REPORT1b):
// the same ground as verify.ReadIndex, a file rashomon wrote, capped, in a
// closed shape. It is receipt's one decode.
// verify.ReadCheckpoints reads the project's checkpoint file, which the Stop
// writes beside the index (INDEX-POINTER-FILE1): the same ground again, a
// file rashomon wrote, capped at MaxCheckpointsBytes (4 KiB), read once by
// each Stop that cuts a checkpoint and once by SessionStart's brief.
// cmd/rashomon.decodeUnitBrief reads a unit-brief file (W-M2.3 hook half,
// card m2-unitbrief-hook1 D2): the same ground as ReadCheckpoints, a file
// the prompt hook wrote under the store root, capped at maxUnitBriefBytes
// (8 KiB) before the decoder sees it, in a closed shape
// (DisallowUnknownFields, one version), by the post hook of the first edit
// in a unit: the file's object with its lines kept raw, then, for a file at
// the index's commit, that lines value, a slice of the same capped bytes.
// It decodes no payload and no tool_input span.
// cmd/rashomon.readConflictBaseHead and readConflictBase read the session's
// conflict base, a file the prompt hook alone writes under the store root
// (graphBriefWith, writeConflictBase, graph.UnitBriefDir): the same ground
// as decodeUnitBrief, a file rashomon wrote. readConflictBaseHead reads at
// most maxConflictBaseHead (512 bytes) and decodes the first line only
// when it ends inside them; the prompt hook reads it to keep a base whose
// head is current. readConflictBase reads at most maxConflictBaseBytes
// (256 KiB) and refuses a file over it before the decoder sees it; the post
// hook reads it to check a Go edit against its prompt's base
// (conflictpost.go). Both refuse a head whose v is not conflictBaseVersion.
// Both open through regfile.Open, so a named pipe at the path is a miss,
// never a wait.
// Neither is a closed shape: plain json.Unmarshal, no DisallowUnknownFields,
// so a key the reader does not know is dropped, not refused. Neither
// decodes a payload or a tool_input span.
// internal/graph/index.ReadConfig reads a repository's .rashomon/graph.json,
// a file a person writes, not rashomon: it opens through regfile.Open, so a
// named pipe at the path is a miss, never a wait, and refuses a file over
// MaxConfigBytes (64 KiB) before the decoder sees it. A hook reaches it
// through index.Wire's Python step, which runs when a Python file is first
// claimed under a root; the registry keeps the step's result by root, so a
// hook process reads the file at most once per root (LANG-REG1); and through
// hook.unlisted, once per session and language, for the line that says why an
// edit's language has no records. It decodes no payload and no tool_input
// span.
// verify.ReadPassed reads a project's passed file (card PYGATE1), which the
// Stop writes beside the index and the checkpoints: the same ground as
// ReadCheckpoints, a file rashomon wrote under the store root, read through
// a limit one byte past MaxPassedBytes (1 KiB), one JSON value and nothing
// after it. Not a closed shape: a key it does not name is read and dropped.
// A hook reaches it through HasPassed, from two Stop steps
// (gateinfer_stop.go, laststop.go) and SessionStart's brief (brief.go). It
// opens through regfile.Open, as ReadIndex and ReadCheckpoints do, so a named
// pipe at the path of any of the three is an error, never a wait. It decodes
// no payload and no tool_input span.
//
// hook.knowDecodeOne decodes rashomon's own knowledge-trust.json under the
// store root (the trust step, rulings 48 and 62), a file only the person's
// own verbs write. ReadKnowBindings reads it through regfile.ReadCapped,
// which refuses it over MaxKnowTrustBytes (4 MiB) before it is read, and a
// named pipe at its path at the open, and decodes a
// closed shape: a field it does not name is refused, one value and nothing
// after it; the bindings inside are decoded only after their HMAC under
// spec-trust.key checks. A hook reaches it at a
// prompt whose index holds a knowledge node (KnowBindingsAt), and at each
// plan check: once in Post.knowRoot, before any run read, and, where that
// finds a binding and the index holds a knowledge node, once more through the
// plan port. It decodes no payload and no tool_input span.
//
// cmd/rashomon.demoHookText and cmd/rashomon.demoInstalledLines are the demo
// verb's two (`rashomon demo`, 2026-12-21). demoHookText decodes the answer a
// hook entry of this same process has just printed into a buffer, to show the
// text a person reads of it, never a payload or a tool_input span.
// demoInstalledLines decodes the scratch settings.json that this process's own
// watch --yes has just written under the verb's scratch directory, to read
// back the eight lines it installed; plain json.Unmarshal into a typed
// struct, a key it does not name dropped, not refused. Only the demo verb
// calls either, and no hook entry does. Both names start with demo so that a
// row cannot cover another function of the same plain name in cmd/rashomon.
//
// learn.screenValues reads the values of an episode row this process has just
// built, before the row is appended. AppendRow calls it, and only the miner
// calls AppendRow, under `rashomon learn mine`; no hook entry does.
//
// internal/graph/index.ReadWorkspace reads .rashomon/workspace.json, a file a
// person writes, through readCapped (MaxConfigBytes, 64 KiB, opened by
// regfile.Open), as ReadConfig does. Only the join of an index build calls it,
// so `rashomon graph index` and the background sync do, and no hook entry.
//
// internal/graph/lexicon.Read reads a repository's .rashomon/lexicon.json, a
// file rashomon graph enrich writes and a person commits: opened through
// regfile.ReadCapped, so a named pipe at the path is a miss, never a wait, and
// refused over MaxFileBytes before the decoder sees it. A prompt hook reads it
// once, where the repository has an index. It decodes no payload and no
// tool_input span.
//
// internal/graph/knowledge.ReadDir reads the row files under a repository's
// .rashomon/knowledge, which an import writes and a clone fills: each through
// regfile.ReadCapped (MaxKnowledgeFileBytes, 16 MiB), so a named pipe is a miss,
// never a wait, and the directory refused over MaxKnowledgeDirBytes (32 MiB) or
// MaxKnowledgeDirFiles (256) before the decoder sees any of it. A prompt whose
// index holds a knowledge node reads it once (cmd/rashomon.knowRowsAt), and so
// does the plan check. It decodes no payload and no tool_input span. The
// package's other four run under `rashomon graph knowledge import` and
// `rashomon learn import` alone, on a source file the person names or the row
// file it would replace, each read under a cap: kept, IsTeamPack, parsePack and
// ParseTruthTable. No hook entry reaches them.
//
// cmd/rashomon.toldIn reads the time and the project of a steer log's lines for
// wrap end, a verb no hook entry reaches.
//
// cmd/rashomon.newRules reads which rules a session of another agent was told,
// from the lines this install wrote for it, so a rule is told once. Its hook runs
// it only for an edit that met a rule. No payload passes through it: the agents'
// own are decoded by their adapters (internal/hookio/codex, cursor, gemini).
//
// Those three adapters' rows are the hooks of other agents, which no Claude Code
// hook entry reaches: each Decode reads its agent's payload once into a closed
// set of fields, and codex.result, cursor.act and cursor.landed read what that
// agent wraps in a value of it (an answer, a command's directory, an output).
// The commands of each read one entry of the agent's own hooks file while
// installing, and no payload. internal/hookio itself, Claude Code's, has none.
//
// The rows with a file name are the MCP server's (`rashomon mcp`). It is a
// process of its own that a client starts and no hook entry reaches, and what
// it decodes is its client's messages, each at most mcpMaxMessage bytes. The file
// is in the row because its functions have plain names, and a row for "call"
// alone would cover a hook's.
var res5Allowed = map[string]bool{"internal/shape.canonical": true, "internal/verify.ReadIndex": true,
	"internal/verify.ReadCheckpoints": true, "internal/learn.decode": true, "internal/learn.decodeActive": true,
	"cmd/rashomon.steerRows": true, "internal/receipt.decodeHead": true, "cmd/rashomon.decodeUnitBrief": true,
	"cmd/rashomon.readConflictBaseHead": true, "cmd/rashomon.readConflictBase": true,
	"internal/graph/index.ReadConfig": true, "internal/verify.ReadPassed": true,
	"internal/hook.knowDecodeOne": true,
	"cmd/rashomon.demoHookText":   true, "cmd/rashomon.demoInstalledLines": true,
	"internal/learn.screenValues": true, "internal/graph/index.ReadWorkspace": true,
	"internal/graph/lexicon.Read": true, "cmd/rashomon.toldIn": true, "cmd/rashomon.newRules": true,
	"internal/graph/knowledge.ReadDir": true, "internal/graph/knowledge.kept": true,
	"internal/graph/knowledge.IsTeamPack": true, "internal/graph/knowledge.parsePack": true,
	"internal/graph/knowledge.ParseTruthTable": true,
	"cmd/rashomon/mcp.go.answer":               true, "cmd/rashomon/mcp.go.dispatch": true, "cmd/rashomon/mcp.go.dispatchLegacy": true,
	"cmd/rashomon/mcp.go.mcpCheckMeta": true, "cmd/rashomon/mcp.go.named": true,
	"cmd/rashomon/mcp_tools.go.call": true, "cmd/rashomon/mcp_tools.go.mcpArgs": true,
	"internal/hookio/codex.Decode": true, "internal/hookio/codex.result": true, "internal/hookio/codex.commands": true,
	"internal/hookio/cursor.Decode": true, "internal/hookio/cursor.act": true, "internal/hookio/cursor.landed": true,
	"internal/hookio/cursor.commands": true,
	"internal/hookio/gemini.Decode":   true, "internal/hookio/gemini.commands": true}

// TestRES5_PayloadScannedOnce: each hook process reads its payload once, in
// hookio.Intake or IntakeStream, and locates fields rather than decoding
// them. No hook-path package calls
// json.Unmarshal or builds a json.Decoder, so neither the raw payload nor a
// tool_input span is decoded again into any, map[string]json.RawMessage or
// another map; the exceptions are named in res5Allowed. Break: restore the
// second decode of the payload for backgroundTaskId, and this names it.
func TestRES5_PayloadScannedOnce(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	scanned := 0
	for _, dir := range res5Dirs {
		if _, err := os.Stat(filepath.Join(root, dir)); os.IsNotExist(err) {
			t.Logf("%s: not on this tree", dir)
			continue
		}
		err := filepath.WalkDir(filepath.Join(root, dir), func(f string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() || !strings.HasSuffix(f, ".go") || strings.HasSuffix(f, "_test.go") {
				return err
			}
			rel, err := filepath.Rel(root, f)
			if err != nil {
				return err
			}
			scanned++
			for _, d := range decodesIn(t, f) {
				if !res5Allowed[filepath.ToSlash(filepath.Dir(rel))+"."+d.fn] && !res5Allowed[filepath.ToSlash(rel)+"."+d.fn] {
					t.Errorf("%s:%d: %s in %s decodes JSON on a hook path; read spans from hookio instead", rel, d.line, d.call, d.fn)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned < 20 {
		t.Fatalf("scanned %d files: the package list no longer matches the tree", scanned)
	}
}

type decode struct {
	fn, call string
	line     int
}

// decodesIn lists the calls to encoding/json's Unmarshal and NewDecoder in
// one file, under whatever name the file imports the package as.
func decodesIn(t *testing.T, path string) []decode {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	name := ""
	for _, imp := range f.Imports {
		if p, err := strconv.Unquote(imp.Path.Value); err == nil && p == "encoding/json" {
			name = "json"
			if imp.Name != nil {
				name = imp.Name.Name
			}
		}
	}
	if name == "" {
		return nil
	}
	var out []decode
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == name && (sel.Sel.Name == "Unmarshal" || sel.Sel.Name == "NewDecoder") {
				out = append(out, decode{fn: fn.Name.Name, call: name + "." + sel.Sel.Name, line: fset.Position(call.Pos()).Line})
			}
			return true
		})
	}
	return out
}
