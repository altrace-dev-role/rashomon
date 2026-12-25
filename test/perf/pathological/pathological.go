// Package pathological is the set of Bash command lines that have driven the
// shape of a call past its memory, shared by the tests that bound them at two
// levels: internal/shape's, which bound each reading of a line by allocation,
// and cmd/rashomon's, which run the hook entry on each one and bound its peak
// RSS (RES-29). One table, so a shape added at one level is measured at both.
//
// It imports nothing of this module: internal/shape's own tests import it, and
// anything that imported shape would be a cycle.
package pathological

import (
	"strconv"
	"strings"
)

// Line is a command line built as Prefix, then Unit repeated as many times as
// the caller's size allows, then Suffix. A unit holding a backslash, a newline
// or a quote costs more encoded than its length, so a caller sizing a payload
// measures a unit's encoded cost rather than counting its bytes.
type Line struct {
	Name, Prefix, Unit, Suffix string
}

// Lines is every shape, each one unit repeated behind echo where the unit is
// not a command of its own.
func Lines() []Line {
	return []Line{
		{"short words", "echo", " a", ""},
		{"backslash-newlines", "echo ", "a\\\n", ""},
		{"one word of $a", "echo ", "$a", ""},
		{"escaped blanks", "echo ", "\\ ", ""},
		{"quoted blanks", "echo ", "'' ", ""},
		{"double-quoted blanks", "echo ", `"" `, ""},
		{"one double-quoted word", "echo \"", "a", "\""},
		{"redirections", "", "<", ""},
		{"cd a&&", "", "cd a&&", ""},
		{"a here-document", "python3 - <<'E'\n", "w1 w2 w3 w4 w5 w6 w7 w8 w9 w0\n", "E\n"},
		{"substitutions", "echo ", "$(a) ", ""},
		{"assignments", "", "X_TOKEN=abc ", ""},
		{"empty lines", "echo", "\n", ""},
		{"short lines", "echo", "\na", ""},
		{"ssh lines", "", "ssh a\n", ""},
		{"urls", "curl", " https://a.b/", ""},
		{"git@ scheme runs", "", "git@", ""},
		{"unterminated bracket hosts", "", "https://[", ""},
		// Appended rather than inserted beside the other quoted-blanks rows:
		// cmd/rashomon's own premise check pins this table's indices, and a
		// row inserted in the middle would shift them silently.
		{"blanks inside one quote", "echo '", "a ", "'"},
		// A shell's -c line is a line of its own, which more than one walk
		// of the call reads (card RES29b).
		{"a -c line of escaped blanks after eval", "bash -c 'eval ", "\\ ", "'"},
		// Lines just under the token bound (RES-9) that cost a reading its
		// tokens squared: every word a shell's name with no -c after it, the
		// same behind each of forty -c lines, and one command repeated, whose
		// runs, cds, stages or limits were each searched for the others. The
		// blanks and the long words only fill the payload.
		{"shell names", "echo", " " + strings.Repeat("a/", 63) + "sh", ""},
		{"-c lines of shell names", "", "bash -c 'echo" + strings.Repeat(" sh", 65_000) + "';", ""},
		{"cds between runs", strings.Repeat("cd\nmake\n", 16_500), " ", ""},
		{"a pipe of runs", strings.Repeat("make|", 33_000) + "tail", " ", ""},
		{"runs on lines of their own", strings.Repeat("make\n", 66_000), " ", ""},
		{"limits before runs", strings.Repeat("timeout 1 make\n", 22_000), " ", ""},
		// The same -c lines, no two alike: a line read once however often it
		// stands (card RES29b) costs what one does, and these had the token
		// bound each (W11-A3-M1). As many as the payload holds, none cut short.
		{"distinct -c lines of shell names", distinctLines(42), " ", ""},
		// A compound command opened inside the last, up to the token bound:
		// the parser calls itself for each (W11-A3-M2).
		{"nested subshells", strings.Repeat("( ", 66_000), " ", ""},
	}
}

// distinctLines is n -c lines of 60,000 shell names, each with its own number
// for its first word.
func distinctLines(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString("bash -c 'echo " + strconv.Itoa(i) + strings.Repeat(" sh", 60_000) + "';")
	}
	return b.String()
}
