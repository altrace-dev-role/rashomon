package diagnose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// compiled is a finding as a compiler decodes it, by the names in the JSON.
type compiled struct {
	ID, Bucket string
	Gate       *spec.Gate
	Rule       *spec.Rule
	Preview    *struct {
		Matched int `json:"matched_failures"`
		False   int `json:"false_blocks"`
		Clean   int `json:"clean_sessions"`
	}
}

func compiledFrom(t *testing.T, enc []byte) map[string]compiled {
	t.Helper()
	var rep struct{ Findings []compiled }
	if err := json.Unmarshal(enc, &rep); err != nil {
		t.Fatal(err)
	}
	out := map[string]compiled{}
	for _, f := range rep.Findings {
		out[f.Bucket] = f
	}
	return out
}

// drafting is a world with a gate, a rule and a lesson to draft, and a clean
// session.
func drafting(t *testing.T) *world {
	w := newWorld(t)
	for range 2 {
		w.session(edited("cart.go"), ran(testCmd+" | tail -5", "FAIL"))
		w.session(refused("deploy push shop"))
	}
	for range 4 {
		w.session(failed("report build q3", "Exit code 1\nthe quarter needs a year"), ran("report build q3 2026", "ok"))
	}
	clean(w)
	return w
}

// A finding carries its cluster's bucket, draft and preview, in the report
// printed and in the one a pack holds, so a compiler joins nothing.
func TestFinding_CarriesTheDraftAndItsPreview(t *testing.T) {
	rep := drafting(t).report()
	dir := filepath.Join(t.TempDir(), "pack")
	if err := WritePack(dir, rep); err != nil {
		t.Fatal(err)
	}
	packed, err := os.ReadFile(filepath.Join(dir, PackReport))
	if err != nil {
		t.Fatal(err)
	}
	printed, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	for name, enc := range map[string][]byte{"printed": printed, "packed": packed} {
		got := compiledFrom(t, enc)
		if len(got) != 3 {
			t.Fatalf("%s: premise: findings in %d buckets, want 3: %+v", name, len(got), got)
		}
		if f := got[GateSpec]; f.Gate == nil || join(f.Gate.Argv) != "go test" || f.Rule != nil || f.Preview == nil || f.Preview.Matched != 2 || f.Preview.False != 0 || f.Preview.Clean != 1 {
			t.Errorf("%s: the gate's finding %+v, gate %+v, preview %+v", name, f, f.Gate, f.Preview)
		}
		if f := got[BoundaryPolicy]; f.Rule == nil || f.Rule.Command == nil || f.Rule.Kind != "forbid_command" || f.Gate != nil || f.Preview == nil || f.Preview.Matched != 2 {
			t.Errorf("%s: the rule's finding %+v, rule %+v, preview %+v", name, f, f.Rule, f.Preview)
		}
		if f := got[BehavioralLesson]; f.Gate != nil || f.Rule != nil || f.Preview != nil {
			t.Errorf("%s: a lesson has a draft of a gate or rule: %+v", name, f)
		}
	}
	for _, f := range rep.Findings {
		for _, c := range rep.Clusters {
			if c.ID == f.ID && (f.Bucket != c.Bucket || !reflect.DeepEqual(f.Gate, c.Gate) || !reflect.DeepEqual(f.Rule, c.Rule) || !reflect.DeepEqual(f.Preview, c.Preview)) {
				t.Errorf("finding %+v is not its cluster's %+v", f, c)
			}
		}
	}
}

// The fields are additions: a finding with no draft encodes no empty ones, and
// what was there keeps its names.
func TestFinding_TheNewFieldsAreLeftOutWhereThereIsNone(t *testing.T) {
	b, err := json.Marshal(Finding{Paths: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"id", "title", "clause", "pr", "commit", "fix", "message", "paths", "check"} {
		if _, ok := got[name]; !ok {
			t.Errorf("no %q in %s", name, b)
		}
	}
	if len(got) != 9 {
		t.Errorf("%d fields, want the 9 there were: %s", len(got), b)
	}
}

// A redacted finding names no folder and no key, and a rule whose folder was
// taken out is not offered to a compiler: it would hold nothing.
func TestFinding_ARedactedDraftLeaksNothing(t *testing.T) {
	w := leaky(t)
	o := w.options()
	o.Redact = true
	rep, err := Run(o)
	if err != nil {
		t.Fatal(err)
	}
	enc, err := json.Marshal(rep.Findings)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"alice", "github.com", "/other", "secret", "AKIA", w.home} {
		if strings.Contains(string(enc), leak) {
			t.Errorf("%q is in\n%s", leak, enc)
		}
	}
	rule := func(rep Report) (r *spec.Rule, pv *Preview) {
		for _, f := range rep.Findings {
			if f.Bucket == BoundaryPolicy {
				return f.Rule, f.Preview
			}
		}
		t.Fatal("premise: no finding is a boundary")
		return nil, nil
	}
	if r, pv := rule(rep); r != nil || pv == nil || pv.MatchedFailures != 2 {
		t.Errorf("redacted: rule %+v, preview %+v; want no rule, and its preview", r, pv)
	}
	if r, _ := rule(w.report()); r == nil || !strings.Contains(join(r.Command.Argv), w.home) {
		t.Errorf("control: without --redact the rule names its folder: %+v", r)
	}

	// A draft with nothing to take out goes through redaction whole.
	d := drafting(t)
	o = d.options()
	o.Redact = true
	if rep, err = Run(o); err != nil {
		t.Fatal(err)
	}
	enc, err = json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	got := compiledFrom(t, enc)
	if got[GateSpec].Gate == nil || got[BoundaryPolicy].Rule == nil {
		t.Errorf("a redacted report dropped a draft that names no path: %+v", got)
	}
}
