package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// learnBriefUsage is the usage screen's entry for the two brief ranker
// verbs, joined as learnUsage is.
const learnBriefUsage = `  rashomon learn brief-fit FILE [--weights OUT]
                               fit the brief's line weights from labelled
                               rows (ndjson, label 1 if the fact was later
                               needed) and write the five numbers to
                               .rashomon/rank.json in this repository, or
                               to OUT; the store keeps none of it
  rashomon learn brief-eval FILE [--weights IN]
                               print recall at 3 and 6 of the rows in FILE
                               ranked by the repository's weights, or IN's;
                               the default where there is no file; writes
                               nothing
`

// briefArgs is what a brief ranker verb was given: the one FILE of rows,
// and the file --weights names, "" for the repository's own.
func briefArgs(verb string, args []string) (file, weights string, err error) {
	named := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--weights":
			if named || i+1 == len(args) || args[i+1] == "" {
				return "", "", fmt.Errorf("learn %s: --weights takes one FILE", verb)
			}
			i++
			weights, named = args[i], true
		case strings.HasPrefix(a, "-"):
			return "", "", fmt.Errorf("unknown argument %q", a)
		case file != "":
			return "", "", fmt.Errorf("learn %s takes one FILE of rows, and got %q too", verb, a)
		default:
			file = a
		}
	}
	if file == "" {
		return "", "", fmt.Errorf("learn %s needs the FILE of rows", verb)
	}
	return file, weights, nil
}

// rankRoot is the repository whose weights a brief ranker verb reads and
// writes: the directory at or above the working directory that holds an
// index, where the lexicon is too; with none, the git root at or above it;
// with neither, the working directory.
func rankRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	if at := graph.FindIndex(cwd); at != "" {
		return at, nil
	}
	if root, ok := gitRootOf(cwd); ok {
		return root, nil
	}
	return cwd, nil
}

// readBriefRows is the rows of FILE (ParseRankRows, read capped).
func readBriefRows(file string) ([]learn.RankRow, error) {
	b, err := regfile.ReadCapped(file, learn.RankReadCap)
	if err != nil {
		return nil, err
	}
	return learn.ParseRankRows(b)
}

// cmdLearnBriefFit is `rashomon learn brief-fit FILE [--weights OUT]`: the
// offline fit of the brief's ranker (learn.FitRank). Its five numbers go to
// .rashomon/rank.json under the repository's root (rankRoot), a file a
// person reads and commits as they do the lexicon, or to OUT. It needs no
// store and writes nothing under one.
func cmdLearnBriefFit(args []string, stdout io.Writer) error {
	file, out, err := briefArgs("brief-fit", args)
	if err != nil {
		return err
	}
	rows, err := readBriefRows(file)
	if err != nil {
		return err
	}
	w, err := learn.FitRank(rows, learn.RankRidge)
	if err != nil {
		return err
	}
	next := "the prompt brief orders its related lines by it from now on; it is the repository's, yours to read over and commit; rashomon learn brief-eval FILE scores it"
	if out != "" {
		err = learn.WriteRankWeightsTo(out, w)
		next = "no brief reads it there, only " + learn.FileRank + "; rashomon learn brief-eval FILE --weights " + shown(out) + " scores it"
	} else {
		var root string
		if root, err = rankRoot(); err == nil {
			out, err = learn.WriteRankWeights(root, w)
		}
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "fitted %d rows; wrote the weights to %s\n", len(rows), shown(out))
	fmt.Fprintf(stdout, "closeness %.3f freshness %.3f evidence %.3f\n", w[0], w[1], w[2])
	fmt.Fprintf(stdout, "authority %.3f usefulness %.3f\n", w[3], w[4])
	fmt.Fprintf(stdout, "the file holds five numbers and no text; %s\n", next)
	return nil
}

// briefWeights is the weights brief-eval ranks by and the line that says
// where they are from: the file --weights names, else the repository's,
// else the default.
func briefWeights(named string) (learn.RankWeights, string, error) {
	if named != "" {
		w, err := learn.ReadRankWeights(named)
		return w, "weights: " + shown(named), err
	}
	root, err := rankRoot()
	if err != nil {
		return learn.RankWeights{}, "", err
	}
	w, kept, err := learn.LoadRankWeights(root)
	if err != nil || kept {
		return w, "weights: " + learn.FileRank + " of " + shown(root), err
	}
	return w, "weights: the default; no " + learn.FileRank + " in " + shown(root) + " (rashomon learn brief-fit FILE writes one)", nil
}

// liveRankWeights is the weights the repository at root keeps, for a brief to
// rank its related lines by (engine.Options.RankWeights): nil with no file,
// so the engine's own sum ranks and not the default weights, which nobody
// fitted here; nil and the error for a file that does not read, so a brief
// is never lost to one.
func liveRankWeights(root string) (*[learn.RankFeatures]float64, error) {
	kept, found, err := learn.LoadRankWeights(root)
	if err != nil || !found {
		return nil, err
	}
	w := [learn.RankFeatures]float64(kept)
	return &w, nil
}

// rankLine says what graph brief ranked its related lines by where the
// repository keeps weights, and nothing where it keeps none.
func rankLine(stdout io.Writer, used bool, err error) {
	switch {
	case err != nil:
		fmt.Fprintf(stdout, "rank weights: not used, %s does not read: %v\n", learn.FileRank, err)
	case used:
		fmt.Fprintf(stdout, "rank weights: %s orders the related lines\n", learn.FileRank)
	}
}

// cmdLearnBriefEval is `rashomon learn brief-eval FILE [--weights IN]`: it
// ranks the rows by the weights (briefWeights) and prints recall at 3 and 6
// of the rows labelled needed, and the precision of the lines the brief's
// budget would keep. It writes nothing.
func cmdLearnBriefEval(args []string, stdout io.Writer) error {
	file, in, err := briefArgs("brief-eval", args)
	if err != nil {
		return err
	}
	rows, err := readBriefRows(file)
	if err != nil {
		return err
	}
	w, from, err := briefWeights(in)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, from)
	ranked := learn.RankRows(rows, w)
	needed := map[string]bool{}
	ids := make([]string, len(ranked))
	for i, r := range ranked {
		ids[i] = r.ID
		needed[r.ID] = needed[r.ID] || r.Label == 1
	}
	for _, k := range []int{3, 6} {
		if v, ok := learn.RecallAtK(ids, needed, k); ok {
			fmt.Fprintf(stdout, "recall@%d %.3f\n", k, v)
		} else {
			fmt.Fprintf(stdout, "recall@%d none of the %d rows was needed\n", k, len(rows))
		}
	}
	shownRows := learn.SelectBrief(ranked)
	sample := make([]string, len(shownRows))
	for i, r := range shownRows {
		sample[i] = r.ID
	}
	if v, ok := learn.PrecisionOfSample(sample, needed); ok {
		fmt.Fprintf(stdout, "precision of the %d lines kept %.3f\n", len(sample), v)
	}
	return nil
}
