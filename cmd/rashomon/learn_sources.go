package main

import (
	"fmt"
	"io"
	"os"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/learn"
)

// learnSourcesUsage is the usage screen's entry for the sources verb, joined
// as learnUsage is.
const learnSourcesUsage = `  rashomon learn sources         count the review, ticket, wiki and git-export
                               records you placed under sources/, and what
                               each gives; reads them, writes nothing
`

// cmdLearnSources is `rashomon learn sources`: it reads the project's
// sources (learn.ReadSources) and prints what they give: the records and
// those left out, the episodes of each source, the knowledge rows of the
// wiki, and, for each review finding, on how many other pull requests the
// same finding is raised (learn.SourceRecurrence). It writes nothing.
func cmdLearnSources(stdout io.Writer) error {
	st, err := openStoreForRead()
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	set, err := learn.ReadSources(st.Root(), learn.SourcesDir(st.Root(), cwd))
	if err != nil {
		return err
	}
	printSources(stdout, set)
	return nil
}

func printSources(w io.Writer, set learn.SourceSet) {
	fmt.Fprintf(w, "%d source records read, %d files left out", len(set.Records), set.Skipped)
	if set.OverCap {
		if len(set.Records) >= learn.SourceMaxRecords {
			fmt.Fprintf(w, "; reading stopped at %d records", learn.SourceMaxRecords)
		} else {
			fmt.Fprintf(w, "; reading stopped at %d MiB", learn.CapSources>>20)
		}
	}
	fmt.Fprintln(w)
	eps := learn.SourceEpisodes(set.Records)
	idx := learn.NewSourceIndex(set.Records)
	for _, e := range eps {
		line := fmt.Sprintf("%s %s: %s in %q", e.Source, e.ID, e.Key.Kind, e.Key.Scope.Dir)
		if e.Key.Kind == episode.ReviewFinding {
			line += fmt.Sprintf(", raised again on %d other pull requests", findingRecurrences(e, set.Records, idx))
		}
		fmt.Fprintln(w, line)
	}
	for _, k := range learn.SourceKnowledgeRows(set.Records) {
		fmt.Fprintf(w, "wiki %s: %s for %d paths: %s\n", k.ID, k.Kind, len(k.AppliesTo), k.Text)
	}
}

// findingRecurrences counts the other pull requests on which the finding of
// e is raised again, each tested as the pull request its commit went into.
func findingRecurrences(e learn.SourceEpisode, recs []learn.SourceRecord, idx *learn.SourceIndex) int {
	n := 0
	seen := map[string]bool{}
	for _, r := range recs {
		pr := learn.PullRequestOf(r.ID)
		if r.Source != "review" || r.Commit == "" || pr == learn.PullRequestOf(e.ID) || seen[pr] {
			continue
		}
		seen[pr] = true
		if idx.Recurrence(e.Key, []string{r.Commit}) == learn.RecurrencePresent {
			n++
		}
	}
	return n
}
