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
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/secretshape"
)

// DataMark is where a page takes its data.
const DataMark = "__DATA__"

// Clean is s fit for a page: secrets redacted, control characters and runs of
// space folded to one space, cut to max bytes between words, or inside one
// too long to leave out.
func Clean(s string, max int) string {
	s, _ = secretshape.Redact(s)
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r <= ' ' || r == 0x7f }), " ")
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
		// What may stand before a path. "/home/" after a host name is part
		// of a web address, not a directory.
		lead = `(^|[^A-Za-z0-9._]|\\[nrt]|-[A-Za-z])`
		// What may stand before a drive letter: the same, less the
		// separators, so the "x:" that ends one path of a list is no drive.
		driveLead = `(^|[^A-Za-z0-9._/\\]|\\[nrt]|-[A-Za-z])`
		// Where the home directories are: /Users and /home, also as Windows'
		// subsystem for Linux mounts a drive (/mnt/c/Users) and a shell
		// ported to Windows names one (/c/Users), and /var/home, where an
		// image-based Linux keeps them.
		root = `(?:(?:/mnt)?/[a-z]|/var)?/(?:Users|home)/`
		// A separator of a Windows path: a slash, or a backslash, which is
		// two in JSON and four in JSON a transcript quotes.
		sep  = `(?:/|(?:\\\\)+)`
		name = `(?:-|` + nameEnd + `)+`
		// One more word of a name that holds spaces ("John Smith"). A word
		// starts with a letter or a digit, so a flag or a shell operator
		// after a path is not read as one.
		word = ` [\p{L}\p{N}][\p{L}\p{N}_.-]*`
	)
	drive := driveLead + `[A-Za-z]:` + sep + `Users` + sep + name
	// A name with spaces is told from a path followed by other words by the
	// separator that follows it: the words before a separator are a folder's.
	return homePatterns{
		{regexp.MustCompile(drive + `(?:` + word + `)+(` + sep + `)`), []byte("${1}~${2}")},
		{regexp.MustCompile(drive), []byte("${1}~")},
		{regexp.MustCompile(lead + root + name + `(?:` + word + `)+/`), []byte("${1}~/")},
		{regexp.MustCompile(lead + root + name), []byte("${1}~")},
		{regexp.MustCompile(`(^|[^A-Za-z0-9-]|\\[nrt])-(?:Users|home)-` + nameEnd + `+`), []byte("${1}-~")},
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
	forms := []string{home}
	if s := filepath.ToSlash(home); s != home {
		forms = append(forms, s)
	}
	for _, f := range forms {
		enc, err := json.Marshal(f)
		if err != nil {
			continue
		}
		b = replaceName(b, enc[1:len(enc)-1], []byte("~"))
	}
	return b
}

// replaceName is b with to in place of each name that ends where it is found:
// one that runs on into more of a name (/home/ada in /home/adam) is another
// name, and is left for the patterns.
func replaceName(b, name, to []byte) []byte {
	if len(name) == 0 || !bytes.Contains(b, name) {
		return b
	}
	var out []byte
	for {
		i := bytes.Index(b, name)
		if i < 0 {
			return append(out, b...)
		}
		end := i + len(name)
		out = append(out, b[:i]...)
		if end < len(b) && nameRuns(b[end]) {
			out = append(out, name...)
		} else {
			out = append(out, to...)
		}
		b = b[end:]
	}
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
