// Package pagetext is the one way words from a transcript or a graph reach an
// offline page: cleaned of secrets and control characters, made relative to
// the repository, and written into the page as escaped JSON.
package pagetext

import (
	"encoding/json"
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

// homes finds a person's name in a home directory, written as a path or as the
// folder name an agent derives from one. The patterns read encoded JSON, where
// a line break is a backslash and a letter.
var homes = sync.OnceValues(func() (*regexp.Regexp, *regexp.Regexp) {
	// "/home/" after a host name is part of a web address, not a directory.
	path := `/Users/(?:-|` + nameEnd + `)+|(^|[^A-Za-z0-9.]|\\[nrt]|-[A-Za-z])/home/(?:-|` + nameEnd + `)+`
	slug := `(^|[^A-Za-z0-9-]|\\[nrt])-(?:Users|home)-` + nameEnd + `+`
	return regexp.MustCompile(path), regexp.MustCompile(slug)
})

// noHomes is b with every home directory written as "~".
func noHomes(b []byte) []byte {
	path, slug := homes()
	return slug.ReplaceAll(path.ReplaceAll(b, []byte("${1}~")), []byte("${1}-~"))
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
