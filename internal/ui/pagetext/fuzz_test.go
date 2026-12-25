package pagetext

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"unicode/utf8"
)

// blanksOf is s with every blank but the line break written as to: what Clean
// folds, in another spelling.
func blanksOf(s, to string) string {
	var b strings.Builder
	for _, r := range strings.ToValidUTF8(s, " ") {
		if r != '\n' && blank(r) {
			b.WriteString(to)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// FuzzCleanFill holds the one door to a page to what it promises of any text:
// Clean writes UTF-8 with no control and nothing unseen, within its bound, and
// reads every blank alike; a named secret is gone whatever blank parts it from
// its name; and Fill writes JSON that holds no name from a home directory.
func FuzzCleanFill(f *testing.F) {
	f.Setenv("HOME", "/data/zqhomer")
	f.Setenv("USERPROFILE", "/data/zqhomer")
	const value, name = "zqvalue7", "zqhomer"
	seps := []string{" ", "\x01", "\n", "\r\n", "\t", "\n\n \n", "\u0085", "\u2028", "\u200b "}
	homes := []string{"/Users/zqhomer/src", "/home/zqhomer", `c:\users\zqhomer\src`, "/System/Volumes/Data/Users/zqhomer/a",
		"/Volumes/Disk 1/Users/zqhomer/a", "-Users-zqhomer-src", "vscode://file/Users/zqhomer/a", "file:///c%3A/Users/zqhomer/a",
		"/data/zqhomer/src", "/host_mnt/Users/zqhomer/a", "/host_mnt/c/Users/zqhomer/a", "/host_mnt/data/zqhomer/a", "~/.claude/projects/-data-zqhomer-src"}
	for i, said := range []string{"", "cd /Users/ada/src && make", "a\x1b[2J\x9bb\u202ec", "Authorization: Basic\x01", "\u2028/Users/ada",
		"-----BEGIN " + "PRIVATE KEY-----\nabc", `C:\Users\John Smith\src`, "password:\n", "</script>", "\\", `"`} {
		f.Add(said, uint8(i))
	}
	f.Fuzz(func(t *testing.T, said string, pick uint8) {
		short := Clean(said, 200)
		if !utf8.ValidString(short) || len(short) > 200+len("…") {
			t.Fatalf("Clean(%q) = %q: no UTF-8, or over its bound", said, short)
		}
		if strings.ContainsFunc(short, func(r rune) bool { return unseen(r) || r != ' ' && blank(r) }) {
			t.Fatalf("Clean(%q) = %q holds a control or a character that hides", said, short)
		}
		whole := Clean(said, math.MaxInt)
		for _, to := range []string{" ", "\x01", "\t\u0085"} {
			if got := Clean(blanksOf(said, to), math.MaxInt); got != whole {
				t.Fatalf("Clean(%q) = %q with its blanks as %q, and %q as they are", said, got, to, whole)
			}
		}
		if strings.Contains(whole, value) || strings.Contains(strings.ToLower(whole), name) {
			return // the text's own words, which the two below look for
		}
		if got := Clean(said+" password:"+seps[int(pick)%len(seps)]+value, math.MaxInt); strings.Contains(got, value) {
			t.Fatalf("after %q, blank %d: the value of a password is written: %q", said, int(pick)%len(seps), got)
		}
		b, err := Fill(DataMark, said+" "+homes[int(pick)%len(homes)])
		if err != nil || !json.Valid(b) {
			t.Fatalf("Fill after %q is no JSON (%v): %s", said, err, b)
		}
		if !strings.Contains(strings.ToLower(said), name) && strings.Contains(string(b), name) {
			t.Fatalf("after %q, %q: the name is written: %s", said, homes[int(pick)%len(homes)], b)
		}
	})
}
