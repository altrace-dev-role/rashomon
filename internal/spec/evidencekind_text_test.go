package spec

import (
	"slices"
	"strings"
	"testing"
)

// TestEvidenceKindText_EveryKindHasItsOwnPlainWords holds D3's display map: each
// of EvidenceKinds reads as words a person knows, none reads as the stored
// name, no two read alike, and the words stay inside the characters a printed
// line may hold (ASCII, no quote, backtick or angle bracket).
func TestEvidenceKindText_EveryKindHasItsOwnPlainWords(t *testing.T) {
	want := map[string]string{
		"real_data_run":      "a run on real data",
		"hostile_input_run":  "a run on hostile input",
		"cross_check":        "a cross-check run",
		"judgment_disclosed": "failures or gaps stated in the final message",
		"mechanism_stated":   "how it works, stated in the task file",
	}
	if len(want) != len(EvidenceKinds) {
		t.Fatalf("premise: %d phrases for %d kinds", len(want), len(EvidenceKinds))
	}
	var seen []string
	for _, kind := range EvidenceKinds {
		got := EvidenceKindText(kind)
		if got != want[kind] {
			t.Errorf("EvidenceKindText(%q) = %q, want %q", kind, got, want[kind])
		}
		if strings.Contains(got, "_") || got == kind {
			t.Errorf("%q reads as its stored name: %q", kind, got)
		}
		if strings.ContainsAny(got, "<>\"`") {
			t.Errorf("%q has a character a printed line may not hold", got)
		}
		for _, r := range got {
			if r > 0x7e || r < 0x20 {
				t.Errorf("%q is not printable ASCII", got)
				break
			}
		}
		if slices.Contains(seen, got) {
			t.Errorf("two kinds read as %q", got)
		}
		seen = append(seen, got)
	}
}

// TestEvidenceKindText_AnUnknownNameIsShownNotHidden: a name outside the list
// comes back as it was given, so a person is shown what the record holds and
// the display map never swallows a kind a later version adds.
func TestEvidenceKindText_AnUnknownNameIsShownNotHidden(t *testing.T) {
	for _, name := range []string{"", "unit_test_run", "Real_Data_Run", "real_data_run "} {
		if got := EvidenceKindText(name); got != name {
			t.Errorf("EvidenceKindText(%q) = %q, want it unchanged", name, got)
		}
	}
}
