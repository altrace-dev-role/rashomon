package brief

import (
	"time"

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
