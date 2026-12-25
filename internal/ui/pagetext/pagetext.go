// Package pagetext is the one way words from a transcript or a graph reach an
// offline page: cleaned of secrets and control characters, made relative to
// the repository, and written into the page as escaped JSON.
package pagetext

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/secretshape"
)

// DataMark is where a page takes its data.
const DataMark = "__DATA__"

// Clean is s fit for a page: secrets redacted, the characters that hide or
// reorder what is read taken out (unseen), control characters and runs of
// space folded to one space, cut to max bytes between words, or inside one
// too long to leave out. The controls are the C1 ones too (0x80 to 0x9f): a
// terminal that reads 0x9b as the start of a sequence obeys it as it does an
// escape, and a project's name goes from here to the terminal. Bytes that
// are no UTF-8 are space first: a lone 0x9b decodes as no character at all,
// so no test of a character would find it, and it would be written as it is.
func Clean(s string, max int) string {
	s = strings.ToValidUTF8(s, " ")
	// Before the secrets are looked for: a secret with one of these inside
	// it has no secret's shape until it is taken out.
	if strings.ContainsFunc(s, unseen) {
		s = strings.Map(func(r rune) rune {
			if unseen(r) {
				return -1
			}
			return r
		}, s)
	}
	// The blanks are folded before too, for the same reason: "Basic\x01" and a
	// credential, or "password:" and its value on the next line, are apart to
	// the redactor and side by side on the page.
	s, _ = secretshape.Redact(folded(s))
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= max {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	// Inside a word, go back to the space before it, unless that would leave
	// under a quarter of what fits.
	if i := strings.LastIndexByte(s[:max], ' '); s[max] != ' ' && i >= max/4 && i > 0 {
		max = i
	}
	return s[:max] + "…"
}

// folded is s with each run of blanks in a line one space, and no blank line.
// The lines are kept, since the redactor reads by them: a value with blanks in
// it ends where its line does, and a private key's block is known by its lines.
// Two are joined only where a name or a scheme ends one and what it names
// opens the next (awaitsValue), or a name ends one and the next opens with its
// sign. A sign after any other word joins nothing: PGP's armor ends a key with
// a checksum line ("=aB3d"), and one joined to the key's last line made a line
// with a blank in it, which no key's block holds, so both were written.
func folded(s string) string {
	var b strings.Builder
	for line := range strings.SplitSeq(s, "\n") {
		line = strings.Join(strings.FieldsFunc(line, blank), " ")
		if line == "" {
			continue
		}
		if b.Len() > 0 {
			_, last := lastWord(b.String())
			if (line[0] == ':' || line[0] == '=') && namesSecret(last) || awaitsValue(b.String()) {
				b.WriteByte(' ')
			} else {
				b.WriteByte('\n')
			}
		}
		b.WriteString(line)
	}
	return b.String()
}

// awaitsValue reports text whose last word is a secret's name with its sign
// ("password:", "token =", "Authorization:") or the scheme before a
// credential, so that what comes next is the secret. text is folded: one blank
// between two words, and none at its end.
func awaitsValue(text string) bool {
	before, last := lastWord(text)
	switch strings.ToLower(strings.Trim(last, quotes)) {
	case "basic", "bearer", "negotiate", "ntlm":
		return true
	}
	name := strings.TrimRight(last, ":=>")
	if name == last {
		return false // no sign, so nothing is awaited
	}
	if name == "" { // the sign stands alone, after its name
		_, name = lastWord(before)
	}
	return namesSecret(name)
}

// quotes are what may stand around a name or a scheme.
const quotes = `"'`

// lastWord is the last word of text, folded, and what is before its blank.
func lastWord(text string) (before, last string) {
	i := strings.LastIndexAny(text, " \n")
	return text[:max(i, 0)], text[i+1:]
}

// namesSecret reports a word that names a secret, in quotes or not: one the
// redactor calls secret, or an authorization header's name.
func namesSecret(word string) bool {
	word = strings.Trim(word, quotes)
	return secretshape.SecretNamed(word) || strings.HasSuffix(strings.ToLower(word), "authorization")
}

// blank reports what Clean folds to one space: a space, a control character
// of either set (C0 and the delete, C1), and a line or paragraph separator.
func blank(r rune) bool {
	return r <= ' ' || r >= 0x7f && r <= 0x9f || r == 0x2028 || r == 0x2029
}

// unseen reports a character that can hide or reorder what a person reads on
// a page made to be shared: a bidirectional embedding, override or isolate,
// which shows a command or a path in another order than it is run in, the
// zero width space, the word joiner, the byte order mark and a tag character.
// It is the set a spec's text is refused for (invisible, internal/spec), less
// the line and paragraph separators, which are space here and are folded as
// space is. The other format characters are part of how text is written and
// are kept: the joiner of an emoji sequence, the non-joiner of Persian and
// Indic words, the soft hyphen, the marks that say a direction and override
// none.
func unseen(r rune) bool {
	switch {
	case r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
	case r == 0x200b, r == 0x2060, r == 0xfeff:
	case r >= 0xe0000 && r <= 0xe007f:
	default:
		return false
	}
	return true
}

// Relative is p under root in slash form, and false when p is outside it.
func Relative(root, p string) (string, bool) {
	if !filepath.IsAbs(p) {
		p = filepath.ToSlash(filepath.Clean(p))
		return p, p != ".." && !strings.HasPrefix(p, "../")
	}
	r, err := filepath.Rel(root, p)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(r), true
}

// nameEnd is what a user name in a path cannot hold, inside encoded JSON.
const nameEnd = "[^-/\\s\"'`\\\\:;,()<>|=*{}$]"

// homePatterns are the forms a home directory is found in, each with what it
// is written as. They are tried in order, the longer form of a name first.
type homePatterns []struct {
	re *regexp.Regexp
	to []byte
}

// homes finds a person's name in a home directory, written as a path or as the
// folder name an agent derives from one. The patterns read encoded JSON, where
// a line break is a backslash and a letter, and a backslash is two.
var homes = sync.OnceValue(func() homePatterns {
	const (
		// "<", ">" and "&" as the encoder writes them, six bytes each
		// (\u003c, \u003e, \u0026). The last of the six is a letter or a
		// digit, so a path after a redirect (>/Users/ada/out) would start
		// after a byte of a name, and its home would be written.
		mark = `\\u00(?:3[cCeE]|26)`
		// What may stand before a path. "/home/" after a host name is part
		// of a web address, not a directory.
		lead = `(^|[^A-Za-z0-9._]|\\[nrt]|` + mark + `|-[A-Za-z])`
		// What may stand before a drive letter: the same, less the
		// separators, so the "x:" that ends one path of a list is no drive.
		driveLead = `(^|[^A-Za-z0-9._/\\]|\\[nrt]|` + mark + `|-[A-Za-z])`
		// Two more, of a file's address, that end in a letter: the host an
		// editor's link opens files by (vscode://file/Users/ada), and a
		// drive's colon as an address may write it (file:///c%3A/Users/ada).
		opener = `(://file|%3[Aa])`
		// A volume macOS mounts, by its name, which may hold a space (escaped
		// or not), and the one its own /Users is really on. A name ends at a
		// ";" or a "|", and in no space but an escaped one: the path after
		// either is another word's (ls /Volumes/Backup /Users/ada).
		// Docker Desktop shows a container the machine's own files under
		// /host_mnt, a Mac's from the root and Windows' by drive.
		volume = `/System/Volumes/Data|/host_mnt|/Volumes/(?:[^/"\\;|]|\\\\ )*(?:[^/"\\;|\s]|\\\\ )`
		// Where the home directories are: /Users and /home, also as Windows'
		// subsystem for Linux mounts a drive (/mnt/c/Users) and a shell
		// ported to Windows names one (/c/Users), /var/home, where an
		// image-based Linux keeps them, and on a volume.
		root = `(?:(?:/mnt|/host_mnt)?/[a-z]|/var|` + volume + `)?/(?:Users|home)/`
		// A separator of a Windows path: a slash, or a backslash, which is
		// two in JSON and four in JSON a transcript quotes.
		sep   = `(?:/|(?:\\\\)+)`
		plain = `(?:-|` + nameEnd + `)+`
		// A name with each space in it escaped (John\ Smith), which a shell
		// reads as one word whatever the case of its letters. A Windows path
		// has none: its backslash ends a directory's name.
		name = plain + `(?:(?:\\\\)+ ` + plain + `)*`
		// One more word of a name that holds spaces ("John Smith"), with the
		// particles before it ("Ludwig van Beethoven"). It starts with a
		// letter that is no lower case one, so a flag or a shell operator
		// is not read as one.
		word = ` (?:(?:van|von|der|den|de|da|di|du|del|la|le|al|bin|ibn) )*[\p{Lu}\p{Lt}\p{Lo}][\p{L}\p{N}_.-]*`
		// What says that such words are the name's and not the next word of a
		// command: a quote right before the path, the one that opens a JSON
		// string among them, or a file's address. A bare space parts two
		// words, and read as a name's it took the second path of
		// rm -rf /Users/ada Documents/old off the page, which then said that
		// another folder was removed.
		quote = "([\"'`])"
		// The end of a quoted path that is the home itself.
		closing = "\\\\*[\"'`]"
		// A file's address up to its path, with a host or a drive in it.
		file = `(file://[^/\s"'\\]*(?:/[A-Za-z]:)?)`
	)
	// Windows folds the case of a path, and a person types c:\users.
	drive := `[A-Za-z]:` + sep + `(?i:Users)` + sep + plain
	// A name with spaces is told from a path followed by other words by what
	// is before it (quote, file), the separator or the quote that follows it
	// and the case of its words (word).
	return homePatterns{
		{regexp.MustCompile(opener + root + name + `(?:` + word + `)+/`), []byte("${1}~/")},
		{regexp.MustCompile(file + root + name + `(?:` + word + `)+/`), []byte("${1}~/")},
		{regexp.MustCompile(opener + root + name), []byte("${1}~")},
		{regexp.MustCompile(quote + drive + `(?:` + word + `)+(` + sep + `|` + closing + `)`), []byte("${1}~${2}")},
		{regexp.MustCompile(driveLead + drive), []byte("${1}~")},
		{regexp.MustCompile(quote + root + name + `(?:` + word + `)+(/|` + closing + `)`), []byte("${1}~${2}")},
		{regexp.MustCompile(lead + root + name), []byte("${1}~")},
		{regexp.MustCompile(`(^|[^A-Za-z0-9-]|\\[nrt]|` + mark + `)-(?:Users|home)-` + nameEnd + `+`), []byte("${1}-~")},
	}
})

// noHomes is b with every home directory written as "~": this machine's own,
// wherever it is and whatever its name holds (ownHome), then any that reads
// as one.
func noHomes(b []byte) []byte {
	b = ownHome(b)
	for _, p := range homes() {
		b = p.re.ReplaceAll(b, p.to)
	}
	return b
}

// ownHome is b, encoded JSON, with the home directory of the person the page
// is made for written as "~". The patterns of homes know a home by where
// homes usually are; this one is known exactly, so it is found where no
// pattern would look (/data/people/ada, a drive of its own) and whole when
// its name holds a space. It is looked for as JSON holds it, and with
// slashes where the system writes backslashes. A home that is a root, or is
// not known, is left: "/" written as "~" would redact every path.
func ownHome(b []byte) []byte {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return b
	}
	home = filepath.Clean(home)
	if home == filepath.VolumeName(home)+string(filepath.Separator) {
		return b
	}
	return hideHome(b, home, runtime.GOOS == "darwin" || runtime.GOOS == "windows")
}

// hideHome is ownHome for the directory home. fold says the system reads a
// path in any case of its letters, as macOS does, where /users/ada is the home
// too. The folder name an agent derives from home is written as the patterns
// write one, "-~", and whole: they end a name at its first dash, so of
// -Users-john-smith-src they would leave the surname. A home of one part
// (/root) has none that is told from a flag (-root).
func hideHome(b []byte, home string, fold bool) []byte {
	slashed := filepath.ToSlash(home)
	forms := []string{"/System/Volumes/Data" + slashed, "/host_mnt" + slashed, home}
	if slashed != home {
		forms = append(forms, slashed)
	}
	for _, f := range forms {
		enc, err := json.Marshal(f)
		if err != nil {
			continue
		}
		b = replaceIn(b, enc[1:len(enc)-1], []byte("~"), fold, nameRuns)
	}
	if name := folderName(home); strings.Count(name, "-") > 1 {
		b = replaceIn(b, []byte(name), []byte("-~"), fold, func(c byte) bool { return c != '-' && nameRuns(c) })
	}
	return b
}

// folderName is the name an agent keeps a directory's sessions under: dir with
// a dash for each character that is no ASCII letter or digit.
func folderName(dir string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, dir)
}

// replaceName is b with to in place of each name that starts and ends where
// it is found. One that runs on into more of a name (/home/ada in /home/adam)
// is another name, and is left for the patterns. One that only ends a longer
// path is no home at all: with a home of /root, the "/root" of app/root.tsx
// is a file's name, and written as "~" it would name a file that is not there.
func replaceName(b, name, to []byte) []byte { return replaceIn(b, name, to, false, nameRuns) }

// replaceIn is replaceName with name found in any case of its ASCII letters
// where fold is set, and with runs to say which byte carries a name on.
func replaceIn(b, name, to []byte, fold bool, runs func(byte) bool) []byte {
	in := b // what name is looked for in, byte for byte as long as b
	if fold {
		in, name = lowered(b), lowered(name)
	}
	if len(name) == 0 || !bytes.Contains(in, name) {
		return b
	}
	var out []byte
	done := 0 // b up to here is in out
	for from := 0; ; {
		i := bytes.Index(in[from:], name)
		if i < 0 {
			return append(out, b[done:]...)
		}
		i += from
		from = i + len(name)
		if pathStarts(b, i) && !(from < len(b) && runs(b[from])) {
			out = append(append(out, b[done:i]...), to...)
			done = from
		}
	}
}

// lowered is b with its ASCII letters in lower case, a copy as long as b:
// bytes.ToLower may change the length of another letter, and a place found in
// one is a place in the other.
func lowered(b []byte) []byte {
	b = bytes.Clone(b)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return b
}

// pathStarts says whether a path may start at b[i], as lead and opener say it
// for the patterns of homes: at the start of the text, after a byte that is no
// part of a file's name, after the letter of a flag (-I/home/ada/inc), after a
// line break or a tab as JSON writes one, after what opens a path in a file's
// address (afterOpener), and after "<", ">" or "&" as the encoder writes one
// (afterMark).
func pathStarts(b []byte, i int) bool {
	if i == 0 {
		return true
	}
	c := b[i-1]
	letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	if !letter && c != '.' && c != '_' && (c < '0' || c > '9') {
		return true
	}
	if i < 2 {
		return false
	}
	return letter && b[i-2] == '-' || b[i-2] == '\\' && (c == 'n' || c == 'r' || c == 't') || afterOpener(b[:i]) || afterMark(b[:i])
}

// afterOpener says whether b ends as opener reads: in "://file", or in the
// colon of a drive as an address writes it.
func afterOpener(b []byte) bool {
	return bytes.HasSuffix(b, []byte("://file")) || bytes.HasSuffix(b, []byte("%3A")) || bytes.HasSuffix(b, []byte("%3a"))
}

// afterMark says whether b ends in "<", ">" or "&" as the encoder writes
// one: \u003c, \u003e or \u0026, which json.Marshal writes in lower case and
// another encoder may write in upper. A redirect or a job's "&" stands right
// before a path (cat </root/in, a&/root/b), and the last of its six bytes is
// a letter or a digit, which alone would read as more of a file's name.
func afterMark(b []byte) bool {
	if len(b) < 6 || string(b[len(b)-6:len(b)-2]) != `\u00` {
		return false
	}
	switch string(b[len(b)-2:]) {
	case "3c", "3C", "3e", "3E", "26":
		return true
	}
	return false
}

// nameRuns says whether c carries a name on: a letter, a digit, a dash, an
// underscore, or a byte of a letter outside ASCII.
func nameRuns(c byte) bool {
	return c >= 0x80 || c == '_' || c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// Fill is page with v in place of DataMark, as JSON. The encoder escapes
// every angle bracket, so no word in v can close the element that holds it.
// A page is made to be shared, so no home directory is written into it; this
// is the one door every word goes through.
func Fill(page string, v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return []byte(strings.Replace(page, DataMark, string(noHomes(b)), 1)), nil
}
