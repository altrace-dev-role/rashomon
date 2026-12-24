package treesit

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
)

// qualSumForms is one class, or module, of each language that holds members
// under a name: the line that opens it around the name, a member by its
// number, what closes it, and whether it is a declaration itself, whose own
// name the budget counts before any member's.
var qualSumForms = []struct {
	name, rel, open, member, shut string
	own                           bool
}{
	{"c++ class", "a.cpp", "class %s {", "void f%05d();", "};", true},
	{"typescript class", "a.ts", "class %s {", "f%05d() {}", "}", true},
	{"java class", "a.java", "class %s {", "void f%05d() {}", "}", true},
	{"php class", "a.php", "<?php class %s {", "function f%05d() {}", "}", true},
	{"ruby class", "a.rb", "class %s", "def f%05d; end", "end", true},
	{"rust module", "a.rs", "mod %s {", "fn f%05d() {}", "}", false},
}

// TestM5_TheNamesOfOneFileAreHeldToABudget: a qualified name at maxQualBytes
// is read, and every declaration under a long name spells that name again,
// so a file of short members under one long class kept a kilobyte for each:
// a hundred megabytes of names from the megabyte a file may hold, each name
// within its own cap. The names of one file are held to maxQualSum together.
// A class whose name and members spell that much and no more is read, every
// member of it; one member more refuses the file at that member's line, with
// no declaration of it kept.
// Break: drop the sum from add, and the file one member past the budget is
// read.
func TestM5_TheNamesOfOneFileAreHeldToABudget(t *testing.T) {
	const member = len("f00000")
	scope := "A" + strings.Repeat("a", maxQualBytes-member-2) // with its dot and a member, a name at the cap
	for _, c := range qualSumForms {
		fits, decls := maxQualSum/maxQualBytes, 0 // the members the budget holds
		if c.own {
			fits, decls = (maxQualSum-len(scope))/maxQualBytes, 1
		}
		src := func(n int) []byte {
			var b strings.Builder
			fmt.Fprintf(&b, "\n"+c.open+"\n", scope)
			for i := 1; i <= n; i++ {
				fmt.Fprintf(&b, c.member+"\n", i)
			}
			return []byte(b.String() + c.shut + "\n")
		}
		at := src(fits)
		if len(at) > maxSourceBytes {
			t.Fatalf("premise: %s is %d bytes, more than a file may hold", c.name, len(at))
		}
		if f, err := Scan(c.rel, at); err != nil || len(f.Decls) != fits+decls {
			t.Errorf("%s, at the budget: %d declarations, %v; want all %d read", c.name, len(f.Decls), err, fits+decls)
		}
		if Calls(c.rel, at) == nil {
			t.Errorf("%s, at the budget: Calls does not read it", c.name)
		}
		var refused ParseError
		f, err := Scan(c.rel, src(fits+1))
		if !errors.As(err, &refused) || !strings.Contains(refused.Why, "qualified name") || refused.Line != fits+3 {
			t.Errorf("%s, one member past the budget: %v; want a refusal of the qualified name at line %d, the member's", c.name, err, fits+3)
		}
		if len(f.Decls) != 0 {
			t.Errorf("%s, one member past the budget: %d declarations of a file refused", c.name, len(f.Decls))
		}
	}
}

// TestM5_ALongScopeIsNotSpelledForEveryMember: the megabyte a file may hold,
// spent on one class whose name is within its cap and the short members that
// fill the rest, is refused, and costs no more to read than the same file
// under a short name by more than the budget allows: add spells a qualified
// name and its key, so twice maxQualSum, and the bound is twice that.
// Before, each member spelled the class's name twice over, and the long name
// cost some two hundred megabytes more than the short one.
//
// add is one function for every language, and the rows are the three whose
// readers spend nothing of their own on such a file. Limit: the C++ reader
// spells a destructor's name beside each member to compare it, bytes it
// drops at once, and the Java and Rust readers take tens of seconds over a
// megabyte of members with no semicolon between them, under a name of any
// length; neither is add's, and neither is measured here.
// Break: drop the sum from add, and each row allocates past the bound.
func TestM5_ALongScopeIsNotSpelledForEveryMember(t *testing.T) {
	read := func(rel, src string) (uint64, error) {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := Scan(rel, []byte(src))
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc, err
	}
	for _, c := range qualSumForms {
		if c.rel != "a.ts" && c.rel != "a.php" && c.rel != "a.rb" {
			continue
		}
		file := func(scope string) string {
			head, one := "\n"+fmt.Sprintf(c.open, scope)+"\n", fmt.Sprintf(c.member, 1)+"\n"
			return head + strings.Repeat(one, (maxSourceBytes-maxQualBytes-64-len(c.shut))/len(one)) + c.shut + "\n"
		}
		short, err := read(c.rel, file("A"))
		if err != nil {
			t.Errorf("%s, under a short name: %v; want it read", c.name, err)
		}
		long, err := read(c.rel, file("A"+strings.Repeat("a", maxQualBytes-8)))
		var refused ParseError
		if !errors.As(err, &refused) || !strings.Contains(refused.Why, "qualified name") {
			t.Errorf("%s, under a long name: %v; want a refusal of the qualified name", c.name, err)
		}
		if long > short+4*maxQualSum {
			t.Errorf("%s: %d MiB allocated under a long name and %d under a short one; want no more than %d apart",
				c.name, long>>20, short>>20, 4*maxQualSum>>20)
		}
	}
}
