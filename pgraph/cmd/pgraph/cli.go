package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"syscall"
	"time"

	"github.com/altrace-dev-role/rashomon/pgraph"
)

// newFlags is a verb's flag set. The flag package writes what is wrong with
// an argument to stderr; the usage that follows is this command's own
// (usageEnd), so the package prints none.
func newFlags(name string, stderr io.Writer) *flag.FlagSet {
	fl := flag.NewFlagSet(name, flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.Usage = func() {}
	return fl
}

// usageEnd ends a call whose arguments asked for the usage or were wrong, and
// is its status. A person who asked (flag.ErrHelp) gets it on stdout, with
// fl's flags after it where the call named a verb, and status 0; an error
// gets it on stderr and status 2. A hook's stdout goes to the model, so a
// hook has it on stderr whatever was asked.
func usageEnd(fl *flag.FlagSet, err error, hook bool, stdout, stderr io.Writer) int {
	if hook || !errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stderr, usage)
		return 2
	}
	fmt.Fprint(stdout, usage)
	if fl != nil {
		fmt.Fprintf(stdout, "flags of %s:\n", fl.Name())
		fl.SetOutput(stdout)
		fl.PrintDefaults()
	}
	return 0
}

// The most rashomon's reader takes of a log and of a digests file, which is
// less than a sync writes (pgraph.MaxLogBytes). They are internal/platform's
// MaxLogBytes and MaxDigestsBytes, spelled again here since pgraph imports
// nothing of rashomon's; TestW9C_L14 holds the two pairs equal.
const (
	readerLogBytes    = 64 << 20
	readerDigestBytes = 16 << 20
)

// fileSizes is the bytes of the files one sync wrote that a reader caps.
type fileSizes struct{ log, digests int }

// sizeWarning is what a person's sync says of a file it wrote that rashomon
// will not read, "" where there is none. The sync succeeded, so without a
// word every later reading of the graph is unknown and names no reason.
func sizeWarning(s fileSizes) string {
	switch {
	case s.log > readerLogBytes:
		return fitted(fmt.Sprintf("warning: %s is %d MiB and rashomon reads at most %d, so it reads no fact of it; "+
			"pgraph compact <root> drops the retracted history", pgraph.LogFile, s.log>>20, readerLogBytes>>20))
	case s.digests > readerDigestBytes:
		return fitted(fmt.Sprintf("warning: %s is %d MiB and rashomon reads at most %d, so it reads no fact of this graph; "+
			"sync a root that holds fewer files", pgraph.DigestsFile, s.digests>>20, readerDigestBytes>>20))
	}
	return ""
}

// renamed is rename, tried again for about a third of a second where goos is
// windows. There a rename over a file another process has open fails, and a
// reader holds one of these files for as long as its read takes. Any other
// system renames over an open file, and any other failure is final.
func renamed(goos string, rename func() error) error {
	const sharingViolation = syscall.Errno(32) // Windows' ERROR_SHARING_VIOLATION
	err := rename()
	for wait := 5 * time.Millisecond; err != nil && goos == "windows" && wait < 300*time.Millisecond; wait *= 2 {
		if !errors.Is(err, fs.ErrPermission) && !errors.Is(err, sharingViolation) {
			break
		}
		time.Sleep(wait)
		err = rename()
	}
	return err
}
