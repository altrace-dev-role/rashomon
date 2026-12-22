package report

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// TestQ1_TheChecksLineSaysWhatEachKindMeans: the report's checks line names
// each expected row in the words a person reads, a colon between those words
// and the state, and never by the name the task file and the record store it
// under; a name that is on no list is shown as it was, not hidden.
func TestQ1_TheChecksLineSaysWhatEachKindMeans(t *testing.T) {
	cs := []AutosteerCheck{
		{Kind: "real_data_run", State: "met", Seq: 41},
		{Kind: "hostile_input_run", State: "unmet"},
		{Kind: "cross_check", State: "open"},
		{Kind: "judgment_disclosed", State: "unknown"},
		{Kind: "mechanism_stated", State: "unmet", Reason: "the task file states no mechanism"},
		{Kind: "a_future_kind", State: "open"},
	}
	want := "a run on real data: met at #41; a run on hostile input: unmet; a cross-check run: open; " +
		"failures or gaps stated in the final message: unknown (no readable state); " +
		"how it works, stated in the task file: unmet (the task file states no mechanism); a_future_kind: open"
	got := checksText(cs)
	if got != want {
		t.Errorf("checksText\n got %q\nwant %q", got, want)
	}
	for _, kind := range spec.EvidenceKinds {
		if strings.Contains(got, kind) {
			t.Errorf("the checks line %q names %q as the record stores it", got, kind)
		}
	}
	if got := checksText(nil); got != "none expected" {
		t.Errorf("checksText(nil) = %q, want %q", got, "none expected")
	}
}

// TestQ1_TheJSONKeepsTheStoredKindName: --json is for a reader that matches
// on the closed names, so only the printed line maps them.
func TestQ1_TheJSONKeepsTheStoredKindName(t *testing.T) {
	body, err := json.Marshal(AutosteerCheck{Kind: "judgment_disclosed", State: "unknown"})
	if err != nil {
		t.Fatal(err)
	}
	if want := `"kind":"judgment_disclosed"`; !strings.Contains(string(body), want) {
		t.Errorf("json %s, want it to hold %s", body, want)
	}
}
