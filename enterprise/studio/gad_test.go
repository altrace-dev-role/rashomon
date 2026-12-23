package studio

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/enterprise/gad"
)

func TestEverySampleExposureCanBeChecked(t *testing.T) {
	episodes, err := Sample()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range episodes {
		if len(e.Given) == 0 {
			t.Errorf("%s: premise: no exposure", e.ID)
		}
		last := 0
		for _, g := range e.Given {
			if sealed, err := g.Sealed(); err != nil || sealed != g || g.Digest == "" || g.Seq <= last {
				t.Errorf("%s: exposure %+v: not sealed, or out of order (%v)", e.ID, g, err)
			}
			last = g.Seq
		}
		if len(e.Provenance.A) != len(e.Given) || len(e.Provenance.D) == 0 {
			t.Errorf("%s: the rule's provenance holds %d of %d exposures and %d observed checks",
				e.ID, len(e.Provenance.A), len(e.Given), len(e.Provenance.D))
		}
	}
}

func TestAnEpisodeWithAForgedExposureIsRefused(t *testing.T) {
	var ins []input
	if err := json.Unmarshal(sampleEpisodes, &ins); err != nil {
		t.Fatal(err)
	}
	ins[0].Given = []gad.Exposure{{Channel: "task", Seq: 1, Text: "abc", Digest: "sha256:00"}}
	if _, err := build(ins[0]); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Errorf("build = %v, want the digest refused", err)
	}
}

// What the agent was given and what its commit did come from different records.
// One card for both reads as "it saw the rule and ignored it".
func TestPageKeepsWhatTheAgentHadApartFromWhatItDid(t *testing.T) {
	dom := rendered(t, "")
	cards := map[string]string{}
	for _, m := range regexp.MustCompile(`(?s)<section class="card" data-gad="([GAD])">(.*?)</section>`).FindAllStringSubmatch(dom, -1) {
		cards[m[1]] += m[2]
	}
	given := cards["A"]
	for _, want := range []string{"What the agent was given", "sha256:", "task"} {
		if !strings.Contains(given, want) {
			t.Errorf("the A card has no %q: %q", want, given)
		}
	}
	for _, not := range []string{`class="add"`, `class="del"`, "commit", "Check "} {
		if strings.Contains(given, not) {
			t.Errorf("the A card also shows %q", not)
		}
	}
	for _, want := range []string{"commit did", "What failed", `class="add"`} {
		if !strings.Contains(cards["D"], want) {
			t.Errorf("the D cards have no %q", want)
		}
	}
	for _, k := range []string{"G", "A", "D"} {
		if !strings.Contains(dom, `data-gad="`+k+`"`) {
			t.Errorf("no element is marked %s", k)
		}
	}
}

// The episode's data is read without its page too, so each record in it says
// which kind it is.
func TestTheEpisodeDataSaysWhichKindEachRecordIs(t *testing.T) {
	episodes, err := Sample()
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(episodes)
	if err != nil {
		t.Fatal(err)
	}
	type kind struct{ GAD, Slug, Repo string }
	var got []struct {
		Rule, Correction kind
		Given            []kind
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	for _, e := range got {
		if e.Rule.GAD != "G" || e.Correction.GAD != "D" || len(e.Given) == 0 || e.Given[0].GAD != "A" {
			t.Errorf("rule %q, correction %q, given %+v, want G, D and A", e.Rule.GAD, e.Correction.GAD, e.Given)
		}
		if e.Rule.Slug == "" || e.Correction.Repo == "" {
			t.Error("the record lost its own fields when the kind was added")
		}
	}
}
