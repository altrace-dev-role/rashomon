package secretshape

import (
	"regexp"
	"sync"
)

// lazyRegexp compiles pattern on first use and never again. A package-scope
// regexp.MustCompile would run in every process that links this package,
// hooks included, whether or not it ever screens a value; this is the
// on-first-use form instead, so a caller that never asks pays for no compile.
//
// A pattern that is itself built, as denyRE's is from its rules, is given as
// build and resolved at the first text or get.
type lazyRegexp struct {
	once    sync.Once
	re      *regexp.Regexp
	pattern string
	build   func() string
	built   sync.Once
}

// text is the pattern, built on first use when it was given as build.
func (l *lazyRegexp) text() string {
	l.built.Do(func() {
		if l.build != nil {
			l.pattern = l.build()
		}
	})
	return l.pattern
}

func (l *lazyRegexp) get() *regexp.Regexp {
	l.once.Do(func() {
		l.re = regexp.MustCompile(l.text())
	})
	return l.re
}
