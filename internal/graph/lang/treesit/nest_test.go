package treesit

import (
	"errors"
	"strings"
	"testing"
)

// TestCRIT2_NestingPastTheCapIsRefused: what a file nests, the lexer and the
// readers call themselves for, so a clone could end the hook that reads it
// with a stack overflow, status 2. Each form reads at a depth no one writes
// and is refused past maxNestDepth with its line, whether it closes or not.
// Break: drop the cap from one walker, and its row reads a file it must not.
func TestCRIT2_NestingPastTheCapIsRefused(t *testing.T) {
	for _, c := range []struct{ name, rel, before, open, in, shut, after string }{
		{"rust modules", "a.rs", "\n", "mod a{", "", "}", ""},
		{"rust use trees", "a.rs", "\nuse ", "a::{", "b", "}", ";"},
		{"typescript namespaces", "a.ts", "\n", "namespace a{", "", "}", ""},
		{"typescript conditional types", "a.ts", "\nconst a: ", "b extends ", "b", "", ";"},
		{"templates", "a.ts", "\nconst a = ", "`${", "b", "}`", ";"},
		{"markup in braces", "a.tsx", "\nconst a = ", "<a>{", "b", "}</a>", ";"},
		{"markup in attributes", "a.tsx", "\nconst a = ", "<a b={", "b", "}/>", ";"},
		{"ruby strings", "a.rb", "\na = ", `"#{`, "b", `}"`, "\n"},
		{"php strings", "a.php", "<?php\n$a = ", `"{$b[`, "1", `]}"`, ";"},
		{"c++ namespaces", "a.cpp", "\n", "namespace a{", "", "}", ""},
		{"java classes", "a.java", "\n", "class a{", "", "}", ""},
	} {
		nested := func(n int, shut bool) error {
			src := c.before + strings.Repeat(c.open, n) + c.in
			if shut {
				src += strings.Repeat(c.shut, n) + c.after
			}
			_, err := Scan(c.rel, []byte(src))
			if got := Calls(c.rel, []byte(src)); err == nil && got == nil {
				t.Errorf("%s, %d deep: Scan reads it and Calls does not", c.name, n)
			}
			return err
		}
		if err := nested(100, true); err != nil {
			t.Errorf("%s, 100 deep: %v", c.name, err)
		}
		for _, n := range []int{maxNestDepth + 2, 20_000} {
			var refused ParseError
			if err := nested(n, true); !errors.As(err, &refused) || !strings.Contains(refused.Why, "nests past") || refused.Line != 2 {
				t.Errorf("%s, %d deep: %v; want a refusal at line 2", c.name, n, err)
			}
			if err := nested(n, false); err == nil && c.shut != "" {
				t.Errorf("%s, %d deep and never closed: read", c.name, n)
			}
		}
	}
}

// TestCRIT2_DepthIsNotLength: a level left is given back, so a file of many
// siblings is read however long it is. Break: never leave a level.
func TestCRIT2_DepthIsNotLength(t *testing.T) {
	const n = 3 * maxNestDepth
	for rel, src := range map[string]string{
		"a.rs":   strings.Repeat("mod a{ use b::{c}; }\n", n),
		"a.ts":   strings.Repeat("namespace a{ const b: c extends d ? e : f; const g = `${h}`; }\n", n),
		"a.tsx":  strings.Repeat("const a = <a b={c}>{d}</a>;\n", n),
		"a.cpp":  strings.Repeat("namespace a{ struct b{}; }\n", n),
		"a.java": strings.Repeat("class a{ class b{} }\n", n),
	} {
		if _, err := Scan(rel, []byte(src)); err != nil {
			t.Errorf("%s: %v", rel, err)
		}
	}
}

// TestCRIT2_AUseTreeWithNoColons: use a{self} is no Rust, and what it names
// is read without slicing past the start of a path of one letter.
func TestCRIT2_AUseTreeWithNoColons(t *testing.T) {
	for src, want := range map[string]string{
		"use a{self};":          "a",
		"use abc{self};":        "abc",
		"use a::b::{self, c};":  "a::b a::b::c",
		"use a::{self as b};":   "a",
		"use {self, a::{self}}": "self a",
	} {
		f, err := Scan("a.rs", []byte(src))
		var got []string
		for _, im := range f.Imports {
			got = append(got, im.Spec)
		}
		if s := strings.Join(got, " "); err != nil || s != want {
			t.Errorf("%s: imports %q, %v; want %q", src, s, err, want)
		}
	}
}
