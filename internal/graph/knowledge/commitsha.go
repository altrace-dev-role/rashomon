package knowledge

import "strings"

// shownSHA is how many digits of a commit id CutCommitSHAs leaves, git's own
// short form.
const shownSHA = 7

// commitWords are the words a commit id is written directly after: git's
// revert message ("This reverts commit ID", and for a merge "changes made to
// ID"), a link ("commit:ID") and a commit's page ("/commit/ID").
func commitWords() [4]string { return [4]string{"commit ", "commit:", "commit/", "changes made to "} }

// CutCommitSHAs is s as a secret screen may read it: each full commit id, 40 or
// 64 lower-case hex digits, is cut to its first 7 where the words directly
// before it name a commit (commitWords). A run of that length counts as a key
// by the screen's own rule (secretshape), so a text that cites a commit was
// refused for it. Nothing else is cut: some keys are 40 bare hex digits, so a
// run with no such word before it stays, as does one of any other length, one
// that goes on in a letter, a digit, '_' or '-', and one whose word is the end
// of a longer name ("my_commit:"). The result is for the screen alone and is
// never kept or shown.
func CutCommitSHAs(s string) string {
	var out strings.Builder
	done := 0
	for i := 0; i < len(s); {
		at := wordEnd(s, i)
		if at < 0 {
			i++
			continue
		}
		end := at
		for end < len(s) && hexDigit(s[end]) {
			end++
		}
		if IsFullSHA(s[at:end]) && (end == len(s) || !nameByte(s[end])) {
			out.WriteString(s[done : at+shownSHA])
			done, at = end, end
		}
		i = at
	}
	return out.String() + s[done:]
}

// IsFullSHA reports whether s is a whole commit id and nothing else: 40
// lower-case hex digits, or the 64 of a SHA-256 repository.
func IsFullSHA(s string) bool { return (len(s) == 40 || len(s) == 64) && lowerHex(s) }

// wordEnd is where the commit word that starts at s[i] ends, -1 for none.
func wordEnd(s string, i int) int {
	if s[i] != 'c' || i > 0 && nameByte(s[i-1]) {
		return -1
	}
	for _, w := range commitWords() {
		if strings.HasPrefix(s[i:], w) {
			return i + len(w)
		}
	}
	return -1
}

func hexDigit(c byte) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' }

func nameByte(c byte) bool { return alnum(c) || c == '_' || c == '-' }
