package main

import "testing"

// TestDEMO2_TypedNameQuotesWhatAShellReads: the name printed under "type:" is
// the one the program was started by, and a shell that reads it must get that
// same word back: a plain path stays as it is, and anything a shell would split
// or expand is put in single quotes.
func TestDEMO2_TypedNameQuotesWhatAShellReads(t *testing.T) {
	for _, tc := range []struct{ started, want string }{
		{"", "rashomon"},
		{"rashomon", "rashomon"},
		{"./rashomon", "./rashomon"},
		{"/home/user/.local/bin/rashomon", "/home/user/.local/bin/rashomon"},
		{"/home/my dir/bin/rashomon", "'/home/my dir/bin/rashomon'"},
		{"/tmp/it's/rashomon", `'/tmp/it'\''s/rashomon'`},
		{"/tmp/$HOME/rashomon", "'/tmp/$HOME/rashomon'"},
	} {
		if got := typedName(tc.started); got != tc.want {
			t.Errorf("typedName(%q) = %q, want %q", tc.started, got, tc.want)
		}
	}
}
