package learn

import (
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/episode"
)

// SourceIndex is source records found by commit and by pull request, each
// review comment's finding read once: what a report that asks SourceRecurrence
// of every finding and every pull request reads instead of all the records
// each time. It holds the records it was given and is not for a caller that
// changes them after.
type SourceIndex struct {
	recs []SourceRecord
	// byCommit is the records by the first commitPrefix digits of their commit,
	// the least sameCommit compares; byPR the review records by pull request.
	// Both hold places in recs, in its order.
	byCommit map[string][]int
	byPR     map[string][]int
	findings map[int]SourceEpisode
}

const commitPrefix = 7

// NewSourceIndex indexes recs.
func NewSourceIndex(recs []SourceRecord) *SourceIndex {
	x := &SourceIndex{recs: recs, byCommit: map[string][]int{}, byPR: map[string][]int{}, findings: map[int]SourceEpisode{}}
	for i, r := range recs {
		if hexSHA(r.Commit) {
			x.byCommit[r.Commit[:commitPrefix]] = append(x.byCommit[r.Commit[:commitPrefix]], i)
		}
		if r.Source != "review" {
			continue
		}
		x.byPR[prOf(r.ID)] = append(x.byPR[prOf(r.ID)], i)
		if e, ok := findingEpisode(r); ok {
			x.findings[i] = e
		}
	}
	return x
}

// onCommit is the places of the records of the commit sha, in order.
func (x *SourceIndex) onCommit(sha string) []int {
	if !hexSHA(sha) {
		return nil
	}
	var out []int
	for _, i := range x.byCommit[sha[:commitPrefix]] {
		if sameCommit(x.recs[i].Commit, sha) {
			out = append(out, i)
		}
	}
	return out
}

// Recurrence is SourceRecurrence over the records indexed.
func (x *SourceIndex) Recurrence(k episode.Key, commits []string) Recurrence {
	if !comparableKey(k) {
		return RecurrenceUnknown
	}
	prs := map[string]bool{}
	for _, c := range commits {
		for _, i := range x.onCommit(c) {
			switch r := x.recs[i]; r.Source {
			case "review":
				prs[prOf(r.ID)] = true
			case "git":
				for _, l := range r.Links {
					if pr, ok := strings.CutPrefix(l, "pr:"); ok {
						prs[pr] = true
					}
				}
			}
		}
	}
	answer := RecurrenceUnknown
	for pr := range prs {
		for _, i := range x.byPR[pr] {
			answer = RecurrenceAbsent
			if e, ok := x.findings[i]; ok && raises(e, k) {
				return RecurrencePresent
			}
		}
	}
	return answer
}
