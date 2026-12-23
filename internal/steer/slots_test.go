package steer

import (
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// TestSlotsOf_MatchesTheSpecExample: a regression-location Message built
// from the spec example's values writes the example line's slots byte for
// byte, keys sorted (tech 4.2.3): the gate as its raw value, never the
// quoted text it renders as, numbers as numbers, and the path list as
// `paths` and `more` (card 2.2 R10, A2).
func TestSlotsOf_MatchesTheSpecExample(t *testing.T) {
	m, err := render.New(pattern.RegressionLocation, render.RegressionLocationBinding{
		Gate: "go test", Minutes: 6, Exit: 1,
		Paths: slot.NewPathList([]slot.Path{"internal/a.go", "internal/b.go"}, 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := slotsOf(m)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"exit":1,"gate":"go test","minutes":6,"more":0,"paths":["internal/a.go","internal/b.go"]}`
	if string(b) != want {
		t.Errorf("slots = %s, want %s", b, want)
	}
	if got, err := slotsOf(render.Message{}); err != nil || len(got) != 0 {
		t.Errorf("the zero Message's slots = %v, %v, want none", got, err)
	}
}

// TestSlotsOf_EverySlotTypeHasARow: every type in package slot that
// implements its sealed Value (a bind method) stands in exactly one of two
// tables: a sample that writes valid JSON under its own name, or a type a
// steer line refuses, with its reason, for which slotsFrom gives errSlot.
// So a slot type neither table knows fails this test instead of reaching a
// line as a silent string. Two slots that would write one key refuse the
// set.
func TestSlotsOf_EverySlotTypeHasARow(t *testing.T) {
	samples := map[string]slot.Value{
		"Program":   slot.Program("aws"),
		"Gate":      slot.Gate("go test"),
		"Mechanism": slot.Mechanism("AWS_PROFILE"),
		"Approved":  slot.Approved("use the staging profile"),
		"Count":     slot.Count(3),
		"Exit":      slot.Exit(-2),
		"Minutes":   slot.Minutes(6),
		"TaskID":    slot.TaskID("7"),
		"AgentType": slot.AgentType("reviewer"),
		"RuleID":    slot.RuleID("no-shell-true"),
		"Model":     slot.Model("claude-sonnet-5[1m]"),
		"USD":       slot.USD(1.5),
		"Date":      slot.Date("2026-10-27"),
		"Path":      slot.Path("internal/a.go"),
		"PathList":  slot.NewPathList([]slot.Path{"a.go"}, 2),
		"Enum":      slot.NewEnum(slot.EnumGateKinds, "test, build or lint"),
		"FactValue": slot.FactValue{Kind: slot.FactAWSRegion, Value: "us-east-1"},
		"PathSet":   slot.NewPathSet([]slot.Path{"a.go"}, 2, 1),
		"RuleRefs": slot.NewRuleRefs([]slot.RuleRef{
			{ID: "conv-errors", Trust: slot.NewEnum(slot.EnumTrust, "trusted"), Why: "errors are wrapped"},
			{ID: "no-init", Trust: slot.NewEnum(slot.EnumTrust, "managed")},
		}, 0, 2, 1),
		"GateRefs": slot.NewGateRefs([]slot.GateRef{{Words: "go test", Trust: slot.NewEnum(slot.EnumTrust, "trusted")}}, 0, 2),
		"EnumList": slot.NewEnumList(slot.EnumEvidenceKinds, []string{"cross_check", "judgment_disclosed"}),
		"LessonID": slot.LessonID("go-test-cwd"),
		"SymbolFacts": slot.NewSymbolFacts([]slot.SymbolFact{
			{Name: "CountRows", Dir: "internal/a", Callers: 2, Packages: 2},
		}, 1),
		// The record form: the plain form, the person's words, is refused
		// (TestCSL1_ALineRecordsTheKeyedFormAndNeverTheWords).
		"Said":        slot.NewSaidDigest("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", 57, "", 0),
		"RelPath":     slot.RelPath("../acme-ops/jobs/purge.py"),
		"Ident":       slot.Ident("public.sessions"),
		"KnowledgeID": slot.KnowledgeID("les:INC-212"),
		"Revision":    slot.Revision("C1+ov16"),
		// By name: by its path it is refused (TestSelf_ALineHoldsNoPath).
		"Self": slot.SelfName,
		"GraphLine": slot.NewTableLine(slot.TableFact{Table: "public.sessions", Writers: []slot.Ident{"purge.run"},
			Lessons: []slot.KnowledgeID{"les:INC-212"}}),
	}
	want := map[string]string{
		"Program": `"aws"`, "Gate": `"go test"`, "Mechanism": `"AWS_PROFILE"`, "Approved": `"use the staging profile"`,
		"Count": `3`, "Exit": `-2`, "Minutes": `6`, "TaskID": `"7"`, "AgentType": `"reviewer"`, "RuleID": `"no-shell-true"`,
		"Model": `"claude-sonnet-5[1m]"`, "USD": `1.50`, "Date": `"2026-10-27"`, "Path": `"internal/a.go"`,
		"PathList": `["a.go"]`, "Enum": `"test, build or lint"`, "FactValue": `"us-east-1"`,
		"PathSet":     `{"earlier":1,"items":["a.go"],"more":2}`,
		"RuleRefs":    `{"earlier":2,"ids":["conv-errors","no-init"],"more":0,"trust":["trusted","managed"],"why":["errors are wrapped",""],"withheld":1}`,
		"GateRefs":    `{"gates":["go test"],"learned":2,"more":0,"trust":["trusted"]}`,
		"EnumList":    `["cross_check","judgment_disclosed"]`,
		"LessonID":    `"go-test-cwd"`,
		"SymbolFacts": `{"callers":[2],"dirs":["internal/a"],"more":1,"names":["CountRows"],"packages":[2]}`,
		"Said":        `{"bytes":57,"digest":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","restates_bytes":0,"restates_digest":""}`,
		"RelPath":     `"../acme-ops/jobs/purge.py"`,
		"Ident":       `"public.sessions"`,
		"KnowledgeID": `"les:INC-212"`,
		"Revision":    `"C1+ov16"`,
		"Self":        `"rashomon"`,
		"GraphLine": `{"calls":[],"clause":"","consumers":[],"counts":{"calls":0,"consts":0,"consumers":0,"imports":0,"lessons":0,"names":0,"readers":0,"reads":0,"records":0,"writers":0,"writes":0},` +
			`"digest":"","id":"","imports":[],"kind":"table","lessons":["les:INC-212"],"names":[],"path":"","readers":[],"reads":[],"records":[],"role":"","source":"","source_digest":"","table":"public.sessions","writers":["purge.run"],"writes":[]}`,
	}
	// The slot types a steer line refuses, each with its reason: slotsFrom
	// gives errSlot, so a line that would hold one is refused whole.
	refused := map[string]slot.Value{
		// The caller note's names. Its record form binds the two counts
		// alone (BlastCallersRecordBinding), so no steer line holds them.
		"IdentList": slot.NewIdentList([]slot.Ident{"purge.run"}, 2),
	}
	for _, name := range slotTypes(t) {
		v, sampled := samples[name]
		rv, isRefused := refused[name]
		switch {
		case sampled && isRefused:
			t.Errorf("slot.%s has a sample and a row in the refused table: keep one", name)
			continue
		case !sampled && !isRefused:
			t.Errorf("slot.%s implements Value and has no row in slotsOf's test: add its sample and its JSON form, or a row in the refused table with its reason", name)
			continue
		case isRefused:
			if _, err := slotsFrom([]render.Slot{{Name: "s", Value: rv}}); !errors.Is(err, errSlot) {
				t.Errorf("slot.%s is in the refused table and slotsFrom gives %v, want errSlot", name, err)
			}
			continue
		}
		got, err := slotsFrom([]render.Slot{{Name: "s", Value: v}})
		if err != nil {
			t.Errorf("slot.%s: %v", name, err)
			continue
		}
		if string(got["s"]) != want[name] || !json.Valid(got["s"]) {
			t.Errorf("slot.%s writes %s, want %s", name, got["s"], want[name])
		}
		if name == "PathList" && string(got["more"]) != "2" {
			t.Errorf("a path list writes more = %s, want 2", got["more"])
		}
	}
	if _, err := slotsFrom([]render.Slot{{Name: "more", Value: slot.Count(1)}, {Name: "paths", Value: slot.NewPathList([]slot.Path{"a.go"}, 0)}}); err == nil {
		t.Error("a slot named more beside a path list was written over")
	}
	if _, err := slotsFrom([]render.Slot{{Name: "s", Value: nil}}); err == nil {
		t.Error("a nil slot value was written")
	}
}

// TestSelf_ALineHoldsNoPath: the binary's path names the person's home
// folder, so a line that would hold it is refused whole; the finding's Record
// carries the command by name.
func TestSelf_ALineHoldsNoPath(t *testing.T) {
	if got, err := slotsFrom([]render.Slot{{Name: "s", Value: slot.Self("/Users/jo/bin/rashomon")}}); !errors.Is(err, errSlot) {
		t.Errorf("slots %v, error %v, want errSlot", got, err)
	}
}

// slotTypes is every type package slot gives a bind method: the sealed
// Value's implementations.
func slotTypes(t *testing.T) []string {
	t.Helper()
	dir := filepath.Join("render", "slot")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	fset := token.NewFileSet()
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Name.Name != "bind" {
				continue
			}
			if id, ok := fn.Recv.List[0].Type.(*ast.Ident); ok {
				seen[id.Name] = true
			}
		}
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) < 17 {
		t.Fatalf("found %d slot types, want at least the 17 this test knows: %v", len(names), names)
	}
	return names
}

// TestPW1b3_TheLineHoldsCountedSymbolsAsACount: at record scope v4 the steer
// line's symbols slot is the record form (Counted), so it holds the count
// and no name or directory: the names are the request's words. Break: write
// the items of a counted slot, or drop more.
func TestPW1b3_TheLineHoldsCountedSymbolsAsACount(t *testing.T) {
	sf := slot.NewSymbolFacts([]slot.SymbolFact{{Name: "CountRows", Dir: "internal/a", Callers: 2, Packages: 2}}, 1)
	got, err := slotsFrom([]render.Slot{{Name: "symbols", Value: sf.Counted()}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"callers":[],"dirs":[],"more":2,"names":[],"packages":[]}`; string(got["symbols"]) != want {
		t.Errorf("the counted symbols write %s, want %s", got["symbols"], want)
	}
}
