package brief

import (
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/gateinfer"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// beside is what the index requires beside in, the inferred command (card
// REQLINE2): more, how many required test families are not the command's
// own, and own, whether one is, as verify.RequiredBeside decides them from
// the command's words and its directory. It reads the install key under
// storeRoot, so the words digest as the Stop's did, and opens no store and
// makes nothing (K1). No storeRoot, a key that does not read, or no gate is
// (0, false), and the line is then REQLINE1's.
func beside(root, storeRoot string, idx *verify.ProjectIndex, in gateinfer.Inferred) (more int, own bool) {
	if storeRoot == "" {
		return 0, false
	}
	key, err := store.ReadKey(storeRoot)
	if err != nil {
		return 0, false
	}
	// The gate as the Stop builds it: inferredGate reads Argv and Dir for
	// its runner and location (cmd/rashomon/gateinfer_stop.go).
	inf := &verify.InferredGate{Argv: in.Argv, Dir: in.Dir}
	b, ok := verify.RequiredBeside(inf, key, root, idx, time.Now().UnixMilli())
	if !ok {
		return 0, false
	}
	return b.Others, b.Own
}

// quoteCut is s quoted, at most n runes with its two quotes: whole where
// that fits, else its longest head that fits with "..." after it. The quoted
// form is what is measured. A quote, a backslash and a rune that does not
// print are each longer quoted than raw, so text cut raw to its room and
// then quoted ran past it, and Render cut the line's end at Width: the
// closing quote and the words after it, which on a spec gate's line are its
// trust. The head ends between two runes, so no escape is cut in half.
func quoteCut(s string, n int) string {
	const dots = "..."
	w, keep := 2, 0 // the runes so far, quotes included; the bytes of s that fit with dots after them
	for i := 0; i < len(s); {
		_, size := utf8.DecodeRuneInString(s[i:])
		w += utf8.RuneCountInString(strconv.Quote(s[i:i+size])) - 2
		if w > n {
			return strconv.Quote(s[:keep] + dots)
		}
		i += size
		if w+len(dots) <= n {
			keep = i
		}
	}
	return strconv.Quote(s)
}
