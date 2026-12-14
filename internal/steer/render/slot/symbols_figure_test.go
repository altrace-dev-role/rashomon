package slot

import "testing"

// TestPL7r_SymbolFactsSayTheirFanInWhereKnown (PL7 render pair): a symbol
// whose fan-in the platform graph read says it after its direct callers, "no
// proven or possible callers" for none, "1 proven or possible caller" in the
// singular and the count otherwise. A fan-in that was not read says nothing,
// never a 0, so the line reads as it did before the figure. Break: leave the
// fan-in out of the text, say it where it is not known, or print a 0 for an
// unknown one, and this fails.
func TestPL7r_SymbolFactsSayTheirFanInWhereKnown(t *testing.T) {
	for _, tc := range []struct {
		name string
		s    SymbolFacts
		want string
	}{
		{"plural", NewSymbolFacts([]SymbolFact{{Name: "CountRows", Dir: "a", Callers: 2, Packages: 2, Inclusive: 5, InclusiveKnown: true}}, 0),
			"'CountRows' declared in 'a', direct callers 2 in 2 packages, 5 proven or possible callers"},
		{"singular", NewSymbolFacts([]SymbolFact{{Name: "Rect.Area", Dir: "b/c", Callers: 1, Packages: 1, Inclusive: 1, InclusiveKnown: true}}, 0),
			"'Rect.Area' declared in 'b/c', direct callers 1 in 1 package, 1 proven or possible caller"},
		{"possible callers only", NewSymbolFacts([]SymbolFact{{Name: "Pair", Dir: "b", Inclusive: 5, InclusiveKnown: true}}, 0),
			"'Pair' declared in 'b', no direct callers, 5 proven or possible callers"},
		{"known none", NewSymbolFacts([]SymbolFact{{Name: "Pair", Dir: "b", InclusiveKnown: true}}, 0),
			"'Pair' declared in 'b', no direct callers, no proven or possible callers"},
		{"a count that is not known", NewSymbolFacts([]SymbolFact{{Name: "CountRows", Dir: "a", Callers: 2, Packages: 2, Inclusive: 5}}, 0),
			"'CountRows' declared in 'a', direct callers 2 in 2 packages"},
		{"a zero that is not known", NewSymbolFacts([]SymbolFact{{Name: "Pair", Dir: "b"}}, 0),
			"'Pair' declared in 'b', no direct callers"},
		{"two in one list", NewSymbolFacts([]SymbolFact{
			{Name: "CountRows", Dir: "a", Callers: 2, Packages: 2, Inclusive: 5, InclusiveKnown: true},
			{Name: "Rect.Area", Dir: "b/c", Callers: 1, Packages: 1, Inclusive: 1, InclusiveKnown: true},
			{Name: "Pair", Dir: "b", Callers: 1, Packages: 1},
		}, 0),
			"'CountRows' declared in 'a', direct callers 2 in 2 packages, 5 proven or possible callers; " +
				"'Rect.Area' declared in 'b/c', direct callers 1 in 1 package, 1 proven or possible caller; " +
				"'Pair' declared in 'b', direct callers 1 in 1 package"},
	} {
		if got := bound(t, tc.name, tc.s); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestPL7r_ASymbolFactRefusesAFanInOutOfRange (PL7 render pair): a fan-in
// below 0 or above the count limit refuses the fact, which a bind leaves out
// and counts and Validate reports; the limit itself is a count a line may
// say. Break: leave the fan-in out of the fact's checks, or move its limit,
// and this fails.
func TestPL7r_ASymbolFactRefusesAFanInOutOfRange(t *testing.T) {
	below := SymbolFact{Name: "Pair", Dir: "b", Inclusive: -1, InclusiveKnown: true}
	above := SymbolFact{Name: "Pair", Dir: "b", Inclusive: maxCount + 1, InclusiveKnown: true}
	kept := SymbolFact{Name: "CountRows", Dir: "a", Callers: 2, Packages: 2, Inclusive: 5, InclusiveKnown: true}
	for _, tc := range []struct {
		name string
		s    SymbolFacts
		want string
	}{
		{"below zero", NewSymbolFacts([]SymbolFact{below}, 0), "1 left out"},
		{"above the limit", NewSymbolFacts([]SymbolFact{above}, 0), "1 left out"},
		{"at the limit", NewSymbolFacts([]SymbolFact{{Name: "Pair", Dir: "b", Inclusive: maxCount, InclusiveKnown: true}}, 0),
			"'Pair' declared in 'b', no direct callers, 1000000 proven or possible callers"},
		{"beside a fact that is kept", NewSymbolFacts([]SymbolFact{below, kept}, 0),
			"'CountRows' declared in 'a', direct callers 2 in 2 packages, 5 proven or possible callers and 1 more"},
	} {
		if got := bound(t, tc.name, tc.s); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	for name, fact := range map[string]SymbolFact{"below zero": below, "above the limit": above} {
		if err := NewSymbolFacts([]SymbolFact{fact}, 0).Validate(); err == nil {
			t.Errorf("%s: a fan-in out of range: valid", name)
		}
	}
	if err := NewSymbolFacts([]SymbolFact{kept}, 0).Validate(); err != nil {
		t.Errorf("a fan-in in range: %v", err)
	}
}

// TestPL7r_TheCountedFormHoldsNoFigure (PL7 render pair): the record form of
// symbol facts is the count of symbols alone, whatever fan-in they carry: no
// name, no directory and no figure. Break: carry the fan-in into the counted
// form, and this fails.
func TestPL7r_TheCountedFormHoldsNoFigure(t *testing.T) {
	facts := NewSymbolFacts([]SymbolFact{{Name: "CountRows", Dir: "a", Callers: 2, Packages: 2, Inclusive: 5, InclusiveKnown: true}}, 1)
	counted := facts.Counted()
	if got, want := bound(t, "counted", counted), "2 from the platform graph"; got != want {
		t.Errorf("counted: %q, want %q", got, want)
	}
	if items := counted.Items(); len(items) != 0 {
		t.Errorf("the counted form holds %d symbols, want none", len(items))
	}
}
