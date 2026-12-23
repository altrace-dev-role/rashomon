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
