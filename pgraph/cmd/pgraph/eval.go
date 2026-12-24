package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/altrace-dev-role/rashomon/pgraph"
)

// evalTimeout bounds an eval's load. A corpus is small, but on an empty build
// cache its load also type-checks the standard library it imports, so it is
// given twice a sync's minute.
const evalTimeout = 2 * time.Minute

// labelsName is the label file of a corpus that -labels does not name.
const labelsName = "labels.tsv"

// runEval is `pgraph eval` (PF-PL13): the dispatch facts of the Go module at
// <corpus>, scored against its hand-written labels and printed as the one line
// a figure is published by (pgraph.Accuracy.Describe). That line is not folded
// to columns: it is quoted and compared whole. The status is 0 on a figure
// printed, 1 on a corpus or labels that cannot be read, 2 on a usage error.
// An eval only reads: no log, no lock and no .pgraph is written.
func runEval(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("pgraph eval", flag.ContinueOnError)
	fl.SetOutput(stderr)
	timeout := fl.Duration("timeout", evalTimeout, "the most the load of the corpus may take")
	labels := fl.String("labels", "", "read the labels from `path` (default <corpus>/"+labelsName+")")
	if err := fl.Parse(args); err != nil || fl.NArg() != 1 || *timeout <= 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	root, err := filepath.Abs(fl.Arg(0))
	if err == nil {
		root, err = filepath.EvalSymlinks(root)
	}
	if err != nil {
		err = fmt.Errorf("the corpus: %w", pathless(err))
	} else {
		if *labels == "" {
			*labels = filepath.Join(root, labelsName)
		}
		var line string
		if line, err = evalCorpus(ctx, root, *labels); err == nil {
			fmt.Fprintln(stdout, line)
			return 0
		}
	}
	if isColdModCache(err) {
		fmt.Fprint(stderr, coldCacheHint())
		return 1
	}
	fmt.Fprint(stderr, fitted(sanitize(err.Error(), fl.Arg(0), root)))
	return 1
}

// evalCorpus is the published line for the module at root against the labels
// at labelsPath. The labels are read first: a label file that does not parse
// is refused before the load, which is the slow part. The load is Load, with
// dependency bodies, since Dispatch refuses a program without them.
func evalCorpus(ctx context.Context, root, labelsPath string) (string, error) {
	b, err := readCapped(labelsPath, pgraph.MaxLabelBytes)
	var labels pgraph.Labels
	if err == nil {
		labels, err = pgraph.ParseLabels(b)
	}
	if err != nil {
		return "", fmt.Errorf("labels %s: %w", filepath.Base(labelsPath), pathless(err))
	}
	prog, err := pgraph.Load(ctx, root, pgraph.Config{})
	if err != nil {
		return "", err
	}
	got, err := pgraph.Dispatch(prog)
	if err != nil {
		return "", err
	}
	return pgraph.Score(got, labels.Truth).Describe(labels.Corpus), nil
}

// pathless is err without the path a file error carries. The label file may
// be anywhere, and a corpus that does not resolve has no resolved root, so
// sanitize cannot know either path to take it out.
func pathless(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}
