package main

import "testing"

// TestDEMO2_MaskSteerIDMasksTheReportsNoteLinesAlone: a note's id is random, so
// the report's line on one is masked as scripts/demo1.sh's sed masks it, and no
// other line is touched.
func TestDEMO2_MaskSteerIDMasksTheReportsNoteLinesAlone(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for _, tc := range []struct{ line, want string }{
		{"         A  " + id + " on PostToolUse after seq 9, seen", "         A  <steer> on PostToolUse after seq 9, seen"},
		{"A  " + id + " on Stop", "A  " + id + " on Stop"},
		{"  A  " + id[1:] + " on Stop", "  A  " + id[1:] + " on Stop"},
		{"  A  g" + id[1:] + " on Stop", "  A  g" + id[1:] + " on Stop"},
		{"  A  " + id, "  A  " + id},
		{"  D  held on x", "  D  held on x"},
		{"", ""},
	} {
		if got := maskSteerID(tc.line); got != tc.want {
			t.Errorf("maskSteerID(%q) = %q, want %q", tc.line, got, tc.want)
		}
	}
}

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
