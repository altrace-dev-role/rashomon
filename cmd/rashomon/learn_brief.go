package main

import (
	"fmt"
	"io"

	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// learnBriefUsage is the usage screen's entry for the two brief ranker
// verbs, joined as learnUsage is.
const learnBriefUsage = `  rashomon learn brief-fit FILE  fit the brief's line weights from labelled
                               rows (ndjson, label 1 if the fact was later
                               needed) and keep them under learn/
  rashomon learn brief-eval FILE print recall at 3 and 6 of the rows in FILE
                               ranked by the kept weights; writes nothing
`

// readBriefRows is the rows of FILE (ParseRankRows, read capped).
func readBriefRows(file string) ([]learn.RankRow, error) {
	b, err := regfile.ReadCapped(file, learn.RankReadCap)
	if err != nil {
		return nil, err
	}
	return learn.ParseRankRows(b)
}

// cmdLearnBriefFit is `rashomon learn brief-fit FILE`: the offline fit of the
// brief's ranker (learn.FitRank), its weights kept in rank.json.
func cmdLearnBriefFit(file string, stdout io.Writer) error {
	rows, err := readBriefRows(file)
	if err != nil {
		return err
	}
	st, err := openStoreForRead()
	if err != nil {
		return err
	}
	_, dir, err := bodiesProject()
	if err != nil {
		return err
	}
	w, err := learn.FitRank(rows, learn.RankRidge)
	if err != nil {
		return err
	}
	if err := learn.WriteRankWeights(st.Root(), dir, w); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "fitted %d rows; weights kept in %s\n", len(rows), learn.FileRank)
	fmt.Fprintf(stdout, "closeness %.3f freshness %.3f evidence %.3f\n", w[0], w[1], w[2])
	fmt.Fprintf(stdout, "authority %.3f usefulness %.3f\n", w[3], w[4])
	return nil
}

// cmdLearnBriefEval is `rashomon learn brief-eval FILE`: it ranks the rows by
// the project's weights (the default where none are kept) and prints recall
// at 3 and 6 of the rows labelled needed, and the precision of the lines the
// brief's budget would keep. It writes nothing.
func cmdLearnBriefEval(file string, stdout io.Writer) error {
	rows, err := readBriefRows(file)
	if err != nil {
		return err
	}
	st, err := openStoreForRead()
	if err != nil {
		return err
	}
	_, dir, err := bodiesProject()
	if err != nil {
		return err
	}
	w, err := learn.LoadRankWeights(st.Root(), dir)
	if err != nil {
		return err
	}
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
	shown := learn.SelectBrief(ranked)
	sample := make([]string, len(shown))
	for i, r := range shown {
		sample[i] = r.ID
	}
	if v, ok := learn.PrecisionOfSample(sample, needed); ok {
		fmt.Fprintf(stdout, "precision of the %d lines kept %.3f\n", len(sample), v)
	}
	return nil
}
