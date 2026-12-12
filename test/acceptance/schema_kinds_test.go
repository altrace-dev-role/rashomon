package acceptance

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// unwrittenKinds are the kinds store.AcceptsKind reads that no writer
// stamps: the 1.2.0 kinds frozen in internal/store/kinds.go ahead of their
// writers, each of which lands with its own change. The schema publishes no
// def for them, since there is no record to describe; the change that adds
// a kind's writer adds its def and drops it from here, or
// TestStoreSchemaHasADefForEveryWrittenKind fails.
var unwrittenKinds = []string{
	store.TypeSession, store.TypePrompt, store.TypeTurnEnd, store.TypeTurnCost, store.TypeHuman,
	store.TypeSubagent, store.TypeBatch, store.TypeTask, store.TypeCompact, store.TypeInstructions,
	store.TypeModel, store.TypeWriteObserved,
}

// TestStoreSchemaHasADefForEveryWrittenKind: every kind the store accepts
// (the keys of kindVersion, read from internal/store's source, which
// AcceptsKind and so AppendRecord read) and some writer stamps on a record
// has a def the schema's oneOf names, whose type is that kind; and every
// kind it accepts that no writer stamps is in unwrittenKinds. A validator
// built from a schema without the def rejects every record of the kind.
// Break: drop the verify def's oneOf entry, and the checkpoint the Stop
// appends, which a commit receipt digests, is named.
func TestStoreSchemaHasADefForEveryWrittenKind(t *testing.T) {
	schema := readSchema(t)
	refs := map[string]bool{}
	for _, e := range toAnySlice(schema["oneOf"]) {
		ref, _ := e.(map[string]any)["$ref"].(string)
		if kind, ok := strings.CutPrefix(ref, "#/$defs/"); ok {
			refs[kind] = true
		}
	}
	accepted := acceptedKinds(t)
	writers := kindWriters(t, slices.Collect(maps.Keys(accepted)))
	for _, name := range slices.Sorted(maps.Keys(accepted)) {
		kind, writer := accepted[name], writers[name]
		unwritten := slices.Contains(unwrittenKinds, kind)
		switch {
		case unwritten && writer != "":
			t.Errorf("unwrittenKinds lists %q, and %s writes it: publish its def and drop it from the list", kind, writer)
		case unwritten && refs[kind]:
			t.Errorf("unwrittenKinds lists %q, and %s's oneOf names a def for it", kind, schemaPath)
		case unwritten:
		case writer == "":
			t.Errorf("the store accepts %q (store.%s) and no writer stamps it: list it in unwrittenKinds", kind, name)
		case !refs[kind]:
			t.Errorf("the store accepts %q (store.%s) and %s writes it, and %s's oneOf names no $defs/%s, "+
				"so a validator built from the schema rejects every such record", kind, name, writer, schemaPath, kind)
		default:
			typ, _ := pointerNode(schema, "/$defs/"+kind+"/properties/type/enum").([]any)
			if !slices.Equal(typ, []any{kind}) {
				t.Errorf("$defs/%s's type enum is %v, want [%q]", kind, typ, kind)
			}
		}
	}
	for _, kind := range unwrittenKinds {
		if !slices.Contains(slices.Collect(maps.Values(accepted)), kind) {
			t.Errorf("unwrittenKinds lists %q, which the store does not accept", kind)
		}
	}
}

// acceptedKinds is kindVersion's keys, by constant name, with the kind each
// names: read from internal/store's source, since the map is unexported, and
// checked against store.AcceptsKind at the version store.KindVersion gives.
func acceptedKinds(t *testing.T) map[string]string {
	t.Helper()
	consts, keys := map[string]string{}, []string(nil)
	dir := filepath.Join(moduleRoot, "internal", "store")
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			vs, ok := n.(*ast.ValueSpec)
			if !ok {
				return true
			}
			for i, id := range vs.Names {
				if i >= len(vs.Values) {
					break
				}
				if lit, ok := vs.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					consts[id.Name], _ = strconv.Unquote(lit.Value)
				}
				if cl, ok := vs.Values[i].(*ast.CompositeLit); ok && id.Name == "kindVersion" {
					for _, e := range cl.Elts {
						if kv, ok := e.(*ast.KeyValueExpr); ok {
							keys = append(keys, kv.Key.(*ast.Ident).Name)
						}
					}
				}
			}
			return true
		})
	}
	if len(keys) == 0 {
		t.Fatalf("no kindVersion map literal under %s", dir)
	}
	out := map[string]string{}
	for _, name := range keys {
		kind := consts[name]
		v, ok := store.KindVersion(kind)
		if !ok || !store.AcceptsKind(kind, v) {
			t.Errorf("kindVersion's key %s is %q, which store.AcceptsKind does not read at its version", name, kind)
		}
		out[name] = kind
	}
	return out
}

// kindWriters is, for each kind constant in names, the first non-test Go
// file of the module that stamps it on a record, as file:line, or "": a
// composite literal's `Type: store.X` (or `Type: X` in the store) or an
// assignment `r.Type = X`, `r.Type, r.SchemaVersion = X, ...`. A comparison
// (`r.Type == X`, `!=`) is a read, not a writer.
func kindWriters(t *testing.T, names []string) map[string]string {
	t.Helper()
	writer := regexp.MustCompile(`(?:Type:\s*|\.Type(?:\s*,\s*[\w.]+)*\s*=\s*)(?:store\.)?(Type\w+)\b`)
	out := map[string]string{}
	err := filepath.WalkDir(moduleRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p != moduleRoot && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		body, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, m := range writer.FindAllSubmatchIndex(body, -1) {
			if n := string(body[m[2]:m[3]]); slices.Contains(names, n) && out[n] == "" {
				rel, _ := filepath.Rel(moduleRoot, p)
				out[n] = fmt.Sprintf("%s:%d", rel, 1+strings.Count(string(body[:m[0]]), "\n"))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// verifyEnums is every enum the verify def publishes that the type,
// schema_version, reason and state rows of schemaVocabularies do not
// compare, each with the code list it must equal and whether it offers null.
func verifyEnums() []enumRow {
	var components []string
	typ := reflect.TypeFor[verify.PracticeComponents]()
	for i := range typ.NumField() {
		components = append(components, typ.Field(i).Tag.Get("json"))
	}
	const p = "/$defs/verify/properties/"
	return []enumRow{
		// cmd/rashomon/recap_stop.go:88, the one checkpoint writer.
		{p + "point", "the recap's Stop point, verify.PointStop", []string{verify.PointStop}, false},
		{p + "spec_trust", "spec.Trusts, of which Compiled.Trust is the lowest of its sources'", wordsOf(spec.Trusts), true},
		{p + "recording", "verify.Complete and verify.Incomplete", wordsOf([]verify.Recording{verify.Complete, verify.Incomplete}), false},
		{p + "gates/items/properties/kind", "shape.RunnerKinds() and custom (internal/spec/parse.go's gateKinds)",
			append(shape.RunnerKinds(), "custom"), false},
		// sourceDeclared and sourceCICommands (internal/verify/declared.go:20),
		// sourceLearned (gates.go:17) and SourceInferred.
		{p + "gates/items/properties/source", "verify's gate sources",
			[]string{"declared", "ci_commands", "learned", verify.SourceInferred}, false},
		{p + "claims/items/properties/source", "verify's ClaimSource constants", wordsOf([]verify.ClaimSource{
			verify.SourceFinalMessage, verify.SourceSubagentStop, verify.SourceHandback}), false},
		{p + "claims/items/properties/class", "verify.ClaimClasses", wordsOf(verify.ClaimClasses), false},
		{p + "claims/items/properties/verdict", "verify.States and verify.NoGateKnown",
			append(wordsOf(verify.States), string(verify.NoGateKnown)), false},
		{p + "spec_verdicts/items/properties/kind", "spec.RuleKinds", wordsOf(spec.RuleKinds), false},
		{p + "spec_verdicts/items/properties/verdict", "verify's RuleVerdictValue constants", wordsOf([]verify.RuleVerdictValue{
			verify.NoRecordedViolation, verify.RuleUnknown, verify.Insufficient, verify.Violation}), false},
		{p + "integrity/properties/unresolved/items/properties/check", "verify.IntegrityKinds", wordsOf(verify.IntegrityKinds), false},
		{p + "practice/properties/practice_version", "verify.PracticeVersion", []string{strconv.Itoa(verify.PracticeVersion)}, false},
		{p + "practice/properties/not_applicable/items", "verify.PracticeComponents' json names", components, false},
	}
}

// TestStoreSchemaVerifyEnumsAreTheirCodeLists: each closed vocabulary of the
// verify def equals its code list both ways, null included, and every enum
// the def publishes is compared, here or by a schemaVocabularies row. Break:
// drop store_touched from the integrity check enum, and its row names it.
func TestStoreSchemaVerifyEnumsAreTheirCodeLists(t *testing.T) {
	schema := readSchema(t)
	rows := verifyEnums()
	want := []string{"/$defs/verify/properties/type", "/$defs/verify/properties/schema_version",
		"/$defs/verify/properties/gates/items/properties/reason", "/$defs/verify/properties/gates/items/properties/state"}
	for _, r := range rows {
		want = append(want, r.path)
	}
	var found []string
	var walk func(node any, path string)
	walk = func(node any, path string) {
		v, _ := node.(map[string]any)
		if _, ok := v["enum"]; ok {
			found = append(found, path)
		}
		for k, child := range v {
			walk(child, path+"/"+k)
		}
	}
	walk(pointerNode(schema, "/$defs/verify"), "/$defs/verify")
	if slices.Sort(found); !slices.Equal(found, slices.Sorted(slices.Values(want))) {
		t.Errorf("the verify def publishes enums at %q, want %q: compare a new one", found, slices.Sorted(slices.Values(want)))
	}
	for _, r := range rows {
		node, _ := pointerNode(schema, r.path).(map[string]any)
		got, null := map[string]bool{}, false
		for _, w := range toAnySlice(node["enum"]) {
			if s, ok := enumWord(w); ok {
				got[s] = true
			}
			null = null || w == nil
		}
		code := map[string]bool{}
		for _, w := range r.code {
			code[w] = true
		}
		if !maps.Equal(got, code) || null != r.nullable {
			t.Errorf("the enum at %s offers %v, null %v; %s is %v, null %v",
				r.path, slices.Sorted(maps.Keys(got)), null, r.from, r.code, r.nullable)
		}
	}
}

// TestStoreSchemaVerifyDefTakesACheckpoint: checkpoints the package builds
// conform to the verify def -- a turn with every list filled, the same turn
// cut to the budget with its practice gone, and the record a real Stop
// appends -- by conforms, which reads type, enum, required,
// additionalProperties, properties and items. The two built ones take by
// hand the pins only a Stop gives a checkpoint (pinStop). The validator is
// held to rejecting a key dropped, a key added and a word outside an enum,
// so a pass is not one that reads nothing.
func TestStoreSchemaVerifyDefTakesACheckpoint(t *testing.T) {
	def := pointerNode(readSchema(t), "/$defs/verify")
	now := time.UnixMilli(1_700_000_000_000)
	full := verify.Cut(fullSnapshot(1), now)
	cut := verify.Cut(fullSnapshot(200), now)
	if !cut.Truncated || cut.Practice != nil || cut.GatesOmitted == 0 {
		t.Fatalf("the 200-gate checkpoint is truncated %v, practice %v, gates omitted %d: want it cut",
			cut.Truncated, cut.Practice, cut.GatesOmitted)
	}
	var records []string
	for _, cp := range []verify.Checkpoint{full, cut} {
		seq := int64(12)
		cp.SetSeq(&seq)
		pinStop(&cp)
		b, err := json.Marshal(&cp)
		if err != nil {
			t.Fatal(err)
		}
		records = append(records, string(b))
	}
	e := newEnv(t)
	e.watched(testSession)
	e.greenTurn(t, "prompt-1")
	e.mustSpeak(stopEvent("Stop", "All 42 tests pass.", e.cwd))
	for _, r := range e.checkpoints() {
		records = append(records, r.raw)
	}
	if len(records) != 3 {
		t.Fatalf("%d checkpoints, want the two built and the Stop's one", len(records))
	}
	for i, raw := range records {
		var v any
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			t.Fatal(err)
		}
		for _, p := range conforms(def, v, "") {
			t.Errorf("checkpoint %d: %s\n%s", i, p, raw)
		}
	}
	var v map[string]any
	_ = json.Unmarshal([]byte(records[0]), &v)
	broken := []func(m map[string]any){
		func(m map[string]any) { delete(m, "truncated") },
		func(m map[string]any) { m["extra"] = 1 },
		func(m map[string]any) { m["gates"].([]any)[0].(map[string]any)["state"] = "purple" },
		func(m map[string]any) {
			delete(m["integrity"].(map[string]any)["unresolved"].([]any)[0].(map[string]any), "marker")
		},
	}
	for i, br := range broken {
		m := copySchema(t, v)
		br(m)
		if len(conforms(def, m, "")) == 0 {
			t.Errorf("break %d leaves a checkpoint the def still takes", i)
		}
	}
}

// fullSnapshot is a Stop snapshot with every list the checkpoint keeps
// filled: n green gates and a backgrounded one, a claim, a rule verdict,
// two unresolved checks (one a store_touched with its path), and a practice.
func fullSnapshot(n int) verify.Snapshot {
	prompt, score := "prompt-1", 80
	snap := verify.Snapshot{VerifyVersion: verify.Version, RulesVersion: verify.RulesVersion,
		PracticeVersion: verify.PracticeVersion,
		Point:           verify.Point{Kind: verify.PointStop, Seq: 11, SessionID: testSession, PromptID: &prompt},
		Recording:       verify.Complete, ProjectRoot: "/home/u/proj",
		Spec: &verify.SpecInfo{Path: "spec.json", Digest: "sha256:" + strings.Repeat("0", 64), Trust: spec.Trusted},
		Claims: []verify.ClaimVerdict{{Source: verify.SourceFinalMessage, Class: verify.ClaimTestsPass, Strict: true,
			Verdict: verify.Verdict(verify.Green), Gates: []verify.SlotID{"learned:test:go@."},
			QuoteHMAC: verify.QuoteHMAC(verify.QuoteHMACPrefix + strings.Repeat("ab", 32))}},
		SpecVerdicts: []verify.RuleVerdict{{Rule: "no-skip", Kind: spec.ForbidCode, Verdict: verify.Violation,
			Seqs: []int64{4}, HardControl: "the spec's own words"}},
		Integrity: verify.Integrity{Unresolved: []verify.IntegrityEntry{
			{Check: verify.SkipAdded, Marker: "go.t_skip", Seq: 4},
			{Check: verify.StoreTouched, Marker: "store", Seq: 6, Path: ".claude/rashomon/x"}},
			Counts: verify.IntegrityCounts{TestsDelta: -1, SkipsAdded: 1}, UnknownMarks: 1},
		Practice: &verify.Practice{Version: verify.PracticeVersion, Score: &score,
			Components: verify.PracticeComponents{Gates: 1, Claims: 0.5}, NotApplicable: []string{"spec"}},
	}
	for i := range n {
		snap.Gates = append(snap.Gates, verify.GateState{Gate: fmt.Sprintf("learned:test:go@d%d", i), Kind: "test",
			Family: fmt.Sprintf("go@d%d", i), Source: "learned", Required: true, State: verify.Green, Reason: verify.OK,
			LastRun: &verify.RunRef{Seq: 3}, LastGreen: &verify.RunRef{Seq: 3}, LastWrite: &verify.WriteRef{Seq: 2}})
	}
	snap.Gates = append(snap.Gates, verify.GateState{Gate: "learned:test:npm@.", Kind: "test", Family: "npm@.",
		Source: "learned", State: verify.Backgrounded, Reason: verify.BackgroundLaunch, LastRun: &verify.RunRef{Seq: 5}})
	return snap
}

// pinStop gives a built checkpoint what only a Stop gives one (card RC-8):
// the stop object, which Cut copies from a snapshot EvaluateStop built and
// fullSnapshot's literal cannot hold, and on its first green gate a tree pin
// with every key of its state set, so that conforms reads each key the pins
// can carry.
func pinStop(cp *verify.Checkpoint) {
	inferred := verify.InferredPin{Argv: strings.Repeat("ab", 32), Learned: true, Pending: true}
	cp.Stop = &verify.StopPins{Row: string(verify.RowVerified), Inferred: &inferred, Indexed: true}
	state := verify.StatePin{Changed: 1, Gone: 1, IgnoredChanged: 1, IgnoredGone: 1, Skipped: 1, SkippedRun: 1, SkippedNow: 1, CallSame: true}
	for i := range cp.Gates {
		if cp.Gates[i].State == verify.Green {
			cp.Gates[i].Tree = &verify.TreePin{State: &state, Bound: "met"}
			return
		}
	}
}

// conforms lists where v breaks the schema node s, under the keywords the
// store schema's record defs use: type, enum, required,
// additionalProperties false, properties and items.
func conforms(s any, v any, at string) []string {
	node, _ := s.(map[string]any)
	if node == nil {
		return []string{at + ": no schema"}
	}
	jt := jsonType(v)
	if types := schemaTypes(node["type"]); types != nil && !slices.Contains(types, jt) &&
		!(jt == "integer" && slices.Contains(types, "number")) {
		return []string{fmt.Sprintf("%s: a %s, want %v", at, jt, types)}
	}
	if enum, ok := node["enum"].([]any); ok && !slices.Contains(enum, v) {
		return []string{fmt.Sprintf("%s: %v is not in %v", at, v, enum)}
	}
	var out []string
	switch v := v.(type) {
	case map[string]any:
		props, _ := node["properties"].(map[string]any)
		for _, k := range toAnySlice(node["required"]) {
			if _, ok := v[k.(string)]; !ok {
				out = append(out, fmt.Sprintf("%s: no %q, which is required", at, k))
			}
		}
		for _, k := range slices.Sorted(maps.Keys(v)) {
			child, ok := props[k]
			if !ok && node["additionalProperties"] == false {
				out = append(out, fmt.Sprintf("%s: %q is not declared", at, k))
				continue
			}
			if ok {
				out = append(out, conforms(child, v[k], at+"/"+k)...)
			}
		}
	case []any:
		if items, ok := node["items"]; ok {
			for i, e := range v {
				out = append(out, conforms(items, e, at+"/"+strconv.Itoa(i))...)
			}
		}
	}
	return out
}

// schemaTypes is a type keyword as a list, nil without one.
func schemaTypes(t any) []string {
	switch t := t.(type) {
	case string:
		return []string{t}
	case []any:
		var out []string
		for _, s := range t {
			out = append(out, s.(string))
		}
		return out
	}
	return nil
}

// jsonType is the JSON Schema type of a decoded value; a whole number is an
// integer, which a number also admits (as the schema reads them).
func jsonType(v any) string {
	switch v := v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case float64:
		if v == float64(int64(v)) {
			return "integer"
		}
		return "number"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return "unknown"
}
