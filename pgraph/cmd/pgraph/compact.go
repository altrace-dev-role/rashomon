package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/altrace-dev-role/rashomon/pgraph"
)

// runCompact implements `pgraph compact [-timeout d] <root>` (PF-PL5): it
// rewrites <root>/.pgraph/pgraph.log to live Assert records only under the
// root lock and updates <root>/.pgraph/pgraph.walk's log SHA-256 vouch when
// the walk file vouched for the prior log, so internal/platform keeps reading
// the compacted log without a re-sync. That holds for a walk file of four
// lines too, from a pgraph before the symbols sidecar; a walk file that
// holds a refusal is removed, so the next hook syncs the tree again
// (compactedWalk). The compacted log keeps the time the prior log was
// written, which is -cha-debounce's clock. A root with no log is an error
// that says so: "compacted 0 records" would read as a log compacted.
func runCompact(args []string, stdout, stderr io.Writer) int {
	fl := newFlags("pgraph compact", stderr)
	timeout := fl.Duration("timeout", defaultTimeout, "the most waiting for the root lock may take")
	if err := fl.Parse(args); err != nil || fl.NArg() != 1 || *timeout <= 0 {
		return usageEnd(fl, err, false, stdout, stderr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	abs, err := filepath.Abs(fl.Arg(0))
	if err != nil {
		fmt.Fprint(stderr, fitted("compact: "+sanitize(err.Error(), fl.Arg(0), "")))
		return 1
	}
	before, after, err := compactRoot(ctx, abs)
	if err != nil {
		fmt.Fprint(stderr, fitted("compact: "+sanitize(err.Error(), fl.Arg(0), abs)))
		return 1
	}
	fmt.Fprintf(stdout, "compacted %d records to %d live facts\n", before, after)
	return 0
}

// compactRoot is the compaction of abs's log: how many records it held, and
// how many it holds after. Where the root has no lock to give (lockRoot's
// held), a sync may write the log while this one is made, and the rename would
// drop what that sync recorded. So the log is read again just before the
// rename, and one that changed is refused (unchanged).
func compactRoot(ctx context.Context, abs string) (before, after int, err error) {
	unlock, locked, err := lockRoot(ctx, abs)
	if err != nil {
		return 0, 0, err
	}
	defer unlock()
	dir := filepath.Join(abs, pgraph.StateDir)
	logPath := filepath.Join(dir, pgraph.LogFile)
	name := filepath.Join(pgraph.StateDir, pgraph.LogFile)
	l, raw, err := readLogBytes(logPath, name)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, 0, fmt.Errorf("there is no %s here, so nothing to compact; pgraph sync <root> writes one", name)
	}
	if err != nil {
		return 0, 0, err
	}
	compacted := l.Compact()
	enc := compacted.Encode()
	before, after = l.Len(), compacted.Len()
	if before == after {
		return before, after, nil
	}
	// The log's time is -cha-debounce's clock, and the compacted log holds
	// no dispatch fact the old one did not: it keeps the old one's time, or
	// a compaction would put off the next run of the dispatch by a debounce.
	var written time.Time
	if fi, err := os.Lstat(logPath); err == nil {
		written = fi.ModTime()
	}
	walk, walkErr := readCapped(filepath.Join(dir, walkFile), maxWalkBytes)
	sd, err := stateDir(abs, false)
	if err != nil {
		return 0, 0, err
	}
	defer sd.Close()
	if !locked {
		if err := unchanged(logPath, pgraph.MaxLogBytes, raw); err != nil {
			return 0, 0, err
		}
	}
	if err := writeAtomicAt(sd, pgraph.LogFile, enc, written); err != nil {
		return 0, 0, err
	}
	// A walk file that cannot be read is left as it is: it vouched for
	// nothing a reader would take, and the next sync rewrites it.
	if walkErr != nil {
		return before, after, nil
	}
	switch next, remove := compactedWalk(walk, sum(raw), sum(enc)); {
	case remove:
		if err := sd.Remove(walkFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return 0, 0, err
		}
	case next != nil:
		if err := writeAtomic(sd, walkFile, next); err != nil {
			return 0, 0, err
		}
	}
	return before, after, nil
}
