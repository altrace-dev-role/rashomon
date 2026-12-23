// Package pagetext is the one way words from a transcript or a graph reach an
// offline page: cleaned of secrets and control characters, made relative to
// the repository, and written into the page as escaped JSON.
package pagetext

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/secretshape"
)

// DataMark is where a page takes its data.
const DataMark = "__DATA__"

// Clean is s fit for a page: secrets redacted, control characters and runs of
// space folded to one space, cut to max bytes on a rune boundary.
func Clean(s string, max int) string {
	s, _ = secretshape.Redact(s)
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r <= ' ' || r == 0x7f }), " ")
	if len(s) <= max {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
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

// Fill is page with v in place of DataMark, as JSON. The encoder escapes
// every angle bracket, so no word in v can close the element that holds it.
func Fill(page string, v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return []byte(strings.Replace(page, DataMark, string(b), 1)), nil
}
