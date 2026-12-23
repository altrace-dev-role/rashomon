package slot

import (
	"errors"
	"testing"
)

// TestPW1b3_SymbolFactsScreensAndCounts (PW1b-ON-230 step 3): a symbol
// renders quoted with its package's directory and its direct callers, "1
// package" in the singular and "no direct callers" for none; a name that is
// no identifier, or is secret-shaped (by the entropy test or by the deny
// list alone), is left out and counted; caller
// packages that cannot fit the callers refuse the fact; the record form is
// the count alone; none reads "none". Break: render a refused name, or the
// counted form's names, and this fails.
func TestPW1b3_SymbolFactsScreensAndCounts(t *testing.T) {
	for _, tc := range []struct {
		name string
		s    SymbolFacts
		want string
	}{
		{"two", NewSymbolFacts([]SymbolFact{{Name: "CountRows", Dir: "a", Callers: 2, Packages: 2}, {Name: "T.M", Dir: "b/c", Callers: 1, Packages: 1}}, 0),
			"'CountRows' declared in 'a', direct callers 2 in 2 packages; 'T.M' declared in 'b/c', direct callers 1 in 1 package"},
		{"no callers", NewSymbolFacts([]SymbolFact{{Name: "Pair", Dir: "b", Callers: 0, Packages: 0}}, 0), "'Pair' declared in 'b', no direct callers"},
		{"not an identifier", NewSymbolFacts([]SymbolFact{{Name: "a b", Dir: "a"}, {Name: "Pair", Dir: "b"}}, 0), "'Pair' declared in 'b', no direct callers and 1 more"},
		{"secret-shaped", NewSymbolFacts([]SymbolFact{{Name: "AKIAIOSFODNN7EXAMPLEZQ", Dir: "a"}}, 0), "1 left out"},
		// Low entropy and no token run: only the deny list refuses it.
		{"on the deny list alone", NewSymbolFacts([]SymbolFact{{Name: "AKIAAAAAAAAAAAAAAAAA", Dir: "a"}}, 0), "1 left out"},
		{"a root package", NewSymbolFacts([]SymbolFact{{Name: "Pair", Dir: "."}}, 0), "'Pair' declared in '.', no direct callers"},
		{"a root package with callers", NewSymbolFacts([]SymbolFact{{Name: "Pair", Dir: ".", Callers: 3, Packages: 2}}, 0), "'Pair' declared in '.', direct callers 3 in 2 packages"},
		{"a dot segment", NewSymbolFacts([]SymbolFact{{Name: "Pair", Dir: "./b"}}, 0), "1 left out"},
		{"counted", NewSymbolFacts([]SymbolFact{{Name: "CountRows", Dir: "a", Callers: 2, Packages: 2}}, 1).Counted(), "2 from the platform graph"},
		{"none", NewSymbolFacts(nil, 0), "none"},
	} {
		if got := bound(t, tc.name, tc.s); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	bad := NewSymbolFacts([]SymbolFact{{Name: "Pair", Dir: "b", Callers: 1, Packages: 2}}, 0)
	if err := bad.Validate(); err == nil {
		t.Error("two caller packages for one caller: valid")
	}
	if err := NewSymbolFacts([]SymbolFact{{Name: "AKIAIOSFODNN7EXAMPLEZQ", Dir: "a"}}, 0).Validate(); !errors.Is(err, ErrSecretShaped) {
		t.Errorf("a secret-shaped name: %v, want ErrSecretShaped", err)
	}
}

// TestPW1b3_SymbolFactsRootIsNoPath: the root package's "." is a symbol's
// directory and still no Path: every other slot refuses it. Break: let
// Path.Validate take ".".
func TestPW1b3_SymbolFactsRootIsNoPath(t *testing.T) {
	if err := NewSymbolFacts([]SymbolFact{{Name: "Pair", Dir: "."}}, 0).Validate(); err != nil {
		t.Errorf("a symbol of the root package: %v", err)
	}
	if Path(".").Validate() == nil {
		t.Error("\".\" is valid as a path")
	}
}

// TestPW1b3_SymbolFactsKeepLongNames: a long name made of camelCase words is
// given, though the entropy test alone refuses it (the premise below), and a
// token is still refused, by the deny list or by the entropy test, whole or
// as a method's half. Break: test the name with highEntropy, or let any
// part that reads as words excuse the rest.
func TestPW1b3_SymbolFactsKeepLongNames(t *testing.T) {
	check := func(name string) error {
		return NewSymbolFacts([]SymbolFact{{Name: name, Dir: "a"}}, 0).Validate()
	}
	for _, name := range []string{"MarkFlagsRequiredTogether", "Command.ValidateRequiredFlags"} {
		if !highEntropy(name) {
			t.Errorf("the premise: highEntropy(%q) = false", name)
		}
	}
	for _, name := range []string{"MarkFlagsRequiredTogether", "Command.ValidateRequiredFlags", "ExecuteContextC", "T.M"} {
		if err := check(name); err != nil {
			t.Errorf("%s: %v, want it kept", name, err)
		}
	}
	for _, name := range []string{"AKIAIOSFODNN7EXAMPLEZQ", "AKIAAAAAAAAAAAAAAAAA", "aB3dE5fG7hJ9kL1mN3pQ5r", "Command.aB3dE5fG7hJ9kL1mN3pQ5r"} {
		if err := check(name); !errors.Is(err, ErrSecretShaped) {
			t.Errorf("%s: %v, want ErrSecretShaped", name, err)
		}
	}
}

// TestPW1b3_SymbolFactsKeepShortReceivers: a method whose receiver is one to
// four letters (T, DB) is given where its own name reads as words, though the
// receiver does not; the receiver excuses nothing else: a token stays refused
// behind it, the deny list is still read first, and a receiver with a digit,
// or of five letters in one case, is no short one. Break: pass over any
// receiver, or let a short one excuse the method.
func TestPW1b3_SymbolFactsKeepShortReceivers(t *testing.T) {
	check := func(name string) error {
		return NewSymbolFacts([]SymbolFact{{Name: name, Dir: "a"}}, 0).Validate()
	}
	if name := "T.MarkFlagsRequiredTogether"; !highEntropy(name) {
		t.Errorf("the premise: highEntropy(%q) = false", name)
	}
	for _, name := range []string{"T.MarkFlagsRequiredTogether", "DB.ValidateRequiredConnectionFlags", "db.MarkFlagsRequiredTogether", "HTTP.MarkFlagsRequiredTogether"} {
		if err := check(name); err != nil {
			t.Errorf("%s: %v, want it kept", name, err)
		}
	}
	for _, name := range []string{
		"AKIAIOSFODNN7EXAMPLEZQ", "T.AKIAIOSFODNN7EXAMPLEZQ", "T.aB3dE5fG7hJ9kL1mN3pQ5r", "a1.aB3dE5fG7hJ9kL1mN3pQ5r",
		"a1.MarkFlagsRequiredTogether", "HTTPS.MarkFlagsRequiredTogether",
	} {
		if err := check(name); !errors.Is(err, ErrSecretShaped) {
			t.Errorf("%s: %v, want ErrSecretShaped", name, err)
		}
	}
}
