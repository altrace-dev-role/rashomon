package main

import (
	"fmt"
	"io"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/recap"
)

// statusRecap reports the exception line's own evaluation history: whether a
// Stop/StopFailure has ever been evaluated here, when the last one was, and
// whether it completed cleanly (H-92).
//
// Silence on Stop is a notification policy, never a claim that the turn was
// clean -- a plugin can be disabled, a hook can fail to run, a turn can end
// without Stop at all -- so this is the fact silence itself cannot carry.
// "Evaluated, no findings" and "not evaluated" have to read as different
// lines here, or exception-only notification collapses into silence-reads-
// as-zero, which is the whole failure this part exists to avoid.
func statusRecap(stdout io.Writer, root string) error {
	evaluated, lastAt, healthy, err := recap.Status(root)
	switch {
	case err != nil:
		fmt.Fprintf(stdout, "recap: %s (state unreadable)\n", statusUnknown)
	case !evaluated:
		fmt.Fprintln(stdout, "recap: not evaluated (no Stop/StopFailure has completed here yet)")
	case !healthy:
		fmt.Fprintf(stdout, "recap: evaluated, last at %s -- that run did not complete cleanly\n",
			lastAt.UTC().Format(time.RFC3339))
	default:
		fmt.Fprintf(stdout, "recap: evaluated, last at %s\n", lastAt.UTC().Format(time.RFC3339))
	}
	return nil
}
