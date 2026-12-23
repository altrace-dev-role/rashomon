package slot

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
)

// Self is the words that run this binary, for a line the person reads and
// may paste: SelfName where a rashomon is on their PATH, else the binary's
// absolute path, inside single quotes, which a shell reads as one word. A
// path names the person's home folder, so no steer line records one (steer's
// slotsFrom) and no text for the agent holds one.
type Self string

// SelfName is the binary by its name.
const SelfName Self = "rashomon"

const maxSelfBytes = 512

// Validate admits SelfName and a clean absolute path of printed characters
// with no quote in it.
func (s Self) Validate() error {
	p := string(s)
	switch {
	case s == SelfName:
		return nil
	case len(p) > maxSelfBytes:
		return fmt.Errorf("slot: the binary's path is over %d bytes", maxSelfBytes)
	case !filepath.IsAbs(p) || filepath.Clean(p) != p:
		return errors.New("slot: the binary's path is not a clean absolute path")
	case strings.ContainsFunc(p, func(r rune) bool { return r == '\'' || r == unicode.ReplacementChar || !unicode.IsPrint(r) }):
		return errors.New("slot: the binary's path holds a quote or an unprinted character")
	}
	return nil
}

// ByPath reports a binary named by its path.
func (s Self) ByPath() bool { return s != SelfName }

func (s Self) Text() string {
	if s.ByPath() {
		return quoted(string(s))
	}
	return string(s)
}

func (s Self) bind() (Value, error) { return checked(s, s.Validate()) }
