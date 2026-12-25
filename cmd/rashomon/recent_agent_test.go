package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// declareRashomon records a call that ran rashomon, stamped at, in the store
// at root, as the hook records an agent's.
func declareRashomon(t *testing.T, root string, at time.Time) {
	t.Helper()
	st, err := store.OpenExisting(root)
	if err != nil {
		t.Fatal(err)
	}
	program := "rashomon"
	d := store.Declaration{Type: store.TypeDeclaration, SchemaVersion: store.SchemaVersion, RecordedAtMS: at.UnixMilli(),
		ToolUseID: "toolu_sg2", SessionID: "sess-sg2", ToolName: "Bash"}
	d.Shape.Program = &program
	if err := st.AppendDeclaration(d); err != nil {
		t.Fatal(err)
	}
}

// recentRefusal is how a guarded command's second refusal ends.
func recentRefusal(command, nothing string) string {
	return ", so only you can run it, in a terminal outside your agent: `rashomon " + command + "`. Nothing was " + nothing +
		". (A tool call naming rashomon was recorded in the last 120 s.)"
}

// TestSG2_ARecentCallRefusesTheGuardedCommands: with no agent's variable set,
// a call that ran rashomon seconds ago has each command refuse, in the words
// of its first refusal, and change nothing.
func TestSG2_ARecentCallRefusesTheGuardedCommands(t *testing.T) {
	root, cfg, _ := agentHere(t)
	declareRashomon(t, root, time.Now())
	pack := filepath.Join(t.TempDir(), "pack")
	before := treeState(t, root, cfg)
	for _, c := range []struct {
		args          []string
		want, nothing string
	}{
		{[]string{"detach"}, "detach", "written"},
		{[]string{"pause"}, "pause", "written"},
		{[]string{"resume"}, "resume", "written"},
		{[]string{"purge", "--yes"}, "purge", "removed"},
		{[]string{"purge", "--binary"}, "purge --binary", "removed"},
		{[]string{"steer", "off"}, "steer off --user", "written"},
		{[]string{"steer", "on", "--repair"}, "steer on --repair", "written"},
		{[]string{"summary", "off"}, "summary off --user", "written"},
		{[]string{"edit-marks", "off"}, "edit-marks off", "written"},
		{[]string{"bodies", "on"}, "bodies on", "written"},
		{[]string{"audit", "--keep"}, "audit --keep", "kept"},
		{[]string{"learn", "off"}, "learn off --user", "written"},
		{[]string{"learn", "mine"}, "learn mine", "written"},
		{[]string{"learn", "propose"}, "learn propose", "written"},
		{[]string{"learn", "ingest"}, "learn ingest", "changed"},
		{[]string{"learn", "replay", "--label", pack}, "learn replay --label", "written"},
		{[]string{"diagnose", "--out-pack", pack}, "diagnose --out-pack", "written"},
		{[]string{"graph", "knowledge", "trust", "--all"}, "graph knowledge trust --all", "written"},
		{[]string{"graph", "knowledge", "untrust", "k1"}, "graph knowledge untrust k1", "written"},
	} {
		var stdout, stderr bytes.Buffer
		code := run(c.args, nil, &stdout, &stderr)
		if want := recentRefusal(c.want, c.nothing); code != exitFail || stdout.Len() != 0 || !strings.Contains(stderr.String(), want) {
			t.Errorf("rashomon %s: exit %d, stdout %q, stderr %q; want %q", strings.Join(c.args, " "), code, stdout.String(), stderr.String(), want)
		}
	}
	if after := treeState(t, root, cfg); after != before {
		t.Errorf("a refused command changed the store or settings.json:\n%s\nwas:\n%s", after, before)
	}
}

// TestSG2_ARecentCallRefusesTheConsentScreen: askConsent, which watch and
// consent share, prints the screen and then refuses, --yes given or not.
func TestSG2_ARecentCallRefusesTheConsentScreen(t *testing.T) {
	root, _, _ := agentHere(t)
	declareRashomon(t, root, time.Now())
	for _, verb := range []string{"watch", "consent"} {
		var out bytes.Buffer
		ans, err := askConsent(verb, []byte("screen\n"), true, false, workTreeQuestion{}, &out)
		if err == nil || ans != nil {
			t.Fatalf("%s: answers %v, error %v; want a refusal", verb, ans, err)
		}
		if want := recentRefusal(verb, "written"+refusalLeaves(verb)); !strings.Contains(err.Error(), want) {
			t.Errorf("%s: the refusal is %q, want %q", verb, err, want)
		}
		if out.String() != "screen\n" {
			t.Errorf("%s: printed %q before the refusal it speaks of", verb, out.String())
		}
	}
}

// TestSG2_AnOldCallLeavesThePersonsCommand: the same call, past the window,
// refuses nothing: pause and resume run for the person.
func TestSG2_AnOldCallLeavesThePersonsCommand(t *testing.T) {
	root, _, _ := agentHere(t)
	declareRashomon(t, root, time.Now().Add(-3*time.Minute))
	for _, verb := range []string{"pause", "resume"} {
		var out bytes.Buffer
		if code := run([]string{verb}, nil, &out, &out); code != exitOK {
			t.Errorf("%s: exit %d, %s", verb, code, out.String())
		}
	}
}

// TestSG2_EveryGuardHasItsSecondCheck: each function that refuses on an
// agent's variable refuses on a recent declaration too, once for each guard
// it holds, so a guard added with the first check alone fails here.
func TestSG2_EveryGuardHasItsSecondCheck(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	second := map[string]bool{"refuseRecent": true, "personsRoot": true, "refuseRecentScreen": true}
	fset, total := token.NewFileSet(), 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || name == "recent_agent.go" {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			guards, checks := 0, 0
			ast.Inspect(decl, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				switch fn := call.Fun.(type) {
				case *ast.SelectorExpr:
					if x, ok := fn.X.(*ast.Ident); ok && x.Name == "selfguard" && fn.Sel.Name == "Refusal" {
						guards++
					}
				case *ast.Ident:
					if second[fn.Name] {
						checks++
					}
				}
				return true
			})
			if guards != checks {
				t.Errorf("%s: %d refusals on an agent's variable, %d on a recent declaration", fset.Position(decl.Pos()), guards, checks)
			}
			total += checks
		}
	}
	if total != 30 {
		t.Errorf("found %d second checks, want the 30 guards TestAGRF1 counts", total)
	}
}
