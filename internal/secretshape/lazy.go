package secretshape

import (
	"regexp"
	"strings"
	"sync"
)

// lazyRegexp compiles pattern on first use and never again. A package-scope
// regexp.MustCompile would run in every process that links this package,
// hooks included, whether or not it ever screens a value; this is the
// on-first-use form instead, so a caller that never asks pays for no compile.
type lazyRegexp struct {
	once    sync.Once
	re      *regexp.Regexp
	pattern string
	// parts, when set, are the alternatives of the pattern, joined with `|`
	// on first use: a strings.Join in the package-scope initialiser would run
	// in every process that links the package (RES-2).
	parts []string
}

// source is the pattern as one string.
func (l *lazyRegexp) source() string {
	if l.parts != nil {
		return strings.Join(l.parts, "|")
	}
	return l.pattern
}

func (l *lazyRegexp) get() *regexp.Regexp {
	l.once.Do(func() {
		l.re = regexp.MustCompile(l.source())
	})
	return l.re
}
