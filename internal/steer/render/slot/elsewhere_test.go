package slot

import (
	"strings"
	"testing"
)

// TestElsewhere_OnlyATableLinesUsersTakeIt: the code of another repository
// is named among a table line's writers and readers, by its name and the
// repository's in a quote each, and nowhere else: an Ident of that form is
// refused as a table, a call or a declared name. A repository's name that
// holds a host, a secret's shape, a space, a quote or more than two
// segments, and a name there that is neither an identifier nor a path, are
// left out and counted. Breaks: let Ident.Validate take the form; skip a
// screen of the repository's name; or print the two as one name.
func TestElsewhere_OnlyATableLinesUsersTakeIt(t *testing.T) {
	for _, c := range []struct {
		repo, name, want string
	}{
		{"org/api", "app.run", "'app.run' in repo 'org/api'"},
		{"api", "db/purge.sql", "'db/purge.sql' in repo 'api'"},
		{"org/build.example.com", "app.run", ""},
		{"AKIAABCDEFGHIJKLMNOP", "app.run", ""},
		{"AKIAAAAAAAAAAAAAAAAA", "app.run", ""},
		{strings.Repeat("deadbeef", 5), "app.run", ""},
		{"org/a b", "app.run", ""},
		{"org/api' and", "app.run", ""},
		{"group/org/api", "app.run", ""},
		{"", "app.run", ""},
		{"org/api", "", ""},
		{"org/api", "run it now", ""},
		{"org/api", "../up.sql", ""},
		{"org/api", "AKIAABCDEFGHIJKLMNOP", ""},
	} {
		u := Elsewhere(c.repo, c.name)
		if u.Validate() == nil {
			t.Errorf("%q passes as this repository's identifier", u)
		}
		l := NewTableLine(TableFact{Table: "sessions", Writers: []Ident{u}, Readers: []Ident{"here.read", u}})
		bound, err := Bind(l)
		if err != nil {
			t.Fatal(err)
		}
		want := "table 'sessions' is written by 1 writers; is read by 'here.read' and 1 more"
		if c.want != "" {
			want = "table 'sessions' is written by " + c.want + "; is read by 'here.read', " + c.want
		}
		if got := bound.Text(); got != want {
			t.Errorf("%q renders\n%s\nwant\n%s", u, got, want)
		}
		if err := l.Validate(); (err == nil) != (c.want != "") {
			t.Errorf("the line as it is, naming %q: %v", u, err)
		}
		code, err := Bind(NewCodeLine(CodeFact{Path: "a.go", Names: []Ident{"ok", u}}))
		if err != nil || code.(GraphLine).More().Names != 1 {
			t.Errorf("a code line names %q as its own: %v %v", u, code, err)
		}
	}
}

// TestElsewhere_MultiSegmentRepoNamesAndLocalPaths: ordinary owner/repo names
// joined across '/' or built from lower-case hyphenated words are kept, while
// secret-shaped segments are refused; a table line also keeps path-shaped
// names of this repository while a code line still refuses them.
func TestElsewhere_MultiSegmentRepoNamesAndLocalPaths(t *testing.T) {
	if !highEntropy("org/analytics-service") {
		t.Error("the premise: highEntropy(\"org/analytics-service\") = false")
	}
	for _, c := range []struct {
		repo, name string
		ok         bool
	}{
		{"org/analytics-service", "src/revenue.revenueSummary", true},
		{"org/customer-analytics-service", "src/revenue.revenueSummary", true},
		{"org/" + strings.Repeat("deadbeef", 5), "app.run", false},
		{"org/aB3dE5fG7hJ9-kL1mN3pQ5r", "app.run", false},
		{"org/AbCdEfGhIj-KlMnOpQrSt", "app.run", false},
		{"org/foo--bar-abcdefghijklmnop", "app.run", false},
		{"org/ab-cdefghijklmnopqrstuvwx", "app.run", false},
		{"org/AKIAABCDEFGHIJKLMNOP", "app.run", false},
		{"org/a-b", "app.run", true},
	} {
		u := Elsewhere(c.repo, c.name)
		l := NewTableLine(TableFact{Table: "invoices", Readers: []Ident{u}})
		err := l.Validate()
		if (err == nil) != c.ok {
			t.Errorf("%q: Validate() = %v, want ok=%v", u, err, c.ok)
		}
		if c.ok {
			bound, berr := Bind(l)
			if berr != nil {
				t.Fatalf("Bind(%q): %v", u, berr)
			}
			want := "table 'invoices' is read by '" + c.name + "' in repo '" + c.repo + "'"
			if got := bound.Text(); got != want {
				t.Errorf("%q renders %q, want %q", u, got, want)
			}
		}
	}
	local := NewTableLine(TableFact{
		Table:   "invoices",
		Writers: []Ident{"src/store.saveInvoice", "../up.sql"},
		Readers: []Ident{"test/store.test.ts", "src/AKIAABCDEFGHIJKLMNOP.ts"},
	})
	bound, err := Bind(local)
	if err != nil {
		t.Fatal(err)
	}
	want := "table 'invoices' is written by 'src/store.saveInvoice' and 1 more; is read by 'test/store.test.ts' and 1 more"
	if got := bound.Text(); got != want {
		t.Errorf("local path users render\n%s\nwant\n%s", got, want)
	}
	if m := bound.(GraphLine).More(); m.Writers != 1 || m.Readers != 1 {
		t.Errorf("local path users left out: %+v, want 1 writer and 1 reader", m)
	}
	code, err := Bind(NewCodeLine(CodeFact{Path: "a.go", Names: []Ident{"ok", "src/store.saveInvoice"}}))
	if err != nil || code.(GraphLine).More().Names != 1 {
		t.Errorf("a code line names a path-shaped local ident: %v %v", code, err)
	}
}
