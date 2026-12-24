package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/altrace-dev-role/rashomon/pgraph"
)

// runCompact implements `pgraph compact [-timeout d] <root>` (PF-PL5): it
// rewrites <root>/.pgraph/pgraph.log to live Assert records only under the
// root lock and updates <root>/.pgraph/pgraph.walk's log SHA-256 vouch when
// the walk file vouched for the prior log, so internal/platform keeps reading
// the compacted log without a re-sync.
func runCompact(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("pgraph compact", flag.ContinueOnError)
	fl.SetOutput(stderr)
	timeout := fl.Duration("timeout", defaultTimeout, "the most waiting for the root lock may take")
	if err := fl.Parse(args); err != nil || fl.NArg() != 1 || *timeout <= 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	abs, err := filepath.Abs(fl.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "pgraph compact: %s\n", sanitize(err.Error(), fl.Arg(0), ""))
		return 1
	}
	before, after, err := compactRoot(ctx, abs)
	if err != nil {
		fmt.Fprintf(stderr, "pgraph compact: %s\n", sanitize(err.Error(), fl.Arg(0), abs))
		return 1
	}
	fmt.Fprintf(stdout, "compacted %d records to %d live facts\n", before, after)
	return 0
}

func compactRoot(ctx context.Context, abs string) (before, after int, err error) {
	unlock, err := lockRoot(ctx, abs)
	if err != nil {
		return 0, 0, err
	}
	defer unlock()
	dir := filepath.Join(abs, pgraph.StateDir)
	logPath := filepath.Join(dir, pgraph.LogFile)
	raw, err := readCapped(logPath, pgraph.MaxLogBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	l, err := pgraph.DecodeLog(raw)
	if err != nil {
		return 0, 0, err
	}
	compacted := l.Compact()
	enc := compacted.Encode()
	before, after = l.Len(), compacted.Len()
	if before == after {
		return before, after, nil
	}
	last := readWalk(dir)
	digests, errD := readCapped(filepath.Join(dir, pgraph.DigestsFile), pgraph.MaxLogBytes)
	symbols, errS := readCapped(filepath.Join(dir, pgraph.SymbolsFile), pgraph.MaxLogBytes)
	sd, err := stateDir(abs, false)
	if err != nil {
		return 0, 0, err
	}
	defer sd.Close()
	if err := writeAtomic(sd, pgraph.LogFile, enc); err != nil {
		return 0, 0, err
	}
	if last.synced && last.log == sum(raw) && errD == nil && errS == nil {
		if err := writeAtomic(sd, walkFile, encodeWalk(last.walk, enc, digests, symbols)); err != nil {
			return 0, 0, err
		}
	} else if last.synced && last.log == sum(raw) && errD == nil && os.IsNotExist(errS) {
		if err := writeAtomic(sd, walkFile, encodeWalk(last.walk, enc, digests, nil)); err != nil {
			return 0, 0, err
		}
	}
	return before, after, nil
}
